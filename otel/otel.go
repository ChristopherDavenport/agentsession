// Package otel projects an agent session onto OpenTelemetry spans, as
// RFC 0001 defines the projection: every span carries the session ID
// and the ID of the entry it corresponds to; a tool span links to the
// inference span whose output contained the call; each inference span
// links to the previous turn's; and the first span after a branch
// links to the branched-from entry when that entry's span is known.
//
// [Export] replays a stored session's path into a tracer, with the
// entries' own timestamps, so a session recorded anywhere can be
// looked at in a trace viewer. [Wrap] decorates a store so a live
// harness emits the same spans as it appends, without the harness
// knowing about tracing. Both run one engine, so the trace of a live
// run and the trace of its replayed file are the same shape.
//
// Span names follow the OpenTelemetry generative AI conventions where
// they exist, "chat <model>" for an inference and "execute_tool
// <name>" for a call, and the gen_ai.* attributes are used for what
// they cover. Everything the format adds beyond that is under
// agentsession.*.
//
// An env entry is an event on the session span carrying cwd and each
// string member of its workspace as workspace.<member>, and
// [AttrSubstitution] when it comes after a response on the path and its
// workspace is not the one in force before it, the absent workspace
// before the first env entry included.
package otel

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/ChristopherDavenport/agentsession"
	"github.com/ChristopherDavenport/openresponses"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Span names.
const (
	SpanSession    = "agentsession.session"
	SpanRun        = "agentsession.run"
	SpanCompaction = "agentsession.compaction"
	SpanBranch     = "agentsession.branch"
	// OpInference and OpTool are the gen_ai.operation.name values and
	// the prefixes of the inference and tool span names.
	OpInference = "chat"
	OpTool      = "execute_tool"
)

// Attribute keys. The session ID key is the one the RFC names; the
// gen_ai keys are the OpenTelemetry generative AI conventions.
const (
	AttrSessionID      = "session.id"
	AttrEntryID        = "agentsession.entry.id"
	AttrFormat         = "agentsession.format"
	AttrHarnessName    = "agentsession.harness.name"
	AttrHarnessVersion = "agentsession.harness.version"
	AttrSessionName    = "agentsession.name"
	AttrResumed        = "agentsession.resumed"
	AttrRunID          = "agentsession.run.id"
	AttrRunSource      = "agentsession.run.source"
	AttrRunTrigger     = "agentsession.run.trigger"
	AttrTriggerKind    = "agentsession.run.trigger.kind"
	AttrTriggerRef     = "agentsession.run.trigger.ref"
	AttrTriggerSource  = "agentsession.run.trigger.source"
	AttrRunReason      = "agentsession.run.reason"
	AttrRunCause       = "agentsession.run.cause"
	AttrRunPending     = "agentsession.run.pending"
	AttrCallState      = "agentsession.call.state"
	AttrArgsRewritten  = "agentsession.call.args_rewritten"
	// AttrDispatch is, on a tool span a dispatch opened, which hand-off
	// of the call to its tool the span covers, counting from 1: a call
	// run again after a restart has a span for each.
	AttrDispatch       = "agentsession.call.dispatch"
	AttrRequestHash    = "agentsession.request_hash"
	AttrBranchFrom     = "agentsession.branch.from"
	AttrFirstKept      = "agentsession.compaction.first_kept"
	AttrTokensBefore   = "agentsession.compaction.tokens_before"
	AttrSubsession     = "agentsession.subsession"
	AttrDecisionBy     = "agentsession.decision.by"
	AttrDecisionReason = "agentsession.decision.reason"
	AttrVerdict        = "agentsession.decision.verdict"
	// AttrWithdrawn marks a decision event for a reject that withdrew the
	// hand-off it follows (RFC 0001 0.14): the tool never ran.
	AttrWithdrawn = "agentsession.decision.withdrawn"
	// AttrResultFailed marks a result event whose result is failed (RFC
	// 0001 0.15).
	AttrResultFailed  = "agentsession.result.failed"
	AttrOutcomeKind   = "agentsession.outcome.kind"
	AttrOutcomeTarget = "agentsession.outcome.target"
	AttrOutcomeScore  = "agentsession.outcome.score"
	AttrOutcomePass   = "agentsession.outcome.pass"
	AttrLinkRel       = "agentsession.link.rel"
	AttrLinkSession   = "agentsession.link.session"
	// AttrLinkURL, AttrLinkTask and AttrLinkContext name a callee in
	// another system, reached over a protocol such as A2A, on a
	// subsession or peer link; AttrLinkTarget is the link a cancel
	// notice is about.
	AttrLinkURL     = "agentsession.link.url"
	AttrLinkTask    = "agentsession.link.task"
	AttrLinkContext = "agentsession.link.context"
	AttrLinkTarget  = "agentsession.link.target"
	// AttrPeer is set on a call's tool span to the URL of the peer the
	// call reached, a callee whose work outlives the call, or its
	// session when the link names no URL.
	AttrPeer = "agentsession.peer"
	// AttrSubstitution marks an env event, after a response on the
	// path, whose workspace is not the one in force before it, which
	// RFC 0001 calls a substitution. Before the first env entry the
	// workspace is absent, so a first env entry after a response that
	// names one is a substitution, as a session recorded without an env
	// entry and resumed in a container is; an env entry before any
	// response is not one, whatever it names, since nothing was
	// recorded yet to hold fixed.
	AttrSubstitution = "agentsession.substitution"

	AttrOperation     = "gen_ai.operation.name"
	AttrRequestModel  = "gen_ai.request.model"
	AttrResponseModel = "gen_ai.response.model"
	AttrResponseID    = "gen_ai.response.id"
	AttrInputTokens   = "gen_ai.usage.input_tokens"
	AttrOutputTokens  = "gen_ai.usage.output_tokens"
	AttrToolName      = "gen_ai.tool.name"
	AttrToolCallID    = "gen_ai.tool.call.id"
)

// Event names.
const (
	EventDecision = "decision"
	EventEnv      = "env"
	EventOutcome  = "outcome"
	EventLink     = "link"
	// EventCancel is a cancel notice: the caller told a callee it no
	// longer wanted the work, which says nothing of whether it stopped.
	EventCancel = "cancel"
	// EventResult is a call's result (RFC 0001 0.15): its tool returned,
	// before the output joined the path. The hand-off's span ends here.
	EventResult = "result"
)

// Export replays the path to leaf into tracer as spans, with the
// entries' own timestamps, under any span in ctx. Pending calls are
// closed at the path's last timestamp with their state as the format
// reads it. It returns the span contexts created, by entry ID, so a
// second export of another leaf can link the first span after a
// branch to the branched-from entry: pass them back through
// [WithKnownSpans].
func Export(ctx context.Context, tracer trace.Tracer, s *agentsession.Session, leaf string, opts ...ExportOption) (map[string]trace.SpanContext, error) {
	path := s.Path(leaf)
	if path == nil {
		return nil, fmt.Errorf("otel: %w: %s", agentsession.ErrNoEntry, leaf)
	}
	var cfg exportConfig
	for _, o := range opts {
		o(&cfg)
	}
	h := s.Header()
	t := newTracker(ctx, tracer, h, s.Name(), h.CreatedAt, false, s)
	for id, sc := range cfg.known {
		t.spans[id] = sc
	}
	for _, e := range path {
		t.entry(e)
	}
	end := h.CreatedAt
	if n := len(path); n > 0 {
		end = path[n-1].Base().Timestamp
	}
	t.finish(end)
	return t.spans, nil
}

// ExportOption configures Export.
type ExportOption func(*exportConfig)

type exportConfig struct {
	known map[string]trace.SpanContext
}

// WithKnownSpans supplies span contexts from an earlier Export of the
// same session, so a branch on this path can link to the entry it
// left when that entry's span was created then.
func WithKnownSpans(spans map[string]trace.SpanContext) ExportOption {
	return func(c *exportConfig) { c.known = spans }
}

// Store decorates an [agentsession.Store] so every append emits the
// spans the format projects, as [Export] would emit them for the file
// afterwards. Create starts a session span; Open starts one marked
// resumed and primes it with the calls already on the path so a
// resume's outputs close spans for them; Append feeds the entry;
// Delete and [Store.Close] end the session's spans.
type Store struct {
	agentsession.Store
	tracer trace.Tracer

	mu   sync.Mutex
	live map[string]*tracker
}

// Wrap returns a Store over inner that emits spans through tracer.
func Wrap(inner agentsession.Store, tracer trace.Tracer) *Store {
	return &Store{Store: inner, tracer: tracer, live: map[string]*tracker{}}
}

// Create implements agentsession.Store and starts the session span.
func (s *Store) Create(ctx context.Context, h agentsession.Header) (*agentsession.Session, error) {
	sess, err := s.Store.Create(ctx, h)
	if err != nil {
		return nil, err
	}
	hdr := sess.Header()
	s.mu.Lock()
	s.live[hdr.ID] = newTracker(ctx, s.tracer, hdr, sess.Name(), hdr.CreatedAt, false, sess)
	s.mu.Unlock()
	return sess, nil
}

// Open implements agentsession.Store. A session this store has not
// seen gets a session span marked resumed, primed with the calls on
// the current path so later outputs close their spans.
func (s *Store) Open(ctx context.Context, id string) (*agentsession.Session, error) {
	sess, err := s.Store.Open(ctx, id)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	if t, ok := s.live[id]; ok {
		// The store may have rebuilt the session since the tracker was
		// made; ask the one it holds now.
		t.sess = sess
	} else {
		t := newTracker(ctx, s.tracer, sess.Header(), sess.Name(), time.Now(), true, sess)
		t.prime(sess.Path(sess.Leaf()))
		s.live[id] = t
	}
	s.mu.Unlock()
	return sess, nil
}

// Append implements agentsession.Store and feeds the entry to the
// session's spans once the inner store has accepted it.
func (s *Store) Append(ctx context.Context, sessionID string, e agentsession.Entry) (string, error) {
	id, err := s.Store.Append(ctx, sessionID, e)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	t, ok := s.live[sessionID]
	s.mu.Unlock()
	if !ok {
		// Appended without Create or Open through this store: start
		// tracing from here.
		if _, err := s.Open(ctx, sessionID); err != nil {
			return id, nil
		}
		s.mu.Lock()
		t = s.live[sessionID]
		s.mu.Unlock()
	}
	t.entry(e)
	return id, nil
}

// Delete implements agentsession.Store, ending the session's spans
// first.
func (s *Store) Delete(ctx context.Context, id string) error {
	s.Close(id)
	return s.Store.Delete(ctx, id)
}

// Close ends the spans of a session this store is tracing, closing
// pending calls with their state, and forgets it. A session that is
// not being traced is ignored. Call it when the harness is done with
// the session; nothing else ends the session span.
func (s *Store) Close(id string) {
	s.mu.Lock()
	t, ok := s.live[id]
	delete(s.live, id)
	s.mu.Unlock()
	if ok {
		t.finish(time.Now())
	}
}

// CloseAll ends the spans of every session this store is tracing.
func (s *Store) CloseAll() {
	s.mu.Lock()
	all := s.live
	s.live = map[string]*tracker{}
	s.mu.Unlock()
	now := time.Now()
	for _, t := range all {
		t.finish(now)
	}
}

// tracker is the engine: it consumes entries in path order and keeps
// the open spans. Export and Store both drive it.
type tracker struct {
	tracer trace.Tracer
	header agentsession.Header
	// sess is the session the entries come from, which says whether a
	// call is on a fork's prefix, which the header's records promise
	// does not cover, and whether another branch holds its dispatch;
	// nil when there is none to ask.
	sess *agentsession.Session

	sessionCtx context.Context
	session    trace.Span
	runCtx     context.Context
	run        trace.Span
	runID      string
	runStart   time.Time

	model         string
	lastInference trace.SpanContext
	inference     map[string]trace.SpanContext // by response ID
	firstItemTS   map[string]time.Time         // first output item per response ID
	spans         map[string]trace.SpanContext // by entry ID
	// calls is the latest call with each call ID and byEntry the call
	// each function call entry holds: a decision or dispatch names its
	// call by target, an output or link by call ID, and in a file that
	// repeats a call ID that names the latest call with it.
	calls      map[string]*callState
	byEntry    map[string]*callState
	order      []*callState // in the order seen
	branchLink *trace.Link
	// workspace is the workspace in force, nil until an env entry puts
	// one in force, and responded reports a response on the path, after
	// which a change of workspace is a substitution.
	workspace *agentsession.Workspace
	responded bool
}

type callState struct {
	name, callID, entryID, responseID string
	seen                              time.Time
	span                              trace.Span
	events                            []pendingEvent
	rewritten, held, rejected         bool
	answered                          bool
	dispatched                        bool
	// inPrefix is set for a call made in a fork's prefix.
	inPrefix bool
	output   bool
	// dispatches counts the hand-offs to the tool, and lastDispatch is
	// the entry ID of the latest.
	dispatches   int
	lastDispatch string
	// lastIsDispatch reports that the call's latest decision, dispatch
	// or output is a dispatch, which a withdrawal may follow; heldBefore
	// and lastBefore are held and lastDispatch as they were before that
	// dispatch, which a withdrawal restores, as Calls reads it.
	lastIsDispatch bool
	heldBefore     bool
	lastBefore     string
	// onPath holds the IDs of the call's dispatches on the path, a
	// withdrawn one included: one the session holds elsewhere may have
	// run.
	onPath map[string]bool
	// closed reports that a run end closed the call's last span with
	// the call still pending, in the state closedState, so finish opens
	// another only when a later decision changed what the path reads.
	closed      bool
	closedState agentsession.CallState
	// gone reports that the call's last span has ended for good.
	gone bool
	// callee holds the span attributes a subsession or peer link
	// names, for the span the call's next hand-off opens.
	callee []attribute.KeyValue
	// returned reports that a result follows the call's last dispatch
	// (RFC 0001 0.15): the tool returned at returnedAt, which is where
	// the hand-off's span ends, the output's append being no tool time.
	returned   bool
	returnedAt time.Time
}

// endAt is when the call's current span ends for an event at ts: at its
// result, when the tool returned, and at ts otherwise.
func (c *callState) endAt(ts time.Time) time.Time {
	if c.returned && !c.returnedAt.IsZero() {
		return c.returnedAt
	}
	return ts
}

// CallStateWithdrawn is the call state a tool span carries when a
// withdrawal ended it: the hand-off it covers was never made, and the
// call is what it was before it.
const CallStateWithdrawn = "withdrawn"

// Links a tool span carries to an earlier span of the same call: the
// hand-off it repeats, or the hand-off whose outcome it records.
const (
	linkDispatchedAgain = "dispatched_again"
	linkFollowsHandOff  = "follows_hand_off"
)

// pendingState is the state the path reads for a call with no output.
func (t *tracker) pendingState(c *callState) agentsession.CallState {
	switch {
	case c.answered:
		return agentsession.CallAnswered
	case c.rejected:
		return agentsession.CallRejected
	case c.returned:
		return agentsession.CallReturned
	case c.held:
		return agentsession.CallHeld
	case c.dispatched:
		return agentsession.CallInFlight
	case t.header.HasRecord(agentsession.TypeDispatch) && !c.inPrefix && !t.dispatchedElsewhere(c):
		return agentsession.CallNeverStarted
	}
	return agentsession.CallUnknown
}

// dispatchedElsewhere reports whether the session holds a dispatch for
// the call off the path, which may have run, withdrawn or not.
func (t *tracker) dispatchedElsewhere(c *callState) bool {
	if t.sess == nil {
		return false
	}
	for _, d := range t.sess.Dispatches(c.entryID) {
		if !c.onPath[d.ID] {
			return true
		}
	}
	return false
}

// noteDispatch records one hand-off of the call, remembering what a
// withdrawal of it would restore.
func (c *callState) noteDispatch(d *agentsession.DispatchEntry) {
	c.heldBefore, c.lastBefore = c.held, c.lastDispatch
	c.dispatched, c.held, c.returned = true, false, false
	c.dispatches++
	c.lastDispatch = d.ID
	c.lastIsDispatch = true
	if c.onPath == nil {
		c.onPath = map[string]bool{}
	}
	c.onPath[d.ID] = true
}

// lastHandOff is the span of the call's last dispatch, or none.
func (t *tracker) lastHandOff(c *callState) trace.SpanContext {
	if c.lastDispatch == "" {
		return trace.SpanContext{}
	}
	return t.spans[c.lastDispatch]
}

type pendingEvent struct {
	name  string
	at    time.Time
	attrs []attribute.KeyValue
}

func newTracker(ctx context.Context, tracer trace.Tracer, h agentsession.Header, name string, at time.Time, resumed bool, sess *agentsession.Session) *tracker {
	t := &tracker{
		tracer:      tracer,
		header:      h,
		sess:        sess,
		inference:   map[string]trace.SpanContext{},
		firstItemTS: map[string]time.Time{},
		spans:       map[string]trace.SpanContext{},
		calls:       map[string]*callState{},
		byEntry:     map[string]*callState{},
	}
	attrs := []attribute.KeyValue{
		attribute.String(AttrSessionID, h.ID),
		attribute.String(AttrFormat, h.Format),
	}
	if h.Harness != nil {
		attrs = append(attrs, attribute.String(AttrHarnessName, h.Harness.Name))
		if h.Harness.Version != "" {
			attrs = append(attrs, attribute.String(AttrHarnessVersion, h.Harness.Version))
		}
	}
	if name != "" {
		attrs = append(attrs, attribute.String(AttrSessionName, name))
	}
	if resumed {
		attrs = append(attrs, attribute.Bool(AttrResumed, true))
	}
	t.sessionCtx, t.session = tracer.Start(ctx, SpanSession, trace.WithTimestamp(at), trace.WithAttributes(attrs...))
	t.runCtx = t.sessionCtx
	return t
}

// prime registers the calls and settings on an existing path without
// emitting spans, so a resumed session's outputs close spans for the
// calls the previous process left pending.
func (t *tracker) prime(path []agentsession.Entry) {
	for _, e := range path {
		switch v := e.(type) {
		case *agentsession.ConfigEntry:
			if v.Model != "" {
				t.model = v.Model
			}
		case *agentsession.EnvEntry:
			t.workspace = v.Workspace
		case *agentsession.ResponseEntry:
			t.responded = true
		case *agentsession.CompactionEntry:
			if v.Config.Model != "" {
				t.model = v.Config.Model
			}
		case *agentsession.ItemEntry:
			switch it := v.Item.(type) {
			case *openresponses.FunctionCall:
				t.register(v, it)
			case *openresponses.FunctionCallOutput:
				if c, ok := t.calls[it.CallID]; ok {
					c.output = true
					c.lastIsDispatch = false
				}
			}
		case *agentsession.DecisionEntry:
			if c := t.callFor(v.CallID, v.Target); c != nil {
				t.noteDecision(c, v)
			}
		case *agentsession.DispatchEntry:
			if c := t.callFor(v.CallID, v.Target); c != nil {
				c.noteDispatch(v)
			}
		case *agentsession.ResultEntry:
			if c := t.callFor(v.CallID, v.Target); c != nil {
				c.noteResult(v)
			}
		}
	}
}

// noteResult records that the call's tool returned, with what the
// result says.
func (c *callState) noteResult(r *agentsession.ResultEntry) {
	if c.dispatches == 0 {
		return // a result with no hand-off, which the format forbids
	}
	c.returned, c.returnedAt = true, r.Timestamp
	c.lastIsDispatch = false
}

func (t *tracker) register(e *agentsession.ItemEntry, fc *openresponses.FunctionCall) {
	if _, ok := t.byEntry[e.ID]; ok {
		return
	}
	if e.CopiedFrom != nil {
		// A copied call was made in another session, which traces it:
		// it has no tool span here (RFC 0001 0.15), and its output,
		// finding no call, opens none.
		return
	}
	c := &callState{name: fc.Name, callID: fc.CallID, entryID: e.ID, responseID: e.ResponseID, seen: e.Timestamp}
	c.inPrefix = t.sess != nil && t.sess.Prefix(e.ID)
	t.calls[fc.CallID] = c
	t.byEntry[e.ID] = c
	t.order = append(t.order, c)
}

// callFor returns the call a decision or dispatch names: the one whose
// function call entry is target, else the latest with the call ID. It
// is nil for a call that has its output, whose span has ended: nothing
// after the output changes what the path reads for it.
func (t *tracker) callFor(callID, target string) *callState {
	c, ok := t.byEntry[target]
	if !ok {
		c = t.calls[callID]
	}
	if c == nil || c.output || c.gone {
		return nil
	}
	return c
}

// forget drops a call whose span has ended for good.
func (t *tracker) forget(c *callState) {
	c.gone = true
	if t.calls[c.callID] == c {
		delete(t.calls, c.callID)
	}
}

func (t *tracker) noteDecision(c *callState, d *agentsession.DecisionEntry) (withdrawn bool) {
	if d.Verdict == agentsession.VerdictReject && d.Withdrawn && c.lastIsDispatch {
		// A withdrawal: the dispatch it follows was no hand-off, and it
		// is no decision, so the call is what it was before it.
		c.dispatches--
		c.dispatched = c.dispatches > 0
		c.held, c.lastDispatch = c.heldBefore, c.lastBefore
		c.lastIsDispatch = false
		return true
	}
	c.lastIsDispatch = false
	// A call is held while its latest decision is a hold, so any later
	// decision answers the hold.
	c.held = d.Verdict == agentsession.VerdictHold
	switch d.Verdict {
	case agentsession.VerdictReject:
		c.rejected = true
	case agentsession.VerdictAnswer:
		c.answered = true
	}
	// An answer's args are the answer's and no tool ran with them, as
	// Call.Args reads them; the tool span says rewritten only of a
	// decision that rewrote what the tool ran with.
	if len(d.Args) > 0 && d.Verdict != agentsession.VerdictAnswer {
		c.rewritten = true
	}
	return false
}

// entry feeds one entry, in path order, to the open spans.
func (t *tracker) entry(e agentsession.Entry) {
	ts := e.Base().Timestamp
	switch v := e.(type) {
	case *agentsession.ConfigEntry:
		if v.Model != "" {
			t.model = v.Model
		}
	case *agentsession.ItemEntry:
		switch it := v.Item.(type) {
		case *openresponses.FunctionCall:
			t.register(v, it)
			if v.ResponseID != "" {
				if _, ok := t.firstItemTS[v.ResponseID]; !ok {
					t.firstItemTS[v.ResponseID] = ts
				}
			}
		case *openresponses.FunctionCallOutput:
			t.output(it.CallID, v, ts)
		default:
			if v.ResponseID != "" {
				if _, ok := t.firstItemTS[v.ResponseID]; !ok {
					t.firstItemTS[v.ResponseID] = ts
				}
			}
		}
	case *agentsession.ResponseEntry:
		t.responded = true
		t.response(v, ts)
	case *agentsession.RunEntry:
		if v.IsStart() {
			t.startRun(v, ts)
		} else {
			t.endRun(v, ts)
		}
	case *agentsession.DecisionEntry:
		t.decision(v, ts)
	case *agentsession.DispatchEntry:
		t.dispatch(v, ts)
	case *agentsession.ResultEntry:
		if c := t.callFor(v.CallID, v.Target); c != nil {
			c.noteResult(v)
			if c.span != nil && c.returned {
				attrs := []attribute.KeyValue{attribute.String(AttrEntryID, v.ID)}
				if v.Failed {
					attrs = append(attrs, attribute.Bool(AttrResultFailed, true))
				}
				c.span.AddEvent(EventResult, trace.WithTimestamp(ts), trace.WithAttributes(attrs...))
			}
		}
	case *agentsession.CompactionEntry:
		if v.Config.Model != "" {
			t.model = v.Config.Model
		}
		attrs := []attribute.KeyValue{attribute.String(AttrFirstKept, v.FirstKept)}
		if v.TokensBefore > 0 {
			attrs = append(attrs, attribute.Int(AttrTokensBefore, v.TokensBefore))
		}
		attrs = append(attrs, usageAttrs(v.Usage)...)
		t.instant(SpanCompaction, e, ts, attrs)
	case *agentsession.BranchSummaryEntry:
		attrs := []attribute.KeyValue{attribute.String(AttrBranchFrom, v.From)}
		if sc, ok := t.spans[v.From]; ok {
			t.branchLink = &trace.Link{SpanContext: sc, Attributes: []attribute.KeyValue{attribute.String(AttrBranchFrom, v.From)}}
		}
		t.instant(SpanBranch, e, ts, attrs)
	case *agentsession.EnvEntry:
		attrs := []attribute.KeyValue{attribute.String(AttrEntryID, v.ID)}
		if v.CWD != "" {
			attrs = append(attrs, attribute.String("cwd", v.CWD))
		}
		attrs = append(attrs, workspaceAttrs(v.Workspace)...)
		if t.responded && !agentsession.SameWorkspace(t.workspace, v.Workspace) {
			attrs = append(attrs, attribute.Bool(AttrSubstitution, true))
		}
		t.workspace = v.Workspace
		t.session.AddEvent(EventEnv, trace.WithTimestamp(ts), trace.WithAttributes(attrs...))
	case *agentsession.OutcomeEntry:
		attrs := []attribute.KeyValue{attribute.String(AttrEntryID, v.ID), attribute.String(AttrOutcomeKind, v.Kind)}
		if v.Target != "" {
			attrs = append(attrs, attribute.String(AttrOutcomeTarget, v.Target))
		}
		if v.Score != nil {
			attrs = append(attrs, attribute.Float64(AttrOutcomeScore, *v.Score))
		}
		if v.Pass != nil {
			attrs = append(attrs, attribute.Bool(AttrOutcomePass, *v.Pass))
		}
		t.session.AddEvent(EventOutcome, trace.WithTimestamp(ts), trace.WithAttributes(attrs...))
	case *agentsession.LinkEntry:
		t.link(v, ts)
	case *agentsession.InfoEntry:
		if v.Name != "" {
			t.session.SetAttributes(attribute.String(AttrSessionName, v.Name))
		}
	}
}

func (t *tracker) startRun(r *agentsession.RunEntry, ts time.Time) {
	if t.run != nil {
		// A start closes the run before it, as a branch does.
		t.run.SetAttributes(attribute.String(AttrRunReason, "cut_off"))
		t.run.End(trace.WithTimestamp(ts))
	}
	attrs := []attribute.KeyValue{
		attribute.String(AttrSessionID, t.header.ID),
		attribute.String(AttrEntryID, r.ID),
		attribute.String(AttrRunID, r.RunID),
		attribute.String(AttrRunSource, r.Source),
	}
	if r.Ref != "" {
		attrs = append(attrs, attribute.String(AttrRunTrigger, r.Ref))
	}
	if tr := r.Trigger; tr != nil {
		for _, kv := range [][2]string{{AttrTriggerKind, tr.Kind}, {AttrTriggerRef, tr.Ref}, {AttrTriggerSource, tr.Source}} {
			if kv[1] != "" {
				attrs = append(attrs, attribute.String(kv[0], kv[1]))
			}
		}
	}
	opts := []trace.SpanStartOption{trace.WithTimestamp(ts), trace.WithAttributes(attrs...)}
	opts = t.withBranchLink(opts)
	t.runCtx, t.run = t.tracer.Start(t.sessionCtx, SpanRun, opts...)
	t.runID, t.runStart = r.RunID, ts
	t.spans[r.ID] = t.run.SpanContext()
}

func (t *tracker) endRun(r *agentsession.RunEntry, ts time.Time) {
	if t.run == nil || r.RunID != t.runID {
		return
	}
	attrs := []attribute.KeyValue{attribute.String(AttrRunReason, r.Reason)}
	if r.Ref != "" {
		attrs = append(attrs, attribute.String(AttrRunCause, r.Ref))
	}
	if len(r.Pending) > 0 {
		attrs = append(attrs, attribute.StringSlice(AttrRunPending, r.Pending))
	}
	t.run.SetAttributes(attrs...)
	if r.Reason == agentsession.ReasonError {
		t.run.SetStatus(codes.Error, r.Ref)
	}
	t.spans[r.ID] = t.run.SpanContext()
	// A hand-off the run left without an output ends with the run, in
	// the state the path reads for it; a later hand-off or output of the
	// call opens a span of its own.
	for _, c := range t.order {
		if c.gone || c.span == nil || c.output {
			continue
		}
		state := t.pendingState(c)
		c.span.SetAttributes(attribute.String(AttrCallState, state.String()))
		if state == agentsession.CallInFlight {
			c.span.SetStatus(codes.Error, "no output before the run ended")
		}
		c.span.End(trace.WithTimestamp(c.endAt(ts)))
		c.span, c.closed, c.closedState = nil, true, state
	}
	t.run.End(trace.WithTimestamp(ts))
	t.run, t.runCtx = nil, t.sessionCtx
}

func (t *tracker) response(r *agentsession.ResponseEntry, ts time.Time) {
	start := ts
	if first, ok := t.firstItemTS[r.ResponseID]; ok && first.Before(start) {
		start = first
	}
	if r.LatencyMS > 0 {
		if s := ts.Add(-time.Duration(r.LatencyMS) * time.Millisecond); s.Before(start) {
			start = s
		}
	}
	model := r.Model
	if model == "" {
		model = t.model
	}
	attrs := []attribute.KeyValue{
		attribute.String(AttrSessionID, t.header.ID),
		attribute.String(AttrEntryID, r.ID),
		attribute.String(AttrOperation, OpInference),
		attribute.String(AttrRequestModel, t.model),
		attribute.String(AttrResponseID, r.ResponseID),
	}
	if r.Model != "" {
		attrs = append(attrs, attribute.String(AttrResponseModel, r.Model))
	}
	if r.RequestHash != "" {
		attrs = append(attrs, attribute.String(AttrRequestHash, r.RequestHash))
	}
	attrs = append(attrs, usageAttrs(r.Usage)...)
	opts := []trace.SpanStartOption{trace.WithTimestamp(start), trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(attrs...)}
	if t.lastInference.IsValid() {
		opts = append(opts, trace.WithLinks(trace.Link{SpanContext: t.lastInference, Attributes: []attribute.KeyValue{attribute.String("agentsession.link", "previous_turn")}}))
	}
	opts = t.withBranchLink(opts)
	_, span := t.tracer.Start(t.runCtx, OpInference+" "+model, opts...)
	if r.Error != nil {
		span.SetStatus(codes.Error, r.Error.Message)
	}
	if r.Incomplete != nil {
		span.SetAttributes(attribute.String("gen_ai.response.finish_reasons", string(r.Incomplete.Reason)))
	}
	span.End(trace.WithTimestamp(ts))
	sc := span.SpanContext()
	t.lastInference = sc
	t.inference[r.ResponseID] = sc
	t.spans[r.ID] = sc
	// The decisions on the response's calls are made after it, so
	// nothing is pending here; the tool spans link to it when they start.
}

func (t *tracker) decision(d *agentsession.DecisionEntry, ts time.Time) {
	c := t.callFor(d.CallID, d.Target)
	if c == nil {
		return
	}
	withdrawn := t.noteDecision(c, d)
	attrs := []attribute.KeyValue{attribute.String(AttrEntryID, d.ID), attribute.String(AttrVerdict, d.Verdict)}
	if withdrawn {
		// The hand-off's span ends at its withdrawal, without an error:
		// the tool never ran. A later hand-off opens a span of its own.
		attrs = append(attrs, attribute.Bool(AttrWithdrawn, true))
		if c.span != nil {
			c.span.AddEvent(EventDecision, trace.WithTimestamp(ts), trace.WithAttributes(attrs...))
			c.span.SetAttributes(attribute.String(AttrCallState, CallStateWithdrawn))
			c.span.End(trace.WithTimestamp(ts))
			c.span = nil
		}
		t.spans[d.ID] = trace.SpanContext{}
		return
	}
	if d.By != "" {
		attrs = append(attrs, attribute.String(AttrDecisionBy, d.By))
	}
	if d.Reason != "" {
		attrs = append(attrs, attribute.String(AttrDecisionReason, d.Reason))
	}
	if len(d.Args) > 0 {
		attrs = append(attrs, attribute.Bool(AttrArgsRewritten, true))
	}
	if c.span != nil {
		c.span.AddEvent(EventDecision, trace.WithTimestamp(ts), trace.WithAttributes(attrs...))
		return
	}
	c.events = append(c.events, pendingEvent{name: EventDecision, at: ts, attrs: attrs})
	t.spans[d.ID] = trace.SpanContext{}
}

// link records a link entry on the session span. A subsession or peer
// link, and a cancel notice, also annotate the tool span of the call
// they name: the span open now, or the one the call's next hand-off
// opens. One that comes after a run end closed the call's span is the
// session's alone, so it opens no second span for the call.
func (t *tracker) link(v *agentsession.LinkEntry, ts time.Time) {
	name := EventLink
	attrs := []attribute.KeyValue{attribute.String(AttrEntryID, v.ID), attribute.String(AttrLinkRel, v.Rel)}
	if v.Session != "" {
		attrs = append(attrs, attribute.String(AttrLinkSession, v.Session))
	}
	for _, a := range [][2]string{{AttrLinkURL, v.URL}, {AttrLinkTask, v.Task}, {AttrLinkContext, v.Context}} {
		if a[1] != "" {
			attrs = append(attrs, attribute.String(a[0], a[1]))
		}
	}
	if v.Cancel != "" {
		name = EventCancel
		attrs = append(attrs, attribute.String(AttrLinkTarget, v.Target))
	}
	t.session.AddEvent(name, trace.WithTimestamp(ts), trace.WithAttributes(attrs...))
	if v.Rel != agentsession.RelSubsession && v.Rel != agentsession.RelPeer {
		return
	}
	c, ok := t.calls[v.CallID]
	if !ok {
		return
	}
	var callee []attribute.KeyValue
	if v.Cancel == "" && v.Rel == agentsession.RelSubsession && v.Session != "" {
		callee = append(callee, attribute.String(AttrSubsession, v.Session))
	}
	if v.Cancel == "" && v.Rel == agentsession.RelPeer {
		// A peer is named by the url it was reached at, or by its own
		// session when it was linked by that alone.
		if peer := cmp.Or(v.URL, v.Session); peer != "" {
			callee = append(callee, attribute.String(AttrPeer, peer))
		}
	}
	switch {
	case c.span != nil:
		c.span.AddEvent(name, trace.WithTimestamp(ts), trace.WithAttributes(attrs...))
		c.span.SetAttributes(callee...)
	case !c.closed:
		c.events = append(c.events, pendingEvent{name: name, at: ts, attrs: attrs})
		c.callee = append(c.callee, callee...)
	}
}

// dispatch opens a tool span for one hand-off of a call to its tool. A
// call handed over again, run again after a restart, gets a span for
// each hand-off, linked to the one before it when this tracker made
// that span: the first hand-off's span ends at its run's end, and one
// still open here, a hand-off repeated within one run, ends in
// flight. A tracker primed from a path an earlier process wrote,
// which Store does on Open, never saw that process's spans, so its
// first hand-off links to none; Export with WithKnownSpans can.
func (t *tracker) dispatch(d *agentsession.DispatchEntry, ts time.Time) {
	c := t.callFor(d.CallID, d.Target)
	if c == nil {
		return
	}
	var prev trace.SpanContext
	if c.lastDispatch != "" {
		prev = t.spans[c.lastDispatch]
	}
	c.noteDispatch(d)
	if c.span != nil && c.dispatches > 1 {
		prev = c.span.SpanContext()
		c.span.SetAttributes(attribute.String(AttrCallState, agentsession.CallInFlight.String()))
		c.span.SetStatus(codes.Error, "handed to its tool again before an output")
		c.span.End(trace.WithTimestamp(ts))
		c.span = nil
	}
	t.startCall(c, ts, d.ID, prev, linkDispatchedAgain)
	c.span.SetAttributes(attribute.Int(AttrDispatch, c.dispatches))
}

// startCall opens the tool span for a call, linked to the inference
// span whose output contained it and to prev, an earlier span of the
// call, as link says, and flushes the decisions made before it started
// as events. It starts no earlier than the run it is a child of.
func (t *tracker) startCall(c *callState, at time.Time, entryID string, prev trace.SpanContext, link string) {
	if c.span != nil {
		return
	}
	if t.run != nil && at.Before(t.runStart) {
		at = t.runStart
	}
	attrs := []attribute.KeyValue{
		attribute.String(AttrSessionID, t.header.ID),
		attribute.String(AttrEntryID, entryID),
		attribute.String(AttrOperation, OpTool),
		attribute.String(AttrToolName, c.name),
		attribute.String(AttrToolCallID, c.callID),
	}
	if c.rewritten {
		attrs = append(attrs, attribute.Bool(AttrArgsRewritten, true))
	}
	attrs = append(attrs, c.callee...)
	c.callee = nil
	opts := []trace.SpanStartOption{trace.WithTimestamp(at), trace.WithSpanKind(trace.SpanKindInternal), trace.WithAttributes(attrs...)}
	if sc, ok := t.inference[c.responseID]; ok {
		opts = append(opts, trace.WithLinks(trace.Link{SpanContext: sc, Attributes: []attribute.KeyValue{attribute.String("agentsession.link", "produced_by")}}))
	}
	if prev.IsValid() {
		opts = append(opts, trace.WithLinks(trace.Link{SpanContext: prev, Attributes: []attribute.KeyValue{attribute.String("agentsession.link", link)}}))
	}
	opts = t.withBranchLink(opts)
	_, c.span = t.tracer.Start(t.runCtx, OpTool+" "+c.name, opts...)
	c.closed = false
	for _, ev := range c.events {
		c.span.AddEvent(ev.name, trace.WithTimestamp(ev.at), trace.WithAttributes(ev.attrs...))
	}
	c.events = nil
	t.spans[entryID] = c.span.SpanContext()
}

func (t *tracker) output(callID string, e *agentsession.ItemEntry, ts time.Time) {
	c, ok := t.calls[callID]
	if !ok {
		return
	}
	c.output = true
	state := agentsession.CallCompleted.String()
	if c.span == nil {
		// No dispatch: a rejected call, or a file that does not record
		// dispatches. The span covers the call from the moment the
		// path knows of it to its output.
		start := c.seen
		if (c.rejected || c.answered) && len(c.events) > 0 {
			start = c.events[0].at
		}
		// An answer to a call whose hand-off span a run end closed
		// links to that span.
		t.startCall(c, start, e.ID, t.lastHandOff(c), linkFollowsHandOff)
	}
	switch {
	case c.rejected:
		state = "rejected"
	case c.answered:
		// A call that may have run, answered without its tool: the
		// output is the harness's, not the tool's.
		state = "answered"
	}
	c.span.SetAttributes(attribute.String(AttrCallState, state))
	if e.Failed || agentsession.IsErrorOf(e.Item) {
		// The output says the tool failed, or that the harness gave the
		// call up, or is an error result (is_error, 0.27): the call
		// completed, and its span reports the failure.
		c.span.SetStatus(codes.Error, "the call failed")
	}
	t.spans[e.ID] = c.span.SpanContext()
	c.span.End(trace.WithTimestamp(c.endAt(ts)))
	t.forget(c)
}

// finish ends everything still open at ts: pending calls with the
// state the format reads for them, the open run, and the session.
func (t *tracker) finish(ts time.Time) {
	for _, c := range t.order {
		if c.gone || c.output {
			continue
		}
		state := t.pendingState(c)
		if c.closed && state == c.closedState && len(c.events) == 0 {
			// The span a run end closed already says it.
			t.forget(c)
			continue
		}
		if c.span == nil {
			start, prev := c.seen, trace.SpanContext{}
			if c.closed {
				// A decision after the run end changed what the path
				// reads: a span from that decision records it.
				start, prev = ts, t.lastHandOff(c)
				if len(c.events) > 0 {
					start = c.events[0].at
				}
			}
			t.startCall(c, start, c.entryID, prev, linkFollowsHandOff)
		}
		c.span.SetAttributes(attribute.String(AttrCallState, state.String()))
		if state == agentsession.CallInFlight {
			c.span.SetStatus(codes.Error, "no output before the record stopped")
		}
		c.span.End(trace.WithTimestamp(c.endAt(ts)))
		t.forget(c)
	}
	if t.run != nil {
		t.run.End(trace.WithTimestamp(ts))
		t.run, t.runCtx = nil, t.sessionCtx
	}
	t.session.End(trace.WithTimestamp(ts))
}

// instant emits a span of no duration for an entry that is an event
// in the record rather than an interval.
func (t *tracker) instant(name string, e agentsession.Entry, ts time.Time, attrs []attribute.KeyValue) {
	attrs = append(attrs, attribute.String(AttrSessionID, t.header.ID), attribute.String(AttrEntryID, e.Base().ID))
	opts := []trace.SpanStartOption{trace.WithTimestamp(ts), trace.WithAttributes(attrs...)}
	opts = t.withBranchLink(opts)
	_, span := t.tracer.Start(t.runCtx, name, opts...)
	span.End(trace.WithTimestamp(ts))
	t.spans[e.Base().ID] = span.SpanContext()
}

// withBranchLink attaches the link a branch left for the next span.
func (t *tracker) withBranchLink(opts []trace.SpanStartOption) []trace.SpanStartOption {
	if t.branchLink != nil {
		opts = append(opts, trace.WithLinks(*t.branchLink))
		t.branchLink = nil
	}
	return opts
}

// workspaceAttrs is a workspace as workspace.<member> attributes: kind,
// ref, host and instance, then every other member that is a non-empty
// string, by key, so whatever tells one file system from another, which
// RFC 0001 puts inside workspace, reaches the trace.
func workspaceAttrs(w *agentsession.Workspace) []attribute.KeyValue {
	if w == nil {
		return nil
	}
	members := map[string]string{"ref": w.Ref, "host": w.Host, "instance": w.Instance}
	for key, raw := range w.Unknown {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			members[key] = s
		}
	}
	keys := make([]string, 0, len(members))
	for key := range members {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	attrs := []attribute.KeyValue{attribute.String("workspace.kind", w.Kind)}
	for _, key := range keys {
		if s := members[key]; s != "" {
			attrs = append(attrs, attribute.String("workspace."+key, s))
		}
	}
	return attrs
}

func usageAttrs(u *openresponses.Usage) []attribute.KeyValue {
	if u == nil {
		return nil
	}
	return []attribute.KeyValue{
		attribute.Int(AttrInputTokens, u.InputTokens),
		attribute.Int(AttrOutputTokens, u.OutputTokens),
	}
}
