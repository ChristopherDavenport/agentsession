package agentsession

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/ChristopherDavenport/openresponses"
)

// ErrNoEntry is returned when an entry ID is not in the session.
var ErrNoEntry = errors.New("agentsession: no such entry")

// ErrBadConvergence is returned for an entry whose Parents break the
// format's rules: a reference naming no entry, the same entry named
// twice, a reference to the entry's own parent, or a reference into
// this session naming an entry that does not already exist.
var ErrBadConvergence = errors.New("agentsession: bad convergence reference")

// Session is one session in memory: the header, the entries in file
// order, the tree they form and the current leaf. It is safe for
// concurrent use. Entries are shared, not copied, and must not be
// modified after they are appended.
type Session struct {
	mu        sync.RWMutex
	header    Header
	entries   []Entry
	byID      map[string]Entry
	children  map[string][]string
	leaf      string
	truncated *TruncatedLine
	now       func() time.Time
	// prefix holds the IDs on the path to the header's base, when the
	// session has one: the entries another session wrote, carried so
	// the file stands alone. Own entries hang from the base or from
	// each other.
	prefix map[string]bool
	// callIDs holds the call ID of every function call the session
	// holds, on any branch: a call ID names one call in a session.
	callIDs map[string]bool
	// spawnIDs holds the spawn_id of every subsession link that names a
	// child the host started (RFC 0001, link, since 0.19), cancel
	// notices excepted, on any branch: a spawn_id names one child.
	spawnIDs map[string]bool
	// copied holds the call ID of every copied call the session holds
	// (RFC 0001, item, since 0.15), whose outputs are copied too.
	copied map[string]bool
	// results holds the call ID of every call the session holds a
	// result for (RFC 0001, result, since 0.15), whose output an append
	// checks against it.
	results map[string]bool
	// dispatches holds the dispatches for each call, by target, on
	// every branch: a rebase above a dispatch leaves a call that may
	// have run with none on its path.
	dispatches map[string][]*DispatchEntry
	// repeated lists the IDs Read met a second time, each treated as
	// the same entry; unresolved lists the entries a migration could
	// not rewrite, which keeps a migrated file from being re-emitted.
	repeated   []string
	unresolved []string
	migrated   bool
	// declared is the format the file's header named when Read met it,
	// before the header was brought up to this package's.
	declared string
	// heldRedacted is set when the session holds an entry read under a
	// declared format before 0.13 with a redacted member, which that
	// minor does not define, so the file may not be written at 0.13 or
	// later: see [Session.RaiseRefused].
	heldRedacted bool
	// read is the state Extend keeps of Read's leaf rule, so each entry
	// it adds places the leaf without a pass over the whole session.
	read *readLeaf
}

// readLeaf is resolveLeaf's state as of the first n entries: the durable
// leaf mark in force and the line it sits on, the entries under the mark,
// and the newest of those after the mark's line.
type readLeaf struct {
	n      int
	marked string
	at     int
	under  map[string]bool
	tip    string
}

// New creates an empty session. Header fields left empty are filled:
// a UUIDv7 ID, the current time, this package's format and payload.
// Times the session assigns are in UTC so a file carries one offset
// however the writer's clock is configured; times the caller supplies
// are kept as given.
func New(h Header) *Session {
	s := &Session{now: utcNow}
	h.fill(s.now())
	s.header = h
	s.declared = h.Format
	s.byID = map[string]Entry{}
	s.callIDs = map[string]bool{}
	s.spawnIDs = map[string]bool{}
	s.children = map[string][]string{}
	return s
}

// DeclaredFormat returns the format the session's file named in its
// header when it was read, before Read brought the header up to the
// format this package writes; for a session made here, the format it
// writes. A reader that hedges on a rule a minor gained says so of the
// minor the file declared. A store that raises the header before an
// append leaves this as read; the session read again declares the
// raised format.
func (s *Session) DeclaredFormat() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.declared
}

// Header returns a copy of the header.
func (s *Session) Header() Header {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.header
}

// ID returns the session ID.
func (s *Session) ID() string { return s.Header().ID }

// Leaf returns the ID of the entry the next append will name as its
// parent, or "" when the head is the universal root, the empty context
// every session's first entries hang from, and the next append is a
// first entry.
func (s *Session) Leaf() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.leaf
}

// Len returns the number of entries.
func (s *Session) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.entries)
}

// Entry returns the entry with the given ID.
func (s *Session) Entry(id string) (Entry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.byID[id]
	return e, ok
}

// Resolve returns the ID of the entry id names: id itself when it is an
// entry's ID, else the ID of the entry a migration rewrote from id,
// whose LegacyID it is, in the session as read or in a 0.5 file that
// kept the member. Everything written about a session before its
// file was migrated names entries by their old IDs; Resolve is how a
// reader holding one finds the entry, since Entry, Path and the rest
// take the current ID alone.
func (s *Session) Resolve(id string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.byID[id]; ok {
		return id, true
	}
	if id == "" {
		return "", false
	}
	for _, e := range s.entries {
		if b := e.Base(); b.LegacyID == id {
			return b.ID, true
		}
	}
	return "", false
}

// Entries returns the entries in file order. The slice is a copy; the
// entries are shared.
func (s *Session) Entries() []Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Entry(nil), s.entries...)
}

// Children returns the IDs of the entries whose parent is id, in file
// order. Pass "" for the roots.
func (s *Session) Children(id string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]string(nil), s.children[id]...)
}

// Roots returns the IDs of the first entries, those that hang from the
// universal root, in file order. A session with a base has one; one
// without may branch at the root.
func (s *Session) Roots() []string { return s.Children("") }

// Leaves returns the IDs of the entries that have no children, in file
// order.
func (s *Session) Leaves() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []string
	for _, e := range s.entries {
		if len(s.children[e.Base().ID]) == 0 {
			out = append(out, e.Base().ID)
		}
	}
	return out
}

// Path returns the entries from the first entry to id, the first entry
// first, or nil when id is not in the session. The path ends, above its
// first entry, at the universal root.
func (s *Session) Path(id string) []Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.path(id)
}

func (s *Session) path(id string) []Entry {
	var rev []Entry
	for id != "" {
		e, ok := s.byID[id]
		if !ok {
			return nil
		}
		rev = append(rev, e)
		id = e.Base().Parent
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// Branch moves the leaf to id, so the next append becomes a child of
// that entry. When id is inside a run, the run is open on the new path;
// see [Session.EndRun] for who closes it.
func (s *Session) Branch(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.byID[id]; !ok {
		return fmt.Errorf("%w: %s", ErrNoEntry, id)
	}
	s.leaf = id
	return nil
}

// ResetLeaf moves the leaf to the universal root, so the next append is
// a first entry.
func (s *Session) ResetLeaf() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leaf = ""
}

// Append adds e to the tree. Its ID is the hash of its envelope over the
// hash of its body, as the format defines, and is computed here; an ID
// the caller set must match or the append is refused. An empty Parent
// is set to the current leaf, so an explicit Parent branches in place,
// unless the caller set the ID: an entry whose ID is set and whose
// Parent is empty hangs from the universal root, a branch there that
// continues only when the leaf is the root, as RFC 0002's Append has it;
// a zero Timestamp is set to now, and any timestamp is taken to UTC,
// the one spelling the format admits. In a session with a base, the
// parent must be the base or an own entry.
//
// An append under the leaf makes the entry the leaf; an append elsewhere
// is a branch and the leaf does not move. A leaf label makes its target
// the leaf, wherever the label's own parent sits, when the target is the
// base or an own entry and not itself a label; otherwise nothing moves.
// The leaf never rests on a leaf label. An entry the session already
// holds — same type, body, parent, parents and timestamp — is a no-op
// that returns the existing ID.
//
// Parents, when the caller set any, is sorted into the order the format
// requires and checked against the convergence rules; it does not move
// the leaf and does not reach any context. On success e is owned by the
// session and must not be modified.
func (s *Session) Append(e Entry) (string, error) {
	if err := s.checkNew(e); err != nil {
		return "", err
	}
	r, err := s.Commit(e)
	return r.ID, err
}

// checkNew applies the rules a writer is held to for an entry it is
// adding, which a reader does not apply to one a store already holds:
// [Session.Append] and [Session.Prepare] run it, Commit and Extend,
// which read paths use, do not. A peer link names its call and a url
// or a session, and a cancel notice names a subsession or peer link of
// its call and relation on the path it is appended to. A session whose
// file may not be raised to this package's format takes no entry
// ([ErrNoRaise]), since appending under the raised header is what a
// writer does: [Session.RaiseRefused] decides it, for the header's
// redacted_from and every entry's redacted. A continued_in link goes
// only into a session that holds none, or one naming the same
// successor ([ErrSuperseded]). A store raises the stored
// header only after its session's Prepare has run this check, so the
// store's raise, which sees the header alone, never raises a file whose
// entries forbid it. Nor does an entry that holds a redacted member read
// under a minor before 0.13 ([GateEntry]) go into any session: the
// writer clears it ([ClearRedacted]) or marks it ([SetRedacted]) first.
// An env entry's checkout at "." carries the entry's vcs
// ([ErrCheckoutVCS]), its checkouts member is the typed one or none
// ([ErrCheckoutsForm]), and its place member is a JSON object held typed
// or none ([ErrPlaceForm]).
func (s *Session) checkNew(e Entry) error {
	s.mu.RLock()
	err := s.raiseRefused(Format)
	s.mu.RUnlock()
	if err != nil {
		return fmt.Errorf("agentsession: append to %s: %w", s.ID(), err)
	}
	if e != nil && e.Base().gated {
		// An entry read under a minor before 0.13 whose redacted member
		// the gate left unknown: appended as it is, a 0.13 file would
		// give the member a meaning it was not written with. The writer
		// says what it means first.
		return fmt.Errorf("agentsession: append to %s: %w: the entry holds a redacted member read under a minor before 0.13; ClearRedacted or SetRedacted it first", s.ID(), ErrNoRaise)
	}
	if c, ok := e.(*ConfigEntry); ok && c.Omit != nil && c.Omit.Outputs != nil {
		if err := s.checkOutputs(c); err != nil {
			return err
		}
	}
	if v, ok := e.(*EnvEntry); ok {
		if err := checkNewEnv(v); err != nil {
			return fmt.Errorf("agentsession: append to %s: %w", s.ID(), err)
		}
	}
	l, ok := e.(*LinkEntry)
	if ok && l.Rel == RelContinuedIn {
		// A session continues once: a second successor would fork the
		// chain (RFC 0002, Refs and continuation). Checked here, under
		// the lock a store appends under, two writers continuing at once
		// cannot both land a link. The same successor again is a retry.
		if next := s.SupersededBy(); next != "" && next != l.Session {
			return fmt.Errorf("%w: %s was continued in %s", ErrSuperseded, s.ID(), next)
		}
		return nil
	}
	if !ok || !l.callee() {
		return nil
	}
	if l.Rel == RelPeer && l.Cancel == "" && (l.CallID == "" || l.URL == "" && l.Session == "") {
		return fmt.Errorf("%w: a peer link names its call and a url or a session", ErrCalleeLink)
	}
	if l.Rel == RelSubsession {
		// A subsession link is anchored by its call or, for a child the
		// host started, by its spawn_id: one of the two, and a spawn_id
		// names one child in the session (RFC 0001, link, since 0.19).
		// A link with neither, which an earlier writer may have
		// written, is read but no longer written.
		switch {
		case l.CallID != "" && l.SpawnID != "":
			return fmt.Errorf("%w: link carries call_id %s and spawn_id %s", ErrSpawnLink, l.CallID, l.SpawnID)
		case l.CallID == "" && l.SpawnID == "":
			return fmt.Errorf("%w: link carries neither call_id nor spawn_id", ErrSpawnLink)
		}
	}
	if l.Cancel == "" {
		return nil
	}
	parent := l.Parent
	if parent == "" {
		parent = s.Leaf()
	}
	return checkCallee(l, func(id string) *LinkEntry {
		for _, p := range s.Path(parent) {
			if to, ok := p.(*LinkEntry); ok && p.Base().ID == id && to.callee() && to.Cancel == "" {
				return to
			}
		}
		return nil
	})
}

// checkOutputs refuses a config entry whose omit outputs would put an
// entry in two groups with the outputs in force where it is appended
// (RFC 0001, Items left out of the context): a reader would take it as
// a form the format does not define, so a writer does not write it. A
// replace starts the groups afresh, as a reader does, and is checked
// against nothing before it.
func (s *Session) checkOutputs(c *ConfigEntry) error {
	parent := c.Parent
	if parent == "" {
		parent = s.Leaf()
	}
	var held *OmitOutputs
	if parent != "" && !c.Replace {
		ctx, err := s.ContextAt(parent)
		if err != nil {
			return nil // the append reports the parent it cannot hang from
		}
		held = ctx.Settings.Omit.Outputs
	}
	if outputsOverlap(held, c.Omit.Outputs) {
		return fmt.Errorf("agentsession: append to %s: %w", s.ID(), ErrOmitOverlap)
	}
	return nil
}

// RaiseRefused reports whether the session may be written under format,
// as a writer raising its header to format would write it: nil when it
// may, and [ErrNoRaise], wrapped, when format is 0.13 or later and the
// session holds a member that minor would give a meaning it was not
// written with: its header names a minor before 0.13 and holds
// redacted_from, or an entry holds a redacted member it was read with
// under a header naming such a minor, which [RedactedOf] reports as not
// redacted. That is one rule for a raise and for a new file: an append
// ([Session.Append] and [Session.Prepare] refuse with it), [Fork], which
// refuses a fork at 0.13 or later whose prefix holds such an entry, and
// a store. [Header.Raise] sees the header alone, so a store that raises
// a session's header outside an append, as an exchange or a fork's
// create does, calls RaiseRefused on the session it holds first.
func (s *Session) RaiseRefused(format string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.raiseRefused(format)
}

// holdImported puts the header of a session read for import back at
// the format its file declared, as [ImportHeader] gives it, for a store
// that holds the session it read: the store then raises it as it does
// any session's, on the first append.
func (s *Session) holdImported() {
	f := ImportHeader(s).Format
	s.mu.Lock()
	s.header.Format = f
	s.mu.Unlock()
}

// raiseHeader raises the header of a session whose header names an
// earlier minor to format, as a store does before it appends to it, and
// refuses one [Session.RaiseRefused] refuses. A header at format or
// later is left.
func (s *Session) raiseHeader(format string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, have, err1 := ParseFormat(s.header.Format)
	_, want, err2 := ParseFormat(format)
	if err1 != nil || err2 != nil || have >= want {
		return nil
	}
	if err := s.raiseRefused(format); err != nil {
		return err
	}
	return s.header.Raise(format)
}

// raiseRefused is [Session.RaiseRefused] with s.mu held.
func (s *Session) raiseRefused(format string) error {
	if err := s.header.raiseRefused(format); err != nil {
		return err
	}
	if s.heldRedacted && definesRedactedFrom(format) {
		return fmt.Errorf("%w: %s to %s: an entry holds redacted from before 0.13", ErrNoRaise, s.header.Format, format)
	}
	return nil
}

// Outcome is what an append did, which the format has a store report.
type Outcome int

const (
	// Continued: the entry was added under the leaf and is the leaf.
	Continued Outcome = iota
	// Branched: the entry was added elsewhere and the leaf did not move.
	Branched
	// Held: the session already held the entry; nothing changed.
	Held
	// LeafMoved: a leaf label moved the leaf to its target.
	LeafMoved
	// LeafNotMoved: a leaf label named a target the leaf may not rest
	// on, and was added without moving it.
	LeafNotMoved
)

// String names the outcome.
func (o Outcome) String() string {
	switch o {
	case Continued:
		return "continued"
	case Branched:
		return "branched"
	case Held:
		return "held"
	case LeafMoved:
		return "leaf moved"
	case LeafNotMoved:
		return "leaf not moved"
	}
	return fmt.Sprintf("outcome(%d)", int(o))
}

// Result is what Commit reports: the entry's ID and what appending it
// did. A store adds what it alone can know.
type Result struct {
	ID      string
	Outcome Outcome
	// Unresolved lists references in the entry a store could not
	// resolve — a sidecar blob it does not hold, a convergence into a
	// session it does not have — which the format lets a store report
	// rather than refuse. A session in memory sets nothing here.
	Unresolved []string
	// Reopen is set by a store when the append is durable but the
	// caller's session could not be brought in step with it, so the
	// caller opens the session again before using it further.
	Reopen bool
	// Durable is set by a store that says whether it acknowledged the
	// append once it was durable, as RFC 0002 asks of a store that
	// may acknowledge one before. A session in memory, and a store
	// that does not report it, leaves it false.
	Durable bool
}

// Prepare does everything Append does short of adding the entry: it
// fills the parent and the timestamp, sorts and checks the references,
// applies the parent rule, and computes the hashes, setting the ID on
// the entry. It reports the outcome Commit would have. A store uses it
// to know the entry's hashes before anything is written, so that
// nothing is visible in memory before the store's commit point; a
// Commit of the same entry afterwards recomputes the same values.
func (s *Session) Prepare(e Entry) (Result, error) {
	if err := validateEntry(e); err != nil {
		return Result{}, err
	}
	if err := s.checkNew(e); err != nil {
		return Result{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.prepare(e)
}

// Commit is Append with its outcome reported.
func (s *Session) Commit(e Entry) (Result, error) {
	if err := validateEntry(e); err != nil {
		return Result{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.prepare(e)
	if err != nil || r.Outcome == Held {
		return r, err
	}
	s.add(e)
	s.moveLeafFor(e)
	return r, nil
}

// Extend adds e, an entry a store already holds, to a session read
// from that store, and places the leaf as [Read] would had e been in
// what it read: the newest entry under the durable leaf mark that was
// appended after it, the mark itself when none was, and the newest
// entry when no mark is in force. [Session.Commit] applies the live
// rule instead, under which an entry whose parent is not the leaf is a
// branch and moves nothing; a session read from a file has no live
// leaf to follow, so the two differ after a writer's
// [Session.Branch]. A follower of a store whose sessions [Read] builds
// keeps its session up to date with Extend.
//
// Extend reads e under the format the session's file declared
// ([Session.DeclaredFormat]), as Read reads each line: before 0.13 an
// entry's redacted member is one this package does not know, so a
// typed one goes back to Unknown as written and e is not redacted
// ([RedactedOf]), and the session then holds a file a writer may not
// raise ([ErrNoRaise]).
func (s *Session) Extend(e Entry) (Result, error) {
	if err := validateEntry(e); err != nil {
		return Result{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	gateRedacted(e, s.declared)
	r, err := s.prepare(e)
	if err != nil || r.Outcome == Held {
		return r, err
	}
	if s.read == nil || s.read.n != len(s.entries) {
		s.read = s.readLeafState()
	}
	s.add(e)
	s.read.extend(s, len(s.entries)-1)
	if s.read.marked == "" {
		// A late output written as a branch is never the leaf: the
		// leaf stays where the rule had it.
		if !s.lateBranch(e) {
			s.leaf = s.notOnLabel(e.Base().ID)
		}
	} else {
		s.leaf = s.notOnLabel(unmark(s.read.tip))
	}
	return r, nil
}

// rootMark is a leaf mark on the universal root, which "" spells
// everywhere but here, where "" is no mark at all.
const rootMark = "\x00root"

// markOf is the mark a leaf label's target puts in force.
func markOf(target string) string {
	if target == "" {
		return rootMark
	}
	return target
}

// unmark is the entry, or "" for the root, a mark or a tip names.
func unmark(m string) string {
	if m == rootMark {
		return ""
	}
	return m
}

// readLeafState computes resolveLeaf's state over the session's entries.
func (s *Session) readLeafState() *readLeaf {
	st := &readLeaf{at: -1}
	st.marked, st.at = s.durableLeafAt()
	st.mark(s, st.marked, st.at)
	st.n = len(s.entries)
	return st
}

// mark puts the mark on target at line at: the entries under it are its
// descendants anywhere in the session, and its tip is the newest of them
// after line at, the mark itself when there is none.
func (st *readLeaf) mark(s *Session, target string, at int) {
	st.marked, st.at, st.tip, st.under = target, at, target, nil
	if target == "" {
		return
	}
	st.under = map[string]bool{target: true}
	if target == rootMark {
		st.under[""] = true // every first entry hangs from the root
	}
	for i, e := range s.entries {
		b := e.Base()
		if st.under[b.Parent] {
			st.under[b.ID] = true
			if i > at && !s.lateBranch(e) {
				st.tip = b.ID
			}
		}
	}
}

// extend takes the entry at line i, the session's newest, into the state
// as resolveLeaf's passes would.
func (st *readLeaf) extend(s *Session, i int) {
	e := s.entries[i]
	b := e.Base()
	if l, ok := e.(*LabelEntry); ok {
		switch {
		case l.Label != nil && *l.Label == LeafLabel:
			if s.mayRestOn(l.Target) {
				st.mark(s, markOf(l.Target), i)
				st.n = i + 1
				return
			}
		case l.Label == nil && st.marked != "" && l.Target == unmark(st.marked):
			st.mark(s, "", -1)
			st.n = i + 1
			return
		}
	}
	if st.marked != "" && st.under[b.Parent] {
		st.under[b.ID] = true
		if !s.lateBranch(e) {
			st.tip = b.ID
		}
	}
	st.n = i + 1
}

// prepare is prepareEntry with the envelope put back on refusal: the
// parent, timestamp, id and parents it fills in, sorts or clears, and
// an unknown entry's raw line, belong to the caller until the entry is
// accepted, so a retry starts from what the caller set and not from
// where the first attempt would have gone. The body is a different
// matter: a caller-set id is checked against the normalised line,
// since that is what the id is the hash of, and the call rules are
// checked after the hash, so an entry refused with ErrBadID or by a
// call rule keeps its normalised body and the record of the rewrite,
// and a retry produces the same line.
func (s *Session) prepare(e Entry) (Result, error) {
	b := e.Base()
	parent, ts, id := b.Parent, b.Timestamp, b.ID
	orig := b.Parents
	parents := append([]EntryRef(nil), orig...)
	var raw []byte
	if u, ok := e.(*UnknownEntry); ok {
		raw = u.Raw
	}
	r, err := s.prepareEntry(e)
	if err != nil {
		b.Parent, b.Timestamp, b.ID = parent, ts, id
		b.Parents = orig
		copy(orig, parents)
		if u, ok := e.(*UnknownEntry); ok {
			u.Raw = raw
		}
	}
	return r, err
}

func (s *Session) prepareEntry(e Entry) (Result, error) {
	b := e.Base()
	for k := range b.Unknown {
		if isEnvelopeKey(k) {
			return Result{}, fmt.Errorf("%w: %s", ErrReservedMember, k)
		}
	}
	if b.Parent == "" && b.ID == "" {
		// An entry the caller left incomplete hangs from the leaf; one
		// whose ID is set says its parent is null, the universal root.
		b.Parent = s.leaf
	}
	if err := s.checkParentRule(b.Parent); err != nil {
		return Result{}, err
	}
	if p, ok := s.byID[b.Parent]; ok && s.lateBranch(p) {
		return Result{}, fmt.Errorf("%w: parent %s", ErrLateHasChild, b.Parent)
	}
	if b.Timestamp.IsZero() && b.tsRaw == "" { // a read entry's zero ts is its ts
		b.Timestamp = s.now()
	}
	b.Timestamp = b.Timestamp.UTC()
	// A read entry's parents stay in the order its line has them, as its
	// id does; only an entry the caller built is put in the order a
	// writer owes.
	if b.tsRaw == "" {
		sortParents(b.Parents)
	}
	if err := s.checkParents(b); err != nil {
		return Result{}, err
	}
	want := b.ID
	b.ID = ""
	if u, ok := e.(*UnknownEntry); ok {
		// The raw line is what gets written and hashed; keep it in step
		// with the envelope that was just filled in.
		raw, err := rewriteEnvelope(u)
		if err != nil {
			return Result{}, err
		}
		u.Raw = raw
	}
	// A body a provider produced may fail the I-JSON test the hash
	// is defined over; the format has the writer normalise it and
	// record what changed, rather than refuse it.
	line, err := normaliseEntry(e)
	if err != nil {
		return Result{}, err
	}
	if err := s.hashEntry(e, line); err != nil {
		return Result{}, err
	}
	if want != "" && want != b.ID {
		return Result{}, fmt.Errorf("%w: given %s, computed %s", ErrBadID, want, b.ID)
	}
	if u, ok := e.(*UnknownEntry); ok {
		raw, err := rewriteEnvelope(u)
		if err != nil {
			return Result{}, err
		}
		u.Raw = raw
	}
	r := Result{ID: b.ID}
	if _, held := s.byID[b.ID]; held {
		r.Outcome = Held
		return r, nil
	}
	// The call rules come after the held check, so appending again an
	// entry the session holds stays a no-op whatever followed it.
	if err := s.checkCallRules(e, b.Parent); err != nil {
		return Result{}, err
	}
	r.Outcome = s.outcomeFor(e)
	return r, nil
}

// checkCallRules applies the format's rules on calls to an entry about
// to be appended under parent. A call ID names one function call in
// the session. A decision or dispatch names its call by target, whose
// call ID must agree. What follows an answer or a reject is the call's
// output and nothing else. An answer is for a call that may have run
// and has no output; with dispatches promised, one with none never
// started. A reject is for a call that did not run and has no output,
// so none with a dispatch, save a withdrawal, which directly follows
// the dispatch it withdraws and is written nowhere else. No dispatch
// follows the output, which ends the call. An item copied from a
// session is copied from another; a copied call's output is marked
// copied, and no dispatch or decision names a copied call. A spawn_id
// names one host-started child in the session, as a call ID names one
// call.
func (s *Session) checkCallRules(e Entry, parent string) error {
	switch v := e.(type) {
	case *LinkEntry:
		if v.Rel == RelSubsession && v.SpawnID != "" && v.Cancel == "" && s.spawnIDs[v.SpawnID] {
			return fmt.Errorf("%w: %s", ErrSpawnIDRepeated, v.SpawnID)
		}
	case *ItemEntry:
		if v.CopiedFrom != nil && v.CopiedFrom.Session == s.header.ID {
			return fmt.Errorf("%w: %s", ErrBadCopiedFrom, v.CopiedFrom.Session)
		}
		if v.CopiedFrom != nil && v.ResponseID != "" {
			// A copied item is no response's output in this session.
			return fmt.Errorf("%w: a copied item names response %s", ErrBadCopiedFrom, v.ResponseID)
		}
		if out, ok := v.Item.(*openresponses.FunctionCallOutput); ok && v.CopiedFrom == nil && s.copied[out.CallID] {
			return fmt.Errorf("%w: output of %s", ErrBadCopiedFrom, out.CallID)
		}
		if out, ok := v.Item.(*openresponses.FunctionCallOutput); ok && s.results[out.CallID] {
			// An output after a result, with no answer between, holds
			// the result's item.
			if c := s.callFor(parent, out.CallID); c != nil && c.Returned() && !c.answeredSinceResult && !sameItem(c.Result.Item, v.Item) {
				return fmt.Errorf("%w: %s", ErrResultMismatch, out.CallID)
			}
		}
		fc, ok := v.Item.(*openresponses.FunctionCall)
		switch {
		case !ok:
		case fc.CallID == "":
			return ErrCallIDEmpty
		case s.callIDs[fc.CallID]:
			return fmt.Errorf("%w: %s", ErrCallIDRepeated, fc.CallID)
		}
	case *DecisionEntry:
		c, err := s.targetCall(parent, v.CallID, v.Target)
		if err != nil {
			return err
		}
		switch {
		case c.Copied():
			return fmt.Errorf("%w: %s", ErrCopiedCall, v.CallID)
		case c.Returned() && v.Verdict != VerdictAnswer:
			return fmt.Errorf("%w: %s", ErrCallReturned, v.CallID)
		case c.Answered():
			return fmt.Errorf("%w: %s", ErrCallAnswered, v.CallID)
		case c.Rejected():
			return fmt.Errorf("%w: %s", ErrCallRejected, v.CallID)
		case v.Withdrawn && v.Verdict == VerdictReject:
			// A withdrawal follows the call's dispatch directly, before
			// any output, and withdraws it; it is written nowhere else.
			if !c.withdraws(v) {
				return fmt.Errorf("%w: %s", ErrBadWithdrawal, v.CallID)
			}
		case v.Verdict == VerdictReject && c.Dispatch != nil:
			return fmt.Errorf("%w: %s", ErrRejectDispatched, v.CallID)
		case v.Verdict != VerdictAnswer && v.Verdict != VerdictReject:
		case c.Output != nil:
			return fmt.Errorf("%w: %s", ErrCallCompleted, v.CallID)
		case v.Verdict == VerdictAnswer && c.Dispatch == nil && s.header.HasRecord(TypeDispatch) && !s.prefix[c.Entry.ID] && !s.dispatchedOffLocked(c.Entry.ID, onPath(s.path(parent))):
			return fmt.Errorf("%w: %s", ErrAnswerNotDispatched, v.CallID)
		}
	case *ResultEntry:
		c, err := s.targetCall(parent, v.CallID, v.Target)
		if err != nil {
			return err
		}
		switch {
		case c.Copied():
			return fmt.Errorf("%w: %s", ErrCopiedCall, v.CallID)
		case c.Output != nil:
			return fmt.Errorf("%w: %s", ErrCallCompleted, v.CallID)
		case len(c.Dispatches) == 0 || c.resultAfterLast || c.Answered() || c.Rejected():
			return fmt.Errorf("%w: %s", ErrBadResult, v.CallID)
		}
	case *DispatchEntry:
		c, err := s.targetCall(parent, v.CallID, v.Target)
		if err != nil {
			return err
		}
		if c.Copied() {
			return fmt.Errorf("%w: %s", ErrCopiedCall, v.CallID)
		}
		if c.Returned() {
			return fmt.Errorf("%w: %s", ErrCallReturned, v.CallID)
		}
		if c.Rejected() {
			return fmt.Errorf("%w: %s", ErrCallRejected, v.CallID)
		}
		if c.Answered() {
			return fmt.Errorf("%w: %s", ErrCallAnswered, v.CallID)
		}
		if c.Output != nil {
			return fmt.Errorf("%w: %s", ErrCallCompleted, v.CallID)
		}
	}
	return nil
}

// callFor returns the latest call on the path to parent with the call
// ID, with every entry of the path bound to it, or nil when the path
// holds none.
func (s *Session) callFor(parent, callID string) *Call {
	var about []Entry
	for _, e := range s.path(parent) {
		switch v := e.(type) {
		case *ItemEntry:
			switch it := v.Item.(type) {
			case *openresponses.FunctionCall:
				if it.CallID == callID {
					about = append(about, e)
				}
			case *openresponses.FunctionCallOutput:
				if it.CallID == callID {
					about = append(about, e)
				}
			}
		case *DecisionEntry:
			if v.CallID == callID {
				about = append(about, e)
			}
		case *DispatchEntry:
			if v.CallID == callID {
				about = append(about, e)
			}
		case *ResultEntry:
			if v.CallID == callID {
				about = append(about, e)
			}
		}
	}
	calls := Calls(about)
	for i := len(calls) - 1; i >= 0; i-- {
		if calls[i].ID() == callID {
			return calls[i]
		}
	}
	return nil
}

// targetCall returns the call on the path to parent whose function call
// entry is target, refusing a target that names none or whose call ID
// is not callID.
func (s *Session) targetCall(parent, callID, target string) (*Call, error) {
	// Only the entries that name the call, or a call with its ID, bear
	// on it; reading those alone keeps an append from reading every
	// call on a long path.
	// A decision or dispatch belongs to the call its target names, and
	// falls back to its call ID only when the target is no function
	// call on the path, as Calls binds it.
	var about []Entry
	calls := map[string]bool{}
	mine := func(callID2, target2 string) bool {
		return target2 == target || (callID2 == callID && !calls[target2])
	}
	for _, e := range s.path(parent) {
		switch v := e.(type) {
		case *ItemEntry:
			switch it := v.Item.(type) {
			case *openresponses.FunctionCall:
				calls[v.ID] = true
				if v.ID == target || it.CallID == callID {
					about = append(about, e)
				}
			case *openresponses.FunctionCallOutput:
				if it.CallID == callID {
					about = append(about, e)
				}
			}
		case *DecisionEntry:
			if mine(v.CallID, v.Target) {
				about = append(about, e)
			}
		case *DispatchEntry:
			if mine(v.CallID, v.Target) {
				about = append(about, e)
			}
		case *ResultEntry:
			if mine(v.CallID, v.Target) {
				about = append(about, e)
			}
		}
	}
	for _, c := range Calls(about) {
		if c.Entry.ID != target {
			continue
		}
		if c.ID() != callID {
			return nil, fmt.Errorf("%w: %s names call %s, not %s", ErrBadTarget, target, c.ID(), callID)
		}
		return c, nil
	}
	return nil, fmt.Errorf("%w: %s is no function call on the path for %s", ErrBadTarget, target, callID)
}

// outcomeFor says what moveLeafFor will do with e once added.
func (s *Session) outcomeFor(e Entry) Outcome {
	b := e.Base()
	if l, ok := e.(*LabelEntry); ok && l.Label != nil && *l.Label == LeafLabel {
		if s.mayRestOn(l.Target) {
			return LeafMoved
		}
		return LeafNotMoved
	}
	if b.Parent == s.leaf && !s.lateBranch(e) {
		return Continued
	}
	return Branched
}

// ErrBadID is returned by Append for an entry whose ID was set by the
// caller and does not match the hash the format defines, and by Read
// for a line whose id does not verify.
var ErrBadID = errors.New("agentsession: entry id does not match its hash")

// checkParentRule holds a parent to the format's rule: it exists, and in
// a session with a base it is the base or an own entry, as the base rule
// has it.
func (s *Session) checkParentRule(parent string) error {
	if parent != "" {
		if _, ok := s.byID[parent]; !ok {
			return fmt.Errorf("%w: parent %s", ErrNoEntry, parent)
		}
	}
	if s.header.Base != "" {
		return checkOwnParent(s.header.Base, parent, func(id string) bool { return s.prefix[id] })
	}
	return nil
}

// ErrBaseRule is returned for an entry that breaks the rule a base
// imposes on a session: the entries before the base are the path to it,
// one root and each the child of the one before, and every entry after
// it hangs from the base or from an entry after it, never from null,
// since a session with a base has one root, and never from the prefix
// above the base, since the prefix is another session's record and
// branching above the base is a new session with a lower base. Read and
// Scan hold a file's lines to it and Append the entry it is given, so a
// file that reads is one Append can continue. An error reporting it is
// also [ErrNoEntry] under errors.Is, which Append returned for it before
// this sentinel existed.
var ErrBaseRule = errors.New("agentsession: entry breaks the base rule")

// baseRuleError reports an entry that breaks the base rule as
// ErrBaseRule and as ErrNoEntry both.
type baseRuleError struct{ detail string }

func (e *baseRuleError) Error() string   { return ErrBaseRule.Error() + ": " + e.detail }
func (e *baseRuleError) Unwrap() []error { return []error{ErrBaseRule, ErrNoEntry} }

// NewBaseRuleError returns an error reporting that an entry breaks the base
// rule, with detail saying how: [ErrBaseRule] and [ErrNoEntry] both
// under errors.Is, as the session reports it. A store that meets the
// rule before the session does, as one recording a reset leaf on a
// session with a base, reports it the same way.
func NewBaseRuleError(detail string) error {
	return &baseRuleError{detail}
}

// checkOwnParent is the base rule for an entry after the base: one a
// session with a base appends, or a line after the base in its file.
// onPrefix says whether an entry is on the path to the base.
func checkOwnParent(base, parent string, onPrefix func(string) bool) error {
	if parent == "" {
		return &baseRuleError{"a session with a base has no second root"}
	}
	if parent != base && onPrefix(parent) {
		return &baseRuleError{"parent " + parent + " is on the prefix above the base"}
	}
	return nil
}

// baseRule holds the lines of a file with a base to the base rule in
// file order, as Read and Scan meet them: the lines up to the base are
// the path to it, so the first is a first entry and each later one the child
// of the line before it, and the lines after it hang from the base or
// from one another. Append holds the entry it is given to the same rule
// through checkParentRule, so the three cannot differ on it. A nil
// *baseRule, for a file with no base, checks nothing.
type baseRule struct {
	base string
	// prev is the last prefix line met, "" before the first; met reports
	// that the base has been; prefix holds the lines met up to it.
	prev   string
	met    bool
	prefix map[string]bool
}

// newBaseRule returns the rule for a file whose header names base, or
// nil for one that names none.
func newBaseRule(base string) *baseRule {
	if base == "" {
		return nil
	}
	return &baseRule{base: base, prefix: map[string]bool{}}
}

// line checks the next line of the file, the entry id under parent, and
// takes it into the prefix when it comes before or at the base. A line
// met a second time is the same entry and is not passed here.
func (r *baseRule) line(id, parent string) error {
	if r == nil {
		return nil
	}
	if r.met {
		return checkOwnParent(r.base, parent, func(p string) bool { return r.prefix[p] })
	}
	switch {
	case r.prev == "" && parent != "":
		return &baseRuleError{"entry " + id + " opens a file with a base and is not a root; the prefix opens with the root"}
	case r.prev != "" && parent == "":
		return &baseRuleError{"entry " + id + " before the base is a second root; the prefix is one path"}
	case parent != r.prev:
		return &baseRuleError{"entry " + id + " before the base hangs from " + parent + ", not from the line before it; the prefix is the path to the base"}
	}
	r.prefix[id] = true
	r.prev = id
	r.met = id == r.base
	return nil
}

// hashEntry computes the entry's content hash and ID from its encoded
// form, data when the caller has it and the entry marshalled otherwise and sets them on the envelope.
func (s *Session) hashEntry(e Entry, data []byte) error {
	if data == nil {
		var err error
		if data, err = MarshalEntry(e); err != nil {
			return err
		}
	}
	id, content, err := EntryHashes(data)
	if err != nil {
		return err
	}
	b := e.Base()
	b.ID = id
	b.content = content
	return nil
}

// moveLeafFor applies the leaf rule after an append: under the leaf, the
// entry is the leaf; elsewhere, a branch and nothing moves; a leaf label
// moves the leaf to its target when the target is one the leaf may rest
// on.
func (s *Session) moveLeafFor(e Entry) {
	b := e.Base()
	if l, ok := e.(*LabelEntry); ok && l.Label != nil && *l.Label == LeafLabel {
		if s.mayRestOn(l.Target) {
			s.leaf = l.Target
		}
		return
	}
	if b.Parent == s.leaf && !s.lateBranch(e) {
		s.leaf = b.ID
	}
}

// mayRestOn reports whether the leaf may rest on id: the universal root
// ("") in a session with no base, or an entry that is the base or an
// own entry and is not a leaf label.
func (s *Session) mayRestOn(id string) bool {
	if id == "" {
		return s.header.Base == ""
	}
	e, ok := s.byID[id]
	if !ok {
		return false
	}
	if s.header.Base != "" && id != s.header.Base && s.prefix[id] {
		return false
	}
	if l, ok := e.(*LabelEntry); ok && l.Label != nil && *l.Label == LeafLabel {
		return false
	}
	return !s.lateBranch(e)
}

// Repeated returns the IDs Read met a second time in the file, each
// treated as the same entry as the first, in file order.
func (s *Session) Repeated() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]string(nil), s.repeated...)
}

// Migrated reports whether the session was read from a file of an
// earlier minor version and rewritten in memory, so its entries carry
// LegacyID, and returns the IDs of entries the migration could not
// rewrite: extension entries, whose members may name entries the reader
// cannot recognise. A migrated session with unresolved entries cannot
// be written as 0.5.
func (s *Session) Migrated() (bool, []string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.migrated, append([]string(nil), s.unresolved...)
}

// Prefix reports whether id is on the path to the session's base: an
// entry another session wrote, carried so the file stands alone.
func (s *Session) Prefix(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.prefix[id]
}

// MarkLeaf builds the label entry that makes the current leaf durable,
// so a reopened session resumes on this branch rather than on whichever
// one the last line happens to be under. Append it through the store
// after Branch; the leaf stays where it is, and appending past the mark
// moves the resumed leaf with it. It returns an error when there is no
// leaf.
//
// A mark records which branch is live, so a host that moves to another
// branch marks again; nothing under an abandoned mark follows it, and
// the abandoned mark is what a reopen honours.
func (s *Session) MarkLeaf() (*LabelEntry, error) {
	leaf := s.Leaf()
	if leaf == "" {
		return nil, errors.New("agentsession: no leaf to mark")
	}
	return NewLabelEntry(leaf, LeafLabel), nil
}

// HeadLabel is the compare of a head compare-and-swap ([HeadStore]) for
// a store that moves a session's head by appending a leaf label: it
// checks that the leaf is expected and that the head may rest on to,
// and returns the label whose append moves the leaf there, hung from to
// as [Session.MarkLeaf]'s is. Either may be "", the universal root, the
// empty context: a label to the root has a null target. A leaf that is
// not expected is [ErrHeadMoved]; a target the session does not hold,
// holds on the prefix above its base, or the root in a session with a
// base, is [ErrNoEntry]; and a leaf label is [ErrHeadTarget]. The store appends the label under the same lock it
// read the leaf under, so nothing moves the leaf between the two.
func (s *Session) HeadLabel(expected, to string) (*LabelEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.headLabel(expected, to)
}

// headLabel is HeadLabel with s.mu held.
func (s *Session) headLabel(expected, to string) (*LabelEntry, error) {
	if s.leaf != expected {
		leaf := s.leaf
		if leaf == "" {
			leaf = "none"
		}
		return nil, fmt.Errorf("%w: head is %s", ErrHeadMoved, leaf)
	}
	if to == "" {
		if s.header.Base != "" {
			return nil, fmt.Errorf("%w: the head of a session with a base rests on the base or an own entry, not the root", ErrNoEntry)
		}
		return NewLabelEntry("", LeafLabel), nil
	}
	e, ok := s.byID[to]
	if !ok || (s.header.Base != "" && to != s.header.Base && s.prefix[to]) {
		return nil, fmt.Errorf("%w: the head may rest on the root, the base or an own entry, not %s", ErrNoEntry, to)
	}
	if l, ok := e.(*LabelEntry); ok && l.Label != nil && *l.Label == LeafLabel {
		return nil, fmt.Errorf("%w: %s", ErrHeadTarget, to)
	}
	label := NewLabelEntry(to, LeafLabel)
	label.Parent = to
	return label, nil
}

// commitHead is the whole compare-and-swap on a session in memory: the
// compare and the leaf label's append under one hold of s.mu, so no
// append comes between them.
func (s *Session) commitHead(expected, to string) (*LabelEntry, error) {
	if err := s.checkNew(nil); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	label, err := s.headLabel(expected, to)
	if err != nil {
		return nil, err
	}
	if _, err := s.prepare(label); err != nil {
		return nil, err
	}
	s.add(label)
	s.moveLeafFor(label)
	return label, nil
}

// LeafMarkNeeded returns the leaf label a store that keeps the session
// as RFC 0001 lines appends after an append, so that a reader of those
// lines resolves the head the session has, or nil when they already
// do. A reader takes the newest entry under the leaf label in force, or
// the last line, so a branch, an entry appended away from the head,
// would read back as the head, which RFC 0002 says does not move; the
// label keeps it where it is, the universal root among the places it may
// be, which a label with a null target names. The label hangs from the
// leaf, as [Session.MarkLeaf]'s does.
func (s *Session) LeafMarkNeeded() *LabelEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.entries) == 0 || !s.mayRestOn(s.leaf) {
		return nil
	}
	s.readCaughtUp()
	resolved := unmark(s.read.tip)
	if s.read.marked == "" {
		last, _ := s.newestOther()
		resolved = last.Base().ID
	}
	if s.notOnLabel(resolved) == s.leaf {
		return nil
	}
	return s.leafMark()
}

// LeafMarkBefore is [Session.LeafMarkNeeded] decided before e, an entry
// [Session.Prepare] has filled, is appended: the label that, appended
// first, keeps a reader of the lines on the session's head once e
// follows it, or nil when e needs none before it. A store of lines
// writes the label ahead of e, so a crash that tears e off the end of
// the file leaves the label, never e without it. An entry that descends
// from the head is the one case a label ahead cannot cover, since a
// reader takes the newest line under the label after it; the store asks
// [Session.LeafMarkNeeded] after such an entry.
func (s *Session) LeafMarkBefore(e Entry) *LabelEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := e.Base()
	if s.lateBranch(e) {
		// Never the leaf, so a reader's rule passes over it and no
		// label need keep the head ahead of it.
		return nil
	}
	if b.Parent == s.leaf || s.leaf == "" {
		// Under the head, or every entry is, the head being the root: a
		// label ahead would pick e, so none goes ahead of it.
		return nil
	}
	if l, ok := e.(*LabelEntry); ok && l.Label != nil && *l.Label == LeafLabel {
		return nil
	}
	for p := b.Parent; p != ""; {
		if p == s.leaf {
			return nil // under the head: a label ahead would pick e
		}
		pe, ok := s.byID[p]
		if !ok {
			break
		}
		p = pe.Base().Parent
	}
	if len(s.entries) > 0 {
		s.readCaughtUp()
		if s.read.marked != "" && !s.read.under[b.Parent] && s.notOnLabel(unmark(s.read.tip)) == s.leaf {
			return nil // e is off the marked branch, which still reads as the head
		}
	}
	return s.leafMark()
}

// readCaughtUp brings Read's leaf state up to the session's entries.
// The caller holds s.mu.
func (s *Session) readCaughtUp() {
	if s.read == nil || s.read.n > len(s.entries) {
		s.read = s.readLeafState()
	}
	for i := s.read.n; i < len(s.entries); i++ {
		s.read.extend(s, i)
	}
}

// leafMark is the leaf label on the leaf, hung from it. The caller holds
// s.mu.
func (s *Session) leafMark() *LabelEntry {
	label := NewLabelEntry(s.leaf, LeafLabel)
	label.Parent = s.leaf
	return label
}

// durableLeafAt returns the entry the last leaf label in force names
// and the index of that label, or ("", -1) when none is in force: a
// later leaf label replaces an earlier one, and a null label on the
// marked entry clears it.
func (s *Session) durableLeafAt() (string, int) {
	marked, at := "", -1
	for i, e := range s.entries {
		l, ok := e.(*LabelEntry)
		if !ok {
			continue
		}
		switch {
		case l.Label != nil && *l.Label == LeafLabel:
			// In force only when the leaf may rest on the target: an
			// entry in the file that is the base or an own entry and
			// not itself a leaf label. Otherwise the label moved
			// nothing when it was appended, and moves nothing now.
			if s.mayRestOn(l.Target) {
				marked, at = markOf(l.Target), i
			}
		case l.Label == nil && marked != "" && l.Target == unmark(marked):
			marked, at = "", -1
		}
	}
	return marked, at
}

// resolveLeaf returns the entry the next append should hang from: the
// newest entry in file order that descends from the durable leaf mark
// and was appended after it, the mark itself when nothing follows it,
// and the last line when no mark is in force.
//
// The mark says which branch is live, not which entry is its tip, so a
// branch marked and then extended resolves to where it was extended to
// rather than rewinding to the mark. That is the reading the export
// package's PreferCurrentLeaf already takes of it.
//
// Two rules decide it, and the mark carries both coordinates: where it
// points in the tree, and where it sits in the file. Entries under the
// mark that predate it are work the mark was placed in spite of, not
// work done on the branch since, so only entries after its line are
// candidates. When the mark is on a branch that was later left without
// re-marking, nothing under it follows it and the mark stands, which is
// what a mark is for.
func (s *Session) resolveLeaf() string {
	if len(s.entries) == 0 {
		return ""
	}
	marked, at := s.durableLeafAt()
	if marked == "" {
		last, _ := s.newestOther()
		return s.notOnLabel(last.Base().ID)
	}
	// A parent always precedes its children in the file, so descent is a
	// single forward pass and needs no walk back up any path.
	under := map[string]bool{marked: true}
	if marked == rootMark {
		under[""] = true // every first entry hangs from the root
	}
	leaf := marked
	for i, e := range s.entries {
		b := e.Base()
		if under[b.Parent] {
			under[b.ID] = true
			if i > at && !s.lateBranch(e) {
				leaf = b.ID
			}
		}
	}
	return s.notOnLabel(unmark(leaf))
}

// notOnLabel walks up from id while it is a leaf label, since the leaf
// never rests on one; the base stands in when the walk would leave the
// session's own entries, and "" when a baseless session has nothing
// above.
func (s *Session) notOnLabel(id string) string {
	for id != "" {
		e := s.byID[id]
		l, ok := e.(*LabelEntry)
		if !ok || l.Label == nil || *l.Label != LeafLabel {
			break
		}
		id = e.Base().Parent
	}
	if s.header.Base != "" && (id == "" || (s.prefix[id] && id != s.header.Base)) {
		return s.header.Base
	}
	return id
}

// sortParents puts convergence references in the order the format
// requires of a writer: by session, then by entry. A reference to an
// entry in this session omits the session, and the empty string sorts
// before every other, so "those come first" falls out of the same
// comparison rather than needing a case of its own. Sorting is what
// keeps a file independent of the order workers happened to finish in.
//
// Only a writer is held to this. A file that arrives unsorted is read
// and written back as it was, like every other thing a reader is given
// and does not get to improve.
func sortParents(refs []EntryRef) {
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].Session != refs[j].Session {
			return refs[i].Session < refs[j].Session
		}
		return refs[i].Entry < refs[j].Entry
	})
}

// checkParents applies the convergence rules to an entry's Parents:
// every reference names an entry, no entry is named twice, none names
// the entry's own parent, and a reference into this session names an
// entry that already exists. That last one is what makes the structure
// acyclic — with parent, every edge points at something older — so it
// is checked on read as well as on append.
//
// A reference naming this session's own ID is a reference into this
// file, which the format lets a writer say either way, so it is held
// to the same rules as one that leaves the session out. A reference
// into another session is not resolvable here and is only checked for
// shape; whether that session exists is a question for a store.
func (s *Session) checkParents(b *EntryBase) error {
	return checkRefs(b.ID, b.Parent, s.header.ID, b.Parents, func(id string) bool {
		_, ok := s.byID[id]
		return ok
	})
}

// checkRefs is checkParents for an entry id under parent in session,
// with has saying whether an entry is in the session yet. Read, Append
// and Scan all hold parents to it, so they cannot differ on it.
func checkRefs(id, parent, session string, refs []EntryRef, has func(string) bool) error {
	if len(refs) == 0 {
		return nil
	}
	seen := make(map[EntryRef]bool, len(refs))
	for _, r := range refs {
		if r.Entry == "" {
			return fmt.Errorf("%w: entry %s names a predecessor with no entry id", ErrBadConvergence, id)
		}
		if r.Session == session {
			r.Session = ""
		}
		if seen[r] {
			return fmt.Errorf("%w: entry %s names %s twice", ErrBadConvergence, id, r.Entry)
		}
		seen[r] = true
		if r.Session != "" {
			continue
		}
		if r.Entry == parent {
			return fmt.Errorf("%w: entry %s converges its own parent %s", ErrBadConvergence, id, r.Entry)
		}
		if !has(r.Entry) {
			return fmt.Errorf("%w: entry %s converges %s, which is not in this session yet", ErrBadConvergence, id, r.Entry)
		}
	}
	return nil
}

// validateEntry rejects an entry that could not be written: the checks
// MarshalEntry makes, applied before the tree changes.
func validateEntry(e Entry) error {
	switch v := e.(type) {
	case nil:
		return errors.New("agentsession: nil entry")
	case *ResponseEntry:
		if v.Attempts < 0 {
			return errors.New("agentsession: response attempts is negative")
		}
	case *ItemEntry:
		if v.Item == nil {
			return errors.New("agentsession: item entry has no item")
		}
		if _, isOut := v.Item.(*openresponses.FunctionCallOutput); !isOut && (v.Interim != nil || v.Late != nil) {
			return fmt.Errorf("%w: interim and late are defined on a function call output's entry alone", ErrBadLate)
		}
		if v.Late != nil && !lateStatus(v.Late.Status) {
			return fmt.Errorf("%w: status %q", ErrBadLate, v.Late.Status)
		}
		if _, ok := v.Item.(*openresponses.ItemReference); ok {
			// The format's ingress rule: an entry carries what the
			// model saw, and a reference to the provider's store is
			// not that. The same dependency is already refused on the
			// request side, which is built with store: false and no
			// previous_response_id. A file carrying one still reads —
			// this is a rule for writers, and this is the writer.
			return errors.New("agentsession: an item entry cannot hold an item_reference: it names an item in the provider's store rather than carrying what the model saw")
		}
	case *CompactionEntry:
		if v.Summary == nil {
			return errors.New("agentsession: compaction entry has no summary")
		}
	case *BranchSummaryEntry:
		if v.Summary == nil {
			return errors.New("agentsession: branch_summary entry has no summary")
		}
	case *ConfigEntry:
		return validateConfig(v)
	case *EnvEntry:
		// A list the decoder built is in form, so a stored entry is
		// never refused on read; what a writer adds beyond the form is
		// checkNew's.
		if err := validateCheckouts(v.Checkouts); err != nil {
			return err
		}
	case *LinkEntry:
		// Every check here holds of a link the decoder built, which
		// takes a member only where the format defines it, so a stored
		// link is never refused on read; what a reader may still meet
		// in a foreign file is VerifyRecords' to report.
		if v.SpawnID != "" && (v.Rel != RelSubsession || !validSpawnID(v.SpawnID)) {
			return fmt.Errorf("agentsession: a link's spawn_id is defined for the %s relation alone, as letters, digits, _ and -, not %q on %q", RelSubsession, v.SpawnID, v.Rel)
		}
		if v.Target != "" && v.Rel != RelJudgedBy && (!v.callee() || v.Cancel == "") {
			return fmt.Errorf("agentsession: a link target is defined for the %s relation and a cancel notice alone, not %q", RelJudgedBy, v.Rel)
		}
		if (v.URL != "" || v.Task != "" || v.Context != "" || v.Cancel != "") && !v.callee() {
			return fmt.Errorf("agentsession: a link's url, task, context and cancel are defined for the %s and %s relations alone, not %q", RelSubsession, RelPeer, v.Rel)
		}
		if v.Cancel != "" && v.Cancel != CancelSent {
			return fmt.Errorf("agentsession: a link's cancel is %q or absent, not %q", CancelSent, v.Cancel)
		}
		if v.Cancel != "" && v.Target == "" {
			return errors.New("agentsession: a cancel notice names the link it is about: target is empty")
		}
		if (v.Task != "" || v.Context != "") && v.URL == "" {
			return errors.New("agentsession: a link's task and context name a callee at a url: url is empty")
		}
	case *UnknownEntry:
		if len(v.Raw) == 0 {
			return errors.New("agentsession: unknown entry has no raw bytes")
		}
	case *RunEntry, *DispatchEntry, *DecisionEntry, *QueuedEntry, *ResultEntry:
		return validateLifecycle(e)
	}
	return nil
}

// validateConfig checks the instructions parts of a config delta: a
// part is named, named once, or is a keep and nothing else, and when
// every part carries its text the instructions string beside them is
// their join, which is the rule a reader replays. A delta decoded from
// a file is not checked, since a reader preserves what it is given;
// this is what a writer is held to. Whether a keep stays within the
// parts in force depends on the path, and is left to the request hash.
func validateConfig(c *ConfigEntry) error {
	if c.Omit != nil {
		for _, id := range c.Omit.Items {
			if id == "" {
				return errors.New("agentsession: an omit items list names an empty id")
			}
		}
		if o := c.Omit.Outputs; o != nil {
			if slices.Contains(o.Items, "") || slices.ContainsFunc(o.Groups, func(g OmitOutputGroup) bool { return slices.Contains(g.Items, "") }) {
				return errors.New("agentsession: an omit outputs list names an empty id")
			}
			if !outputsWellFormed(o) {
				return fmt.Errorf("%w: within its own groups", ErrOmitOverlap)
			}
		}
		if i := c.Omit.Images; i != nil && i.Keep < 0 {
			return errors.New("agentsession: an omit images keep is negative")
		}
	}
	seen := make(map[string]bool, len(c.InstructionsParts))
	full := true
	for _, p := range c.InstructionsParts {
		if p.Keep < 0 {
			return errors.New("agentsession: an instructions keep is negative")
		}
		if p.Keep > 0 {
			if p.ID != "" || p.Text != "" || p.Source != "" || p.Hash != "" {
				return errors.New("agentsession: an instructions keep carries other members")
			}
			full = false
			continue
		}
		if p.ID == "" {
			return errors.New("agentsession: an instructions part has no id")
		}
		if seen[p.ID] {
			return fmt.Errorf("agentsession: instructions part %q is named twice", p.ID)
		}
		seen[p.ID] = true
		if p.Text == "" && p.Hash != "" {
			full = false
		}
	}
	if full && len(c.InstructionsParts) > 0 && c.Instructions != nil && *c.Instructions != JoinInstructions(c.InstructionsParts) {
		return errors.New("agentsession: instructions and instructions_parts disagree: the string is the parts joined with a blank line")
	}
	if !full && c.Replace && c.Instructions == nil {
		// A replace discards the parts a hash would name, so nothing on
		// the path resolves it and the entry would set instructions a
		// reader cannot rebuild.
		return errors.New("agentsession: a replacing config must carry the text of every instructions part, or the instructions string beside them")
	}
	return validateOmitted(c)
}

// validateOmitted checks a config delta's omitted parts: each is named
// or is a keep, which may carry of and nothing else, a list with a keep
// names each id once, and a replace, which discards the lists a keep
// counts over, has none. Whether a keep stays within the list it counts
// over, and whether an of names an entry on the path, depends on the
// path, and nothing reaches the request to check it, so it is left to
// the writer; [Settings.OmittedDelta] computes one that does.
func validateOmitted(c *ConfigEntry) error {
	keeps := false
	for _, o := range c.InstructionsOmitted {
		if o.Keep < 0 {
			return errors.New("agentsession: an omitted instructions keep is negative")
		}
		if o.Keep > 0 {
			if o.ID != "" || o.Reason != "" || o.Size != 0 || o.Source != "" {
				return errors.New("agentsession: an omitted instructions keep carries other members")
			}
			keeps = true
			continue
		}
		if o.Of != "" {
			return errors.New("agentsession: an omitted instructions part carries of, which belongs to a keep")
		}
		if o.ID == "" {
			return errors.New("agentsession: an omitted instructions part has no id")
		}
	}
	if !keeps {
		return nil
	}
	if c.Replace {
		return errors.New("agentsession: a replacing config must write the omitted instructions parts whole, since the replace discards the list a keep counts over")
	}
	seen := make(map[string]bool, len(c.InstructionsOmitted))
	for _, o := range c.InstructionsOmitted {
		if o.ID == "" {
			continue
		}
		if seen[o.ID] {
			return fmt.Errorf("agentsession: omitted instructions part %q is named twice beside a keep", o.ID)
		}
		seen[o.ID] = true
	}
	return nil
}

// add links an already-validated entry into the indexes.
func (s *Session) add(e Entry) {
	b := e.Base()
	if b.gated {
		// The entry holds a redacted member the pre-0.13 gate left
		// unknown, so the file may not be written at 0.13 or later. A
		// header Read raised in memory from a file declaring an earlier
		// minor goes back to the format it holds, as heldFormat says.
		s.heldRedacted = true
		if !definesRedactedFrom(s.declared) && definesRedactedFrom(s.header.Format) {
			s.header.Format = heldFormat(s.declared)
		}
	}
	s.entries = append(s.entries, e)
	s.byID[b.ID] = e
	s.children[b.Parent] = append(s.children[b.Parent], b.ID)
	switch v := e.(type) {
	case *LinkEntry:
		if v.Rel == RelSubsession && v.SpawnID != "" && v.Cancel == "" {
			s.spawnIDs[v.SpawnID] = true
		}
	case *ItemEntry:
		if fc, ok := v.Item.(*openresponses.FunctionCall); ok {
			s.callIDs[fc.CallID] = true
			if v.CopiedFrom != nil {
				if s.copied == nil {
					s.copied = map[string]bool{}
				}
				s.copied[fc.CallID] = true
			}
		}
	case *DispatchEntry:
		// Only a dispatch that names its call, a function call with its
		// call ID, stands for one: a file may hold one that does not,
		// on a branch nothing verified.
		if it, ok := s.byID[v.Target].(*ItemEntry); ok {
			if fc, ok := it.Item.(*openresponses.FunctionCall); ok && fc.CallID == v.CallID {
				if s.dispatches == nil {
					s.dispatches = map[string][]*DispatchEntry{}
				}
				s.dispatches[v.Target] = append(s.dispatches[v.Target], v)
			}
		}
	case *ResultEntry:
		if s.results == nil {
			s.results = map[string]bool{}
		}
		s.results[v.CallID] = true
	}
}

// Dispatches returns the dispatches for the call whose function call is
// the entry target, anywhere in the session, in the order they were
// added, each naming the call by its call ID, a withdrawn one among
// them: a withdrawal says its dispatch was no hand-off on the path it
// is on, and another branch may have handed the call off from the same
// dispatch. A call with none on its path may have one elsewhere, which
// a rebase above it leaves, and may then have run. A call in a fork's prefix has its dispatches, if any,
// in the session the fork was made from, which the fork does not hold;
// [OriginDispatches] reads them through a store.
func (s *Session) Dispatches(target string) []*DispatchEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]*DispatchEntry(nil), s.dispatches[target]...)
}

// dispatchedOff reports whether the session holds a dispatch for the
// call at target that is not on the path, whose entries on reports: one
// a rebase left above the path, which may have run, withdrawn or not,
// since a withdrawal holds on its own path alone. A dispatch on the path
// is the path's to read, a withdrawn one included.
func (s *Session) dispatchedOff(target string, on func(id string) bool) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.dispatchedOffLocked(target, on)
}

// dispatchedOffLocked is dispatchedOff for a caller holding the lock.
func (s *Session) dispatchedOffLocked(target string, on func(id string) bool) bool {
	for _, d := range s.dispatches[target] {
		if !on(d.ID) {
			return true
		}
	}
	return false
}

// onPath returns a report of whether an entry is on path.
func onPath(path []Entry) func(id string) bool {
	ids := make(map[string]bool, len(path))
	for _, e := range path {
		ids[e.Base().ID] = true
	}
	return func(id string) bool { return ids[id] }
}

// Truncated reports the final line of the file this session was read
// from when that line did not parse, or nil. A truncated line is what a
// crash mid-append leaves behind; the entries before it are intact.
func (s *Session) Truncated() *TruncatedLine {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.truncated
}

// Labels returns the current label of every labelled entry: the last
// label entry per target wins, and a null label clears.
func (s *Session) Labels() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := map[string]string{}
	for _, e := range s.entries {
		if l, ok := e.(*LabelEntry); ok {
			if l.Label == nil {
				delete(out, l.Target)
			} else {
				out[l.Target] = *l.Label
			}
		}
	}
	return out
}

// Name returns the display name from the last info entry that set one.
func (s *Session) Name() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	name := ""
	for _, e := range s.entries {
		if i, ok := e.(*InfoEntry); ok && i.Name != "" {
			name = i.Name
		}
	}
	return name
}

// Compact builds the compaction entry for the current leaf: FirstKept
// names the earliest entry on the path that stays in context, summary
// is the item that replaces everything before it, and the settings
// checkpoint is taken from the context at the leaf. The entry is not
// appended; set TokensBefore, Usage or Pinned if they apply, then
// append it through the store. A caller that knows an item index
// rather than an entry ID uses [Session.CompactFrom] or
// [Session.CompactKeeping].
func (s *Session) Compact(firstKept string, summary openresponses.Item) (*CompactionEntry, error) {
	leaf, ctx, err := s.compactionContext(summary)
	if err != nil {
		return nil, err
	}
	onPath := false
	for _, e := range s.Path(leaf) {
		if e.Base().ID == firstKept {
			onPath = true
			break
		}
	}
	if !onPath {
		return nil, fmt.Errorf("%w: first_kept %s is not on the path to %s", ErrNoEntry, firstKept, leaf)
	}
	return &CompactionEntry{FirstKept: firstKept, Summary: summary, Config: checkpoint(ctx.Settings)}, nil
}

// CompactFrom is [Session.Compact] for a caller that split the request
// input at an index: FirstKept is the entry that contributed item
// first of the context at the leaf, and the items before it are what
// summary replaces. The index counts the items the context algorithm
// produces, [Context.Items], so entries that contribute no item do not
// shift it. The item at first cannot be an earlier compaction's
// summary or one of its pinned items: the format keeps entries, and
// what a compaction contributes is kept only while it is the last
// compaction on the path.
func (s *Session) CompactFrom(first int, summary openresponses.Item) (*CompactionEntry, error) {
	_, ctx, err := s.compactionContext(summary)
	if err != nil {
		return nil, err
	}
	if first < 0 || first >= len(ctx.Items) {
		return nil, fmt.Errorf("agentsession: first kept item %d is outside a context of %d items", first, len(ctx.Items))
	}
	return compactionFrom(ctx, first, summary)
}

// CompactKeeping is [Session.Compact] for a caller that knows how many
// items of the request input it kept: the last kept items of the
// context at the leaf stay, and summary replaces the rest. kept must be
// at least 1, because FirstKept names an entry, and at most the number
// of items in the context.
func (s *Session) CompactKeeping(kept int, summary openresponses.Item) (*CompactionEntry, error) {
	_, ctx, err := s.compactionContext(summary)
	if err != nil {
		return nil, err
	}
	if kept < 1 || kept > len(ctx.Items) {
		return nil, fmt.Errorf("agentsession: cannot keep %d items of a context of %d", kept, len(ctx.Items))
	}
	return compactionFrom(ctx, len(ctx.Items)-kept, summary)
}

// compactionContext checks the summary and returns the leaf and the
// context at it, the inputs every Compact variant shares.
func (s *Session) compactionContext(summary openresponses.Item) (string, Context, error) {
	if summary == nil {
		return "", Context{}, errors.New("agentsession: compaction needs a summary item")
	}
	leaf := s.Leaf()
	if leaf == "" {
		return "", Context{}, errors.New("agentsession: no leaf to compact")
	}
	ctx, err := s.ContextAt(leaf)
	if err != nil {
		return "", Context{}, err
	}
	return leaf, ctx, nil
}

// compactionFrom builds the entry that keeps ctx.Items[first:].
func compactionFrom(ctx Context, first int, summary openresponses.Item) (*CompactionEntry, error) {
	e := ctx.ItemEntries[first]
	if _, ok := e.(*CompactionEntry); ok {
		// A compaction contributes its summary and then each of its
		// pinned items, so the index decides which one this is.
		// Neither can be kept: a later compaction replaces both.
		what := "the summary"
		if first > 0 && ctx.ItemEntries[first-1] == e {
			what = "a pinned item"
		}
		return nil, fmt.Errorf("agentsession: item %d is %s of compaction %s, which a later compaction replaces rather than keeps", first, what, e.Base().ID)
	}
	return &CompactionEntry{FirstKept: e.Base().ID, Summary: summary, Config: checkpoint(ctx.Settings)}, nil
}

// SummarizeBranch builds the branch summary that carries context from
// the abandoned leaf from to the current leaf, where the new branch
// continues. Move the leaf with Branch first, then append the result
// through the store; its parent is set on append. When the new leaf is
// inside a run, that run is open on the new path and the writer closes
// it first: append [Session.EndRun] with ReasonInterrupted before the
// summary, so the path does not read as a run a crash cut off.
func (s *Session) SummarizeBranch(from string, summary openresponses.Item) (*BranchSummaryEntry, error) {
	if summary == nil {
		return nil, errors.New("agentsession: branch summary needs a summary item")
	}
	if _, ok := s.Entry(from); !ok {
		return nil, fmt.Errorf("%w: %s", ErrNoEntry, from)
	}
	if s.Leaf() == "" {
		return nil, errors.New("agentsession: no leaf to continue from")
	}
	return &BranchSummaryEntry{From: from, Summary: summary}, nil
}

// prefixStandsAlone checks that path, a prefix a fork would open with,
// can be written as a file of its own: no entry on it converges an
// entry of this session that is off the path, which the fork's file
// would not hold, and no entry on it is one a migration could not
// rewrite, which a file of this version may not carry. The caller
// holds s.mu.
func (s *Session) prefixStandsAlone(path []Entry) error {
	on := make(map[string]bool, len(path))
	for _, e := range path {
		on[e.Base().ID] = true
	}
	var unresolved map[string]bool
	if s.migrated && len(s.unresolved) > 0 {
		unresolved = make(map[string]bool, len(s.unresolved))
		for _, id := range s.unresolved {
			unresolved[id] = true
		}
	}
	for _, e := range path {
		b := e.Base()
		for _, r := range b.Parents {
			if r.Session == "" && !on[r.Entry] {
				return fmt.Errorf("%w: prefix entry %s converges %s, which is off the path to the base and so not in the fork", ErrBadConvergence, b.ID, r.Entry)
			}
		}
		if b.LegacyID != "" && unresolved[b.LegacyID] {
			return fmt.Errorf("%w: prefix entry %s (was %s)", ErrUnresolvedMigration, b.ID, b.LegacyID)
		}
	}
	return nil
}

// utcNow is the session clock: the current time in UTC with the
// monotonic reading dropped, so what is stamped is what reaches disk.
func utcNow() time.Time { return time.Now().UTC().Round(0) }

// Fork creates a session that continues from entry at of origin: a
// session with a base, in the format's terms. The new session's header
// is h with Base set to at and, when h names none, ParentSession set to
// origin's ID; its entries open with origin's path to at, the prefix,
// which the new session shares with origin rather than copies, and its
// leaf is the base. Every entry it appends hangs from the base or from
// an entry it appended itself, and its file opens with the prefix so it
// stands alone. The base may not be a leaf label, since it is the
// fork's first leaf and the leaf never rests on one, and h's media, when
// set, must be origin's, since the prefix was written in that form.
// Fork refuses a prefix that could not stand alone: one holding an
// entry that converges an entry of origin off the path
// ([ErrBadConvergence]), or an entry of a migrated origin that the
// migration could not rewrite ([ErrUnresolvedMigration]). It refuses a
// fork written at 0.13 or later whose prefix holds an entry with a
// redacted member read under a minor before 0.13 ([ErrNoRaise]), as
// [Session.RaiseRefused] says, since the fork's format would give the
// member a meaning it was not written with, and, the other way round, a
// fork written under a minor before 0.13 whose prefix holds a redacted
// entry ([ErrUnsupportedFormat]).
//
// A store's Create does the same for a header whose Base is set, so
// Fork is the in-memory form and a store's Create the persistent one.
// The memory, jsonl and sqlite stores fork through it. cas reads the
// prefix under the new header, so it asks Fork of the session that
// holds the base, owner or prefix holder, read under its own header,
// when that session's header or the fork's names a minor before 0.13,
// and refuses when it cannot read it: every store refuses the same
// forks over a redacted member written under another minor.
func Fork(origin *Session, at string, h Header) (*Session, error) {
	origin.mu.RLock()
	defer origin.mu.RUnlock()
	path := origin.path(at)
	if path == nil {
		return nil, fmt.Errorf("%w: %s", ErrNoEntry, at)
	}
	if l, ok := path[len(path)-1].(*LabelEntry); ok && l.Label != nil && *l.Label == LeafLabel {
		return nil, fmt.Errorf("%w: a base may not be a leaf label", ErrNoEntry)
	}
	if err := origin.prefixStandsAlone(path); err != nil {
		return nil, err
	}
	if h.Media != "" && mediaForm(h.Media) != mediaForm(origin.header.Media) {
		return nil, fmt.Errorf("%w: the fork's %q, its origin's %q", ErrMediaDiffers, h.Media, mediaForm(origin.header.Media))
	}
	h.Base = at
	if h.ParentSession == "" {
		h.ParentSession = origin.header.ID
	}
	if h.Media == "" {
		h.Media = origin.header.Media
	}
	if h.Payload == "" {
		h.Payload = origin.header.Payload
	}
	s := New(h)
	s.prefix = map[string]bool{}
	for _, e := range path {
		s.add(e)
		s.prefix[e.Base().ID] = true
	}
	if err := s.raiseRefused(s.header.Format); err != nil {
		return nil, fmt.Errorf("agentsession: fork of %s at %s: %w", origin.header.ID, at, err)
	}
	// The other way round: a fork written under a minor before 0.13 over
	// a prefix entry that is redacted would write the member into a file
	// whose format does not define it, where a reader keeps it as a
	// member it does not know and the entry reads as not redacted. That
	// is the meaning changed as surely as a raise changes it, so it is
	// refused rather than written.
	if !definesRedactedFrom(s.header.Format) {
		for _, e := range path {
			if _, ok := RedactedOf(e); ok {
				return nil, fmt.Errorf("agentsession: fork of %s at %s: %w: prefix entry %s is redacted, which %s does not define", origin.header.ID, at, ErrUnsupportedFormat, e.Base().ID, s.header.Format)
			}
		}
	}
	s.leaf = at
	return s, nil
}

// checkpoint is the settings a compaction carries. Its parts must each
// carry their text, with the instructions their join, so parts the path
// could not rebuild are left out and the instructions string stands
// alone: the string a delta carried beside them when it did, and
// otherwise the join the request was built from. The parts that left
// force are not carried: a reader starts from the checkpoint, so a
// later hash resolves against what it holds.
func checkpoint(settings Settings) Settings {
	if unresolvedParts(settings.InstructionsParts) {
		settings.InstructionsParts = nil
	}
	settings.left, settings.lists = nil, nil
	return settings
}
