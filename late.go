package agentsession

import (
	"errors"
	"fmt"

	"github.com/ChristopherDavenport/openresponses"
)

// ErrBadLate is returned for an interim or late member the format does
// not define where it is written: on an item that is no function call
// output (RFC 0001, item, since 0.26), or a late member whose status is
// not one of [LateCompleted], [LateFailed] and [LateCancelled].
var ErrBadLate = errors.New("agentsession: interim or late member is not defined here")

// ErrLateHasChild is returned when an entry is appended under a late
// output written as a branch, which has no child, and by
// [Session.VerifyRecords] for a file that holds one (RFC 0001, item,
// since 0.26).
var ErrLateHasChild = errors.New("agentsession: a late output written as a branch has a child")

// ErrBadLateCall is returned by [Session.VerifyRecords] for a late
// output whose call_id names no function call before it on its path.
var ErrBadLateCall = errors.New("agentsession: late output names no function call before it")

// ErrBadLateParents is returned by [Session.VerifyRecords] for an item
// whose parents name a late output of a call other than the one its
// callee trigger's ref names.
var ErrBadLateParents = errors.New("agentsession: parents name a late output of another call than the callee trigger's")

// lateOf returns the item entry and call ID when e is a late output: an
// item entry carrying late, whose item is a function call output.
func lateOf(e Entry) (*ItemEntry, string, bool) {
	it, ok := e.(*ItemEntry)
	if !ok || it.Late == nil {
		return nil, "", false
	}
	out, ok := it.Item.(*openresponses.FunctionCallOutput)
	if !ok {
		return nil, "", false
	}
	return it, out.CallID, true
}

// lateBranch reports whether e is a late output written as a branch: an
// item entry carrying late whose call already has a function call output
// before it on its own path, the entry's parent and the entries above.
// A late output on the path of a call with no earlier output is the
// call's answer and is not one. It reads the entry's parent chain and
// not the entry, so it answers for an entry about to be appended. The
// caller holds s.mu, or owns the session.
func (s *Session) lateBranch(e Entry) bool {
	_, callID, ok := lateOf(e)
	if !ok {
		return false
	}
	for id := e.Base().Parent; id != ""; {
		pe, ok := s.byID[id]
		if !ok {
			return false
		}
		if it, ok := pe.(*ItemEntry); ok {
			if out, ok := it.Item.(*openresponses.FunctionCallOutput); ok && out.CallID == callID {
				return true
			}
		}
		id = pe.Base().Parent
	}
	return false
}

// LateAsBranch reports whether the entry with the ID is a late output
// written as a branch (RFC 0001, item, since 0.26): an item entry
// carrying late whose call has a function call output before it on its
// own path. Such an entry is never the leaf, is passed over by the leaf
// rule, has no child and reaches no request. A late output on the path
// of a call with no earlier output answers the call and is none of
// these. An ID the session does not hold reports false.
func (s *Session) LateAsBranch(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.byID[id]
	return ok && s.lateBranch(e)
}

// namesOwn reports whether ref names an entry of this session, with the
// session left out or spelled as this one's ID.
func (s *Session) namesOwn(r EntryRef) bool {
	return r.Session == "" || r.Session == s.header.ID
}

// LateOwed returns the late outputs written as a branch off the path to
// leaf that no item on that path names in its parents: the deliveries
// the harness still owes the conversation (RFC 0001, item, since 0.26),
// as a queued entry with no item is an input still owed. A writer that
// resumes the session appends, for each, the input that carries the
// result to the model, naming the late output in parents, before its
// next request. They are in file order. A branch hangs off the path
// when its parent is on it, the base included. An unknown leaf is
// [ErrNoEntry].
func (s *Session) LateOwed(leaf string) ([]*ItemEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var path []Entry
	if leaf != "" {
		if path = s.path(leaf); path == nil {
			return nil, fmt.Errorf("agentsession: %w: %s", ErrNoEntry, leaf)
		}
	}
	on := make(map[string]bool, len(path))
	named := map[string]bool{}
	for _, e := range path {
		on[e.Base().ID] = true
		for _, r := range e.Base().Parents {
			if s.namesOwn(r) {
				named[r.Entry] = true
			}
		}
	}
	var out []*ItemEntry
	for _, e := range s.entries {
		it, _, ok := lateOf(e)
		if !ok || !on[it.Parent] || named[it.ID] || !s.lateBranch(e) {
			continue
		}
		out = append(out, it)
	}
	return out, nil
}

// LateOf returns the late output the input item names in its parents
// (RFC 0001, item, since 0.26): the result the input is the sent form
// of, which the session holds as a branch. It is nil when the input
// names none, or names it in another session. When it names more than
// one, which a writer does not write, the first in the order parents
// holds them.
func (s *Session) LateOf(input *ItemEntry) *ItemEntry {
	if input == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range input.Parents {
		if !s.namesOwn(r) {
			continue
		}
		if it, _, ok := lateOf(s.byID[r.Entry]); ok {
			return it
		}
	}
	return nil
}

// newestOther returns the newest entry in file order that is not a late
// output written as a branch, and false when there is none.
func (s *Session) newestOther() (Entry, bool) {
	for i := len(s.entries) - 1; i >= 0; i-- {
		if !s.lateBranch(s.entries[i]) {
			return s.entries[i], true
		}
	}
	return nil, false
}

// verifyLate checks the late outputs of the session, every branch, and
// the inputs that name them: a late output whose call_id names no
// function call before it on its path, a late output written as a
// branch that has a child, and an item whose parents name a late output
// of a call other than the one its callee trigger's ref names.
func (s *Session) verifyLate() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, e := range s.entries {
		if _, callID, ok := lateOf(e); ok {
			found := false
			for id := e.Base().Parent; id != "" && !found; {
				pe, ok := s.byID[id]
				if !ok {
					break
				}
				if it, ok := pe.(*ItemEntry); ok {
					if c, ok := it.Item.(*openresponses.FunctionCall); ok && c.CallID == callID {
						found = true
					}
				}
				id = pe.Base().Parent
			}
			if !found {
				return fmt.Errorf("%w: %s names %q", ErrBadLateCall, e.Base().ID, callID)
			}
		}
		if p, ok := s.byID[e.Base().Parent]; ok && s.lateBranch(p) {
			return fmt.Errorf("%w: %s is under %s", ErrLateHasChild, e.Base().ID, p.Base().ID)
		}
		it, ok := e.(*ItemEntry)
		if !ok {
			continue
		}
		for _, r := range it.Parents {
			if !s.namesOwn(r) {
				continue
			}
			_, callID, ok := lateOf(s.byID[r.Entry])
			if !ok {
				continue
			}
			if it.Source == nil || it.Source.Kind != TriggerCallee || it.Source.Ref != callID {
				return fmt.Errorf("%w: %s names late output %s of call %q", ErrBadLateParents, it.ID, r.Entry, callID)
			}
		}
	}
	return nil
}
