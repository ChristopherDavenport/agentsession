package agentsession

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/ChristopherDavenport/agentsession/internal/jcs"
	"github.com/ChristopherDavenport/agentsession/internal/jsonx"
	"github.com/ChristopherDavenport/openresponses"
)

// Record entry types added in format 0.2, queued in 0.3 and result in
// 0.15. They are never in context.
const (
	TypeRun      = "run"
	TypeDispatch = "dispatch"
	TypeDecision = "decision"
	TypeQueued   = "queued"
	TypeResult   = "result"
)

// Modes a [QueuedEntry] may carry: an input that joins the run in
// flight, and one that waits for it to end.
const (
	ModeSteer    = "steer"
	ModeFollowUp = "followup"
)

// Phases of a [RunEntry].
const (
	RunStart = "start"
	RunEnd   = "end"
)

// Sources of a run, on its start entry. Both are shapes of the path:
// a resume's first function call output, decision or dispatch takes up
// a call that was pending when the run began, whatever messages come
// before it; an input is everything else, a retry after an error
// included.
const (
	SourceInput  = "input"
	SourceResume = "resume"
)

// Reasons a run ended, on its end entry. The first five are computable
// from the run's segment and the path it ends by [ComputeReason];
// ReasonError and ReasonInterrupted are the two a writer adds where
// the segment cannot show them, and a written one stands over any
// segment.
const (
	ReasonDone          = "done"
	ReasonStopped       = "stopped"
	ReasonInterrupted   = "interrupted"
	ReasonInputRequired = "input_required"
	ReasonAborted       = "aborted"
	ReasonError         = "error"
)

// Verdicts a [DecisionEntry] may carry, each defined by what follows
// the decision on the path: a dispatch, an output carrying the reason,
// nothing, or an output the harness wrote for a call that may already
// have run.
const (
	VerdictProceed = "proceed"
	VerdictReject  = "reject"
	VerdictHold    = "hold"
	// VerdictAnswer ends a call that may already have run, one in
	// flight when the record stopped or one the file cannot say about,
	// with an output the harness wrote rather than one its tool
	// returned: the call is not handed to its tool again. By says who
	// answered and Reason why.
	VerdictAnswer = "answer"
)

// Deciders a [DecisionEntry] may name.
const (
	ByHuman  = "human"
	ByPolicy = "policy"
	ByAgent  = "agent"
)

// Workspace kinds an [EnvEntry] may name.
const (
	WorkspaceLocal     = "local"
	WorkspaceContainer = "container"
	WorkspaceRemote    = "remote"
)

// RunEntry marks the start or the end of one pass of the harness's
// loop. Two entries per run share a RunID. A start carries Source and
// an optional Ref naming what triggered the input in the harness's own
// terms; an end carries Reason, the IDs of the calls left pending and
// an optional Ref naming the cause.
type RunEntry struct {
	EntryBase `json:"-"`
	RunID     string `json:"run_id"`
	Phase     string `json:"phase"`
	// Source is set on a start entry.
	Source string `json:"source,omitempty"`
	// Reason is set on an end entry.
	Reason string `json:"reason,omitempty"`
	// Ref names the trigger of a start or the cause of an end in the
	// harness's own terms. Readers treat it as opaque.
	Ref string `json:"ref,omitempty"`
	// Trigger, on a start entry, says how the input that started the run
	// arrived, in parts, beside Ref and changing nothing about it. A
	// harness's richer facts about the firing, such as when it was due
	// or which attempt it is, go in [Trigger.Unknown]; members of the
	// run entry this package does not define, where format 0.6 put
	// them, are kept in [EntryBase.Unknown]. A trigger member this type
	// cannot hold exactly, one written before the member was defined,
	// is kept there as written and Trigger is nil.
	Trigger *Trigger `json:"-" member:"trigger"`
	// Pending lists, on an end entry, the IDs of the calls left without
	// an output. It is written even when empty.
	Pending []string `json:"pending"`
}

// EntryType returns "run".
func (*RunEntry) EntryType() string { return TypeRun }

// IsStart reports whether the entry opens a run.
func (e *RunEntry) IsStart() bool { return e.Phase == RunStart }

// IsEnd reports whether the entry closes a run.
func (e *RunEntry) IsEnd() bool { return e.Phase == RunEnd }

// NewRunStart builds the entry that opens a run. ref may be "".
func NewRunStart(runID, source, ref string) *RunEntry {
	return &RunEntry{RunID: runID, Phase: RunStart, Source: source, Ref: ref}
}

// NewRunEnd builds the entry that closes a run. pending lists the IDs
// of the calls left without an output; [Session.EndRun] computes it
// from the path. ref may be "".
func NewRunEnd(runID, reason, ref string, pending []string) *RunEntry {
	if pending == nil {
		pending = []string{}
	}
	return &RunEntry{RunID: runID, Phase: RunEnd, Reason: reason, Ref: ref, Pending: pending}
}

// DispatchEntry records that a call was handed to its tool. Target is
// the item entry holding the function call. A writer that names
// "dispatch" in the header's records writes it, durably, before the
// tool runs. Each dispatch for a call is one hand-off, so a call run
// again after a restart has a second.
type DispatchEntry struct {
	EntryBase `json:"-"`
	CallID    string `json:"call_id"`
	Target    string `json:"target"`
	// IdempotencyKey is the key the harness gave the tool for this
	// hand-off. A dispatch that repeats an earlier hand-off carries that
	// hand-off's key, and a new key is a new operation; the last
	// dispatch's key is what [Call.IdempotencyKey] returns. An
	// idempotency_key member
	// that is not a non-empty string, which a file from before the
	// member was defined may hold, is kept as written in Unknown and
	// IdempotencyKey is empty.
	IdempotencyKey string `json:"-" member:"idempotency_key"`
}

// EntryType returns "dispatch".
func (*DispatchEntry) EntryType() string { return TypeDispatch }

// NewDispatch builds a dispatch for the call callID held by the item
// entry target.
func NewDispatch(callID, target string) *DispatchEntry {
	return &DispatchEntry{CallID: callID, Target: target}
}

// WithIdempotencyKey records the key the tool is handed and returns
// the entry, for chaining.
func (e *DispatchEntry) WithIdempotencyKey(key string) *DispatchEntry {
	e.IdempotencyKey = key
	return e
}

// ResultEntry records, in format 0.15, that a call's tool returned
// before its output joined the path: a harness that appends outputs in
// an order other than the one its calls settle in, as one running a
// batch in parallel and appending the outputs in the model's order
// does, writes it durably when the tool returns. Target is the item
// entry holding the function call, as on a dispatch, and Item is the
// output as the harness will append it. A call with a result after its
// last dispatch and no output has returned ([CallReturned]): it is not
// in flight, and the harness that continues the path appends Item as
// its output and runs nothing again. The entry is a record entry: its
// item is not in context and reaches no request.
type ResultEntry struct {
	EntryBase `json:"-"`
	CallID    string `json:"call_id"`
	Target    string `json:"target"`
	// Item is the function call output as the harness will append it,
	// after whatever the harness does to what the tool returned.
	Item openresponses.Item `json:"item"`
	// Failed has the meaning it has on an output's entry: the tool
	// reported failure, or the harness gave the call up. The output's
	// entry carries the same. A failed member that is not true is kept
	// as written in Unknown and Failed is false.
	Failed bool `json:"-" member:"failed"`
	// Trust has the meaning it has on the output's entry, which carries
	// the same; see [Trust].
	Trust *Trust `json:"-" member:"trust"`
}

// EntryType returns "result".
func (*ResultEntry) EntryType() string { return TypeResult }

// NewResult builds the result of the call callID held by the item
// entry target: out is the output as the harness will append it.
func NewResult(callID, target string, out *openresponses.FunctionCallOutput) *ResultEntry {
	return &ResultEntry{CallID: callID, Target: target, Item: out}
}

// Output returns the item entry that appends the result as the call's
// output, carrying Failed and Trust as the result does: what the harness that
// continues a path holding a returned call writes for it.
func (e *ResultEntry) Output() *ItemEntry {
	return &ItemEntry{Item: e.Item, Failed: e.Failed, Trust: e.Trust}
}

// DecisionEntry records that a call's fate was decided outside the
// tool. Target is the item entry holding the function call. Reason is
// required when Verdict is [VerdictReject], since it is what the model
// saw as the output. Args, when present, are the arguments the tool
// ran with after the decision rewrote them; the function call item
// stays as the model produced it. An answer, [VerdictAnswer], ran
// nothing, so Args on one names nothing.
type DecisionEntry struct {
	EntryBase `json:"-"`
	CallID    string          `json:"call_id"`
	Target    string          `json:"target"`
	Verdict   string          `json:"verdict"`
	By        string          `json:"by,omitempty"`
	Reason    string          `json:"reason,omitempty"`
	Args      json.RawMessage `json:"args,omitempty"`
	// Withdrawn marks, in format 0.14, a reject that withdraws the
	// dispatch it directly follows: the writer wrote the dispatch and
	// then did not hand the call to its tool. A reader reads that
	// hand-off as never made and this decision as none, so the call is
	// what it was before the dispatch, never started when it has no
	// other; see [Call.Withdrawn] and [NewWithdrawal]. It is defined on
	// a reject alone: a withdrawn member on another verdict, or one that
	// is not true, is kept as written in Unknown and Withdrawn is false.
	// A reject carrying it that follows no dispatch of its call directly
	// reads as a reject without it.
	Withdrawn bool `json:"-" member:"withdrawn"`
}

// EntryType returns "decision".
func (*DecisionEntry) EntryType() string { return TypeDecision }

// NewDecision builds a decision on the call callID held by the item
// entry target. by may be "".
func NewDecision(callID, target, verdict, by string) *DecisionEntry {
	return &DecisionEntry{CallID: callID, Target: target, Verdict: verdict, By: by}
}

// NewWithdrawal builds the reject that withdraws the dispatch of the
// call callID held by the item entry target: the writer wrote the
// dispatch and then did not hand the call to its tool. It is appended
// directly after that dispatch, before any other decision, dispatch or
// output of the call; reason says why the hand-off was not made.
func NewWithdrawal(callID, target, by, reason string) *DecisionEntry {
	return &DecisionEntry{CallID: callID, Target: target, Verdict: VerdictReject, By: by, Reason: reason, Withdrawn: true}
}

// WithReason sets the decider's text and returns the entry, for
// chaining.
func (e *DecisionEntry) WithReason(reason string) *DecisionEntry {
	e.Reason = reason
	return e
}

// WithArgs records the arguments the tool ran with and returns the
// entry, for chaining. args must be a JSON value.
func (e *DecisionEntry) WithArgs(args json.RawMessage) *DecisionEntry {
	e.Args = append(json.RawMessage(nil), args...)
	return e
}

// TriggerHuman is the one trigger kind RFC 0001 defines, since 0.21: a
// person sent the input, and an input message's text is their words as
// they wrote them. A writer sets it on typed input. Since 0.21 it never
// sets it on a message the harness composed, whatever its provenance (a
// scheduled reminder, a peer's text it forwards, a background result, a
// layer of instructions, a prompt replayed under a run's trigger), which
// it marks with another kind, or with instructions_part or from_link.
// [WordsOf] reads it.
const TriggerHuman = "human"

// TriggerCallee is the trigger kind RFC 0001 defines since 0.23 for the
// late result of a call: an input whose trigger has it carries what the
// call its Ref names, by call_id, handed back after the call's turn,
// such as a task's result or a background process's end. Its member
// task, when present, is the callee's ID for the work. The call is a
// function call before the input on its path, which
// [Session.VerifyRecords] checks ([ErrBadCalleeRef]). The trigger is
// provenance, as from_link is: it does not answer the call. It is never
// the person's, so [WordsOf] reads a message carrying it as
// [WordsComposed]. [NewCalleeTrigger] builds one.
const TriggerCallee = "callee"

// NewCalleeTrigger returns a trigger of the kind [TriggerCallee] for the
// late result of the call callID, carrying task, the callee's ID for
// the work, when it is not empty.
func NewCalleeTrigger(callID, task string) *Trigger {
	t := &Trigger{Kind: TriggerCallee, Ref: callID}
	if task != "" {
		_ = t.SetMember("task", task) // a string always marshals
	}
	return t
}

// CalleeTask returns the task member of a [TriggerCallee] trigger, the
// callee's ID for the work, or "" when the trigger is nil, of another
// kind, or carries no task as a string.
func (t *Trigger) CalleeTask() string {
	if t == nil || t.Kind != TriggerCallee {
		return ""
	}
	var task string
	if json.Unmarshal(t.Unknown["task"], &task) != nil {
		return ""
	}
	return task
}

// Words says whose words an input message is, as RFC 0001 reads its
// trigger ([WordsOf]).
type Words uint8

const (
	// WordsUnclaimed is an entry that makes no claim either way: an
	// input message with no trigger, or an entry that holds no input
	// message. A reader never presents an unclaimed message as the
	// person's words; a host MAY treat it as unclaimed input, as it
	// treats no composed one.
	WordsUnclaimed Words = iota
	// WordsPerson is an input message whose trigger's kind is
	// [TriggerHuman]: a person wrote it.
	WordsPerson
	// WordsComposed is an input message whose trigger has another kind,
	// or that names the instruction layers it was composed from or the
	// link of the callee it came from: it is not the person's words,
	// and a reader does not present it as theirs.
	WordsComposed
)

// WordsOf says whose words the input message e holds, an item entry's
// or a queued entry's, as RFC 0001 reads its trigger, an item's source
// or a queued entry's trigger, as written in a file of any minor.
//
// A user message that names its instruction layers (instructions_part)
// or the callee's link it came from (from_link) is [WordsComposed], whatever
// its trigger, since a writer before the rule may have written human
// beside either and a store keeps such an entry as recorded; otherwise
// one whose trigger has the kind [TriggerHuman] is [WordsPerson]; one whose
// trigger has another kind is [WordsComposed]; and one with no trigger
// is [WordsUnclaimed]. Every other entry is [WordsUnclaimed].
//
// The kind is read as written, whatever the file's minor: before 0.21
// it was the harness's own term, and a writer of 0.20 may have stamped
// human on a message it composed, which a reader cannot tell from the
// person's words.
func WordsOf(e Entry) Words {
	var item openresponses.Item
	switch v := e.(type) {
	case *ItemEntry:
		item = v.Item
		if v.FromLink != "" {
			if m, ok := item.(*openresponses.Message); ok && m.Role == openresponses.RoleUser {
				return WordsComposed
			}
		}
	case *QueuedEntry:
		item = v.Item
	default:
		return WordsUnclaimed
	}
	if m, ok := item.(*openresponses.Message); !ok || m.Role != openresponses.RoleUser {
		return WordsUnclaimed
	}
	trigger, layers := inputOf(e)
	switch {
	case layers != nil:
		return WordsComposed
	case trigger == nil:
		return WordsUnclaimed
	case trigger.Kind == TriggerHuman:
		return WordsPerson
	}
	return WordsComposed
}

// inputOf returns the trigger and the instruction layers of an input an
// item entry or a queued entry holds: an item's source, a queued entry's
// trigger, and either's instructions_part; nil for any other entry.
func inputOf(e Entry) (*Trigger, []LayerRef) {
	switch v := e.(type) {
	case *ItemEntry:
		return v.Source, v.Layers()
	case *QueuedEntry:
		return v.Trigger, v.Layers()
	}
	return nil, nil
}

// Trigger says how an input arrived, in the harness's own terms: Kind
// is the sort of thing it came from (a person, a channel, a schedule,
// another agent), Ref names the thing itself (a message ID, a cron
// name) and Source names the layer that took it. A reader treats all
// three as opaque, but for the kind [TriggerHuman], which the format
// defines since 0.21; what the format fixes is where they are written,
// so two people steering one run are two triggers and not one.
type Trigger struct {
	Kind   string `json:"kind,omitempty"`
	Ref    string `json:"ref,omitempty"`
	Source string `json:"source,omitempty"`
	// Unknown holds the members of the trigger the format does not
	// define, the harness's own facts about the arrival such as when a
	// scheduled firing was due and which attempt it is, encoded inline
	// beside kind, ref and source. It is nil when there are none.
	Unknown map[string]json.RawMessage `json:"-"`
}

// triggerKeys are the members of a trigger the format defines.
var triggerKeys = []string{"kind", "ref", "source"}

// SetMember sets a member of the trigger the format does not define,
// such as when a scheduled firing was due or which attempt it is.
func (t *Trigger) SetMember(key string, v any) error {
	if slices.Contains(triggerKeys, key) {
		return fmt.Errorf("agentsession: trigger member %q is defined; set the field", key)
	}
	data, err := jsonx.MarshalNoEscape(v)
	if err != nil {
		return fmt.Errorf("agentsession: trigger member %q: %w", key, err)
	}
	if t.Unknown == nil {
		t.Unknown = make(map[string]json.RawMessage)
	}
	t.Unknown[key] = data
	return nil
}

// Clone returns a copy of the trigger that shares no map with it, or
// nil for nil.
func (t *Trigger) Clone() *Trigger {
	if t == nil {
		return nil
	}
	out := *t
	out.Unknown = cloneRaw(t.Unknown)
	return &out
}

// Equal reports whether two triggers are the same: kind, ref, source
// and every member the format does not define, compared in canonical
// form, so the order and spacing a line gave them do not count. Two
// nil triggers are equal. A Trigger holds a map, so == does not
// compile on it.
func (t *Trigger) Equal(u *Trigger) bool {
	if t == nil || u == nil {
		return t == u
	}
	ct, err1 := canonicalJSON(t)
	cu, err2 := canonicalJSON(u)
	return err1 == nil && err2 == nil && bytes.Equal(ct, cu)
}

// MarshalJSON emits kind, ref, source and the unknown members as one
// object.
func (t Trigger) MarshalJSON() ([]byte, error) {
	for key := range t.Unknown {
		if slices.Contains(triggerKeys, key) {
			return nil, fmt.Errorf("agentsession: trigger has %s both typed and unknown", key)
		}
	}
	type plain Trigger
	b, err := jsonx.MarshalNoEscape(plain(t))
	if err != nil {
		return nil, err
	}
	return jsonx.JoinObjects(b, nil, t.Unknown), nil
}

// UnmarshalJSON takes kind, ref and source, spelled exactly, and keeps
// every other member in Unknown.
func (t *Trigger) UnmarshalJSON(data []byte) error {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	*t = Trigger{}
	for key, raw := range all {
		var err error
		switch key {
		case "kind":
			err = json.Unmarshal(raw, &t.Kind)
		case "ref":
			err = json.Unmarshal(raw, &t.Ref)
		case "source":
			err = json.Unmarshal(raw, &t.Source)
		default:
			if t.Unknown == nil {
				t.Unknown = make(map[string]json.RawMessage)
			}
			t.Unknown[key] = raw
		}
		if err != nil {
			return fmt.Errorf("trigger %s: %w", key, err)
		}
	}
	return nil
}

// QueuedEntry records an input a harness accepted before it could be
// appended to the conversation: a steer typed while the model is
// running, or a follow-up that waits for the run to end. It is a
// record entry, so the context algorithm ignores it and the item it
// holds reaches no request until it is appended as an [ItemEntry].
//
// A queued entry with no item entry naming it and no run end after it
// on the path is an input the harness still owes the conversation;
// [Session.PendingQueued] lists them, which is what a gateway that
// answered 202 drains on resume. The entry is where the trigger of
// that input lives, since the run entry names the trigger of the run
// and an input that joins a run in flight has a different one.
type QueuedEntry struct {
	EntryBase `json:"-"`
	// Item is the input as it will be appended.
	Item openresponses.Item `json:"item"`
	// Mode is ModeSteer or ModeFollowUp.
	Mode string `json:"mode"`
	// Trigger is what brought the input in.
	Trigger *Trigger `json:"trigger,omitempty"`
	// Ref names the queued input in the harness's own terms, for a
	// caller that holds a handle to it.
	Ref string `json:"ref,omitempty"`
	// Deliver marks, in format 0.15, a steer that arrived on its own
	// time, as a background task's result does, and must reach the
	// model whether or not a run is in flight to take it: it joins a
	// run in flight as any steer does, and when none takes it the
	// harness starts a run that does, once the run in flight has ended,
	// unless calls are pending, when it waits for the resume. One owed
	// when a harness resumes the path is handed back as a delivery and
	// starts a run when nothing else does. It is defined on a steer
	// alone: a deliver member on a follow-up, or one that is not true, is
	// kept as written in Unknown and Deliver is false. See [NewDelivery]
	// and [QueuedEntry.Requeue].
	Deliver bool `json:"-" member:"deliver"`
	// Visible, Trust, InstructionsPart and InstructionsLayers are, in
	// format 0.21, the item entry's members of those names, with the
	// meanings and forms they have there ([ItemEntry]): an input hidden
	// from the person, the trust of its content, and the instruction
	// layers it was composed from, which the input's Item, an Open
	// Responses item, cannot carry. They are record members. The trust
	// is the input's, and does not join the trust of the path until the
	// item entry that drains the input carries it. [QueuedEntry.Drain]
	// and [QueuedEntry.Requeue] copy them. Each is read by its form in a
	// file of any minor; one in another form, or an instructions_part
	// beside an item that is not a message, is kept as written in Unknown.
	Visible            *bool      `json:"-" member:"visible"`
	Trust              *Trust     `json:"-" member:"trust"`
	InstructionsPart   *LayerRef  `json:"-" member:"instructions_part"`
	InstructionsLayers []LayerRef `json:"-" member:"instructions_part"`
}

// EntryType returns "queued".
func (*QueuedEntry) EntryType() string { return TypeQueued }

// NewQueued builds a queued entry for an input accepted in mode
// [ModeSteer] or [ModeFollowUp].
func NewQueued(item openresponses.Item, mode string) *QueuedEntry {
	return &QueuedEntry{Item: item, Mode: mode}
}

// NewDelivery builds a queued entry for an input delivered on its own
// time: a steer carrying deliver, which a harness starts a run for when
// no run takes it.
func NewDelivery(item openresponses.Item) *QueuedEntry {
	return &QueuedEntry{Item: item, Mode: ModeSteer, Deliver: true}
}

// Requeue returns the entry that queues this input again, as a harness
// that still wants it writes one after a run end closed this one: the
// same item, mode, trigger, ref and deliver, and, since 0.21, visible,
// trust and instructions_part, members the format does not define
// included, and no ID. The trigger is copied whole, as
// [QueuedEntry.Drain] copies it.
func (e *QueuedEntry) Requeue() *QueuedEntry {
	out := &QueuedEntry{Item: e.Item, Mode: e.Mode, Trigger: e.Trigger.Clone(), Ref: e.Ref, Deliver: e.Deliver}
	out.Visible, out.Trust, out.InstructionsPart, out.InstructionsLayers = e.inputMembers()
	out.Unknown = cloneRaw(e.Unknown)
	return out
}

// Layers returns the instruction layers the queued input names in its
// instructions_part, in either form, as [ItemEntry.Layers] does: nil
// when it carries neither.
func (e *QueuedEntry) Layers() []LayerRef {
	if e.InstructionsPart != nil {
		return []LayerRef{*e.InstructionsPart}
	}
	return e.InstructionsLayers
}

// inputMembers returns copies of the members, since 0.21, that the item
// draining the input carries as the queued entry wrote them: visible,
// trust and instructions_part in the form the entry holds it.
func (e *QueuedEntry) inputMembers() (*bool, *Trust, *LayerRef, []LayerRef) {
	var visible *bool
	if e.Visible != nil {
		v := *e.Visible
		visible = &v
	}
	var part *LayerRef
	if e.InstructionsPart != nil {
		p := *e.InstructionsPart
		part = &p
	}
	return visible, e.Trust.clone(), part, slices.Clone(e.InstructionsLayers)
}

// WithTrigger records what brought the input in and returns the
// entry, for chaining.
func (e *QueuedEntry) WithTrigger(kind, ref, source string) *QueuedEntry {
	e.Trigger = &Trigger{Kind: kind, Ref: ref, Source: source}
	return e
}

// Drain returns the item entry that appends this queued input to the
// conversation: the item, the trigger as its source and QueuedFrom
// naming this entry, so the record says why the item is there, and,
// since 0.21, visible, trust and instructions_part as this entry holds
// them. The entry must already have an ID, which it has once it is
// appended. The trigger is copied whole, the members the format does
// not define included, so the two entries do not share one once both
// are appended and neither may be modified.
func (e *QueuedEntry) Drain() *ItemEntry {
	it := &ItemEntry{Item: e.Item, QueuedFrom: e.ID, Source: e.Trigger.Clone()}
	it.Visible, it.Trust, it.InstructionsPart, it.InstructionsLayers = e.inputMembers()
	return it
}

// Workspace says which file system an env entry's cwd is a path in.
// Ref is one string the harness can resolve to it, an image digest or
// an endpoint, and is empty for a local workspace. A container's Ref
// should be a digest rather than a tag, because a tag moves. Host and
// Instance, which the format defines since 0.14, name the machine the
// file system is on and the file system among those Kind, Ref and Host
// describe, such as a container's ID. Anything else that tells one file
// system from another goes in Unknown: inside workspace and not beside
// it, since the format's substitution rule compares workspace alone:
// see [SameWorkspace].
type Workspace struct {
	Kind string `json:"kind,omitempty"`
	Ref  string `json:"ref,omitempty"`
	// Host names the machine the file system is on, as the harness names
	// it: a hostname, a node name. A writer sets it whenever another
	// machine could hold a file system with the same Kind and Ref, every
	// local workspace among them.
	Host string `json:"host,omitempty"`
	// Instance names the file system among those Kind, Ref and Host
	// describe: a container's or a sandbox's ID, since a restart from the
	// same image is another file system with the same digest. A writer
	// sets it whenever a restart gives a new file system.
	Instance string `json:"instance,omitempty"`
	// Unknown holds the members of workspace the format does not define,
	// encoded inline beside the others, and a host or an instance member
	// that is not a non-empty string, which a file from before 0.14 was
	// free to write, as written. It is nil when there are none.
	Unknown map[string]json.RawMessage `json:"-"`
}

// SetMember sets a member of the workspace the format does not define,
// such as the zone a node is in. Host and instance are fields; for
// either, a non-empty string sets the field, as a reader takes one, and
// any other value is refused.
func (w *Workspace) SetMember(key string, v any) error {
	switch key {
	case "kind", "ref":
		return fmt.Errorf("agentsession: workspace member %q is defined; set the field", key)
	case "host", "instance":
		s, ok := v.(string)
		if !ok || s == "" {
			return fmt.Errorf("agentsession: workspace member %q is a non-empty string", key)
		}
		if key == "host" {
			w.Host = s
		} else {
			w.Instance = s
		}
		delete(w.Unknown, key)
		return nil
	}
	data, err := jsonx.MarshalNoEscape(v)
	if err != nil {
		return fmt.Errorf("agentsession: workspace member %q: %w", key, err)
	}
	if w.Unknown == nil {
		w.Unknown = make(map[string]json.RawMessage)
	}
	w.Unknown[key] = data
	return nil
}

// MarshalJSON emits kind, ref, host, instance and the unknown members as
// one object.
func (w Workspace) MarshalJSON() ([]byte, error) {
	for key := range w.Unknown {
		if key == "kind" || key == "ref" || key == "host" && w.Host != "" || key == "instance" && w.Instance != "" {
			return nil, fmt.Errorf("agentsession: workspace has %s both typed and unknown", key)
		}
	}
	type plain Workspace
	b, err := jsonx.MarshalNoEscape(plain(w))
	if err != nil {
		return nil, err
	}
	return jsonx.JoinObjects(b, nil, w.Unknown), nil
}

// UnmarshalJSON takes kind and ref, spelled exactly, and host and
// instance, spelled exactly, when each holds a non-empty string, and
// keeps every other member in Unknown as written.
func (w *Workspace) UnmarshalJSON(data []byte) error {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	*w = Workspace{}
	for key, raw := range all {
		var err error
		switch key {
		case "kind":
			err = json.Unmarshal(raw, &w.Kind)
		case "ref":
			err = json.Unmarshal(raw, &w.Ref)
		case "host", "instance":
			var s string
			if json.Unmarshal(raw, &s) == nil && s != "" {
				if key == "host" {
					w.Host = s
				} else {
					w.Instance = s
				}
				continue
			}
			fallthrough
		default:
			if w.Unknown == nil {
				w.Unknown = make(map[string]json.RawMessage)
			}
			w.Unknown[key] = raw
		}
		if err != nil {
			return fmt.Errorf("workspace %s: %w", key, err)
		}
	}
	return nil
}

// SameWorkspace reports whether two workspace members are the same
// under the format's substitution rule: compared member by member in
// their canonical form, the ones the format does not define included,
// and an absent one equal only to another absent one. An empty kind or
// ref is the same as an absent one, as the format says. An env entry whose workspace is not the same as
// the one in force before it on the path is a substitution.
func SameWorkspace(a, b *Workspace) bool {
	if a == nil || b == nil {
		return a == b
	}
	ca, err1 := canonicalWorkspace(a)
	cb, err2 := canonicalWorkspace(b)
	return err1 == nil && err2 == nil && bytes.Equal(ca, cb)
}

func canonicalWorkspace(w *Workspace) ([]byte, error) { return canonicalJSON(w) }

// canonicalJSON is v's encoding in the canonical form the entry hash
// writes.
func canonicalJSON(v json.Marshaler) ([]byte, error) {
	data, err := v.MarshalJSON()
	if err != nil {
		return nil, err
	}
	return jcs.Transform(data)
}

// validateLifecycle checks the members the format requires on the
// three record entries, before they are appended or encoded.
func validateLifecycle(e Entry) error {
	switch v := e.(type) {
	case *RunEntry:
		if v.RunID == "" {
			return errors.New("agentsession: run entry has no run_id")
		}
		switch v.Phase {
		case RunStart:
			if v.Source == "" {
				return errors.New("agentsession: run start has no source")
			}
		case RunEnd:
			if v.Reason == "" {
				return errors.New("agentsession: run end has no reason")
			}
		default:
			return fmt.Errorf("agentsession: run entry phase %q", v.Phase)
		}
	case *DispatchEntry:
		if v.CallID == "" || v.Target == "" {
			return errors.New("agentsession: dispatch entry needs call_id and target")
		}
	case *DecisionEntry:
		if v.CallID == "" || v.Target == "" || v.Verdict == "" {
			return errors.New("agentsession: decision entry needs call_id, target and verdict")
		}
		if v.Verdict == VerdictReject && v.Reason == "" {
			return errors.New("agentsession: a reject decision needs a reason")
		}
		if v.Withdrawn && v.Verdict != VerdictReject {
			return errors.New("agentsession: withdrawn is defined on a reject alone")
		}
	case *ResultEntry:
		if v.CallID == "" || v.Target == "" {
			return errors.New("agentsession: result entry needs call_id and target")
		}
		out, ok := v.Item.(*openresponses.FunctionCallOutput)
		if !ok {
			return errors.New("agentsession: a result's item is a function call output")
		}
		if out.CallID != v.CallID {
			return fmt.Errorf("agentsession: a result's item is the output of call %s, not %s", out.CallID, v.CallID)
		}
	case *QueuedEntry:
		if v.Item == nil {
			return errors.New("agentsession: queued entry has no item")
		}
		if v.Mode == "" {
			return errors.New("agentsession: queued entry has no mode")
		}
		if v.Deliver && v.Mode != ModeSteer {
			return errors.New("agentsession: deliver is defined on a steer alone")
		}
		if v.InstructionsPart != nil || v.InstructionsLayers != nil {
			if _, ok := v.Item.(*openresponses.Message); !ok {
				return errors.New("agentsession: instructions_part is defined beside a message alone")
			}
		}
		if p := v.InstructionsPart; p != nil && !p.valid() {
			return fmt.Errorf("agentsession: instructions_part %+v names no source, or an agentsmd layer with no id", *p)
		}
		if l := v.InstructionsLayers; l != nil {
			if v.InstructionsPart != nil {
				return errors.New("agentsession: instructions_part is both a single layer and a list")
			}
			if !validLayers(l) {
				return fmt.Errorf("agentsession: instructions_part %+v is empty, names no source, an agentsmd layer with no id, or a layer twice", l)
			}
		}
	}
	return nil
}

var (
	runKeys      = jsonx.Keys[RunEntry]()
	dispatchKeys = jsonx.Keys[DispatchEntry]()
	decisionKeys = jsonx.Keys[DecisionEntry]()
	queuedKeys   = jsonx.Keys[QueuedEntry]()
	resultKeys   = jsonx.Keys[ResultEntry]()
)

// MarshalJSON emits the entry as one JSON object. Which members are
// written depends on the phase: a start carries source, an end carries
// reason and always carries pending, even when empty, since a run that
// ended owing nothing is a fact a reader relies on.
//
// The other phase's members are written when they are set rather than
// dropped. Nothing this library builds sets them, and validateLifecycle
// asks only for the phase's own, so a well-formed entry is written
// exactly as it was before. A file from elsewhere that carries one is
// the case that matters: the envelope rule is that a reader preserves
// what it does not itself need, and rewriting such a file to drop a
// member it declared breaks that promise silently. Rejecting the shape
// on the way in would be the alternative, and a larger decision than
// an encoder.
func (e *RunEntry) MarshalJSON() ([]byte, error) {
	if err := validateLifecycle(e); err != nil {
		return nil, err
	}
	if e.Trigger != nil {
		if _, dup := e.Unknown["trigger"]; dup {
			return nil, errors.New("agentsession: run entry has trigger both typed and unknown")
		}
	}
	if e.Phase == RunStart {
		aux := struct {
			RunID   string   `json:"run_id"`
			Phase   string   `json:"phase"`
			Source  string   `json:"source"`
			Reason  string   `json:"reason,omitempty"`
			Ref     string   `json:"ref,omitempty"`
			Pending []string `json:"pending,omitempty"`
			Trigger *Trigger `json:"trigger,omitempty"`
		}{e.RunID, e.Phase, e.Source, e.Reason, e.Ref, e.Pending, e.Trigger}
		return marshalEntry(TypeRun, &e.EntryBase, aux)
	}
	pending := e.Pending
	if pending == nil {
		pending = []string{}
	}
	aux := struct {
		RunID   string   `json:"run_id"`
		Phase   string   `json:"phase"`
		Source  string   `json:"source,omitempty"`
		Reason  string   `json:"reason"`
		Ref     string   `json:"ref,omitempty"`
		Pending []string `json:"pending"`
		Trigger *Trigger `json:"trigger,omitempty"`
	}{e.RunID, e.Phase, e.Source, e.Reason, e.Ref, pending, e.Trigger}
	return marshalEntry(TypeRun, &e.EntryBase, aux)
}

// UnmarshalJSON decodes the entry.
func (e *RunEntry) UnmarshalJSON(data []byte) error {
	all, err := splitMembers(data)
	if err != nil {
		return err
	}
	return finishDecode(e, data, all)
}

func (e *RunEntry) decodeMembers(data []byte, all map[string]json.RawMessage) error {
	type plain RunEntry
	e.Trigger = nil
	if err := unmarshalEntry(data, all, &e.EntryBase, (*plain)(e), runKeys); err != nil {
		return err
	}
	promote(&e.EntryBase, "trigger", &e.Trigger)
	return validateLifecycle(e)
}

// MarshalJSON emits the entry as one JSON object.
func (e *DispatchEntry) MarshalJSON() ([]byte, error) {
	if err := validateLifecycle(e); err != nil {
		return nil, err
	}
	type plain DispatchEntry
	if e.IdempotencyKey != "" {
		if _, dup := e.Unknown["idempotency_key"]; dup {
			return nil, errors.New("agentsession: dispatch entry has idempotency_key both typed and unknown")
		}
	}
	return marshalEntry(TypeDispatch, &e.EntryBase, struct {
		*plain
		IdempotencyKey string `json:"idempotency_key,omitempty"`
	}{(*plain)(e), e.IdempotencyKey})
}

// UnmarshalJSON decodes the entry.
func (e *DispatchEntry) UnmarshalJSON(data []byte) error {
	all, err := splitMembers(data)
	if err != nil {
		return err
	}
	return finishDecode(e, data, all)
}

func (e *DispatchEntry) decodeMembers(data []byte, all map[string]json.RawMessage) error {
	type plain DispatchEntry
	e.IdempotencyKey = ""
	if err := unmarshalEntry(data, all, &e.EntryBase, (*plain)(e), dispatchKeys); err != nil {
		return err
	}
	promote(&e.EntryBase, "idempotency_key", &e.IdempotencyKey)
	return validateLifecycle(e)
}

// MarshalJSON emits the entry as one JSON object.
func (e *DecisionEntry) MarshalJSON() ([]byte, error) {
	if err := validateLifecycle(e); err != nil {
		return nil, err
	}
	type plain DecisionEntry
	if !e.Withdrawn {
		return marshalEntry(TypeDecision, &e.EntryBase, (*plain)(e))
	}
	if _, dup := e.Unknown["withdrawn"]; dup {
		return nil, errors.New("agentsession: decision entry has withdrawn both typed and unknown")
	}
	return marshalEntry(TypeDecision, &e.EntryBase, struct {
		*plain
		Withdrawn bool `json:"withdrawn"`
	}{(*plain)(e), true})
}

// UnmarshalJSON decodes the entry.
func (e *DecisionEntry) UnmarshalJSON(data []byte) error {
	all, err := splitMembers(data)
	if err != nil {
		return err
	}
	return finishDecode(e, data, all)
}

func (e *DecisionEntry) decodeMembers(data []byte, all map[string]json.RawMessage) error {
	type plain DecisionEntry
	e.Withdrawn = false
	if err := unmarshalEntry(data, all, &e.EntryBase, (*plain)(e), decisionKeys); err != nil {
		return err
	}
	if e.Verdict == VerdictReject {
		promote(&e.EntryBase, "withdrawn", &e.Withdrawn)
	}
	return validateLifecycle(e)
}

// MarshalJSON emits the entry as one JSON object.
func (e *QueuedEntry) MarshalJSON() ([]byte, error) {
	if err := validateLifecycle(e); err != nil {
		return nil, err
	}
	type plain QueuedEntry
	if !e.Deliver && e.Visible == nil && e.Trust == nil && e.InstructionsPart == nil && e.InstructionsLayers == nil {
		return marshalEntry(TypeQueued, &e.EntryBase, (*plain)(e))
	}
	for _, m := range []struct {
		key string
		set bool
	}{{"deliver", e.Deliver}, {"visible", e.Visible != nil}, {"trust", e.Trust != nil}, {"instructions_part", e.InstructionsPart != nil || e.InstructionsLayers != nil}} {
		if _, dup := e.Unknown[m.key]; dup && m.set {
			return nil, fmt.Errorf("agentsession: queued entry has %s both typed and unknown", m.key)
		}
	}
	var layers any
	if e.InstructionsPart != nil {
		layers = e.InstructionsPart
	} else if e.InstructionsLayers != nil {
		layers = e.InstructionsLayers
	}
	return marshalEntry(TypeQueued, &e.EntryBase, struct {
		*plain
		Deliver          bool   `json:"deliver,omitempty"`
		Visible          *bool  `json:"visible,omitempty"`
		Trust            *Trust `json:"trust,omitempty"`
		InstructionsPart any    `json:"instructions_part,omitempty"`
	}{(*plain)(e), e.Deliver, e.Visible, e.Trust, layers})
}

// UnmarshalJSON decodes the entry, dispatching the item through the
// openresponses item registry.
func (e *QueuedEntry) UnmarshalJSON(data []byte) error {
	all, err := splitMembers(data)
	if err != nil {
		return err
	}
	return finishDecode(e, data, all)
}

func (e *QueuedEntry) decodeMembers(data []byte, all map[string]json.RawMessage) error {
	var aux struct {
		Item    json.RawMessage `json:"item"`
		Mode    string          `json:"mode"`
		Trigger *Trigger        `json:"trigger"`
		Ref     string          `json:"ref"`
	}
	if err := unmarshalEntry(data, all, &e.EntryBase, &aux, queuedKeys); err != nil {
		return err
	}
	if len(aux.Item) == 0 || isNull(aux.Item) {
		return errors.New("item is required")
	}
	item, err := openresponses.UnmarshalItem(aux.Item)
	if err != nil {
		return err
	}
	e.Item = item
	e.Mode = aux.Mode
	e.Trigger = aux.Trigger
	e.Ref = aux.Ref
	// deliver is taken where 0.15 defines it, true on a steer, in a file
	// of any minor; anything else is kept as written.
	e.Deliver = false
	if e.Mode == ModeSteer {
		promote(&e.EntryBase, "deliver", &e.Deliver)
	}
	// visible, trust and instructions_part are taken in the forms 0.21
	// defines, the item entry's, in a file of any minor; instructions_part
	// beside a message alone. Anything else is kept as written.
	e.Visible, e.InstructionsPart, e.InstructionsLayers = nil, nil, nil
	promote(&e.EntryBase, "visible", &e.Visible)
	promoteTrust(&e.EntryBase, &e.Trust)
	if _, ok := e.Item.(*openresponses.Message); ok {
		if raw, ok := e.Unknown["instructions_part"]; ok {
			switch {
			case layerRefForm(raw):
				promote(&e.EntryBase, "instructions_part", &e.InstructionsPart)
			case layerListForm(raw):
				promote(&e.EntryBase, "instructions_part", &e.InstructionsLayers)
			}
		}
	}
	return validateLifecycle(e)
}

// MarshalJSON emits the entry as one JSON object.
func (e *ResultEntry) MarshalJSON() ([]byte, error) {
	if err := validateLifecycle(e); err != nil {
		return nil, err
	}
	type plain ResultEntry
	if !e.Failed && e.Trust == nil {
		return marshalEntry(TypeResult, &e.EntryBase, (*plain)(e))
	}
	for _, m := range []struct {
		key string
		set bool
	}{{"failed", e.Failed}, {"trust", e.Trust != nil}} {
		if _, dup := e.Unknown[m.key]; dup && m.set {
			return nil, fmt.Errorf("agentsession: result entry has %s both typed and unknown", m.key)
		}
	}
	return marshalEntry(TypeResult, &e.EntryBase, struct {
		*plain
		Failed bool   `json:"failed,omitempty"`
		Trust  *Trust `json:"trust,omitempty"`
	}{(*plain)(e), e.Failed, e.Trust})
}

// UnmarshalJSON decodes the entry, dispatching the item through the
// openresponses item registry.
func (e *ResultEntry) UnmarshalJSON(data []byte) error {
	all, err := splitMembers(data)
	if err != nil {
		return err
	}
	return finishDecode(e, data, all)
}

func (e *ResultEntry) decodeMembers(data []byte, all map[string]json.RawMessage) error {
	var aux struct {
		CallID string          `json:"call_id"`
		Target string          `json:"target"`
		Item   json.RawMessage `json:"item"`
	}
	if err := unmarshalEntry(data, all, &e.EntryBase, &aux, resultKeys); err != nil {
		return err
	}
	if len(aux.Item) == 0 || isNull(aux.Item) {
		return errors.New("item is required")
	}
	item, err := openresponses.UnmarshalItem(aux.Item)
	if err != nil {
		return err
	}
	e.CallID, e.Target, e.Item = aux.CallID, aux.Target, item
	e.Failed = false
	promote(&e.EntryBase, "failed", &e.Failed)
	promoteTrust(&e.EntryBase, &e.Trust)
	return validateLifecycle(e)
}

var (
	_ Entry = (*ResultEntry)(nil)
	_ Entry = (*RunEntry)(nil)
	_ Entry = (*DispatchEntry)(nil)
	_ Entry = (*DecisionEntry)(nil)
	_ Entry = (*QueuedEntry)(nil)
)
