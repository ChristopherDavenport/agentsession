package agentsession

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/ChristopherDavenport/openresponses"
)

// The edges a [TraceStep] follows that are no link's relation: the
// member that names the other point. A step along a link that no entry's
// parents gives a point to has the link's Rel as its Edge.
const (
	// TraceParents: the entry's parents names the point.
	TraceParents = "parents"
	// TraceCopiedFrom: the item was copied from the point.
	TraceCopiedFrom = "copied_from"
	// TraceFromLink: the item's from_link names no link on its path.
	TraceFromLink = "from_link"
	// TraceBranchSummary: the summary was made from the branch ending at
	// the point.
	TraceBranchSummary = "branch_summary"
	// TraceBase: the session is a fork and opens with the path to the
	// point, which another session wrote.
	TraceBase = "base"
	// TraceParentSession: the session the header names started this one,
	// at the point where it linked it.
	TraceParentSession = "parent_session"
	// TraceClaim: a custom entry of a namespace the caller of [Trace]
	// named holds a point a callee claimed.
	TraceClaim = "claim"
)

// Why a trail stops, beside [ErrNoSession] (the session named is not
// held), [ErrNoEntry] (the session is held and holds no such entry) and
// [ErrChildElsewhere] (the session named is another system's, by that
// system's word).
var (
	// ErrNothingPublished: the work was done in another system, which
	// named no session.
	ErrNothingPublished = errors.New("agentsession: done in another system, which published no session")
	// ErrNoPoint: the session is known, and nothing says which entry of
	// it was taken.
	ErrNoPoint = errors.New("agentsession: no point named in the session")
	// ErrNotTaken: no output on the path came from the link's callee: the
	// call was still open, was given up, or was answered by another.
	ErrNotTaken = errors.New("agentsession: no output on the path is this callee's")
	// ErrClaimed: the point is a callee's claim, which the writer of the
	// record did not verify.
	ErrClaimed = errors.New("agentsession: claimed, not verified")
)

// TraceStep is one step of [Trace]: what fed an entry, or where the
// trail stops.
type TraceStep struct {
	// Depth is how many steps lead to this one: 0 for the entry traced.
	// The steps after this one of a greater depth, up to the next that is
	// not, are what fed the point it reached.
	Depth int
	// From is the session that names the point and Entry the entry of it
	// that does, empty when its header does. Both are empty at depth 0.
	From  string
	Entry string
	// Edge is the member that names the point (TraceParents and the
	// constants beside it), or the Rel of Link.
	Edge string
	// Link is the link the step follows, or the one of the call whose
	// output names the point, nil for none; CallID is that call.
	Link   *LinkEntry
	CallID string
	// Session and Point are the session and the entry reached, each empty
	// when nothing names it.
	Session string
	Point   string
	// Seen says the point is on a path the list walks elsewhere, so what
	// fed it is not repeated.
	Seen bool
	// Err says why the trail stops here, nil when it does not.
	Err error
	// Responses are the model calls on the path to the point, and the one
	// that made it, that no step before lists.
	Responses []TracedResponse
}

// TracedResponse is a response entry, and what [Session.Verify] says of
// its request: nil when the request rebuilt from the path is the one
// hashed, [ErrNoHash] when the response recorded no hash to check.
type TracedResponse struct {
	Entry string
	Err   error
}

// Trace walks back from an entry of s to every other session and point
// that fed it: a list in depth-first order, the entry first, then what
// each entry of its path took in, the latest first. Where the trail stops
// the step says why. An entry's own path is what it holds, so what a
// compaction folded is walked with the rest, and no entry is walked twice,
// in whichever sessions it is held.
//
// It follows parents, copied_from, a branch summary's from, the subsession
// and peer links of the path, each from the output it answered or the late
// output, from_link or callee trigger that brought its work in, judged_by
// links, to the outcome of the judge that names the link's target, and the
// header's base and parent_session. A link carrying a url names a callee
// in another system, so a session beside it is that system's word and is
// never resolved: the step has [ErrChildElsewhere]. A call with no callee
// recorded is no step, since a tool need not run a model.
//
// resolve returns the session with an ID, and nil and no error for one it
// does not hold, as for [DelegatedWork]; a nil resolve holds none but s.
// claims are the namespaces of the custom entries a writer keeps a point
// in that it could not verify: each such entry is a step with
// [ErrClaimed], and its data's session and entry members, when it has
// them, are the step's Session and Point.
func Trace(s *Session, entry string, resolve func(id string) (*Session, error), claims ...string) ([]TraceStep, error) {
	if _, ok := s.Entry(entry); !ok {
		return nil, fmt.Errorf("agentsession: %w: %s", ErrNoEntry, entry)
	}
	t := &tracer{
		resolve: resolve, claims: claims,
		held: map[string]*Session{s.ID(): s},
		seen: map[string]bool{}, headers: map[string]bool{}, checked: map[string]bool{},
		copies: map[copyEnd]bool{},
	}
	t.step(TraceStep{Session: s.ID(), Point: entry}, nil)
	return t.steps, nil
}

type tracer struct {
	resolve func(id string) (*Session, error)
	claims  []string
	steps   []TraceStep
	held    map[string]*Session // the sessions resolved
	seen    map[string]bool     // the entries walked
	headers map[string]bool     // the sessions whose header was followed
	checked map[string]bool     // the responses listed
	copies  map[copyEnd]bool    // the copies that lead nowhere, listed once
}

// copyEnd is a session copied from that leads nowhere, and whether the
// copy named no entry of it.
type copyEnd struct {
	session string
	bare    bool
}

func (t *tracer) session(id string) (*Session, error) {
	if s := t.held[id]; s != nil {
		return s, nil
	}
	if t.resolve == nil || id == "" {
		return nil, fmt.Errorf("%w: %q", ErrNoSession, id)
	}
	s, err := t.resolve(id)
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, fmt.Errorf("%w: %s", ErrNoSession, id)
	}
	t.held[id] = s
	return s, nil
}

// step lists st and walks what it reaches, unless st already says why it
// ends. find, when not nil, finds the point in the session reached.
func (t *tracer) step(st TraceStep, find func(*Session) string) {
	var to *Session
	if st.Err == nil {
		to, st.Err = t.session(st.Session)
	}
	if st.Err == nil {
		if find != nil {
			st.Point = find(to)
		}
		_, ok := to.Entry(st.Point)
		switch {
		case st.Point == "":
			st.Err = ErrNoPoint
		case !ok:
			st.Err = fmt.Errorf("%w: %s", ErrNoEntry, st.Point)
		default:
			st.Seen = t.seen[st.Point]
		}
	}
	switch st.Edge {
	case TraceParentSession:
		if st.Seen {
			return // reached from the parent
		}
	case TraceCopiedFrom:
		// A conversation is copied item by item: the latest item's path
		// holds the others, and one that leads nowhere speaks for all.
		if st.Seen {
			return
		}
		if st.Err != nil && !errors.Is(st.Err, ErrNoEntry) {
			key := copyEnd{st.Session, st.Point == ""}
			if t.copies[key] {
				return
			}
			t.copies[key] = true
		}
	}
	at := len(t.steps)
	t.steps = append(t.steps, st)
	if st.Err == nil && !st.Seen {
		t.walk(to, at)
	}
}

// walk lists what fed the point of the step at index at, an entry of s.
func (t *tracer) walk(s *Session, at int) {
	self, h := s.ID(), s.Header()
	point, depth := t.steps[at].Point, t.steps[at].Depth+1
	path := s.Path(point)
	t.steps[at].Responses = t.responses(s, path)

	// Which link brought in each item, and what the path says of others.
	var (
		answered = map[string]*LinkEntry{} // call -> the callee that answered it
		last     = map[string]*LinkEntry{} // call -> its latest link so far
		links    = map[string]*LinkEntry{} // the links so far
		via      = map[string]*LinkEntry{} // item -> the link it came by
		taken    = map[string]bool{}       // links an item came by
		named    = map[string]bool{}       // sessions a parents names
		claimed  = map[string]bool{}       // calls with a claim
		fresh    []Entry
	)
	for _, c := range Callees(path) {
		if c.Answered {
			answered[c.CallID] = c.LinkEntry
		}
	}
	for _, e := range path {
		b := e.Base()
		if !t.seen[b.ID] {
			t.seen[b.ID] = true
			fresh = append(fresh, e)
		}
		for _, r := range b.Parents {
			named[r.Session] = true
		}
		switch v := e.(type) {
		case *LinkEntry:
			if v.callee() && v.Cancel == "" {
				links[v.ID] = v
				if v.CallID != "" {
					last[v.CallID] = v
				}
			}
		case *CustomEntry:
			if v.CallID != "" && slices.Contains(t.claims, v.NS) {
				claimed[v.CallID] = true
			}
		case *ItemEntry:
			call, late := broughtBy(v)
			l := answered[call]
			switch {
			case v.FromLink != "":
				l = links[v.FromLink]
			case late:
				l = last[call]
			}
			if l != nil {
				via[v.ID], taken[l.ID] = l, true
			}
		}
	}

	for _, e := range slices.Backward(fresh) {
		b := e.Base()
		st := TraceStep{Depth: depth, From: self, Entry: b.ID}
		item, _ := e.(*ItemEntry)
		if item != nil {
			st.CallID, _ = broughtBy(item)
		}
		link := via[b.ID]
		pointed := false // the item's link, by a parents reference
		for _, r := range b.Parents {
			p := st
			p.Edge, p.Session, p.Point = TraceParents, r.Session, r.Entry
			if r.Session == "" {
				p.Session = self
			} else if link != nil && (link.URL != "" || link.Session == r.Session) {
				p.Link, pointed = link, true
			}
			t.step(p, nil)
		}
		// A callee in another system published nothing, or its claim is a
		// step of its own.
		if link != nil && !pointed && (link.URL == "" || !claimed[link.CallID]) {
			t.step(st.along(link), nil)
		}
		switch v := e.(type) {
		case *ItemEntry:
			if v.FromLink != "" && link == nil {
				p := st
				p.Edge, p.Session, p.Point = TraceFromLink, self, v.FromLink
				p.Err = fmt.Errorf("%w: %s", ErrNoEntry, v.FromLink)
				t.step(p, nil)
			}
			if c := v.CopiedFrom; c != nil {
				p := st
				p.Edge, p.Session, p.Point = TraceCopiedFrom, c.Session, c.Entry
				t.step(p, nil)
			}
		case *BranchSummaryEntry:
			p := st
			p.Edge, p.Session, p.Point = TraceBranchSummary, self, v.From
			if _, ok := s.Entry(v.From); !ok && s.Prefix(b.ID) {
				p.Session = h.ParentSession // a fork carries no other branch
			}
			t.step(p, nil)
		case *CustomEntry:
			if slices.Contains(t.claims, v.NS) {
				p := st
				p.Edge, p.CallID, p.Link, p.Err = TraceClaim, v.CallID, last[v.CallID], ErrClaimed
				var ref EntryRef
				if json.Unmarshal(v.Data, &ref) == nil {
					p.Session, p.Point = ref.Session, ref.Entry
				}
				t.step(p, nil)
			}
		case *LinkEntry:
			switch {
			case v.Rel == RelJudgedBy:
				p := st.along(v)
				t.step(p, func(judge *Session) string { return outcomeOn(judge, v.Target) })
			case links[v.ID] == nil || taken[v.ID]:
			case v.CallID != "":
				p := st.along(v)
				p.Err = ErrNotTaken
				t.step(p, nil)
			case v.Session == "" || !named[v.Session]:
				// A child the host started: only a parents says what the
				// host took from it.
				t.step(st.along(v), nil)
			}
		}
	}

	up := TraceStep{Depth: depth, From: self, Session: h.ParentSession}
	switch {
	case s.Prefix(point):
		up.Edge, up.Point, up.Seen = TraceBase, point, true
		t.steps = append(t.steps, up)
	case !t.headers[self]:
		t.headers[self] = true
		if h.Base != "" {
			base := up
			base.Edge, base.Point, base.Seen = TraceBase, h.Base, true
			t.steps = append(t.steps, base)
		}
		if h.ParentSession != "" && (h.Base == "" || h.SpawnedBy != "") {
			up.Edge, up.CallID = TraceParentSession, h.SpawnedBy
			t.step(up, func(parent *Session) string { return linkTo(parent, self) })
		}
	}
}

// along is st following l with no point named.
func (st TraceStep) along(l *LinkEntry) TraceStep {
	st.Edge, st.Link, st.CallID, st.Session = l.Rel, l, l.CallID, l.Session
	if l.callee() && l.URL != "" {
		st.Err = ErrChildElsewhere
		if l.Session == "" {
			st.Err = ErrNothingPublished
		}
	}
	return st
}

// responses returns the responses on path not listed before, and the one
// that made the item path ends at, which is written after it.
func (t *tracer) responses(s *Session, path []Entry) []TracedResponse {
	var out []TracedResponse
	add := func(id string) {
		if !t.checked[id] {
			t.checked[id] = true
			out = append(out, TracedResponse{Entry: id, Err: s.Verify(id)})
		}
	}
	for _, e := range path {
		if r, ok := e.(*ResponseEntry); ok {
			add(r.ID)
		}
	}
	end := path[len(path)-1]
	if it, ok := end.(*ItemEntry); ok && it.ResponseID != "" {
		for _, e := range s.Entries() {
			if r, ok := e.(*ResponseEntry); ok && r.ResponseID == it.ResponseID && slices.Contains(s.Path(r.ID), end) {
				add(r.ID)
				break
			}
		}
	}
	return out
}

// broughtBy returns the call whose work an item brings in, by its output
// or its callee trigger, and whether it is the call's late result.
func broughtBy(e *ItemEntry) (call string, late bool) {
	if o, ok := e.Item.(*openresponses.FunctionCallOutput); ok {
		_, late = LateOf(o)
		return o.CallID, late
	}
	if e.Source != nil && e.Source.Kind == TriggerCallee {
		return e.Source.Ref, true
	}
	return "", false
}

// outcomeOn returns the last outcome of judge on the entry target, "" for
// none.
func outcomeOn(judge *Session, target string) string {
	for _, e := range slices.Backward(judge.Entries()) {
		if o, ok := e.(*OutcomeEntry); ok && target != "" && o.Target == target {
			return o.ID
		}
	}
	return ""
}

// linkTo returns the first link of parent that names the session id as
// one held here, "" for none.
func linkTo(parent *Session, id string) string {
	for _, e := range parent.Entries() {
		if l, ok := e.(*LinkEntry); ok && l.Session == id && l.URL == "" && l.Cancel == "" {
			return l.ID
		}
	}
	return ""
}
