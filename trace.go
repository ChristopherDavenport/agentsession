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
	// TraceCallee: the item brings in work that went on after its call's
	// turn, by its interim or late member, its callee trigger or its
	// from_link, or is an event of one of [TraceWords]' Events, and names no
	// callee.
	TraceCallee = "callee"
	// TraceMessage: another agent or session sent the item, by its
	// trigger.
	TraceMessage = "message"
	// TraceBranchSummary: the summary was made from the branch ending at
	// the point.
	TraceBranchSummary = "branch_summary"
	// TraceCompaction: the compaction's summary was made from the path up
	// to the point, the entry the compaction was written after, as far as
	// its first_kept. The path is the one the list walks, so the step is
	// Seen, and [Session.RequestContext] of the compaction gives what the
	// model that wrote the summary was sent, where the record holds it.
	TraceCompaction = "compaction"
	// TraceBase: the session is a fork and opens with the path to the
	// point, which another session wrote.
	TraceBase = "base"
	// TraceParentSession: the session the header names started this one,
	// at the point where it linked it.
	TraceParentSession = "parent_session"
	// TraceClaim: a custom entry of one of [TraceWords]' Claims holds a
	// point a callee claimed.
	TraceClaim = "claim"
)

// Why a trail stops, beside [ErrNoSession] (the session named is not
// held), [ErrNoEntry] (the session is held and holds no such entry) and
// [ErrChildElsewhere] (the work was done in another system: the step's
// Session is what that system says its session is, empty when it
// published none).
var (
	// ErrNoPoint: the session is known, and nothing says which entry of
	// it was taken.
	ErrNoPoint = errors.New("agentsession: no point named in the session")
	// ErrNotTaken: no output on the path came from the link's callee: the
	// call was still open, was given up, or was answered by another.
	ErrNotTaken = errors.New("agentsession: no output on the path is this callee's")
	// ErrNoCallee: the work went on after its call's turn, and the path
	// holds no link that names who did it, or more than one that could. It
	// is no fault: a command left running in the background, which runs no
	// model, looks the same.
	ErrNoCallee = errors.New("agentsession: work that went on after its call, with no callee recorded")
	// ErrNoCaller: another agent or session sent the message, and nothing
	// says which one and by which call.
	ErrNoCaller = errors.New("agentsession: nothing names the call the message came from")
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
}

// TraceWords are the words of a record's writer that the format does not
// define and that [Trace] reads. A nil member reads none.
type TraceWords struct {
	// Claims are the namespaces of the custom entries that hold points a
	// callee claimed and the writer could not verify, in the list origins of
	// its data, each an object with a session and an entry. Each is a step
	// with [ErrClaimed], whose Session and Point they are, and an entry that
	// holds none is one step with neither.
	Claims []string
	// Callers are the kinds of a trigger that say another agent or
	// session sent the input. The format defines none, and what a trigger
	// of another kind brought, an event or a reminder, is no step. An
	// input of such a kind is followed to the call its trigger's session
	// and call members name, and without them has [ErrNoCaller].
	Callers []string
	// Events are the types of the events, the name member of an event item,
	// that give words another agent wrote while it worked. An event names no
	// call, so the task member of its data says whose they are: it is
	// followed as that callee's output is, along the link to the task, when
	// the path before it holds links to it at one url alone, and has
	// [ErrNoCallee] otherwise. An event of any other type is no step.
	Events []string
}

// Trace walks back from an entry of s to every other session and point
// that fed it: a list in depth-first order, the entry first, then what
// each entry of its path took in, the latest first. Where the trail stops
// the step says why. No entry is walked twice, in whichever sessions it is
// held.
//
// The walk is of paths, and not of the requests built from them. What a
// compaction folded and what an omit left out is walked with the rest, and
// so is what came in after the last request: the list may show more than
// one request held, and never less. [Session.Verify] says whether the
// request of a response on the way can be rebuilt, and that of a
// compaction's summary, whose entry is the one a [TraceCompaction] step
// names.
//
// It follows parents, copied_from, a branch summary's from, the subsession
// and peer links of the path, each from the output it answered or the late
// output, from_link, callee trigger or event that brought its work in, judged_by
// links, to the outcome of the judge that names the link's target, and the
// header's base and parent_session. A link carrying a url names a callee
// in another system, so a session beside it is that system's word and is
// never resolved: the step has [ErrChildElsewhere]. A call with no callee
// recorded is no step, since a tool need not run a model, unless its work
// went on after its turn ([ErrNoCallee]). parent_session leads to the link
// that started the session, which is taken for the source of the first
// input another agent sent it, when that names no call of its own.
//
// resolve returns the session with an ID, and nil and no error for one it
// does not hold, as for [DelegatedWork]; a nil resolve holds none but s.
func Trace(s *Session, entry string, resolve func(id string) (*Session, error), words TraceWords) ([]TraceStep, error) {
	if _, ok := s.Entry(entry); !ok {
		return nil, fmt.Errorf("agentsession: %w: %s", ErrNoEntry, entry)
	}
	t := &tracer{
		resolve: resolve, words: words,
		held: map[string]*Session{s.ID(): s},
		seen: map[string]bool{}, headers: map[string]bool{}, copies: map[copyEnd]bool{},
	}
	t.step(TraceStep{Session: s.ID(), Point: entry}, nil)
	return t.steps, nil
}

type tracer struct {
	resolve func(id string) (*Session, error)
	words   TraceWords
	steps   []TraceStep
	held    map[string]*Session // the sessions resolved
	seen    map[string]bool     // the entries walked
	headers map[string]bool     // the sessions whose header was followed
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
	case TraceMessage:
		if st.Seen {
			return // likewise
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
	from, point, depth := t.steps[at].From, t.steps[at].Point, t.steps[at].Depth+1
	path := s.Path(point)

	// Which link brought in each item, and what the path says of others.
	var (
		answered = map[string]*LinkEntry{}   // call -> the callee that answered it
		last     = map[string]*LinkEntry{}   // call -> its latest link so far
		links    = map[string]*LinkEntry{}   // the links so far
		tasks    = map[string][]*LinkEntry{} // task -> the links to it so far
		events   = map[string]bool{}         // items that are an agent's event
		via      = map[string]*LinkEntry{}   // item -> the link it came by
		taken    = map[string]bool{}         // links an item came by
		named    = map[string]bool{}         // sessions a parents names
		claimed  = map[string]bool{}         // calls with a claim
		spawned  = map[string]bool{}         // sessions of the host's own a link names
		told     = map[string]bool{}         // calls whose work a step accounts for
		asked    = ""                        // the first input of the session's own a caller sent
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
				tasks[v.Task] = append(tasks[v.Task], v)
				if v.CallID != "" {
					last[v.CallID] = v
				} else if v.URL == "" {
					spawned[v.Session] = true
				}
			}
		case *CustomEntry:
			if v.CallID != "" && slices.Contains(t.words.Claims, v.NS) {
				claimed[v.CallID], told[v.CallID] = true, true
			}
		case *ItemEntry:
			if asked == "" && t.sent(v) && !s.Prefix(v.ID) {
				asked = v.ID
			}
			call, late := broughtBy(v)
			if elsewhere(v.Parents) {
				told[call] = true
			}
			l := answered[call]
			switch {
			case v.FromLink != "":
				l = links[v.FromLink]
			case late:
				l = last[call]
			default:
				if task, ok := t.event(v); ok {
					events[v.ID] = true
					l = only(tasks[task])
				}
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
			} else if link != nil && (link.Session == r.Session && link.URL == "" || link.URL != "" && spawned[r.Session]) {
				// A link with a url names no session of ours: the point
				// is its callee's when a link of the host's own names
				// the session.
				p.Link, pointed = link, true
			}
			t.step(p, nil)
		}
		// What a callee in another system claims is a step of its own. It is
		// of the call, and a call has many events, so each of those is one
		// too.
		if link != nil && !pointed && (link.URL == "" || !claimed[link.CallID] || events[b.ID]) {
			t.step(st.along(link), nil)
		}
		switch v := e.(type) {
		case *ItemEntry:
			switch _, interim := InterimOf(v.Item); {
			case link != nil:
			case v.FromLink != "", events[v.ID] && !elsewhere(v.Parents):
				// It names no link of a callee on the path: none at all,
				// or a cancel notice; or it is of a task no one link is to.
				p := st
				p.Edge, p.Err = TraceCallee, ErrNoCallee
				t.step(p, nil)
			case (interim || lateWork(v)) && last[st.CallID] == nil && !told[st.CallID]:
				told[st.CallID] = true // once, at the latest item of the call
				p := st
				p.Edge, p.Err = TraceCallee, ErrNoCallee
				t.step(p, nil)
			case t.sent(v):
				p := st
				p.Edge, p.Session, p.CallID = TraceMessage, triggerWord(v.Source, "session"), triggerWord(v.Source, "call")
				if p.Session == "" || p.CallID == "" {
					if h.SpawnedBy != "" && v.ID == asked {
						break // the link that started the session
					}
					p.Err = ErrNoCaller
				}
				t.step(p, func(caller *Session) string { return callOf(caller, p.CallID) })
			}
			if c := v.CopiedFrom; c != nil {
				p := st
				p.Edge, p.Session, p.Point = TraceCopiedFrom, c.Session, c.Entry
				t.step(p, nil)
			}
		case *CompactionEntry:
			p := st
			p.Edge, p.Session, p.Point = TraceCompaction, self, b.Parent
			t.step(p, nil)
		case *BranchSummaryEntry:
			p := st
			p.Edge, p.Session, p.Point = TraceBranchSummary, self, v.From
			if _, ok := s.Entry(v.From); !ok && s.Prefix(b.ID) {
				p.Session = h.ParentSession // a fork carries no other branch
			}
			t.step(p, nil)
		case *CustomEntry:
			if slices.Contains(t.words.Claims, v.NS) {
				p := st
				p.Edge, p.CallID, p.Link, p.Err = TraceClaim, v.CallID, last[v.CallID], ErrClaimed
				var said struct {
					Origins []json.RawMessage `json:"origins"`
				}
				if json.Unmarshal(v.Data, &said) != nil || len(said.Origins) == 0 {
					t.step(p, nil)
				}
				for _, raw := range said.Origins {
					var ref EntryRef
					_ = json.Unmarshal(raw, &ref) // a claim of another form names no point
					p.Session, p.Point = ref.Session, ref.Entry
					t.step(p, nil)
				}
			}
		case *LinkEntry:
			switch {
			case v.Session != "" && v.Session == from:
				// The link of the session the walk came from.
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
	}
	return st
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

// elsewhere reports whether a parents names an entry of another session.
func elsewhere(parents []EntryRef) bool {
	return slices.ContainsFunc(parents, func(r EntryRef) bool { return r.Session != "" })
}

// event reports whether an item is an event that gives another agent's
// words, and the task it is of, "" when it names none.
func (t *tracer) event(e *ItemEntry) (task string, ok bool) {
	if len(t.words.Events) == 0 || e.Source == nil || e.ResponseID != "" {
		return "", false
	}
	raw, err := json.Marshal(e.Item)
	if err != nil {
		return "", false
	}
	var ev struct {
		Name string          `json:"name"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &ev) != nil || !slices.Contains(t.words.Events, ev.Name) {
		return "", false
	}
	var data struct {
		Task string `json:"task"`
	}
	_ = json.Unmarshal(ev.Data, &data)
	return data.Task, true
}

// only returns the latest of the links to a task, nil for none and where they
// are of more than one url: a task's id is its agent's word, and two may
// use the same.
func only(links []*LinkEntry) *LinkEntry {
	var l *LinkEntry
	for _, m := range links {
		if m.Task == "" || l != nil && l.URL != m.URL {
			return nil
		}
		l = m
	}
	return l
}

// lateWork reports whether an item brings in what its call handed back
// after the call's turn.
func lateWork(e *ItemEntry) bool {
	_, late := broughtBy(e)
	return late
}

// sent reports whether an item's trigger says another agent or session
// sent it.
func (t *tracer) sent(e *ItemEntry) bool {
	return e.Source != nil && slices.Contains(t.words.Callers, e.Source.Kind)
}

// triggerWord returns a member of a trigger the format does not define,
// "" when it is absent or no string.
func triggerWord(t *Trigger, name string) string {
	var word string
	if json.Unmarshal(t.Unknown[name], &word) != nil {
		return ""
	}
	return word
}

// callOf returns the entry of the function call of s with an ID, "" for
// none.
func callOf(s *Session, id string) string {
	for _, e := range s.Entries() {
		if it, ok := e.(*ItemEntry); ok {
			if c, ok := it.Item.(*openresponses.FunctionCall); ok && c.CallID == id {
				return it.ID
			}
		}
	}
	return ""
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
