package agentsession

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/ChristopherDavenport/agentsession/internal/jcs"
	"github.com/ChristopherDavenport/openresponses"
)

// Call is one function call on a path and everything that happened to
// it there: the decisions made about it, its dispatches and its output.
type Call struct {
	// Entry is the item entry holding the function call.
	Entry *ItemEntry
	// Call is the function call item.
	Call *openresponses.FunctionCall
	// Decisions are the decisions on the call, in path order.
	Decisions []*DecisionEntry
	// Dispatch is the first dispatch entry, or nil when none is on the
	// path.
	Dispatch *DispatchEntry
	// Dispatches are the dispatch entries, in path order: one for each
	// time the call was handed to its tool, so a call run again after a
	// restart has two. Dispatch is the first of them.
	Dispatches []*DispatchEntry
	// Output is the item entry holding the function call output, or nil
	// when the call is pending.
	Output *ItemEntry
	// Withdrawn are the hand-offs a writer withdrew before the tool ran,
	// in path order: each a dispatch and the reject carrying withdrawn
	// that directly follows it among the call's entries. The format reads
	// such a hand-off as never made and the reject as no decision, so
	// neither is in Dispatches or Decisions, and the call is what it was
	// before the dispatch.
	Withdrawn []Withdrawal
	// Result is the call's latest result entry on the path (format
	// 0.15): its tool returned, and Result.Item is the output the
	// harness will append. A call with one after its last dispatch and
	// no output has returned; see [Call.Returned].
	Result *ResultEntry

	// inPrefix is set by the session for a call made in a fork's
	// prefix, which its header's promise does not cover, and
	// dispatchedElsewhere for a call with no dispatch on the path and
	// one on another branch, which may have run.
	inPrefix, dispatchedElsewhere bool

	// ended is the decision that ended the call, a reject or an answer,
	// that a dispatch follows on the path, which the format forbids.
	ended *DecisionEntry
	// endedBy is the dispatch that follows it.
	endedBy *DispatchEntry
	// sinceDecision reports whether a dispatch follows the latest
	// decision.
	sinceDecision bool
	// dispatchedArgs are the arguments the last dispatch handed the
	// tool.
	dispatchedArgs string
	// lastIsDispatch reports whether the latest of the call's decisions,
	// dispatches and output on the path is a dispatch, which a withdrawal
	// may follow; beforeSince and beforeArgs are sinceDecision and
	// dispatchedArgs as they were before that dispatch, which a
	// withdrawal restores.
	lastIsDispatch bool
	beforeSince    bool
	beforeArgs     string
	// afterAnswer and afterReject are the first decisions that follow
	// an answer and a reject, endAfterOutput the first answer or reject
	// that follows the output, and rejectAfterDispatch the first reject
	// that follows a dispatch; the format forbids all four.
	// dispatchAfterOutput is the first dispatch that follows the
	// output, which it forbids too.
	dispatchAfterOutput                                           *DispatchEntry
	afterAnswer, afterReject, endAfterOutput, rejectAfterDispatch *DecisionEntry
	// resultAfterLast reports whether Result follows the last dispatch,
	// and answeredSinceResult whether an answer follows Result.
	resultAfterLast, answeredSinceResult bool
	// badResult is the first result that follows no dispatch of its call
	// that nothing else ended: none, or one an output, an answer, a
	// reject or another result follows. afterResult is the first
	// dispatch or decision but an answer that follows a result, and
	// outputMismatch the output after a result, with no answer between,
	// that does not hold the result's item. The format forbids all three.
	badResult      *ResultEntry
	afterResult    Entry
	outputMismatch *ItemEntry
}

// Withdrawal is one hand-off withdrawn before the tool ran: the
// dispatch, and the reject carrying withdrawn that directly follows it
// among the call's entries (RFC 0001, decision).
type Withdrawal struct {
	Dispatch *DispatchEntry
	Reject   *DecisionEntry
}

// ID returns the call ID.
func (c *Call) ID() string { return c.Call.CallID }

// Failed reports whether the call's output is marked failed: its tool
// reported failure, or the harness gave the call up, and the output
// describes it. A failed call is completed all the same; a pending call
// has not failed.
func (c *Call) Failed() bool { return c.Output != nil && c.Output.Failed }

// Pending reports whether the call has no output on the path.
func (c *Call) Pending() bool { return c.Output == nil }

// Copied reports whether the call is a copied call (RFC 0001, item,
// since 0.15): its entry carries copied_from, so another session made
// the call and this one holds it as context alone. A copied call is no
// call of this session: it is never one of a run's calls, never pending
// here, no records promise covers it, and no dispatch or decision may
// name it. Its output, whether or not that entry carries copied_from, is
// copied too.
func (c *Call) Copied() bool { return c.Entry.CopiedFrom != nil }

// Held reports whether the call is waiting on an answer: its latest
// decision is a hold and no dispatch follows it. A hold after a
// dispatch is a call that may have run and waits on someone to say
// whether it runs again; it is held, and its Dispatches say it may
// have run.
func (c *Call) Held() bool { return c.latestIs(VerdictHold) }

// InFlight reports whether the call was handed to its tool when the
// record stopped: it has a dispatch and no output, no decision after
// its last dispatch holds it or answers it, and no result follows that
// dispatch. Its side effect may have happened.
func (c *Call) InFlight() bool {
	return c.Output == nil && len(c.Dispatches) > 0 && !c.latestIs(VerdictHold) && !c.latestIs(VerdictAnswer) && !c.Returned()
}

// Returned reports whether the call's tool returned before the record
// stopped and its output is not on the path (format 0.15): a result
// follows its last dispatch, and it has no output. It is not in flight:
// the harness that continues the path appends the result's item as the
// output, and writes no dispatch and no decision for the call, save an
// answer when it withholds the result.
func (c *Call) Returned() bool {
	return c.Output == nil && c.Result != nil && c.resultAfterLast
}

// latestIs reports whether the latest decision has the verdict and no
// dispatch follows it.
func (c *Call) latestIs(verdict string) bool {
	return !c.sinceDecision && len(c.Decisions) > 0 && c.Decisions[len(c.Decisions)-1].Verdict == verdict
}

// Rejected reports whether a decision ended the call without running
// it.
func (c *Call) Rejected() bool { return c.hasVerdict(VerdictReject) }

// Answered reports whether a decision ended the call with an output the
// harness wrote rather than one its tool returned: a call that may have
// run, answered without being handed to its tool again.
func (c *Call) Answered() bool { return c.hasVerdict(VerdictAnswer) }

func (c *Call) hasVerdict(verdict string) bool {
	for _, d := range c.Decisions {
		if d.Verdict == verdict {
			return true
		}
	}
	return false
}

// IdempotencyKey returns the key the call's last dispatch handed its
// tool, or "" when it has no dispatch or the dispatch no key. It is the
// key a further run of that hand-off repeats, and it pairs with
// [Call.DispatchedArgs]: a harness that ran the call again under a new
// key, which it does for new arguments, made a new operation, and the
// key of an earlier dispatch describes the earlier arguments.
func (c *Call) IdempotencyKey() string {
	if len(c.Dispatches) == 0 {
		return ""
	}
	return c.Dispatches[len(c.Dispatches)-1].IdempotencyKey
}

// DispatchedArgs returns the arguments the call's last dispatch handed
// its tool: those of the last decision before it that rewrote them,
// else the call's own. It is "" when the call has no dispatch. A
// replay rule deciding whether that hand-off may run again reads these
// beside [Call.IdempotencyKey]; [Call.Args] are the arguments a new
// hand-off would run with, which a later decision may have changed.
func (c *Call) DispatchedArgs() string {
	if len(c.Dispatches) == 0 {
		return ""
	}
	return c.dispatchedArgs
}

// From returns the predecessors the call's output converges: for a
// call a subagent answered, the leaf of the child session the answer
// was taken from, which the format says the output entry SHOULD name
// and which is the first moment the parent knows it. It is nil for a
// pending call, and for an output whose writer recorded no provenance.
//
// A [LinkEntry] names the child session and is written when the call
// is dispatched, before the child has a point to name; this is the
// other half of that round trip. Without it, a child that branched
// leaves no record of which of its leaves answered, and a projection
// has to choose.
func (c *Call) From() []EntryRef {
	if c.Output == nil {
		return nil
	}
	return c.Output.Parents
}

// Args returns the arguments the tool runs with: those of the last
// decision that rewrote them, else the call's own. An answer's args are
// passed over: no tool ran with them, the format says they name
// nothing, and reading them here would show an output the harness wrote
// as a rewrite of what the tool runs with. They are read from the
// decision itself.
func (c *Call) Args() string {
	for i := len(c.Decisions) - 1; i >= 0; i-- {
		if d := c.Decisions[i]; len(d.Args) > 0 && d.Verdict != VerdictAnswer {
			return string(d.Args)
		}
	}
	return c.Call.Arguments
}

// CallState is what the path says happened to a call.
type CallState int

const (
	// CallCompleted: the call has an output.
	CallCompleted CallState = iota
	// CallHeld: the call waits on an answer to a hold.
	CallHeld
	// CallInFlight: the call was dispatched and no output arrived, so
	// its side effect may have happened.
	CallInFlight
	// CallNeverStarted: no dispatch and no output, for a call the
	// session made under a header that promises dispatches are recorded
	// before the tool runs, so the tool never ran.
	// A call in a fork's prefix was made under its origin's promise,
	// which this header does not vouch for, and is CallUnknown.
	CallNeverStarted
	// CallUnknown: no dispatch and no output, where no promise covers
	// the call, so the file does not say whether the tool ran.
	CallUnknown
	// CallAnswered: an answer decision ended the call and its output is
	// not on the path yet, since the record stopped between the two.
	// The harness that continues the path writes the output and
	// nothing else for the call; no dispatch may follow.
	CallAnswered
	// CallRejected: a reject decision ended the call and its refusal
	// output is not on the path yet, since the record stopped between
	// the two. The call did not run and does not: the harness that
	// continues the path writes the output, carrying the reject's
	// reason, and nothing else for the call.
	CallRejected
	// CallReturned: a result follows the call's last dispatch and its
	// output is not on the path yet (format 0.15): the tool ran and
	// returned. The harness that continues the path appends the result's
	// item as the output and writes nothing else for the call, save an
	// answer when it withholds the result.
	CallReturned
)

// String names the state.
func (s CallState) String() string {
	switch s {
	case CallCompleted:
		return "completed"
	case CallHeld:
		return "held"
	case CallInFlight:
		return "in_flight"
	case CallNeverStarted:
		return "never_started"
	case CallUnknown:
		return "unknown"
	case CallAnswered:
		return "answered"
	case CallRejected:
		return "rejected"
	case CallReturned:
		return "returned"
	}
	return fmt.Sprintf("CallState(%d)", int(s))
}

// State returns what the path says happened to the call, reading the
// header's records to decide whether a missing dispatch means the
// call never started or means the file does not say. A held call with
// dispatches is held, and may have run. The promise covers a call the
// session made, after its base: one in a fork's prefix, from a call
// [Session.Calls] or [Session.PendingCalls] returns, is unknown, since
// its origin may have promised nothing. So is one with no dispatch on
// the path and one on another branch of the session, which a rebase
// above the dispatch leaves. A call from [Calls] over a bare path is
// taken to be the session's own, with nothing beside the path. A prefix
// call's dispatches, when its origin holds any, are what
// [OriginDispatches] reads through a store; they do not change the
// state, which is unknown either way, but say under which key and with
// which arguments the call may have run.
func (c *Call) State(h Header) CallState {
	switch {
	case c.Output != nil:
		return CallCompleted
	case c.Answered():
		return CallAnswered
	case c.Rejected():
		return CallRejected
	case c.Returned():
		return CallReturned
	case c.Held():
		return CallHeld
	case c.Dispatch != nil:
		return CallInFlight
	case h.HasRecord(TypeDispatch) && !c.inPrefix && !c.dispatchedElsewhere && !c.Copied():
		return CallNeverStarted
	}
	return CallUnknown
}

// Calls collects the function calls on a root-first path, in the order
// their items appear, with the decisions, dispatch and output the path
// holds for each. A decision or dispatch belongs to the call its
// target names, an output to the latest call before it with its call
// ID, as the format has it; one whose call is not on the path is
// ignored.
func Calls(path []Entry) []*Call {
	var out []*Call
	// byID is the latest call with each call ID, byEntry the call each
	// function call entry holds. A decision or dispatch names its call
	// by target; one whose target is no call on the path, which the
	// format forbids, falls back to its call ID.
	byID := map[string]*Call{}
	byEntry := map[string]*Call{}
	bind := func(callID, target string) *Call {
		if c, ok := byEntry[target]; ok {
			return c
		}
		return byID[callID]
	}
	for _, e := range path {
		switch v := e.(type) {
		case *ItemEntry:
			switch it := v.Item.(type) {
			case *openresponses.FunctionCall:
				// The format forbids a repeated call ID; in a file that
				// repeats one, an output names the latest call with it.
				c := &Call{Entry: v, Call: it}
				byID[it.CallID] = c
				byEntry[v.ID] = c
				out = append(out, c)
			case *openresponses.FunctionCallOutput:
				if c, ok := byID[it.CallID]; ok && c.Output == nil {
					if c.Returned() && !c.answeredSinceResult && c.outputMismatch == nil && !sameItem(c.Result.Item, v.Item) {
						c.outputMismatch = v
					}
					c.Output = v
					c.lastIsDispatch = false
				}
			}
		case *ResultEntry:
			if c := bind(v.CallID, v.Target); c != nil {
				// A result belongs to the latest dispatch before it, and
				// follows it with nothing that ended the call between.
				if c.badResult == nil && (len(c.Dispatches) == 0 || c.Output != nil || c.resultAfterLast || c.Answered() || c.Rejected()) {
					c.badResult = v
				}
				c.Result = v
				c.resultAfterLast = len(c.Dispatches) > 0
				c.answeredSinceResult = false
				c.lastIsDispatch = false
			}
		case *DecisionEntry:
			if c := bind(v.CallID, v.Target); c != nil {
				if c.withdraws(v) {
					// The hand-off was never made: the call is what it
					// was before the dispatch.
					last := c.Dispatches[len(c.Dispatches)-1]
					c.Dispatches = c.Dispatches[:len(c.Dispatches)-1]
					if len(c.Dispatches) == 0 {
						c.Dispatch = nil
					}
					c.sinceDecision, c.dispatchedArgs = c.beforeSince, c.beforeArgs
					c.Withdrawn = append(c.Withdrawn, Withdrawal{Dispatch: last, Reject: v})
					c.lastIsDispatch = false
					continue
				}
				c.lastIsDispatch = false
				if c.Returned() {
					if v.Verdict == VerdictAnswer {
						c.answeredSinceResult = true
					} else if c.afterResult == nil {
						c.afterResult = v
					}
				}
				if c.afterAnswer == nil && c.Answered() {
					c.afterAnswer = v
				}
				if c.afterReject == nil && c.Rejected() {
					c.afterReject = v
				}
				if c.rejectAfterDispatch == nil && v.Verdict == VerdictReject && c.Dispatch != nil {
					c.rejectAfterDispatch = v
				}
				if c.endAfterOutput == nil && (v.Verdict == VerdictAnswer || v.Verdict == VerdictReject) && c.Output != nil {
					c.endAfterOutput = v
				}
				c.Decisions = append(c.Decisions, v)
				c.sinceDecision = false
			}
		case *DispatchEntry:
			if c := bind(v.CallID, v.Target); c != nil {
				if c.dispatchAfterOutput == nil && c.Output != nil {
					c.dispatchAfterOutput = v
				}
				if c.afterResult == nil && c.Returned() {
					c.afterResult = v
				}
				c.resultAfterLast = false
				if c.Dispatch == nil {
					c.Dispatch = v
				}
				c.beforeSince, c.beforeArgs = c.sinceDecision, c.dispatchedArgs
				c.Dispatches = append(c.Dispatches, v)
				c.dispatchedArgs = c.Args()
				c.sinceDecision = true
				c.lastIsDispatch = c.Output == nil
				if c.ended == nil {
					c.ended = c.endingDecision()
					if c.ended != nil {
						c.endedBy = v
					}
				}
			}
		}
	}
	return out
}

// sameItem reports whether two items are equal member for member, in
// canonical form.
func sameItem(a, b openresponses.Item) bool {
	ja, err1 := json.Marshal(a)
	jb, err2 := json.Marshal(b)
	if err1 != nil || err2 != nil {
		return false
	}
	ca, err1 := jcs.Transform(ja)
	cb, err2 := jcs.Transform(jb)
	return err1 == nil && err2 == nil && bytes.Equal(ca, cb)
}

// withdraws reports whether d withdraws the call's last dispatch: a
// reject carrying withdrawn that directly follows that dispatch among
// the call's decisions, dispatches and output, before any output. One
// anywhere else reads as a reject without the member.
func (c *Call) withdraws(d *DecisionEntry) bool {
	return d.Verdict == VerdictReject && d.Withdrawn && c.lastIsDispatch && c.Output == nil && len(c.Dispatches) > 0
}

// endingDecision returns the first decision that ended the call, a
// reject or an answer, or nil.
func (c *Call) endingDecision() *DecisionEntry {
	for _, d := range c.Decisions {
		if d.Verdict == VerdictReject || d.Verdict == VerdictAnswer {
			return d
		}
	}
	return nil
}

// Calls returns the calls on the path to leaf; see [Calls]. A call
// made in a fork's prefix is known as one, so its State reads the
// header's promise as not covering it.
func (s *Session) Calls(leaf string) ([]*Call, error) {
	path := s.Path(leaf)
	if path == nil {
		return nil, fmt.Errorf("agentsession: %w: %s", ErrNoEntry, leaf)
	}
	calls := Calls(path)
	on := onPath(path)
	for _, c := range calls {
		c.inPrefix = s.Prefix(c.Entry.ID)
		c.dispatchedElsewhere = c.Dispatch == nil && s.dispatchedOff(c.Entry.ID, on)
	}
	return calls, nil
}

// PendingCalls returns the calls on the path to leaf that have no
// output, which is what a resume answers. A copied call is never
// pending in this session, since nothing here may run it, so none is
// among them.
func (s *Session) PendingCalls(leaf string) ([]*Call, error) {
	calls, err := s.Calls(leaf)
	if err != nil {
		return nil, err
	}
	var out []*Call
	for _, c := range calls {
		if c.Pending() && !c.Copied() {
			out = append(out, c)
		}
	}
	return out, nil
}

// Queued returns the queued entries on a root-first path that are
// still waiting: no item entry on the path names them in QueuedFrom,
// and no run end follows them. They are the inputs a harness accepted
// and has not yet appended to the conversation, the durable inbox a
// resume drains. A run end after a queued entry closes it, since the
// run it was queued into has ended: a harness that still wants the
// input queues it again.
func Queued(path []Entry) []*QueuedEntry {
	var open []*QueuedEntry
	drained := map[string]bool{}
	for _, e := range path {
		switch v := e.(type) {
		case *QueuedEntry:
			open = append(open, v)
		case *ItemEntry:
			if v.QueuedFrom != "" {
				drained[v.QueuedFrom] = true
			}
		case *RunEntry:
			if v.IsEnd() {
				open = nil
			}
		}
	}
	var out []*QueuedEntry
	for _, q := range open {
		if !drained[q.ID] {
			out = append(out, q)
		}
	}
	return out
}

// PendingQueued returns the inputs queued on the path to leaf that
// have not been appended; see [Queued].
func (s *Session) PendingQueued(leaf string) ([]*QueuedEntry, error) {
	path := s.Path(leaf)
	if path == nil {
		return nil, fmt.Errorf("agentsession: %w: %s", ErrNoEntry, leaf)
	}
	return Queued(path), nil
}

// Run is one run's segment of a path: the entries from its start entry
// to its end entry, or to the end of the path when the run was cut off
// or closed by a branch.
type Run struct {
	Start *RunEntry
	// End is nil when no end entry for the run is on the segment.
	End     *RunEntry
	Segment []Entry
	// Path is the root-first path up to the last entry of the segment,
	// of which Segment is the tail. The end reason of a run that
	// answers a call an earlier run's model call made is a shape of
	// the path, not of the segment alone; see [ComputeReason]. It is
	// nil in a Run built by hand, and then the segment stands for the
	// path.
	Path []Entry
}

// RunID returns the run's ID.
func (r *Run) RunID() string { return r.Start.RunID }

// Calls returns the run's calls: those on its segment, and those made
// before it that the segment holds a decision, a dispatch or an output
// for, since the run took them up. Each carries what the path holds
// for it; see [Calls].
func (r *Run) Calls() []*Call { return runCalls(r.Path, r.Segment) }

// runCalls returns the calls of the run whose segment ends the path:
// the calls on the path whose function call, or a decision, dispatch
// or output bound to them, is on the segment, copied calls excepted,
// since another session made them. A nil path means the segment
// stands for the path.
func runCalls(path, segment []Entry) []*Call {
	if path == nil {
		path = segment
	}
	in := map[string]bool{}
	for _, e := range segment {
		if id := e.Base().ID; id != "" {
			in[id] = true
		}
	}
	var out []*Call
	for _, c := range Calls(path) {
		if !c.Copied() && c.takenUpIn(in) {
			out = append(out, c)
		}
	}
	return out
}

// takenUpIn reports whether the call's function call, or a decision,
// dispatch or output bound to it, is one of the entries.
func (c *Call) takenUpIn(in map[string]bool) bool {
	if in[c.Entry.ID] || (c.Output != nil && in[c.Output.ID]) {
		return true
	}
	for _, d := range c.Decisions {
		if in[d.ID] {
			return true
		}
	}
	for _, d := range c.Dispatches {
		if in[d.ID] {
			return true
		}
	}
	for _, w := range c.Withdrawn {
		if in[w.Dispatch.ID] || in[w.Reject.ID] {
			return true
		}
	}
	return c.Result != nil && in[c.Result.ID]
}

// ComputeSource returns the source a run's start names, by the
// format's rule: [SourceResume] when the segment's first function call
// output, decision or dispatch takes up a call that was on the path
// with no output when the run began, whatever messages come before
// it, and [SourceInput] otherwise, a run that takes up nothing
// included. A run built by hand with no Path has nothing before its
// segment, so it is an input.
//
// It is the shape the segment shows, which is not always what the
// writer meant: a run started to take up a call and ended before it did
// has a segment that takes nothing up, which computes as an input. The
// format accepts such a run written [SourceResume] as it is written, as
// [Run.Empty] says, and [Session.VerifyRecords] does not report it; a
// writer still computes the source it writes at start from what it
// knows then, and need not change.
func ComputeSource(r *Run) string {
	path := r.Path
	if path == nil {
		path = r.Segment
	}
	before := map[string]bool{}
	for _, e := range path[:len(path)-len(r.Segment)] {
		before[e.Base().ID] = true
	}
	// part names the call each output, decision and dispatch is for.
	part := map[string]*Call{}
	for _, c := range Calls(path) {
		if c.Copied() {
			// No call of this session, so its output takes up nothing.
			continue
		}
		if c.Output != nil {
			part[c.Output.ID] = c
		}
		for _, d := range c.Decisions {
			part[d.ID] = c
		}
		for _, d := range c.Dispatches {
			part[d.ID] = c
		}
		for _, w := range c.Withdrawn {
			part[w.Dispatch.ID] = c
			part[w.Reject.ID] = c
		}
		if c.Result != nil {
			part[c.Result.ID] = c
		}
	}
	for _, e := range r.Segment {
		c, ok := part[e.Base().ID]
		if !ok {
			// An output no call on the path is owed takes up nothing,
			// and is still the segment's first output.
			if it, isItem := e.(*ItemEntry); isItem {
				if _, isOut := it.Item.(*openresponses.FunctionCallOutput); isOut {
					return SourceInput
				}
			}
			continue
		}
		if before[c.Entry.ID] && (c.Output == nil || !before[c.Output.ID]) {
			return SourceResume
		}
		return SourceInput
	}
	return SourceInput
}

// Empty reports whether the run's segment, between its start and its
// end, or after its start for a run that was cut, holds no entry in
// context (an item, a config, a compaction or a branch summary), no
// response and no dispatch or decision: a run refused, or killed, before it took
// anything up, though a writer may have replayed a link onto its branch
// or a hook annotated it. Such a run written [SourceResume] is the shape
// of [SourceInput], and the format accepts it as written, since all it
// shows is that its writer meant to take up a call and took up nothing:
// [Session.VerifyRecords] does not report it with [ErrSourceMismatch].
// Format 0.11 accepted a segment holding nothing; 0.14 accepts record
// entries in it, in a file of any minor. Empty tells it from a resume
// that adds a message, a setting or an output and takes up nothing,
// which is still reported, and from one that called the model and took
// nothing up, which is a retry's shape, an input's.
func (r *Run) Empty() bool {
	for _, e := range r.Segment {
		switch e.(type) {
		case *ItemEntry, *ConfigEntry, *CompactionEntry, *BranchSummaryEntry, *ResponseEntry, *DispatchEntry, *DecisionEntry, *ResultEntry:
			return false
		}
	}
	return true
}

// Pending returns the IDs of the run's calls with no output on the
// path, a call made before the segment that the run took up among them;
// see [Run.Calls].
func (r *Run) Pending() []string {
	var out []string
	for _, c := range r.Calls() {
		if c.Pending() {
			out = append(out, c.ID())
		}
	}
	return out
}

// Runs partitions a root-first path into its runs. Entries before the
// first start entry belong to no run and are dropped; a start entry
// closes any run still open, as a branch does. Only an end entry whose
// run_id matches the open run closes it.
func Runs(path []Entry) []*Run {
	var runs []*Run
	var cur *Run
	for i, e := range path {
		if r, ok := e.(*RunEntry); ok && r.IsStart() {
			cur = &Run{Start: r}
			runs = append(runs, cur)
		}
		if cur == nil {
			continue
		}
		if cur.End != nil {
			// Entries after an end belong to no run until the next start.
			cur = nil
			continue
		}
		cur.Segment = append(cur.Segment, e)
		// Capped, so appending to one run's path cannot overwrite the
		// entry the next run's path starts from.
		cur.Path = path[: i+1 : i+1]
		if r, ok := e.(*RunEntry); ok && r.IsEnd() && r.RunID == cur.Start.RunID {
			cur.End = r
		}
	}
	return runs
}

// Runs returns the runs on the path to leaf; see [Runs].
func (s *Session) Runs(leaf string) ([]*Run, error) {
	path := s.Path(leaf)
	if path == nil {
		return nil, fmt.Errorf("agentsession: %w: %s", ErrNoEntry, leaf)
	}
	return Runs(path), nil
}

// OpenRun returns the run on the path to leaf that has no end entry,
// or nil when every run is closed or there is none.
func (s *Session) OpenRun(leaf string) (*Run, error) {
	runs, err := s.Runs(leaf)
	if err != nil {
		return nil, err
	}
	if n := len(runs); n > 0 && runs[n-1].End == nil {
		return runs[n-1], nil
	}
	return nil, nil
}

// EndRun builds the end entry for the run open at the current leaf:
// its pending list is [Run.Pending]. reason is one of the Reason
// constants and ref may be "". The entry is not appended.
//
// A writer that continues a path on which a run is open that it is not
// running owns that run and closes it before appending anything else,
// as the format has it: after [Session.Branch] into a run, with
// ReasonInterrupted and a ref naming the rewind; on resuming a run a
// crash cut off, with ReasonError and a ref naming the cut.
// [Session.OpenRun] at the leaf says whether there is one.
func (s *Session) EndRun(reason, ref string) (*RunEntry, error) {
	run, err := s.OpenRun(s.Leaf())
	if err != nil {
		return nil, err
	}
	if run == nil {
		return nil, errors.New("agentsession: no open run at the leaf")
	}
	if reason == "" {
		return nil, errors.New("agentsession: a run end needs a reason")
	}
	return NewRunEnd(run.RunID(), reason, ref, run.Pending()), nil
}

// ComputeReason recomputes a run's end reason from its segment and
// the root-first path the segment ends, as the format defines it: the
// first of error, input_required, aborted, done and stopped whose
// shape they match, with aborted again as the value for anything left.
// A nil path means the segment stands for the path. It never returns
// ReasonInterrupted, and returns ReasonError only for a response that
// carries an error; both are values a writer adds where the segment
// cannot show them.
//
// A pending call is one of the run's calls, as [Run.Calls] has them,
// with no output: a call made before the segment counts once the
// segment holds a decision, dispatch or output for it, so a resume
// that holds such a call before any model call ends input_required.
//
// The stopped step reads the path because a run that answers a call
// and ends without calling the model again, which is what a resume
// whose tool asks to terminate and a refusal both are, holds no
// response of its own: the response that made the calls is on the
// path before the segment.
func ComputeReason(path, segment []Entry) string {
	if path == nil {
		path = segment
	}
	last := lastResponse(segment)
	if last != nil && last.Error != nil {
		return ReasonError
	}
	calls := runCalls(path, segment)
	onPath := Calls(path)
	held, dispatched, pending := false, false, false
	for _, c := range calls {
		if !c.Pending() {
			continue
		}
		pending = true
		if c.Held() {
			held = true
		}
		if c.InFlight() {
			dispatched = true
		}
	}
	if held && !dispatched {
		return ReasonInputRequired
	}
	if pending || (last != nil && last.Incomplete != nil) {
		return ReasonAborted
	}
	// Whether the model asked for a tool is a property of the
	// response's own output items, which the path holds wherever they
	// were written: a run that starts between a function call and its
	// response has them outside the segment.
	if last != nil && !madeCalls(onPath, last) {
		return ReasonDone
	}
	if stoppedOnPath(onPath, path, segment) {
		return ReasonStopped
	}
	return ReasonAborted
}

// lastResponse returns the last response entry of a run of entries, or
// nil.
func lastResponse(entries []Entry) *ResponseEntry {
	var last *ResponseEntry
	for _, e := range entries {
		if r, ok := e.(*ResponseEntry); ok {
			last = r
		}
	}
	return last
}

// madeCalls reports whether any of the calls is output of the response.
// A copied call is no response's output in this session.
func madeCalls(calls []*Call, resp *ResponseEntry) bool {
	for _, c := range calls {
		if !c.Copied() && c.Entry.ResponseID == resp.ResponseID {
			return true
		}
	}
	return false
}

// stoppedOnPath is the format's stopped shape: the last response on
// the path before the segment's end has calls, every call on the path
// but a copied one has an output, and the segment holds at least one output or
// decision, so the run finished what an earlier or its own model call
// asked for and the harness chose not to call the model again. No
// response follows, since the response is the last one on the path.
func stoppedOnPath(calls []*Call, path, segment []Entry) bool {
	last := lastResponse(path)
	if last == nil {
		return false
	}
	if !madeCalls(calls, last) {
		return false
	}
	for _, c := range calls {
		if c.Pending() && !c.Copied() {
			return false
		}
	}
	return answersACall(segment, calls)
}

// answersACall reports whether a segment holds a function call output
// or a decision, which is what a run that answered a call rather than
// calling the model leaves behind. A late output (since 0.26) on a
// call that already had an output is an input and answers nothing; one
// that is the output of a call in calls answers it.
func answersACall(segment []Entry, calls []*Call) bool {
	for _, e := range segment {
		switch v := e.(type) {
		case *DecisionEntry:
			return true
		case *ItemEntry:
			if _, ok := v.Item.(*openresponses.FunctionCallOutput); !ok {
				continue
			}
			if _, late := LateOf(v.Item); late && !isCallOutput(calls, v) {
				continue
			}
			return true
		}
	}
	return false
}

// isCallOutput reports whether e is the output one of the calls holds:
// the first output the path has for it.
func isCallOutput(calls []*Call, e *ItemEntry) bool {
	for _, c := range calls {
		if c.Output != nil && c.Output.ID == e.ID {
			return true
		}
	}
	return false
}

// ErrReasonMismatch is returned by [Run.Verify] when a run's written
// end reason or pending list disagrees with its segment.
var ErrReasonMismatch = errors.New("agentsession: run end disagrees with its segment")

// Verify checks the run's end entry against its segment. A written
// error or interrupted stands over any segment; any other reason must
// match [ComputeReason], and the pending list must match
// [Run.Pending]. A run without an end verifies
// trivially.
func (r *Run) Verify() error {
	if r.End == nil {
		return nil
	}
	if r.End.Reason != ReasonError && r.End.Reason != ReasonInterrupted {
		if got := ComputeReason(r.Path, r.Segment); got != r.End.Reason {
			return fmt.Errorf("%w: run %s wrote %s, segment reads %s", ErrReasonMismatch, r.RunID(), r.End.Reason, got)
		}
	}
	want := r.Pending()
	got := append([]string(nil), r.End.Pending...)
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(want, got) {
		return fmt.Errorf("%w: run %s wrote pending %v, segment has %v", ErrReasonMismatch, r.RunID(), r.End.Pending, want)
	}
	return nil
}

// ErrCallRejected is returned when a dispatch or a decision is
// appended for a call that a decision on the path already rejected:
// what follows a reject is the call's refusal output and nothing else.
var ErrCallRejected = errors.New("agentsession: call was rejected")

// ErrBadTarget is returned when a decision or dispatch is appended
// whose target is not the entry of a function call on the path with
// the decision's call ID: a target names the call, and its call ID
// must agree.
var ErrBadTarget = errors.New("agentsession: target does not name the call")

// ErrCallIDRepeated is returned when a function call is appended whose
// call ID another function call in the session has, on any branch, and
// by [Session.VerifyRecords] for a session that holds two: a call ID
// names one call in a session.
var ErrCallIDRepeated = errors.New("agentsession: call ID repeated")

// ErrCallIDEmpty is returned when a function call is appended with no
// call ID, and by [Session.VerifyRecords] for a session that holds one:
// nothing could name the call, not its output, a decision or a pending
// list.
var ErrCallIDEmpty = errors.New("agentsession: function call has no call ID")

// ErrSourceMismatch is returned by [Session.VerifyRecords] for a run
// start whose source is not the shape of its segment; see
// [ComputeSource]. A run written resume over a segment that holds
// record entries at most is not one, as [Run.Empty] says.
var ErrSourceMismatch = errors.New("agentsession: run source disagrees with its segment")

// ErrRejectDispatched is returned when a reject is appended for a call
// that has a dispatch on the path: a reject says the call did not run,
// and one that may have run is ended by an answer.
var ErrRejectDispatched = errors.New("agentsession: reject for a call that was dispatched")

// ErrBadWithdrawal is returned when a reject carrying withdrawn is
// appended anywhere but directly after a dispatch of its call, before
// any other decision, dispatch or output of it: a withdrawal withdraws
// the hand-off it follows and is written nowhere else. A reader reads
// one found elsewhere as a reject without the member.
var ErrBadWithdrawal = errors.New("agentsession: withdrawal does not follow a dispatch of its call")

// ErrBadResult is returned when a result is appended that follows no
// dispatch of its call on the path that no withdrawal follows, or
// follows one that an output, an answer, a reject or another result
// already follows, and by [Session.VerifyRecords] for a path that holds
// one: a result records the return of the hand-off it follows (RFC
// 0001, result, since 0.15).
var ErrBadResult = errors.New("agentsession: result follows no open hand-off of its call")

// ErrCallReturned is returned when a dispatch, or a decision other than
// an answer, is appended for a call that a result says has returned,
// and by [Session.VerifyRecords] for a path that holds one: the tool
// ran, so nothing runs it again, and what follows is its output, or an
// answer when the harness withholds it.
var ErrCallReturned = errors.New("agentsession: call has returned")

// ErrResultMismatch is returned when an output is appended for a call
// that has returned, with no answer after the result, that does not
// hold the result's item, and by [Session.VerifyRecords] for a path
// that holds one: the result is the output as the harness appends it.
var ErrResultMismatch = errors.New("agentsession: output differs from its call's result")

// ErrCallAnswered is returned when a dispatch or a decision is
// appended for a call that an answer decision on the path already
// ended: what follows an answer is the call's output and nothing else.
var ErrCallAnswered = errors.New("agentsession: call was answered")

// ErrCallCompleted is returned when an answer, a reject or a dispatch
// is appended for a call whose output is already on the path: the
// output ends the call, and an answer or reject is for a call that has
// none.
var ErrCallCompleted = errors.New("agentsession: call has its output")

// ErrAnswerNotDispatched is returned when an answer decision is
// appended for a call with no dispatch in a session whose header
// promises dispatch records: the record says that call never started,
// so it did not run, and a writer that ends it without running it
// writes a reject.
var ErrAnswerNotDispatched = errors.New("agentsession: answer for a call the record shows never started")

// ErrDrainMismatch is returned by [Session.VerifyRecords] for an item
// entry that drains a queued entry and lacks or changes a member the
// queued entry carries for it, since 0.21: visible, trust,
// instructions_part, or its trigger as the item's source (RFC 0001,
// queued).
var ErrDrainMismatch = errors.New("agentsession: drained item differs from its queued entry")

// ErrRecordMissing is returned by [Session.VerifyRecords] when the
// header promises a record entry type and the path lacks one where the
// event plainly happened.
var ErrRecordMissing = errors.New("agentsession: promised record entry missing")

// VerifyRecords checks the record entries on the path to leaf against
// the format's rules: every function call has a call ID and none
// repeats in the session, every decision and dispatch names its call
// by target, every run start's source and every run end agree with
// the segment, no dispatch or decision follows a reject or an answer
// on the same call, no answer, reject or dispatch follows an output and
// no reject a dispatch but a withdrawal, every item's from_link names a
// callee's link before it, every callee trigger names a function call before
// its input (since 0.23), no copied_from names this session, no dispatch or
// decision names a copied call and every output of one is marked copied,
// every item that drains a queued input carries what the queued entry
// carries for it (since 0.21), and, when the header names dispatch in records,
// no answer ends a call with no dispatch and every call that ran has a
// dispatch. A run written resume over a segment that takes nothing up,
// holding record entries at most, agrees with it, as [Run.Empty] says,
// in a file of any minor. The
// rules that rest on records apply to what the session wrote, the
// entries after its base: a fork's prefix is another session's record,
// kept to that session's promise. It returns the first problem found.
func (s *Session) VerifyRecords(leaf string) error {
	path := s.Path(leaf)
	if path == nil {
		return fmt.Errorf("agentsession: %w: %s", ErrNoEntry, leaf)
	}
	// Call identity is checked first, since every other rule reads the
	// calls by it: a call ID names one call in the session, on any
	// branch, and a decision or dispatch names by target a function
	// call before it on the path with its call ID.
	if err := s.verifyCallIDs(); err != nil {
		return err
	}
	if err := s.verifySpawnIDs(); err != nil {
		return err
	}
	if err := verifyTargets(path); err != nil {
		return err
	}
	if err := verifyCallees(path); err != nil {
		return err
	}
	if err := verifyFromLinks(path); err != nil {
		return err
	}
	if err := verifyCalleeRefs(path); err != nil {
		return err
	}
	if err := verifyLate(path); err != nil {
		return err
	}
	if err := verifyPresentations(path); err != nil {
		return err
	}
	if err := verifyCopied(s.ID(), path); err != nil {
		return err
	}
	if err := verifyDrains(path); err != nil {
		return err
	}
	calls := Calls(path)
	on := onPath(path)
	for _, r := range Runs(path) {
		if err := r.Verify(); err != nil {
			return err
		}
		if src := r.Start.Source; (src == SourceInput || src == SourceResume) && src != ComputeSource(r) && !(src == SourceResume && r.Empty()) {
			return fmt.Errorf("%w: run %s starts as %s and its segment is the shape of %s", ErrSourceMismatch, r.RunID(), src, ComputeSource(r))
		}
	}
	h := s.Header()
	// promised says the header's records promise covers the entry: one
	// the session wrote, after its base. An answer is owed a dispatch
	// when its call was made here, since one made in a prefix that
	// promised nothing may have run unrecorded, and the answer says the
	// outcome is unknown; an output is owed one when it was written
	// here, since this writer ran the tool, unless an answer stood for
	// the run.
	promised := func(id string) bool { return h.HasRecord(TypeDispatch) && !s.Prefix(id) }
	for _, c := range calls {
		if c.Copied() {
			// No call of this session: no promise covers it, and
			// verifyCopied has refused a dispatch or decision naming it.
			continue
		}
		if c.ended != nil {
			if c.ended.Verdict == VerdictAnswer {
				return fmt.Errorf("%w: dispatch %s follows an answer to call %s", ErrCallAnswered, c.endedBy.ID, c.ID())
			}
			return fmt.Errorf("%w: dispatch %s follows a reject of call %s", ErrCallRejected, c.endedBy.ID, c.ID())
		}
		if c.afterAnswer != nil {
			return fmt.Errorf("%w: decision %s follows an answer to call %s", ErrCallAnswered, c.afterAnswer.ID, c.ID())
		}
		if c.afterReject != nil {
			return fmt.Errorf("%w: decision %s follows a reject of call %s", ErrCallRejected, c.afterReject.ID, c.ID())
		}
		if c.badResult != nil {
			return fmt.Errorf("%w: result %s of call %s", ErrBadResult, c.badResult.ID, c.ID())
		}
		if c.afterResult != nil {
			return fmt.Errorf("%w: %s %s follows a result of call %s", ErrCallReturned, c.afterResult.EntryType(), c.afterResult.Base().ID, c.ID())
		}
		if c.outputMismatch != nil {
			return fmt.Errorf("%w: output %s of call %s", ErrResultMismatch, c.outputMismatch.ID, c.ID())
		}
		if c.rejectAfterDispatch != nil {
			return fmt.Errorf("%w: reject %s follows a dispatch of call %s", ErrRejectDispatched, c.rejectAfterDispatch.ID, c.ID())
		}
		if c.dispatchAfterOutput != nil {
			return fmt.Errorf("%w: dispatch %s follows the output of call %s", ErrCallCompleted, c.dispatchAfterOutput.ID, c.ID())
		}
		if c.endAfterOutput != nil {
			return fmt.Errorf("%w: %s %s follows the output of call %s", ErrCallCompleted, c.endAfterOutput.Verdict, c.endAfterOutput.ID, c.ID())
		}
		if c.Answered() && c.Dispatch == nil && promised(c.Entry.ID) && !s.dispatchedOff(c.Entry.ID, on) {
			return fmt.Errorf("%w: call %s", ErrAnswerNotDispatched, c.ID())
		}
		if c.Output != nil && c.Dispatch == nil && !c.Rejected() && !c.Answered() && promised(c.Output.ID) {
			return fmt.Errorf("%w: call %s has an output and no dispatch", ErrRecordMissing, c.ID())
		}
	}
	return nil
}

// ErrLinkMismatch is returned by [Session.VerifyLinks] for a subsession
// link whose target's header names another session as its parent, or
// another call as the one that spawned it. The link and the header are
// two records of one spawn, written by the parent and by the child, and
// RFC 0001 has them agree. The disagreement is what a line moved to a
// fork after a call ID collision leaves behind when its links were not
// pointed at the subsessions re-derived under the fork's ID: two stores
// derive one ID for the subsession of one call, so the link names the
// other store's subagent, and only that session's header says so.
var ErrLinkMismatch = errors.New("agentsession: subsession link disagrees with its target's header")

// LinkError is the error [Session.VerifyLinks] returns for a link it
// could not pass: the link entry, the session it names, and what went
// wrong, which is [ErrLinkMismatch] naming the member that disagrees,
// or the error the resolver returned for the target.
type LinkError struct {
	// Entry is the link entry's id.
	Entry string
	// Session is the session the link names.
	Session string
	// Err says what is wrong with the link.
	Err error
}

// Error implements error.
func (e *LinkError) Error() string {
	return fmt.Sprintf("agentsession: link %s to session %s: %v", e.Entry, e.Session, e.Err)
}

// Unwrap returns the error the link failed on.
func (e *LinkError) Unwrap() error { return e.Err }

// VerifyLinks checks every subsession link the session wrote against
// the header of the session it names, read through resolve: the
// target's parent_session is this session's id and its spawned_by is
// the link's call_id, or its spawn_id for a child the host started, and
// absent for a link with neither, as RFC 0001 says of a subsession. A target
// resolve does not find, returned as (nil, nil), is a child that never
// started, which a link written at dispatch records by design, and
// passes; an error from resolve is reported for that link. A link on
// a fork's prefix is the origin's, to be checked there against the
// origin's id, since the child it names was spawned by the origin; it
// is passed over, as are links of other relations, which name no
// spawn, a cancel notice, and a link naming a callee in another system
// (its URL set), whose session was not derived from this one. It returns the first problem found, a [*LinkError], and with
// a nil resolve checks nothing.
func (s *Session) VerifyLinks(resolve func(id string) (*Session, error)) error {
	if resolve == nil {
		return nil
	}
	self := s.ID()
	for _, e := range s.Entries() {
		l, ok := e.(*LinkEntry)
		if !ok || l.Rel != RelSubsession || s.Prefix(l.ID) {
			continue
		}
		if l.Cancel != "" || l.URL != "" {
			// A cancel notice names a link, which is checked on its
			// own, and a callee in another system did not derive its
			// session from this one. Both are told by members 0.12
			// defines, so a link of an earlier file without them is
			// checked as it was, whatever the header says now.
			continue
		}
		target, err := resolve(l.Session)
		if err != nil {
			return &LinkError{Entry: l.ID, Session: l.Session, Err: err}
		}
		if target == nil {
			continue
		}
		h := target.Header()
		// The link's anchor is its call_id or, for a child the host
		// started, its spawn_id; a link with neither, as a writer before
		// 0.19 may have written, anchors nothing, and its child carries
		// no spawned_by.
		anchor, member := l.CallID, "call_id"
		if l.SpawnID != "" {
			anchor, member = l.SpawnID, "spawn_id"
		}
		switch {
		case h.ParentSession != self:
			return &LinkError{Entry: l.ID, Session: l.Session, Err: fmt.Errorf("%w: its parent_session is %q, not the linking session %q", ErrLinkMismatch, h.ParentSession, self)}
		case h.SpawnedBy != anchor:
			return &LinkError{Entry: l.ID, Session: l.Session, Err: fmt.Errorf("%w: its spawned_by is %q, not the link's %s %q", ErrLinkMismatch, h.SpawnedBy, member, anchor)}
		}
	}
	return nil
}

// verifyCallIDs reports a call ID two function calls in the session
// share, on any branch.
func (s *Session) verifyCallIDs() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	seen := map[string]string{}
	for _, e := range s.entries {
		it, ok := e.(*ItemEntry)
		if !ok {
			continue
		}
		if fc, ok := it.Item.(*openresponses.FunctionCall); ok {
			if fc.CallID == "" {
				return fmt.Errorf("%w: %s", ErrCallIDEmpty, it.ID)
			}
			if first, dup := seen[fc.CallID]; dup {
				return fmt.Errorf("%w: %s at %s and %s", ErrCallIDRepeated, fc.CallID, first, it.ID)
			}
			seen[fc.CallID] = it.ID
		}
	}
	return nil
}

// verifySpawnIDs reports a subsession link carrying both a call_id and
// a spawn_id, or a spawn_id two links of the session carry, on any
// branch, cancel notices excepted.
func (s *Session) verifySpawnIDs() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	seen := map[string]string{}
	for _, e := range s.entries {
		l, ok := e.(*LinkEntry)
		if !ok || l.Rel != RelSubsession || l.SpawnID == "" {
			continue
		}
		if l.CallID != "" {
			return fmt.Errorf("%w: link %s carries call_id %s and spawn_id %s", ErrSpawnLink, l.ID, l.CallID, l.SpawnID)
		}
		if l.Cancel != "" {
			continue
		}
		if first, dup := seen[l.SpawnID]; dup {
			return fmt.Errorf("%w: %s at %s and %s", ErrSpawnIDRepeated, l.SpawnID, first, l.ID)
		}
		seen[l.SpawnID] = l.ID
	}
	return nil
}

// verifyTargets reports a decision or dispatch on the path whose target
// is not a function call before it on the path, or names one with
// another call ID.
// ErrCalleeLink is returned by [Session.VerifyRecords] for a link that
// carries a member 0.12 defines and breaks the rules that come with it:
// a peer link with a url and no call, or a cancel notice whose target
// is not a subsession or peer link of its call and relation before it
// on the path. [Session.Append] and [Session.Prepare] refuse such a
// link, with a peer link naming neither a url nor a session, when it is
// written; the decoder reads one as written, so a stored one is
// reported here. A link carrying none of those members, which an
// earlier file may hold under an extension's meaning, is not held to
// them.
var ErrCalleeLink = errors.New("agentsession: callee link is not one the format allows")

// ErrSpawnLink is returned when a subsession link is appended that
// carries both a call_id and a spawn_id, or neither, and by
// [Session.VerifyRecords] for one in the session that carries both: a
// subsession is anchored by the call that spawned it or, for a child the
// host started, by its spawn_id, one or the other (RFC 0001, link, since
// 0.19). A link with neither, which a writer before 0.19 may have
// written, is read as a host-started child with no anchor and is not
// reported.
var ErrSpawnLink = errors.New("agentsession: a subsession link carries one of call_id and spawn_id")

// ErrSpawnIDRepeated is returned when a subsession link is appended
// whose spawn_id another link of the session carries, and by
// [Session.VerifyRecords] for a session holding two, on any branch,
// cancel notices excepted: a spawn_id names one child.
var ErrSpawnIDRepeated = errors.New("agentsession: spawn ID repeated")

// ErrBadFromLink is returned by [Session.VerifyRecords] for an item
// whose from_link names no subsession or peer link before it on its path, a
// cancel notice included, since a cancel notice names no callee.
var ErrBadFromLink = errors.New("agentsession: from_link names no callee's link before the item")

// ErrBadCalleeRef is returned by [Session.VerifyRecords] for an input
// whose trigger has the kind [TriggerCallee] and a ref that names no
// function call before it on its path by call_id: an item's source, a
// queued entry's trigger or a run start's (RFC 0001, queued, since
// 0.23). A callee trigger carries the late result of the call it names,
// so that call came first.
var ErrBadCalleeRef = errors.New("agentsession: callee trigger names no function call before the input")

// ErrCopiedCall is returned when a dispatch, a decision or a result is
// appended whose target is a copied call, and by [Session.VerifyRecords] for a
// path that holds one: a copied call was made in another session, and
// nothing in this one may hand it to its tool or decide its fate (RFC
// 0001, item, since 0.15).
var ErrCopiedCall = errors.New("agentsession: dispatch or decision names a copied call")

// ErrBadCopiedFrom is returned when an item is appended whose
// copied_from names this session, or that carries copied_from and
// response, or an output for a copied call that does not carry
// copied_from, and by [Session.VerifyRecords] for a path
// that holds either: an item copied from a session is copied from
// another, and a writer marks every output it gives a copied call.
var ErrBadCopiedFrom = errors.New("agentsession: copied_from names this session, or a copied call's output is not marked")

// verifyCopied checks the copied items of a path: none names the
// session self or carries response, no dispatch, decision or result
// names a copied call, and every output of a copied call carries
// copied_from, as Append has them.
func verifyCopied(self string, path []Entry) error {
	copied := map[string]bool{} // function call entry ID -> copied
	byCallID := map[string]bool{}
	for _, e := range path {
		switch v := e.(type) {
		case *ItemEntry:
			if v.CopiedFrom != nil && v.CopiedFrom.Session == self {
				return fmt.Errorf("%w: item %s names %s", ErrBadCopiedFrom, v.ID, self)
			}
			if v.CopiedFrom != nil && v.ResponseID != "" {
				return fmt.Errorf("%w: copied item %s names response %s", ErrBadCopiedFrom, v.ID, v.ResponseID)
			}
			switch it := v.Item.(type) {
			case *openresponses.FunctionCall:
				copied[v.ID] = v.CopiedFrom != nil
				byCallID[it.CallID] = v.CopiedFrom != nil
			case *openresponses.FunctionCallOutput:
				if byCallID[it.CallID] && v.CopiedFrom == nil {
					return fmt.Errorf("%w: output %s of copied call %s", ErrBadCopiedFrom, v.ID, it.CallID)
				}
			}
		case *DecisionEntry:
			if copied[v.Target] {
				return fmt.Errorf("%w: decision %s names %s", ErrCopiedCall, v.ID, v.Target)
			}
		case *DispatchEntry:
			if copied[v.Target] {
				return fmt.Errorf("%w: dispatch %s names %s", ErrCopiedCall, v.ID, v.Target)
			}
		case *ResultEntry:
			if copied[v.Target] {
				return fmt.Errorf("%w: result %s names %s", ErrCopiedCall, v.ID, v.Target)
			}
		}
	}
	return nil
}

// verifyFromLinks checks every item's from_link on a path against the
// callees' links before it: a peer's alone before 0.28, whose wider rule
// holds in a file of any minor, since a store raises a file that is being
// written and its older entries are not told from its later ones.
func verifyFromLinks(path []Entry) error {
	callees := map[string]bool{}
	for _, e := range path {
		switch v := e.(type) {
		case *LinkEntry:
			if v.callee() && v.Cancel == "" {
				callees[v.ID] = true
			}
		case *ItemEntry:
			if v.FromLink != "" && !callees[v.FromLink] {
				return fmt.Errorf("%w: item %s names %s", ErrBadFromLink, v.ID, v.FromLink)
			}
		}
	}
	return nil
}

// verifyCalleeRefs checks every callee trigger on a path, an item's
// source, a queued entry's trigger and a run start's, against the
// function calls before it.
func verifyCalleeRefs(path []Entry) error {
	calls := map[string]bool{} // call_id -> a function call before
	check := func(id string, t *Trigger) error {
		if t != nil && t.Kind == TriggerCallee && !calls[t.Ref] {
			return fmt.Errorf("%w: %s names %q", ErrBadCalleeRef, id, t.Ref)
		}
		return nil
	}
	for _, e := range path {
		var err error
		switch v := e.(type) {
		case *ItemEntry:
			err = check(v.ID, v.Source)
			if c, ok := v.Item.(*openresponses.FunctionCall); ok {
				calls[c.CallID] = true
			}
		case *QueuedEntry:
			err = check(v.ID, v.Trigger)
		case *RunEntry:
			if v.Phase == RunStart {
				err = check(v.ID, v.Trigger)
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// verifyCallees checks the subsession and peer links of a path that
// carry members 0.12 defines, as RFC 0001 has a writer write them.
func verifyCallees(path []Entry) error {
	seen := make(map[string]*LinkEntry)
	for _, e := range path {
		l, ok := e.(*LinkEntry)
		if !ok || !l.callee() {
			continue
		}
		if err := checkCallee(l, func(id string) *LinkEntry { return seen[id] }); err != nil {
			return err
		}
		if l.Cancel == "" {
			seen[l.ID] = l
		}
	}
	return nil
}

// checkCallee applies the rules of a subsession or peer link that
// carries a member 0.12 defines; before returns the callee link an ID
// names earlier on the path, or nil.
func checkCallee(l *LinkEntry, before func(id string) *LinkEntry) error {
	if l.Cancel != "" {
		to := before(l.Target)
		if to == nil || to.CallID != l.CallID || to.SpawnID != l.SpawnID || to.Rel != l.Rel {
			return fmt.Errorf("%w: cancel notice %s names %q, not a %s link of call %q or spawn %q before it", ErrCalleeLink, l.ID, l.Target, l.Rel, l.CallID, l.SpawnID)
		}
		return nil
	}
	if l.Rel == RelPeer && l.URL != "" && l.CallID == "" {
		return fmt.Errorf("%w: peer link %s names no call", ErrCalleeLink, l.ID)
	}
	return nil
}

func verifyTargets(path []Entry) error {
	calls := map[string]string{}
	check := func(e Entry, callID, target string) error {
		got, ok := calls[target]
		if !ok {
			return fmt.Errorf("%w: %s %s names %s, no function call before it on the path", ErrBadTarget, e.EntryType(), e.Base().ID, target)
		}
		if got != callID {
			return fmt.Errorf("%w: %s %s for call %s names the entry of call %s", ErrBadTarget, e.EntryType(), e.Base().ID, callID, got)
		}
		return nil
	}
	for _, e := range path {
		switch v := e.(type) {
		case *ItemEntry:
			if fc, ok := v.Item.(*openresponses.FunctionCall); ok {
				calls[v.ID] = fc.CallID
			}
		case *DecisionEntry:
			if err := check(v, v.CallID, v.Target); err != nil {
				return err
			}
		case *DispatchEntry:
			if err := check(v, v.CallID, v.Target); err != nil {
				return err
			}
		}
	}
	return nil
}

// verifyDrains checks each item entry on the path that drains a queued
// entry before it against that entry (RFC 0001, queued, since 0.21):
// every member the queued entry carries for the input, visible, trust
// and instructions_part, the item carries as written, and its trigger as
// the item's source, which says whose words the input is ([WordsOf]).
// A member the item
// carries and its queued entry does not is not reported, since a queued
// entry written before 0.21 could not carry it. A source that differs
// from the trigger is reported in a file of any minor, since 0.20 asked
// for the same; one the item lacks only when its queued entry carries a
// member 0.21 defines, which dates the drain after it to 0.21: before,
// an item's source was optional, and a file raised to 0.21 holds such
// drains, which nothing else tells from later ones.
func verifyDrains(path []Entry) error {
	queued := map[string]*QueuedEntry{}
	for _, e := range path {
		switch v := e.(type) {
		case *QueuedEntry:
			queued[v.ID] = v
		case *ItemEntry:
			q, ok := queued[v.QueuedFrom]
			if !ok {
				continue
			}
			switch {
			case q.Visible != nil && (v.Visible == nil || *v.Visible != *q.Visible):
				return fmt.Errorf("%w: item %s drains %s and does not carry its visible", ErrDrainMismatch, v.ID, q.ID)
			case q.Trust != nil && !sameTrust(q.Trust, v.Trust):
				return fmt.Errorf("%w: item %s drains %s and does not carry its trust", ErrDrainMismatch, v.ID, q.ID)
			case q.Layers() != nil && !slices.Equal(q.Layers(), v.Layers()):
				return fmt.Errorf("%w: item %s drains %s and does not carry its instructions_part", ErrDrainMismatch, v.ID, q.ID)
			case q.Trigger != nil && v.Source != nil && !q.Trigger.Equal(v.Source),
				q.Trigger != nil && v.Source == nil && (q.Visible != nil || q.Trust != nil || q.Layers() != nil):
				return fmt.Errorf("%w: item %s drains %s and does not carry its trigger as its source", ErrDrainMismatch, v.ID, q.ID)
			}
		}
	}
	return nil
}

// sameTrust reports whether two trust members carry the same labels,
// both absent counting as the same.
func sameTrust(a, b *Trust) bool {
	if a == nil || b == nil {
		return a == b
	}
	return slices.Equal(UnionTrust(a).Reads, UnionTrust(b).Reads)
}

// holdsTrust reports whether a copy's trust holds every label of its
// source's (RFC 0001, item, since 0.21): a source with trust asks the
// copy for trust holding each of its labels, and more are allowed,
// since a label only narrows what a reader may do with the text; a
// source without trust asks for nothing.
func holdsTrust(copy, source *Trust) bool {
	if source == nil {
		return true
	}
	if copy == nil {
		return false
	}
	for _, r := range source.Reads {
		if !slices.Contains(copy.Reads, r) {
			return false
		}
	}
	return true
}

// ErrCopyMismatch is returned by [Session.VerifyCopies] for a copied
// item whose copied_from names an entry of its source that does not
// hold an equal item, or whose trust the copy lacks a label of, or that
// the source does not hold (RFC 0001, item, since 0.15).
var ErrCopyMismatch = errors.New("agentsession: copied item differs from the entry it names")

// VerifyCopies checks every item of the session whose copied_from names
// an entry against that entry, in the session copied_from names, read
// through resolve: the entry holds the same item, member for member, and
// the copy carries trust holding every label of the entry's, when the
// entry carries trust. Since 0.21 the copy may hold more labels than the
// entry, as a host marking a copy more cautiously writes it, and never
// fewer. A session resolve does not find, returned as (nil,
// nil), is not checked; an error from resolve is returned. With a nil
// resolve it checks nothing. Each session is resolved once. It returns
// the first problem found.
//
// resolve MUST apply the read rights of whoever asks for the check, and
// return (nil, nil) for a session that caller may not read. A resolve
// that reads more than the caller makes VerifyCopies an oracle: a copy
// the caller writes, naming an entry it cannot read, would learn from
// the answer whether that entry holds a given item and trust.
func (s *Session) VerifyCopies(resolve func(id string) (*Session, error)) error {
	if resolve == nil {
		return nil
	}
	sources := map[string]*Session{}
	for _, e := range s.Entries() {
		it, ok := e.(*ItemEntry)
		if !ok || it.CopiedFrom == nil || it.CopiedFrom.Entry == "" {
			continue
		}
		src, seen := sources[it.CopiedFrom.Session]
		if !seen {
			var err error
			if src, err = resolve(it.CopiedFrom.Session); err != nil {
				return fmt.Errorf("agentsession: item %s: %w", it.ID, err)
			}
			sources[it.CopiedFrom.Session] = src
		}
		if src == nil {
			continue
		}
		held, ok := src.Entry(it.CopiedFrom.Entry)
		from, isItem := held.(*ItemEntry)
		switch {
		case !ok || !isItem:
			return fmt.Errorf("%w: item %s names %s, which %s holds no item entry under", ErrCopyMismatch, it.ID, it.CopiedFrom.Entry, it.CopiedFrom.Session)
		case !sameItem(from.Item, it.Item):
			return fmt.Errorf("%w: item %s is not the item of %s", ErrCopyMismatch, it.ID, from.ID)
		case !holdsTrust(it.Trust, from.Trust):
			return fmt.Errorf("%w: item %s does not carry every trust label of %s", ErrCopyMismatch, it.ID, from.ID)
		}
	}
	return nil
}
