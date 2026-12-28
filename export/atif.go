package export

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ChristopherDavenport/agentsession"
	"github.com/ChristopherDavenport/agentsession/atif"
	"github.com/ChristopherDavenport/openresponses"
)

// Options configure [ToATIF].
type Options struct {
	// AgentName and AgentVersion fill the ATIF agent object. They
	// default to the session header's harness, then to "agentsession".
	AgentName    string
	AgentVersion string
	// ModelName overrides the model name the document reports, in
	// agent.model_name and on every agent step, without touching the
	// model the request was sent with. It exists because a consumer
	// may want a name the provider would refuse: Harbor derives a
	// provider by splitting model_name on the first slash, and a
	// self-hosted model called "qwen3.5:9b" has none, while sending
	// "ollama/qwen3.5:9b" is a 404. The session still records what was
	// sent; this is what is reported.
	ModelName string
	// Cost returns the price of one model call when a price source is
	// configured. When nil, cost_usd is left absent.
	Cost func(model string, usage openresponses.Usage) (usd float64, ok bool)
	// Subsessions resolves a link entry's session ID to the session so
	// its main trajectory can be embedded as a subagent trajectory. A
	// nil resolver, or one returning nil, leaves a file reference to
	// [MainDocumentName] of the child, which is where [WriteATIF] puts
	// the child's main trajectory.
	Subsessions func(sessionID string) (*agentsession.Session, error)
	// Preferences decide the continued branch at a fork of an embedded
	// subsession; see [Trajectories]. The caller's own session is
	// walked with the preferences it passed to Trajectories.
	Preferences []Preference
	// Redactors run over the finished document in order.
	Redactors []Redactor
	// Notes is copied to the document's notes member.
	Notes string
	// Blobs reads the sidecar blobs of a sidecar session, and of each
	// subsession embedded, by the session's ID and the blob's hash; see
	// [Blobs]. The export of a session whose header says media sidecar
	// resolves each sidecar: URL a visible part names, an image's, a
	// file's or a video's, through it, and refuses with [ErrBlobUnread]
	// when it is nil or cannot read one (RFC 0001, Projections, ATIF).
	// Text that quotes a reference is text, and an inline session has
	// none, so neither needs it.
	Blobs Blobs
}

// Blobs reads one sidecar blob of a session: its bytes and the media
// type the session holds for it, "" for none. A blob it cannot read is
// an error. [StoreBlobs] reads them from a store, [DirBlobs] from the
// directories beside session files.
type Blobs func(session, hash string) (data []byte, mediaType string, err error)

// ErrBlobUnread is returned by [ToATIF] and [WriteDocument] for a
// sidecar blob of a session that they were given no way to read, or
// could not read, or that does not hash to its name: a projection
// refuses rather than write a reference nothing resolves (RFC 0001,
// Projections, ATIF, since 0.21).
var ErrBlobUnread = errors.New("export: a sidecar blob cannot be read")

// Root extra members the exporter writes.
const (
	ExtraOpenResponses = "openresponses"
	// ExtraAgentSession carries, in the root extra, the session's facts:
	// its format and the trajectory's leaf, the path's trust
	// ([agentsession.PathTrust]) when anything on it carries trust, and
	// when present its cwd,
	// parent_session, spawned_by, records, name, labels, main, and for
	// a redacted session redacted and redacted_from, the latter the
	// header's object with every member it holds. In a step's extra it
	// carries the entry_id the step was built from and, when that entry
	// is redacted, its redacted member as the entry writes it, under
	// redacted. A step built from more than one entry, an agent step from
	// its items, its response and the outputs observed in it, also
	// carries redacted_entries when any of them is redacted: an object
	// from the ID of each redacted one, entry_id's among them, to its
	// redacted member. A step built from native entries alone carries
	// neither. An observation result's carries its output's entry_id.
	ExtraAgentSession = "agentsession"
	// ExtraEntries carries, under ExtraAgentSession in the root extra,
	// an object from the id of each entry the document maps to its
	// type, ts, parent, parents and history members, and under "body"
	// every other member but an item's item and a response's, which the
	// steps carry, so a converter can rebuild each entry to its id
	// ([agentsession.IsHistoryMember]).
	ExtraEntries       = "entries"
	ExtraEnvironment   = "environment"
	ExtraOutcome       = "outcome"
	ExtraPreferredOver = "preferred_over"
	ExtraAbandonedAt   = "abandoned_at"
	ExtraBranchFrom    = "branch_from"
	ExtraContextMgmt   = "context_management"
	// ExtraRun carries, as a list, the runs whose records belong to a
	// step: a run's source, trigger, end reason, cause and pending
	// calls go in the extra of the first step its segment produces, or
	// in the root extra when it produces none. It is a list because a
	// run that produces no step, which is what a refusal on resume is,
	// would otherwise be overwritten by the next run's record, and
	// because a reader needs an order where several land in one place.
	ExtraRun = "run"
	// ExtraCalls carries, keyed by call ID in the extra of the agent
	// step that produced the call, the call's decisions and its first
	// dispatch, and, for a call handed to its tool more than once,
	// every dispatch in path order under "dispatches".
	ExtraCalls = "calls"
	// ExtraQueued carries, as a list, the inputs a harness accepted
	// before it could append them: the item, the mode and the trigger
	// of each. A queued input that was appended is a step of its own
	// carrying the same trigger under "source".
	ExtraQueued = "queued"
	// ExtraOmitted carries, as a list of objects with an entry_id and a
	// reason, the item entries the request at the trajectory's leaf
	// leaves out, in the extra of the step, or of the observation result,
	// that holds each: the model produced the item or the person sent it,
	// so it is a step of the document, and the member says the request
	// does not carry it. The reason is "other_models" or "items", as
	// [agentsession.OmittedItem] has it. [Items] leaves these items out.
	ExtraOmitted = "omitted"
	// ExtraRequestOmitted carries, under ExtraAgentSession in an agent
	// step's extra, the item entries the step's own request left out, the
	// request context of its response, as a list of objects with an
	// entry_id and a reason, where ExtraOmitted says what the request at
	// the leaf leaves out; ExtraRequestReplaced does the same for the
	// items that request sent with a placeholder, with the parts
	// replaced for an image, each with the placeholder text that request
	// sent. Both are written only when the trajectory has its Path, since
	// a step's request is rebuilt from it, and the list is not empty.
	ExtraRequestOmitted  = "request_omitted"
	ExtraRequestReplaced = "request_replaced"
	// ExtraReplaced carries, under ExtraAgentSession in the extra of the
	// step, or of the observation result, that holds an item entry, the
	// placeholders the request at the leaf sends for its item: an object
	// with the entry_id, the reason, "outputs" or "images", the
	// placeholder text, and for images the number of parts. The item as
	// sent rides beside the item
	// as recorded, as "sent" under extra.openresponses, and [Items] reads
	// it.
	ExtraReplaced = "replaced"
)

// ToATIF converts one trajectory into an ATIF document. Every step
// carries the raw items it was built from under extra.openresponses,
// so [Items] can rebuild the item list; the mapping is documented in
// docs/plans/session-layer.md.
func ToATIF(t Trajectory, opts Options) (*atif.Trajectory, error) {
	b := &builder{t: t, opts: opts, stepByEntry: map[string]int{}, stepFrom: map[int][]agentsession.Entry{}, callStep: map[string]int{},
		callFrom: map[string][]agentsession.EntryRef{}, omitted: map[string]string{}, replaced: map[string][]any{}}
	for _, o := range t.Context.OmittedItems {
		b.omitted[o.Entry.ID] = o.Reason
	}
	for _, r := range t.Context.ReplacedItems {
		b.replaced[r.Entry.ID] = append(b.replaced[r.Entry.ID], replacedRecord(r, t.Context.Settings.Omit))
	}
	for i, e := range t.Context.ItemEntries {
		if ie, ok := e.(*agentsession.ItemEntry); ok && len(b.replaced[ie.ID]) > 0 && i < len(t.Context.Items) {
			if b.sent == nil {
				b.sent = map[string]openresponses.Item{}
			}
			b.sent[ie.ID] = t.Context.Items[i]
		}
	}
	// The presentations in force along the whole path, which a step for
	// a presented entry names (RFC 0001, presentation, since 0.26).
	pathEntries := t.Path
	if pathEntries == nil {
		pathEntries = t.Context.Entries
	}
	for _, p := range agentsession.PresentationsInForce(pathEntries) {
		if b.presented == nil {
			b.presented = map[string]*agentsession.PresentationEntry{}
		}
		for _, id := range p.Of {
			b.presented[id] = p
		}
	}
	b.side = newSidecars(t.Header, opts.Blobs)
	b.doc = &atif.Trajectory{
		SchemaVersion: atif.SchemaVersion,
		SessionID:     t.Header.ID,
		TrajectoryID:  t.LeafID,
		Notes:         opts.Notes,
	}
	b.doc.Agent = atif.Agent{Name: opts.AgentName, Version: opts.AgentVersion}
	if b.doc.Agent.Name == "" && t.Header.Harness != nil {
		b.doc.Agent.Name = t.Header.Harness.Name
		if b.doc.Agent.Version == "" {
			b.doc.Agent.Version = t.Header.Harness.Version
		}
	}
	if b.doc.Agent.Name == "" {
		b.doc.Agent.Name = "agentsession"
	}
	if b.doc.Agent.Version == "" {
		b.doc.Agent.Version = agentsession.Format
	}
	if err := b.run(); err != nil {
		return nil, err
	}
	// What a reader sees names no sidecar, resolved where each part was
	// rendered, before anything is hashed; the raw items keep the
	// references the entry IDs hash over.
	if b.side != nil && b.side.err != nil {
		return nil, b.side.err
	}
	// Before the redactors, so each hash is of the document as the
	// export built it from the session: a step a redactor changes no
	// longer shows what its entries hold, and fails its hash. An
	// embedded trajectory's id is set by its parent, after its own
	// export, so it is hashed again here.
	if err := seal(b.doc); err != nil {
		return nil, fmt.Errorf("export: %w", err)
	}
	for _, r := range opts.Redactors {
		if err := r.Redact(b.doc); err != nil {
			return nil, fmt.Errorf("export: redact: %w", err)
		}
	}
	return b.doc, nil
}

type builder struct {
	t    Trajectory
	opts Options
	doc  *atif.Trajectory
	// side resolves the sidecar references of a sidecar session's
	// parts; nil for an inline session.
	side *sidecars

	settings     agentsession.Settings
	pending      map[string]any // extra members for the next step
	group        *agentGroup
	stepByEntry  map[string]int               // entry ID -> step index (0-based)
	stepFrom     map[int][]agentsession.Entry // step index -> the entries it was built from
	callStep     map[string]int               // call ID -> step index
	copied       bool                         // inside the kept window after a compaction
	compactionID string
	// window is the settings in force inside the kept window after a
	// compaction, which the checkpoint does not describe: the
	// checkpoint stands in for every config entry up to the
	// compaction, so settings holds it and the deltas after, while a
	// call inside the window ran under what the config entries before
	// it said. With a Path that is known exactly; without one the
	// window starts from the checkpoint, the nearest description.
	window     agentsession.Settings
	sawEnv     bool
	currentRun map[string]any // the open run's record, shared with the step or root that holds it
	// mapped are the entries the document maps, in the order it took
	// them, whose envelopes and history members the root carries under
	// ExtraEntries.
	mapped []agentsession.Entry

	prompt, completion, cached int
	cost                       float64
	hasCost                    bool
	// unpriced is how many of the path's calls recording usage the
	// price source could not price, which the notes name.
	unpriced int
	// priced remembers what Options.Cost answered for an entry, so a
	// price source with a cost of its own, or a count, is asked once
	// per model call and not once for the step and again for the
	// totals.
	priced map[string]price
	links  []*agentsession.LinkEntry
	// spawns are the subsession links with a spawn_id on the path, for
	// children the host started (RFC 0001, link, since 0.19), each with
	// the record it travels as under subsessions, which finish gives its
	// reference, and the entries of the child that the parents after it
	// name.
	spawns []*spawnRec
	// split is how many of spawns are embedded without an entry that is
	// counted, on another branch of the child, which the notes name.
	split int
	// pendingSubs are the spawn records for the next step's
	// extra.agentsession.subsessions.
	pendingSubs []any
	// callFrom is what each call's output entry converged, by call ID:
	// for a call a subagent answered, the leaf of the child the answer
	// came from. It is what lets a subsession reference name a point in
	// the child rather than the projection choosing one.
	callFrom map[string][]agentsession.EntryRef
	// omitted is the reason the omit setting in force at the leaf leaves
	// each item entry out of the request, by entry ID. The entry is
	// still in the step that holds it, which says so under extra.
	omitted map[string]string
	// replaced is the placeholders the request at the leaf sends for
	// each item entry's item, by entry ID, as ExtraReplaced writes them.
	replaced map[string][]any
	// presented is the presentation in force at the leaf that names each
	// item entry it names: the step for such an entry carries the true
	// item, and the presentation says what was sent in its place.
	presented map[string]*agentsession.PresentationEntry
	// answered is the calls whose step has had its output, reset when a
	// later call with the same ID gets a step.
	answered map[string]bool
	// sent is the item the request at the leaf sends for each entry it
	// sends with a placeholder, by entry ID.
	sent map[string]openresponses.Item
	// inPath is each entry's index in the trajectory's Path, built on
	// first use, which a step's request context is rebuilt from.
	inPath map[string]int
	// anyOmit is whether a config entry or a checkpoint on Path sets
	// omit, without which no request leaves anything out.
	anyOmit bool
	// results are the result records written under calls, each with the
	// entry it was made from, and outputs the calls whose output the
	// document holds: a result carries its item when the document holds
	// no output for its call, so a document cut before the append still
	// says the tool returned.
	results []resultRecord
	outputs map[string]bool
}

// resultRecord is one call's result record and the entry it came from.
type resultRecord struct {
	rec map[string]any
	e   *agentsession.ResultEntry
}

// replacedRecord is one placeholder a request sends for an item entry,
// as ExtraReplaced and ExtraRequestReplaced write it.
// The placeholder text is the request's, from the omit in force for it,
// which a later entry may change, so each request's record carries its
// own.
func replacedRecord(r agentsession.ReplacedItem, omit agentsession.Omit) map[string]any {
	rec := map[string]any{"entry_id": r.Entry.ID, "reason": r.Reason}
	if r.Parts > 0 {
		rec["parts"] = r.Parts
	}
	switch {
	case r.Reason == agentsession.OmitOutputsReason && omit.Outputs != nil:
		if text, ok := omit.Outputs.TextFor(r.Entry.ID); ok {
			rec["text"] = text
		}
	case r.Reason == agentsession.OmitImagesReason && omit.Images != nil:
		rec["text"] = omit.Images.Placeholder
	}
	return rec
}

// agentSessionExtra returns the ExtraAgentSession object of extra,
// creating it on first use.
func agentSessionExtra(extra map[string]any) map[string]any {
	as, _ := extra[ExtraAgentSession].(map[string]any)
	if as == nil {
		as = map[string]any{}
		extra[ExtraAgentSession] = as
	}
	return as
}

// requestRecords returns what the request that produced resp left out
// and sent with a placeholder, rebuilt from the trajectory's Path, as
// ExtraRequestOmitted and ExtraRequestReplaced write them; both nil when
// there is no Path or it does not hold resp.
func (b *builder) requestRecords(resp *agentsession.ResponseEntry) (omitted, replaced []any) {
	if len(b.t.Path) == 0 {
		return nil, nil
	}
	if b.inPath == nil {
		// A path that never sets omit leaves nothing out of any request,
		// and rebuilding each one would cost a context per step.
		b.inPath = make(map[string]int, len(b.t.Path))
		for i, e := range b.t.Path {
			b.inPath[e.Base().ID] = i
			switch v := e.(type) {
			case *agentsession.ConfigEntry:
				b.anyOmit = b.anyOmit || v.Omit != nil && !v.Omit.IsZero()
			case *agentsession.CompactionEntry:
				b.anyOmit = b.anyOmit || !v.Config.Omit.IsZero()
			}
		}
	}
	if !b.anyOmit {
		return nil, nil
	}
	i, ok := b.inPath[resp.ID]
	if !ok {
		return nil, nil
	}
	ctx, err := agentsession.PathRequestContext(b.t.Path[:i+1])
	if err != nil {
		return nil, nil
	}
	for _, o := range ctx.OmittedItems {
		omitted = append(omitted, map[string]any{"entry_id": o.Entry.ID, "reason": o.Reason})
	}
	for _, r := range ctx.ReplacedItems {
		replaced = append(replaced, replacedRecord(r, ctx.Settings.Omit))
	}
	return omitted, replaced
}

// price is one answer from Options.Cost.
type price struct {
	usd float64
	ok  bool
}

// costOf asks the price source about an entry, or returns what it
// answered the first time.
func (b *builder) costOf(entryID, model string, u openresponses.Usage) (float64, bool) {
	if b.opts.Cost == nil {
		return 0, false
	}
	if p, asked := b.priced[entryID]; asked {
		return p.usd, p.ok
	}
	usd, ok := b.opts.Cost(model, u)
	if b.priced == nil {
		b.priced = map[string]price{}
	}
	b.priced[entryID] = price{usd, ok}
	return usd, ok
}

// agentGroup accumulates model output items until their response
// entry arrives.
type agentGroup struct {
	responseID string
	entries    []*agentsession.ItemEntry
	copied     bool // opened inside the kept window after a compaction
	// taken is set for a group of items carrying copied_from: model
	// output another session produced, which is no model call of this
	// path (RFC 0001, Projections/ATIF, since 0.15).
	taken bool
}

func (b *builder) run() error {
	entries := b.t.Context.Entries
	if len(entries) > 0 {
		if c, ok := entries[0].(*agentsession.CompactionEntry); ok {
			b.settings = c.Config
			b.compactionID = c.ID
			b.copied = true
			b.window = settingsBefore(b.t.Path, c.FirstKept, c.Config)
		}
	}
	// Settings at the first step: the agent's default model and tools.
	b.setAgentDefaults()
	for _, e := range entries {
		if b.compactionID != "" && b.copied && e.Base().Parent == b.compactionID {
			// The window ends here: a group still open in it, an
			// output without a response_id say, is closed before the
			// first entry after the compaction can be taken into it.
			b.flushGroup(nil)
			b.copied = false
		}
		if err := b.entry(e); err != nil {
			return err
		}
		b.mapped = append(b.mapped, e)
	}
	b.flushGroup(nil)
	for _, o := range b.t.Outcomes {
		b.outcome(o)
		b.mapped = append(b.mapped, o)
	}
	b.finish()
	return nil
}

func (b *builder) setAgentDefaults() {
	// Replay leading config entries so the agent block reflects the
	// settings the first step ran under. After a compaction those are
	// the checkpoint's: it stands in for every config entry up to the
	// compaction, the kept window included, so nothing in the window
	// is applied, which is the context algorithm's rule.
	if b.compactionID == "" {
		for _, e := range b.t.Context.Entries {
			switch v := e.(type) {
			case *agentsession.ConfigEntry:
				b.settings = b.settings.Apply(v)
				continue
			case *agentsession.EnvEntry, *agentsession.InfoEntry, *agentsession.LabelEntry, *agentsession.CustomEntry,
				*agentsession.RunEntry, *agentsession.DispatchEntry, *agentsession.DecisionEntry, *agentsession.ResultEntry,
				*agentsession.PresentationEntry:
				continue
			}
			break
		}
	}
	b.doc.Agent.ModelName = b.modelName(b.settings.Model)
	b.doc.Agent.ToolDefinitions = toolDefinitions(b.settings.Tools)
	// The replay above is repeated by entry(); reset so the second pass
	// applies deltas from the same baseline.
	if len(b.t.Context.Entries) > 0 {
		if c, ok := b.t.Context.Entries[0].(*agentsession.CompactionEntry); ok {
			b.settings = c.Config
			return
		}
	}
	b.settings = agentsession.Settings{}
}

// spawnRec is a subsession link with a spawn_id and its record.
type spawnRec struct {
	link  *agentsession.LinkEntry
	rec   map[string]any
	named []string
}

func (b *builder) entry(e agentsession.Entry) error {
	// A host-started child is counted to every entry of it that a
	// parents after its link names (RFC 0001, link, since 0.27).
	for _, sp := range b.spawns {
		for _, r := range e.Base().Parents {
			if r.Session == sp.link.Session && !slices.Contains(sp.named, r.Entry) {
				sp.named = append(sp.named, r.Entry)
			}
		}
	}
	switch v := e.(type) {
	case *agentsession.ItemEntry:
		return b.item(v)
	case *agentsession.ResponseEntry:
		b.flushGroup(v)
	case *agentsession.ConfigEntry:
		// A config entry inside the kept window applies to the window
		// alone: the checkpoint already holds its effect on what
		// follows, and applying it there too would price the next
		// step under a model the totals do not use (#46).
		target := &b.settings
		if b.copied {
			target = &b.window
		}
		before := *target
		*target = target.Apply(v)
		if change := toolChange(before.Tools, target.Tools); change != nil {
			b.addPending("tool_changes", change)
		}
		b.addPendingList("config_entries", e.Base().ID)
		if len(v.Unknown) > 0 {
			b.addPendingList("config_extensions", copyUnknown(map[string]any{"entry_id": v.ID}, v.Unknown))
		}
	case *agentsession.PresentationEntry:
		// A record entry that sends nothing at its own place: its
		// record rides on the next step, and the steps of the entries it
		// names carry it beside the true item.
		b.addPendingList("presentations", presentationRecord(v))
	case *agentsession.CompactionEntry:
		b.flushGroup(nil)
		text := itemText(v.Summary)
		// The pinned items are context the fold kept, and the entries
		// they were copied from are before first_kept and so not in
		// the document. They travel raw beside the summary, which is
		// what keeps the projection lossless.
		payload := map[string]any{"item": rawItem(v.Summary)}
		if len(v.Pinned) > 0 {
			pinned := make([]json.RawMessage, 0, len(v.Pinned))
			for _, item := range v.Pinned {
				pinned = append(pinned, rawItem(item))
			}
			payload["pinned"] = pinned
		}
		step := atif.Step{
			Source:          atif.SourceSystem,
			Message:         atif.Text(text),
			Observation:     &atif.Observation{Results: []atif.ObservationResult{{Content: atif.Text(text)}}},
			IsCopiedContext: atif.Ptr(true),
			Extra: map[string]any{
				ExtraContextMgmt:   map[string]any{"type": "compaction", "boundary": "replace"},
				ExtraOpenResponses: payload,
				"first_kept":       v.FirstKept,
			},
		}
		if v.TokensBefore > 0 {
			step.Extra["tokens_before"] = v.TokensBefore
		}
		b.foldUsage(v.ID, step.Extra, v.Config.Model, v.Usage)
		if v.Trust != nil {
			agentSessionExtra(step.Extra)["trust"] = v.Trust
		}
		if v.Requested {
			// Why the fold happened (0.21): asked for, and what it was
			// asked to keep.
			agentSessionExtra(step.Extra)["requested"] = true
			if v.Instructions != "" {
				agentSessionExtra(step.Extra)["instructions"] = v.Instructions
			}
		}
		copyUnknown(step.Extra, v.Unknown)
		b.addStep(step, e)
	case *agentsession.BranchSummaryEntry:
		b.flushGroup(nil)
		step := atif.Step{
			Source:          atif.SourceSystem,
			Message:         messageContent(v.Summary, b.side),
			IsCopiedContext: atif.Ptr(true),
			Extra: map[string]any{
				ExtraBranchFrom:    v.From,
				ExtraOpenResponses: map[string]any{"item": rawItem(v.Summary)},
			},
		}
		b.foldUsage(v.ID, step.Extra, b.inForce(b.copied).Model, v.Usage)
		if v.Trust != nil {
			agentSessionExtra(step.Extra)["trust"] = v.Trust
		}
		copyUnknown(step.Extra, v.Unknown)
		b.addStep(step, e)
	case *agentsession.LabelEntry:
		label := any(nil)
		if v.Label != nil {
			label = *v.Label
		}
		b.addPendingList("labels", copyUnknown(map[string]any{"target": v.Target, "label": label, "entry_id": v.ID}, v.Unknown))
	case *agentsession.InfoEntry:
		info := map[string]any{"entry_id": v.ID}
		if v.Name != "" {
			info["name"] = v.Name
		}
		b.addPendingList("info", copyUnknown(info, v.Unknown))
	case *agentsession.CustomEntry:
		rec := map[string]any{"ns": v.NS, "data": json.RawMessage(v.Data), "entry_id": v.ID}
		if v.CallID != "" {
			rec["call_id"] = v.CallID
		}
		copyUnknown(rec, v.Unknown)
		if _, ok := b.callStep[v.CallID]; ok && v.CallID != "" {
			// A record about a call travels with the call, in the agent
			// step that made it, as its decisions do: the step after it
			// may be the model's next turn, or a step of another call.
			call := b.callExtra(v.CallID)
			list, _ := call["custom"].([]any)
			call["custom"] = append(list, rec)
			break
		}
		b.addPendingList("custom", rec)
	case *agentsession.EnvEntry:
		env := envExtra(v)
		if !b.sawEnv {
			b.sawEnv = true
			b.rootExtra()[ExtraEnvironment] = env
		} else {
			b.addPending(ExtraEnvironment, env)
		}
	case *agentsession.OutcomeEntry:
		b.outcome(v)
	case *agentsession.LinkEntry:
		if v.Rel == agentsession.RelSubsession && v.SpawnID != "" && v.Cancel == "" && v.Session != "" {
			// A child the host started has no observation to carry its
			// reference, so it travels under subsessions on the next
			// step, as a custom entry does (RFC 0001, Projections/ATIF,
			// since 0.19).
			rec := map[string]any{"entry_id": v.ID, "spawn_id": v.SpawnID, "session": v.Session}
			for _, m := range [][2]string{{"url", v.URL}, {"task", v.Task}, {"context", v.Context}} {
				if m[1] != "" {
					rec[m[0]] = m[1]
				}
			}
			copyUnknown(rec, v.Unknown)
			b.spawns = append(b.spawns, &spawnRec{link: v, rec: rec})
			b.pendingSubs = append(b.pendingSubs, rec)
			break
		}
		b.links = append(b.links, v)
	case *agentsession.RunEntry:
		b.runEntry(v)
	case *agentsession.DispatchEntry:
		rec := map[string]any{"entry_id": v.ID}
		if v.IdempotencyKey != "" {
			rec["idempotency_key"] = v.IdempotencyKey
		}
		copyUnknown(rec, v.Unknown)
		// The first hand-off stays under "dispatch", as a call handed
		// over once has always been written; a call run again lists
		// every hand-off, so the count survives the projection.
		call := b.callExtra(v.CallID)
		list, _ := call["dispatches"].([]any)
		first, again := call["dispatch"]
		switch {
		case !again:
			call["dispatch"] = rec
		case len(list) == 0:
			call["dispatches"] = []any{first, rec}
		default:
			call["dispatches"] = append(list, rec)
		}
	case *agentsession.DecisionEntry:
		rec := map[string]any{"entry_id": v.ID, "verdict": v.Verdict}
		if v.By != "" {
			rec["by"] = v.By
		}
		if v.Reason != "" {
			rec["reason"] = v.Reason
		}
		if len(v.Args) > 0 {
			rec["args"] = json.RawMessage(v.Args)
		}
		if v.Withdrawn {
			rec["withdrawn"] = true
		}
		copyUnknown(rec, v.Unknown)
		call := b.callExtra(v.CallID)
		list, _ := call["decisions"].([]any)
		call["decisions"] = append(list, rec)
	case *agentsession.ResultEntry:
		// A call's result travels with its call, as its dispatches do.
		rec := map[string]any{"entry_id": v.ID, "ts": v.Timestamp.UTC().Format(time.RFC3339Nano)}
		if v.Failed {
			rec["failed"] = true
		}
		if v.Trust != nil {
			rec["trust"] = v.Trust
		}
		copyUnknown(rec, v.Unknown)
		b.callExtra(v.CallID)["result"] = rec
		b.results = append(b.results, resultRecord{rec: rec, e: v})
	case *agentsession.QueuedEntry:
		rec := map[string]any{"entry_id": v.ID, "mode": v.Mode, "item": rawItem(v.Item)}
		if v.Trigger != nil {
			rec["trigger"] = v.Trigger
		}
		if v.Ref != "" {
			rec["ref"] = v.Ref
		}
		if v.Deliver {
			rec["deliver"] = true
		}
		// The input's own members (0.21), as the entry writes them.
		if v.Visible != nil {
			rec["visible"] = *v.Visible
		}
		if v.Trust != nil {
			rec["trust"] = v.Trust
		}
		if v.InstructionsPart != nil {
			rec["instructions_part"] = v.InstructionsPart
		} else if v.InstructionsLayers != nil {
			rec["instructions_part"] = v.InstructionsLayers
		}
		copyUnknown(rec, v.Unknown)
		b.addPendingList(ExtraQueued, rec)
	case *agentsession.UnknownEntry:
		b.addPendingList("extensions", json.RawMessage(v.Raw))
	default:
		return fmt.Errorf("export: unhandled entry type %T", e)
	}
	return nil
}

func (b *builder) item(e *agentsession.ItemEntry) error {
	taken := e.CopiedFrom != nil
	if taken && isModelOutput(e.Item) {
		// Copied model output that follows one another forms one step,
		// whatever response it names: no response of this path made it.
		if b.group != nil && !b.group.taken {
			b.flushGroup(nil)
		}
		if b.group == nil {
			b.group = &agentGroup{copied: b.copied, taken: true}
		}
		b.group.entries = append(b.group.entries, e)
		return nil
	}
	if e.ResponseID != "" || isModelOutput(e.Item) {
		if b.group != nil && (b.group.taken || b.group.responseID != "" && e.ResponseID != "" && b.group.responseID != e.ResponseID) {
			b.flushGroup(nil)
		}
		if b.group == nil {
			b.group = &agentGroup{responseID: e.ResponseID, copied: b.copied}
		}
		if b.group.responseID == "" {
			b.group.responseID = e.ResponseID
		}
		b.group.entries = append(b.group.entries, e)
		return nil
	}
	b.flushGroup(nil)
	switch v := e.Item.(type) {
	case *openresponses.Message:
		source := atif.SourceUser
		if v.Role != openresponses.RoleUser {
			source = atif.SourceSystem
		}
		step := atif.Step{Source: source, Message: messageContent(v, b.side), Extra: b.itemExtra(e)}
		if v.Role != openresponses.RoleUser {
			step.Extra["role"] = string(v.Role)
		}
		if taken {
			step.IsCopiedContext = atif.Ptr(true)
		}
		b.addStep(step, e)
	case *openresponses.FunctionCallOutput:
		if b.outputs == nil {
			b.outputs = map[string]bool{}
		}
		// A second output of a call, its late output (0.26), is a step
		// of its own at its place on the path: attached to its call's
		// step it would move before the items between them. The first
		// output of each call made, one id repeated in an old file
		// included, goes to the call's step.
		answered := b.answered[v.CallID]
		if b.answered == nil {
			b.answered = map[string]bool{}
		}
		b.answered[v.CallID] = true
		b.outputs[v.CallID] = true
		if len(e.Parents) > 0 {
			// Where the answer came from, which the subsession
			// reference needs and which nothing else on the path says.
			b.callFrom[v.CallID] = e.Parents
		}
		idx, ok := b.callStep[v.CallID]
		if ok && !answered && b.doc.Steps[idx].Source == atif.SourceAgent {
			step := &b.doc.Steps[idx]
			if step.Observation == nil {
				step.Observation = &atif.Observation{}
			}
			extra := b.itemExtra(e)
			// The output's own entry, as a step names the entry it
			// was built from, so a reader finds its envelope.
			agentSessionExtra(extra)["entry_id"] = e.ID
			step.Observation.Results = append(step.Observation.Results, atif.ObservationResult{
				SourceCallID: v.CallID,
				Content:      outputContent(v.Output, b.side),
				Extra:        extra,
			})
			b.stepByEntry[e.ID] = idx
			b.stepFrom[idx] = append(b.stepFrom[idx], e)
			return nil
		}
		// An output that is not the first of its call's step: a system
		// step so the document still validates. A late output is
		// labelled as what it is and not as an orphan.
		_, isLate := agentsession.LateOf(v)
		step := atif.Step{
			Source:      atif.SourceSystem,
			Message:     atif.Text(""),
			Observation: &atif.Observation{Results: []atif.ObservationResult{{Content: outputContent(v.Output, b.side)}}},
			Extra:       b.itemExtra(e),
		}
		if isLate && ok {
			step.Extra["late_call_id"] = v.CallID
		} else {
			step.Extra["orphan_call_id"] = v.CallID
		}
		if taken {
			step.IsCopiedContext = atif.Ptr(true)
		}
		b.addStep(step, e)
	default:
		// Extension items, item references and anything else that is
		// not model output: a system step by the item's role if it
		// declares one.
		step := atif.Step{Source: atif.SourceSystem, Message: atif.Text(itemText(v)), Extra: b.itemExtra(e)}
		step.Extra["item_type"] = v.ItemType()
		if taken {
			step.IsCopiedContext = atif.Ptr(true)
		}
		if u, ok := v.(*openresponses.UnknownItem); ok {
			var probe struct {
				Role string `json:"role"`
			}
			_ = json.Unmarshal(u.Raw, &probe)
			if probe.Role == string(openresponses.RoleUser) {
				step.Source = atif.SourceUser
			}
		}
		b.addStep(step, e)
	}
	return nil
}

// itemExtra is the extra block of a step built from one item entry.
func (b *builder) itemExtra(e *agentsession.ItemEntry) map[string]any {
	or := map[string]any{"item": rawItem(e.Item)}
	if sent, ok := b.sent[e.ID]; ok {
		or["sent"] = rawItem(sent)
	}
	extra := map[string]any{ExtraOpenResponses: or}
	if !e.IsVisible() {
		extra["visible"] = false
	}
	if e.Source != nil {
		extra["source"] = e.Source
	}
	if e.QueuedFrom != "" {
		extra["queued_from"] = e.QueuedFrom
	}
	if reason, ok := b.omitted[e.ID]; ok {
		extra[ExtraOmitted] = []map[string]any{{"entry_id": e.ID, "reason": reason}}
	}
	if e.Failed {
		agentSessionExtra(extra)["failed"] = true
	}
	if e.FromLink != "" {
		agentSessionExtra(extra)["from_link"] = e.FromLink
	}
	if e.CopiedFrom != nil {
		// A list, as on a step made of several copied items.
		agentSessionExtra(extra)["copied_from"] = []any{e.CopiedFrom}
	}
	if e.Trust != nil {
		agentSessionExtra(extra)["trust"] = e.Trust
	}
	if e.InstructionsPart != nil {
		// A composed layer, which a reader tells from a person's input.
		agentSessionExtra(extra)["instructions_part"] = e.InstructionsPart
	} else if e.InstructionsLayers != nil {
		// Several, as written: a list in the message's order (0.18).
		agentSessionExtra(extra)["instructions_part"] = e.InstructionsLayers
	}
	if p := b.presented[e.ID]; p != nil {
		// The step holds the item as it happened; what was sent in its
		// place, or that nothing was, is the presentation's.
		agentSessionExtra(extra)["presented_by"] = presentationRecord(p)
	}
	if r := b.replaced[e.ID]; len(r) > 0 {
		agentSessionExtra(extra)[ExtraReplaced] = r
	}
	return copyUnknown(extra, e.Unknown)
}

// flushGroup emits the agent step for the open group, with the response
// entry when it has arrived.
func (b *builder) flushGroup(resp *agentsession.ResponseEntry) {
	g := b.group
	b.group = nil
	if g == nil && resp == nil {
		return
	}
	if g == nil {
		g = &agentGroup{responseID: resp.ResponseID, copied: b.copied}
	}
	if resp != nil && (g.taken || g.responseID != "" && g.responseID != resp.ResponseID) {
		// The group belongs to another call, or to none of this path's;
		// close it on its own first.
		b.flushGroupItems(g, nil)
		g = &agentGroup{responseID: resp.ResponseID, copied: b.copied}
	}
	b.flushGroupItems(g, resp)
}

// modelName is the name the document reports for a model, which
// Options.ModelName overrides.
func (b *builder) modelName(model string) string {
	if b.opts.ModelName != "" {
		return b.opts.ModelName
	}
	return model
}

// inForce is the settings a step at this point ran under: inside the
// kept window after a compaction the window's, else the context's.
func (b *builder) inForce(copied bool) agentsession.Settings {
	if copied {
		return b.window
	}
	return b.settings
}

// settingsBefore replays the settings over a root-first path up to the
// entry firstKept, exclusive, with the context algorithm's rule: a
// config applies and a compaction resets to its checkpoint. It is what
// a call at the start of the kept window ran under. Without a path, or
// with one that does not hold the entry, it is fallback.
func settingsBefore(path []agentsession.Entry, firstKept string, fallback agentsession.Settings) agentsession.Settings {
	var settings agentsession.Settings
	for _, e := range path {
		if e.Base().ID == firstKept {
			return settings
		}
		switch v := e.(type) {
		case *agentsession.ConfigEntry:
			settings = settings.Apply(v)
		case *agentsession.CompactionEntry:
			settings = v.Config
		}
	}
	return fallback
}

func (b *builder) flushGroupItems(g *agentGroup, resp *agentsession.ResponseEntry) {
	settings := b.inForce(g.copied)
	// A response that took retries says so in attempts, which is what
	// llm_call_count counts; without a response entry there was one call.
	calls := 1
	if resp != nil {
		calls = resp.Calls()
	}
	step := atif.Step{Source: atif.SourceAgent, ModelName: b.modelName(settings.Model), LLMCallCount: atif.Ptr(calls)}
	if g.taken {
		// Another session's model output: no model call of this path,
		// so no model, no call count and no metrics.
		step.ModelName, step.LLMCallCount, resp = "", nil, nil
		step.IsCopiedContext = atif.Ptr(true)
	}
	if g.copied {
		// Marked from the group, not from where the flush happens: a
		// group the first entry after the compaction flushes is still
		// copied context.
		step.IsCopiedContext = atif.Ptr(true)
	}
	if settings.Reasoning.Effort != "" {
		step.ReasoningEffort = string(settings.Reasoning.Effort)
	}
	var (
		texts     []string
		parts     []atif.ContentPart
		mixed     bool
		reasoning []string
		phases    []string
		raws      = []json.RawMessage{}
		ids       []string
	)
	for _, e := range g.entries {
		raws = append(raws, rawItem(e.Item))
		ids = append(ids, e.ID)
		switch v := e.Item.(type) {
		case *openresponses.Message:
			c := messageContent(v, b.side)
			if c.Parts != nil {
				mixed = true
				parts = append(parts, c.Parts...)
			} else {
				texts = append(texts, c.Text)
				parts = append(parts, atif.ContentPart{Type: atif.PartText, Text: c.Text})
			}
			if v.Phase != "" {
				phases = append(phases, string(v.Phase))
			}
		case *openresponses.ReasoningItem:
			if t := v.Content.Text(); t != "" {
				reasoning = append(reasoning, t)
			} else if t := v.Summary.Text(); t != "" {
				reasoning = append(reasoning, t)
			}
		case *openresponses.FunctionCall:
			step.ToolCalls = append(step.ToolCalls, atif.ToolCall{
				ToolCallID:   v.CallID,
				FunctionName: v.Name,
				Arguments:    parseArguments(v.Arguments),
			})
		}
	}
	if mixed {
		step.Message = atif.Content{Parts: parts}
	} else {
		step.Message = atif.Text(strings.Join(texts, "\n"))
	}
	step.ReasoningContent = strings.Join(reasoning, "\n")
	or := map[string]any{"items": raws}
	step.Extra = map[string]any{ExtraOpenResponses: or}
	if len(phases) > 0 {
		step.Extra["phases"] = phases
	}
	if len(ids) > 0 {
		step.Extra["item_entry_ids"] = ids
	}
	trusts := make([]*agentsession.Trust, 0, len(g.entries))
	for _, e := range g.entries {
		trusts = append(trusts, e.Trust)
	}
	if t := agentsession.UnionTrust(trusts...); t != nil {
		agentSessionExtra(step.Extra)["trust"] = t
	}
	if g.taken {
		from := make([]any, 0, len(g.entries))
		for _, e := range g.entries {
			from = append(from, e.CopiedFrom)
		}
		agentSessionExtra(step.Extra)["copied_from"] = from
	}
	var left []map[string]any
	for _, e := range g.entries {
		if reason, ok := b.omitted[e.ID]; ok {
			left = append(left, map[string]any{"entry_id": e.ID, "reason": reason})
		}
	}
	if len(left) > 0 {
		step.Extra[ExtraOmitted] = left
	}
	var sent []any
	for _, e := range g.entries {
		sent = append(sent, b.replaced[e.ID]...)
	}
	if len(sent) > 0 {
		agentSessionExtra(step.Extra)[ExtraReplaced] = sent
	}
	if resp != nil {
		omitted, replaced := b.requestRecords(resp)
		if len(omitted) > 0 {
			agentSessionExtra(step.Extra)[ExtraRequestOmitted] = omitted
		}
		if len(replaced) > 0 {
			agentSessionExtra(step.Extra)[ExtraRequestReplaced] = replaced
		}
	}
	for _, e := range g.entries {
		copyUnknown(step.Extra, e.Unknown)
	}
	var anchor agentsession.Entry
	if len(g.entries) > 0 {
		anchor = g.entries[0]
	}
	if resp != nil {
		anchor = resp
		or["response"] = responseBody(resp)
		wire := settings.Model
		if resp.Model != "" {
			wire = resp.Model
			step.ModelName = b.modelName(resp.Model)
		}
		step.Timestamp = resp.Timestamp.UTC().Format(time.RFC3339Nano)
		if resp.Usage != nil {
			u := resp.Usage
			step.Metrics = &atif.Metrics{
				PromptTokens:     atif.Ptr(u.InputTokens),
				CompletionTokens: atif.Ptr(u.OutputTokens),
				CachedTokens:     atif.Ptr(u.InputTokensDetails.CachedTokens),
			}
			if u.OutputTokensDetails.ReasoningTokens > 0 {
				step.Metrics.Extra = map[string]any{"reasoning_tokens": u.OutputTokensDetails.ReasoningTokens}
			}
			// Priced by the model the request was sent with, not by the
			// name Options.ModelName reports it under.
			if usd, ok := b.costOf(resp.ID, wire, *u); ok {
				step.Metrics.CostUSD = atif.Ptr(usd)
				b.cost += usd
				b.hasCost = true
			} else {
				b.unpriced++
			}
			b.prompt += u.InputTokens
			b.completion += u.OutputTokens
			b.cached += u.InputTokensDetails.CachedTokens
		}
		if resp.Status != "" && resp.Status != openresponses.ResponseStatusCompleted {
			step.Extra["status"] = string(resp.Status)
		}
		if resp.Error != nil {
			step.Extra["error"] = resp.Error
		}
		if resp.Incomplete != nil {
			step.Extra["incomplete"] = resp.Incomplete.Reason
		}
		if resp.LatencyMS > 0 {
			step.Extra["latency_ms"] = resp.LatencyMS
		}
	} else if g.responseID != "" {
		step.Extra["response_id"] = g.responseID
	}
	if resp != nil {
		copyUnknown(step.Extra, resp.Unknown)
	}
	var usage *openresponses.Usage
	if resp != nil {
		usage = resp.Usage
	}
	if lp := stepLogprobs(g.entries, usage); lp != nil {
		if step.Metrics == nil {
			step.Metrics = &atif.Metrics{}
		}
		step.Metrics.Logprobs = lp
	}
	if anchor == nil {
		return
	}
	idx := b.addStep(step, anchor)
	for _, e := range g.entries {
		b.stepByEntry[e.ID] = idx
		if e != anchor {
			b.stepFrom[idx] = append(b.stepFrom[idx], e)
		}
		if fc, ok := e.Item.(*openresponses.FunctionCall); ok {
			b.callStep[fc.CallID] = idx
			delete(b.answered, fc.CallID)
		}
	}
}

// stepLogprobs is a step's metrics.logprobs: the logprob of each
// output_text token, in item order and then part order, the order the
// step's message is built in. ATIF gives one per completion token, so
// it is filled only when the record covers every one: each item is a
// message, each of its parts an output_text carrying logprobs, and no
// token went to reasoning. Otherwise it is nil, and the raw items under
// extra keep whatever logprobs there are. An output_text with no text
// carries no tokens, so it needs none. Coverage is judged part by part;
// the count is not checked against usage.output_tokens.
func stepLogprobs(entries []*agentsession.ItemEntry, usage *openresponses.Usage) []float64 {
	if usage != nil && usage.OutputTokensDetails.ReasoningTokens != 0 {
		return nil
	}
	var out []float64
	for _, e := range entries {
		m, ok := e.Item.(*openresponses.Message)
		if !ok {
			return nil
		}
		for _, p := range m.Content {
			t, ok := p.(*openresponses.OutputText)
			if !ok || len(t.Logprobs) == 0 && t.Text != "" {
				return nil
			}
			for _, lp := range t.Logprobs {
				out = append(out, lp.Logprob)
			}
		}
	}
	return out
}

// addStep appends a step built from entry, numbering it, stamping it
// with the entry's ID and time, marking copied context and attaching
// pending extras. It returns the step's index.
func (b *builder) addStep(step atif.Step, e agentsession.Entry) int {
	step.StepID = len(b.doc.Steps) + 1
	if step.Timestamp == "" {
		step.Timestamp = e.Base().Timestamp.UTC().Format(time.RFC3339Nano)
	}
	if step.Extra == nil {
		step.Extra = map[string]any{}
	}
	agentSessionExtra(step.Extra)["entry_id"] = e.Base().ID
	if b.copied && step.IsCopiedContext == nil {
		step.IsCopiedContext = atif.Ptr(true)
	}
	for k, v := range b.pending {
		step.Extra[k] = v
	}
	b.pending = nil
	if len(b.pendingSubs) > 0 {
		agentSessionExtra(step.Extra)["subsessions"] = b.pendingSubs
		b.pendingSubs = nil
	}
	b.doc.Steps = append(b.doc.Steps, step)
	idx := len(b.doc.Steps) - 1
	b.stepByEntry[e.Base().ID] = idx
	b.stepFrom[idx] = append(b.stepFrom[idx], e)
	return idx
}

func (b *builder) addPending(key string, v any) {
	if b.pending == nil {
		b.pending = map[string]any{}
	}
	b.pending[key] = v
}

func (b *builder) addPendingList(key string, v any) {
	if b.pending == nil {
		b.pending = map[string]any{}
	}
	list, _ := b.pending[key].([]any)
	b.pending[key] = append(list, v)
}

func (b *builder) rootExtra() map[string]any {
	if b.doc.Extra == nil {
		b.doc.Extra = map[string]any{}
	}
	return b.doc.Extra
}

// foldUsage records what a fold cost. ATIF allows metrics on agent
// steps only, and a compaction or branch summary is a system step, so
// the usage rides under "usage" in the step's extra, priced under
// "cost_usd" when a price source is configured, and both are added to
// the document's totals. Without this a compacting agent reports a
// fraction of what it spent.
func (b *builder) foldUsage(entryID string, extra map[string]any, model string, u *openresponses.Usage) {
	if u == nil {
		return
	}
	extra["usage"] = u
	if usd, ok := b.costOf(entryID, model, *u); ok {
		extra["cost_usd"] = usd
		b.cost += usd
		b.hasCost = true
	} else {
		b.unpriced++
	}
	b.prompt += u.InputTokens
	b.completion += u.OutputTokens
	b.cached += u.InputTokensDetails.CachedTokens
}

// runEntry records a run start under ExtraRun on the next step, and a
// run end on the record its start opened. The record is a map shared
// with the step or root that holds it, so the end's members land
// where the start's did.
func (b *builder) runEntry(r *agentsession.RunEntry) {
	if r.IsStart() {
		rec := map[string]any{"run_id": r.RunID, "source": r.Source, "start_entry_id": r.ID}
		if r.Ref != "" {
			rec["trigger"] = r.Ref
		}
		if r.Trigger != nil {
			// "trigger" has carried the start's ref since before the
			// structured form existed, so the parts sit beside it.
			rec["trigger_parts"] = r.Trigger
		}
		copyUnknown(rec, r.Unknown)
		b.currentRun = rec
		b.addPendingList(ExtraRun, rec)
		return
	}
	rec := b.currentRun
	if rec == nil || rec["run_id"] != r.RunID {
		// An end without its start on this path: record it on its own.
		rec = map[string]any{"run_id": r.RunID}
		b.addPendingList(ExtraRun, rec)
	}
	rec["reason"] = r.Reason
	rec["end_entry_id"] = r.ID
	if r.Ref != "" {
		rec["cause"] = r.Ref
	}
	pending := make([]any, 0, len(r.Pending))
	for _, id := range r.Pending {
		pending = append(pending, id)
	}
	rec["pending"] = pending
	copyUnknown(rec, r.Unknown)
	b.currentRun = nil
}

// callExtra returns the record for a call under ExtraCalls in the
// extra of the agent step that produced it, creating it on first use.
// A call whose step is not on this path gets a record in the root
// extra instead.
func (b *builder) callExtra(callID string) map[string]any {
	var extra map[string]any
	if idx, ok := b.callStep[callID]; ok {
		extra = b.doc.Steps[idx].Extra
	} else {
		extra = b.rootExtra()
	}
	calls, _ := extra[ExtraCalls].(map[string]any)
	if calls == nil {
		calls = map[string]any{}
		extra[ExtraCalls] = calls
	}
	rec, _ := calls[callID].(map[string]any)
	if rec == nil {
		rec = map[string]any{}
		calls[callID] = rec
	}
	return rec
}

func (b *builder) outcome(o *agentsession.OutcomeEntry) {
	rec := map[string]any{"kind": o.Kind, "entry_id": o.ID}
	if o.Target != "" {
		rec["target"] = o.Target
	}
	if o.Score != nil {
		rec["score"] = *o.Score
	}
	if o.Pass != nil {
		rec["pass"] = *o.Pass
	}
	if o.Label != "" {
		rec["label"] = o.Label
	}
	if len(o.Details) > 0 {
		rec["details"] = json.RawMessage(o.Details)
	}
	copyUnknown(rec, o.Unknown)
	if b.doc.FinalMetrics == nil {
		b.doc.FinalMetrics = &atif.FinalMetrics{}
	}
	if b.doc.FinalMetrics.Extra == nil {
		b.doc.FinalMetrics.Extra = map[string]any{}
	}
	list, _ := b.doc.FinalMetrics.Extra[ExtraOutcome].([]any)
	b.doc.FinalMetrics.Extra[ExtraOutcome] = append(list, rec)
	if idx, ok := b.stepByEntry[o.Target]; ok {
		step := &b.doc.Steps[idx]
		list, _ := step.Extra[ExtraOutcome].([]any)
		step.Extra[ExtraOutcome] = append(list, rec)
	}
}

// finish writes the root extras, final metrics, subagent links and
// anything still pending.
func (b *builder) finish() {
	for _, r := range b.results {
		if !b.outputs[r.e.CallID] {
			r.rec["item"] = rawItem(r.e.Item)
		}
	}
	b.markRedacted()
	root := b.rootExtra()
	root[ExtraOpenResponses] = map[string]any{"payload": b.t.Header.Payload}
	as := map[string]any{"format": b.t.Header.Format, "leaf": b.t.LeafID}
	if b.t.Header.CWD != "" {
		as["cwd"] = b.t.Header.CWD
	}
	if b.t.Header.ParentSession != "" {
		as["parent_session"] = b.t.Header.ParentSession
	}
	if b.t.Header.SpawnedBy != "" {
		as["spawned_by"] = b.t.Header.SpawnedBy
	}
	if len(b.t.Header.Records) > 0 {
		as["records"] = b.t.Header.Records
	}
	if b.t.Header.Media == agentsession.MediaSidecar {
		// Which strings are references (0.21): a converter restores the
		// header's media from it, and a writer of the document's files
		// copies blobs for a sidecar session alone.
		as["media"] = agentsession.MediaSidecar
	}
	if b.t.Header.Redacted {
		as["redacted"] = true
	}
	if from := b.t.Header.RedactedFrom; from != nil {
		as["redacted_from"] = redactedFrom(from)
	}
	if b.t.Name != "" {
		as["name"] = b.t.Name
	}
	if len(b.t.Labels) > 0 {
		as["labels"] = b.t.Labels
	}
	if b.t.Main {
		as["main"] = true
	}
	if entries := b.entryRecords(); len(entries) > 0 {
		as[ExtraEntries] = entries
	}
	if len(b.pendingSubs) > 0 {
		as["subsessions"] = b.pendingSubs
		b.pendingSubs = nil
	}
	// The path's trust, an instructions part's labels among them, which
	// otherwise travel only in a config's body under entries.
	path := b.t.Path
	if len(path) == 0 {
		path = b.t.Context.Entries
	}
	if t := agentsession.PathTrust(path); t != nil {
		as["trust"] = t
	}
	root[ExtraAgentSession] = as
	if len(b.t.PreferredOver) > 0 {
		root[ExtraPreferredOver] = b.t.PreferredOver
	}
	if b.t.AbandonedAt != "" {
		root[ExtraAbandonedAt] = b.t.AbandonedAt
	}
	for k, v := range b.pending {
		root[k] = v
	}
	b.pending = nil
	b.subsessions()

	if b.doc.FinalMetrics == nil {
		b.doc.FinalMetrics = &atif.FinalMetrics{}
	}
	calls, hidden := b.pathTotals()
	fm := b.doc.FinalMetrics
	fm.TotalPromptTokens = atif.Ptr(b.prompt)
	fm.TotalCompletionTokens = atif.Ptr(b.completion)
	fm.TotalCachedTokens = atif.Ptr(b.cached)
	fm.TotalSteps = atif.Ptr(calls)
	// ATIF's total_cost_usd includes subagents, where the token totals
	// and total_steps are the steps': the delegated work is added to the
	// path's cost as RFC 0001's link rule counts it, each session once
	// over the union of the paths its links name.
	var costNotes []string
	if b.hasCost {
		priced, excluded, resumed := b.delegatedCost()
		fm.TotalCostUSD = atif.Ptr(b.cost)
		if priced > 0 {
			costNotes = append(costNotes, fmt.Sprintf("total_cost_usd includes the cost of %d delegated session(s), each counted once; the token totals and total_steps are this path's alone.", priced))
		}
		if resumed > 0 {
			costNotes = append(costNotes, fmt.Sprintf("%d delegated session(s) are counted at the leaf a resume takes, since no output named one.", resumed))
		}
		if excluded > 0 {
			costNotes = append(costNotes, fmt.Sprintf("total_cost_usd excludes %d delegated session(s) not read or not priced.", excluded))
		}
		if b.unpriced > 0 {
			costNotes = append(costNotes, fmt.Sprintf("total_cost_usd excludes %d model call(s) of this path the price source could not price.", b.unpriced))
		}
	}
	// total_steps is the path's model calls, which a reader can count
	// in the path and check against the document; it is not the number
	// of steps, since a user turn is a step and no model call and a
	// fold's calls are model calls and no step, and ATIF has the notes
	// say so when the two differ. The steps are the context after
	// compaction, so when a fold left model calls out of them the note
	// says how many.
	var notes []string
	if calls != len(b.doc.Steps) {
		notes = append(notes, fmt.Sprintf("total_steps counts the path's %d model call(s), each response's attempts, folds, branch summaries and calls recorded with their usage alone, and not its %d steps.", calls, len(b.doc.Steps)))
	}
	if hidden > 0 {
		notes = append(notes, fmt.Sprintf("The steps are the context after compaction and leave out %d model call(s) that were folded away; final_metrics totals the whole path.", hidden))
	}
	if b.split > 0 {
		notes = append(notes, fmt.Sprintf("%d session(s) the host started were counted on more than one branch, or at an entry they do not hold, and are embedded at the branch with the most of the entries counted; child_leaves_left_out in the reference names the others.", b.split))
	}
	notes = append(notes, costNotes...)
	if len(notes) > 0 {
		note := strings.Join(notes, " ")
		if b.doc.Notes != "" {
			note = b.doc.Notes + "\n" + note
		}
		b.doc.Notes = note
	}
}

// entryRecords is the root's ExtraEntries: for each entry the document
// maps, by its id, its type, ts, parent and parents and its history
// members, as the entry writes them, and under "body" every other member
// but an item's item, which its step carries, and of a response, whose
// body its step carries whole: so a converter can rebuild every entry to
// its id (RFC 0001, Projections/ATIF, 0.17), an item of an agent step
// too, whose step merges its items' trust and undefined members.
func (b *builder) entryRecords() map[string]any {
	out := make(map[string]any, len(b.mapped))
	for _, e := range b.mapped {
		data, err := agentsession.MarshalEntry(e)
		if err != nil {
			continue
		}
		var all map[string]json.RawMessage
		if json.Unmarshal(data, &all) != nil {
			continue
		}
		rec := map[string]any{}
		body := map[string]json.RawMessage{}
		for k, v := range all {
			switch {
			case k == "id":
			case k == "type" || k == "ts" || k == "parent" || k == "parents" || agentsession.IsHistoryMember(k):
				rec[k] = v
			default:
				body[k] = v
			}
		}
		switch e.(type) {
		case *agentsession.ResponseEntry:
		case *agentsession.ItemEntry:
			delete(body, "item")
			if len(body) > 0 {
				rec["body"] = body
			}
		default:
			if len(body) > 0 {
				rec["body"] = body
			}
		}
		out[e.Base().ID] = rec
	}
	return out
}

// delegatedCost adds to the path's cost the cost of the work it
// delegated, by [agentsession.DelegatedWork] over the resolver: each
// child once, at the model that served each call. It returns how many
// children it priced, how many it left out, unread or held elsewhere or
// with a call recording usage it could not price, and how many it
// counted at a resume leaf for want of one named.
func (b *builder) delegatedCost() (priced, excluded, resumed int) {
	resolve := b.opts.Subsessions
	if resolve == nil {
		resolve = func(string) (*agentsession.Session, error) { return nil, nil }
	}
	path := b.t.Path
	if len(path) == 0 {
		path = b.t.Context.Entries
	}
	children, unread := agentsession.DelegatedWork(path, resolve)
	excluded = len(unread)
	var walk func([]agentsession.Delegated)
	walk = func(ds []agentsession.Delegated) {
		for _, d := range ds {
			// A child is counted when every call of it that records usage
			// is priced, and left out whole otherwise, since its priced
			// calls alone would understate it (RFC 0001, link, 0.18). A
			// call recording no usage adds nothing, as on the path, so a
			// child with no calls counts as 0.
			var usd float64
			whole := true
			for _, c := range d.Calls {
				if c.Usage == nil {
					continue
				}
				v, ok := b.costOf(c.Entry.Base().ID, c.Model, *c.Usage)
				if !ok {
					whole = false
					break
				}
				usd += v
			}
			if whole {
				b.cost += usd
				priced++
			} else {
				excluded++
			}
			// The resume leaf of a host-started child is counted beside
			// the entries named, and stands for one only when it is alone.
			unnamed := func(l agentsession.DelegatedLeaf) bool { return !l.Named }
			if slices.ContainsFunc(d.Leaves, unnamed) && (d.Link.CallID != "" || len(d.Leaves) == 1) {
				resumed++
			}
			walk(d.Children)
		}
	}
	walk(children)
	return priced, excluded, resumed
}

// redactedFrom is a redacted session's redacted_from as the root
// extra carries it: the object the header holds, the original's
// session and the profile with the members a redaction recorded about
// itself as written, so a document published from a redacted session
// links back to its original as the session file does. A typed member
// wins over an Extra one of the same name, which the header could not
// have written either.
func redactedFrom(from *agentsession.RedactedFrom) map[string]any {
	out := make(map[string]any, len(from.Extra)+2)
	for k, v := range from.Extra {
		out[k] = v
	}
	out["session"] = from.Session
	if from.Profile != "" {
		out["profile"] = from.Profile
	}
	return out
}

// markRedacted records, under each step's extra.agentsession, the
// redacted member of the entries it was built from, written as each
// entry writes it, so a reader tells the steps a redaction made from
// the steps appended natively: "redacted" is that of the entry
// entry_id names, and a step built from more than one entry, an agent
// step from its items, its response and the outputs observed in it,
// carries "redacted_entries", an object from the ID of each of those
// entries that is redacted, entry_id's among them, to its member. A
// step built from native entries alone carries neither.
func (b *builder) markRedacted() {
	for idx, from := range b.stepFrom {
		as, ok := b.doc.Steps[idx].Extra[ExtraAgentSession].(map[string]any)
		if !ok {
			continue
		}
		each := map[string]any{}
		for _, e := range from {
			spans, ok := agentsession.RedactedOf(e)
			if !ok {
				continue
			}
			raw, _ := json.Marshal(spans) // a Span always encodes
			each[e.Base().ID] = json.RawMessage(raw)
		}
		if v, ok := each[as["entry_id"].(string)]; ok {
			as["redacted"] = v
		}
		if len(from) > 1 && len(each) > 0 {
			as["redacted_entries"] = each
		}
	}
}

// pathTotals replaces the totals accumulated from the steps with the
// totals of the whole path, and returns the number of model calls the
// path holds and how many of them the document does not show. A
// document's steps are the context after compaction, so a run that
// folded is described by its last summary and what followed; its cost
// is not, or a leaderboard reads the tail's cost as the run's. The
// model calls are what [agentsession.ModelCalls] says. For a Trajectory built without
// a Path, whose context is all there is, the totals the steps
// accumulated stand and the calls are counted in the context.
func (b *builder) pathTotals() (calls, hidden int) {
	if len(b.t.Path) == 0 {
		for _, c := range agentsession.ModelCalls(b.t.Context.Entries) {
			calls += c.Calls
		}
		return calls, 0
	}
	inContext := make(map[string]bool, len(b.t.Context.Entries))
	for _, e := range b.t.Context.Entries {
		inContext[e.Base().ID] = true
	}
	b.prompt, b.completion, b.cached, b.cost, b.hasCost, b.unpriced = 0, 0, 0, 0, false, 0
	// Each call is priced at the model that served it, or the one in
	// force: the same replay the steps use, so the two agree.
	for _, c := range agentsession.ModelCalls(b.t.Path) {
		calls += c.Calls
		if !inContext[c.Entry.Base().ID] {
			hidden += c.Calls
		}
		u := c.Usage
		if u == nil {
			continue
		}
		b.prompt += u.InputTokens
		b.completion += u.OutputTokens
		b.cached += u.InputTokensDetails.CachedTokens
		if usd, ok := b.costOf(c.Entry.Base().ID, c.Model, *u); ok {
			b.cost += usd
			b.hasCost = true
		} else {
			b.unpriced++
		}
	}
	return calls, hidden
}

// subsessions resolves link entries: a subsession is embedded and
// referenced from the observation of the call that spawned it; other
// links are recorded in the root extra.
func (b *builder) subsessions() {
	var others []any
	for _, l := range b.links {
		rec := map[string]any{"rel": l.Rel, "session": l.Session, "entry_id": l.ID}
		if l.CallID != "" {
			rec["call_id"] = l.CallID
		}
		if l.SpawnID != "" {
			rec["spawn_id"] = l.SpawnID // a cancel notice of a host-started child
		}
		if l.Target != "" {
			rec["target"] = l.Target
		}
		for _, m := range [][2]string{{"url", l.URL}, {"task", l.Task}, {"context", l.Context}, {"cancel", l.Cancel}} {
			if m[1] != "" {
				rec[m[0]] = m[1]
			}
		}
		copyUnknown(rec, l.Unknown)
		// A callee in another system has no trajectory here to embed,
		// and a cancel notice repeats the link it is about.
		if l.Rel != agentsession.RelSubsession || l.URL != "" || l.Cancel != "" || l.Session == "" {
			others = append(others, rec)
			continue
		}
		ref := b.subagentRef(l, b.answeredFrom(l))
		if !b.attachRef(l.CallID, ref) {
			rec["subagent_trajectory_ref"] = ref
			others = append(others, rec)
		}
	}
	if len(others) > 0 {
		b.rootExtra()["links"] = others
	}
	for _, sp := range b.spawns {
		if sp.link.URL != "" {
			continue // in another system: no trajectory here, whatever its ID
		}
		leaf, left := b.spawnLeaf(sp)
		ref := b.subagentRef(sp.link, leaf)
		if len(left) > 0 {
			ref.Extra["child_leaves_left_out"] = left
			b.split++
		}
		sp.rec["subagent_trajectory_ref"] = ref
	}
}

// spawnLeaf chooses the path of a host-started child to embed. The cost
// counts the child to every entry named and to its resume leaf, and the
// record has one reference, to one path: the one that holds the most of
// them, the resume leaf's when others hold as many. It returns the path's
// last entry, "" for a resume leaf nothing names, and the entries that the
// path leaves out. Of a child that cannot be read it is the last named.
func (b *builder) spawnLeaf(sp *spawnRec) (leaf string, left []string) {
	var sub *agentsession.Session
	if b.opts.Subsessions != nil {
		sub, _ = b.opts.Subsessions(sp.link.Session)
	}
	if sub == nil {
		if n := len(sp.named); n > 0 {
			leaf = sp.named[n-1]
		}
		return leaf, nil
	}
	resume := sub.Leaf()
	ends := slices.DeleteFunc(slices.Clone(sp.named), func(id string) bool { return id == resume })
	if resume != "" {
		ends = append(ends, resume)
	}
	most := -1
	for _, end := range ends {
		on := map[string]bool{}
		for _, e := range sub.Path(end) {
			on[e.Base().ID] = true
		}
		out := slices.DeleteFunc(slices.Clone(ends), func(id string) bool { return on[id] })
		if held := len(ends) - len(out); held >= most {
			most, leaf, left = held, end, out
		}
	}
	if leaf == resume && !slices.Contains(sp.named, resume) {
		leaf = ""
	}
	return leaf, left
}

// subagentRef is the reference to the child a subsession link names,
// at leaf, the entry of the child the parent named in parents, or ""
// when it named none.
func (b *builder) subagentRef(l *agentsession.LinkEntry, leaf string) atif.SubagentTrajectoryRef {
	ref := atif.SubagentTrajectoryRef{SessionID: l.Session, Extra: map[string]any{"entry_id": l.ID}}
	// The link names the session; the output entry, or for a child the
	// host started an entry after the link that converges it, names the
	// point in it the work was taken from. With the second,
	// the document says which of a branched child's leaves was used;
	// without it, the projection takes the leaf a reader resuming the
	// child takes, as RFC 0001's link rule counts its cost, and says it
	// took it: child_leaf_named is false.
	if leaf != "" {
		ref.Extra["child_leaf"] = leaf
		ref.Extra["child_leaf_named"] = true
		ref.TrajectoryID = trajectoryID(l.Session, leaf)
	}
	if embedded, taken := b.embed(l.Session, leaf); embedded != nil {
		ref.TrajectoryID = embedded.TrajectoryID
		if leaf == "" {
			ref.Extra["child_leaf"] = taken
			ref.Extra["child_leaf_named"] = false
		}
	} else {
		// Nothing was embedded, and when the record named a leaf
		// no other trajectory is put in its place. trajectory_id
		// still says which leaf the record named; the path is where
		// the session's document would be, which is all a document
		// that could not load the child can offer.
		ref.TrajectoryPath = MainDocumentName(l.Session)
	}
	return ref
}

// answeredFrom returns the entry in the link's session that the call's
// output entry converged, or "" when it recorded none. An output may
// converge several predecessors — a join over more than one child —
// and it is the one naming this link's session that answered this
// link's call.
func (b *builder) answeredFrom(l *agentsession.LinkEntry) string {
	if l.CallID == "" || l.Session == "" {
		return ""
	}
	for _, r := range b.callFrom[l.CallID] {
		if r.Session == l.Session {
			return r.Entry
		}
	}
	return ""
}

// trajectoryID is the ID a document built at leaf of sessionID carries,
// which is the one [builder.embed] assigns.
func trajectoryID(sessionID, leaf string) string { return sessionID + "/" + leaf }

// embed converts a path of the subsession and adds it to the document,
// returning it, or nil when it cannot be resolved.
//
// leaf is the entry the parent recorded the answer as coming from. Given
// one, that path is embedded and no other: a record naming a leaf this
// export cannot resolve leaves the reference unembedded rather than
// quietly substituting a different path. Given "", the leaf a reader
// resuming the child takes is chosen ([agentsession.Session.Leaf], which
// a branch or a leaf label moves off the last appended entry), the
// projection choosing where the record did not say. It returns the leaf
// it embedded at.
func (b *builder) embed(sessionID, leaf string) (*atif.Trajectory, string) {
	if b.opts.Subsessions == nil {
		return nil, ""
	}
	sub, err := b.opts.Subsessions(sessionID)
	if err != nil || sub == nil {
		return nil, ""
	}
	if leaf == "" {
		leaf = sub.Leaf()
	}
	var chosen *Trajectory
	for t, err := range Trajectories(sub, b.opts.Preferences...) {
		if err == nil && t.LeafID == leaf {
			t := t
			chosen = &t
		}
	}
	if chosen == nil {
		// An entry with children, such as an answer the child was
		// continued past: its path, as At builds it.
		t, err := At(sub, leaf, b.opts.Preferences...)
		if err != nil {
			return nil, ""
		}
		chosen = &t
	}
	opts := b.opts
	opts.Redactors = nil // the parent's redactors run over the whole document
	opts.Notes = ""
	doc, err := ToATIF(*chosen, opts)
	if err != nil {
		return nil, ""
	}
	doc.TrajectoryID = trajectoryID(sessionID, chosen.LeafID)
	for _, existing := range b.doc.SubagentTrajectories {
		if existing.TrajectoryID == doc.TrajectoryID {
			return existing, chosen.LeafID
		}
	}
	b.doc.SubagentTrajectories = append(b.doc.SubagentTrajectories, doc)
	return doc, chosen.LeafID
}

// attachRef adds the ref to the observation result of callID.
func (b *builder) attachRef(callID string, ref atif.SubagentTrajectoryRef) bool {
	idx, ok := b.callStep[callID]
	if !ok {
		return false
	}
	step := &b.doc.Steps[idx]
	if step.Observation == nil {
		step.Observation = &atif.Observation{}
	}
	for i := range step.Observation.Results {
		r := &step.Observation.Results[i]
		if r.SourceCallID == callID {
			r.SubagentTrajectoryRef = append(r.SubagentTrajectoryRef, ref)
			return true
		}
	}
	step.Observation.Results = append(step.Observation.Results, atif.ObservationResult{
		SourceCallID:          callID,
		SubagentTrajectoryRef: []atif.SubagentTrajectoryRef{ref},
	})
	return true
}

// --- item helpers ---

// isModelOutput reports whether an item is something only the model
// produces, so it belongs to an agent step even without a response ID.
func isModelOutput(item openresponses.Item) bool {
	switch v := item.(type) {
	case *openresponses.Message:
		return v.Role == openresponses.RoleAssistant
	case *openresponses.ReasoningItem, *openresponses.FunctionCall:
		return true
	}
	return false
}

// rawItem returns the item's wire form.
func rawItem(item openresponses.Item) json.RawMessage {
	data, err := json.Marshal(item)
	if err != nil {
		return json.RawMessage(`null`)
	}
	return data
}

// responseBody returns the response entry without its envelope.
func responseBody(r *agentsession.ResponseEntry) json.RawMessage {
	data, err := agentsession.MarshalEntry(r)
	if err != nil {
		return json.RawMessage(`null`)
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return data
	}
	all["entry_id"] = json.RawMessage(`"` + r.ID + `"`)
	delete(all, "type")
	delete(all, "id")
	delete(all, "parent")
	out, err := json.Marshal(all)
	if err != nil {
		return data
	}
	return out
}

// itemText returns the readable text of an item.
func itemText(item openresponses.Item) string {
	switch v := item.(type) {
	case *openresponses.Message:
		return v.Text()
	case *openresponses.ReasoningItem:
		if t := v.Content.Text(); t != "" {
			return t
		}
		return v.Summary.Text()
	case *openresponses.FunctionCall:
		return v.Name + "(" + v.Arguments + ")"
	case *openresponses.FunctionCallOutput:
		return v.Output.String()
	case *openresponses.Compaction:
		return ""
	case *openresponses.ItemReference:
		return ""
	case *openresponses.UnknownItem:
		var probe struct {
			Text    string `json:"text"`
			Content any    `json:"content"`
		}
		_ = json.Unmarshal(v.Raw, &probe)
		if probe.Text != "" {
			return probe.Text
		}
		if s, ok := probe.Content.(string); ok {
			return s
		}
		return ""
	}
	return ""
}

// messageContent converts message parts: text only becomes a string,
// anything else a part list. side resolves a sidecar session's parts.
func messageContent(item openresponses.Item, side *sidecars) atif.Content {
	m, ok := item.(*openresponses.Message)
	if !ok {
		return atif.Text(itemText(item))
	}
	return contentParts(m.Content, side)
}

// outputContent converts a function call output.
func outputContent(d openresponses.FunctionCallOutputData, side *sidecars) atif.Content {
	if d.Parts == nil {
		return atif.Text(d.Text)
	}
	return contentParts(d.Parts, side)
}

// contentParts converts parts. In a sidecar session (side not nil) a
// part's URL that is a sidecar reference is rendered as the data URL of
// its blob, so a visible part never names a sidecar (RFC 0001,
// Projections, ATIF, since 0.21); text is text, whatever it quotes.
func contentParts(parts openresponses.Contents, side *sidecars) atif.Content {
	var out []atif.ContentPart
	textOnly := true
	for _, p := range parts {
		switch v := p.(type) {
		case *openresponses.InputText:
			out = append(out, atif.ContentPart{Type: atif.PartText, Text: v.Text})
		case *openresponses.OutputText:
			out = append(out, atif.ContentPart{Type: atif.PartText, Text: v.Text})
		case *openresponses.Text:
			out = append(out, atif.ContentPart{Type: atif.PartText, Text: v.Text})
		case *openresponses.Refusal:
			out = append(out, atif.ContentPart{Type: atif.PartText, Text: "[refusal] " + v.Refusal})
		case *openresponses.InputImage:
			url, _ := side.imageURL(v.ImageURL)
			ref := url
			if ref == "" {
				ref = v.FileID
			}
			mt := imageMediaType(url)
			if mt == "" {
				// A type Harbor's models refuse: keep the reference as
				// text, as file and video parts already are.
				out = append(out, atif.ContentPart{Type: atif.PartText, Text: "[image: " + describeRef(ref) + "]"})
				continue
			}
			textOnly = false
			out = append(out, atif.ContentPart{Type: atif.PartImage, Source: &atif.MediaSource{MediaType: mt, Path: ref}})
		case *openresponses.InputFile:
			name := v.Filename
			if name == "" {
				name = v.FileID
			}
			if name == "" {
				if url, ok := side.url(v.FileURL); ok {
					name = describeRef(url)
				} else {
					name = v.FileURL
				}
			}
			out = append(out, atif.ContentPart{Type: atif.PartText, Text: "[file: " + name + "]"})
		case *openresponses.InputVideo:
			url := v.VideoURL
			if u, ok := side.url(url); ok {
				url = describeRef(u)
			}
			out = append(out, atif.ContentPart{Type: atif.PartText, Text: "[video: " + url + "]"})
		default:
			data, _ := json.Marshal(p)
			out = append(out, atif.ContentPart{Type: atif.PartText, Text: string(data)})
		}
	}
	if textOnly {
		var sb strings.Builder
		for _, p := range out {
			sb.WriteString(p.Text)
		}
		return atif.Text(sb.String())
	}
	return atif.Content{Parts: out}
}

// imageMediaType returns the ATIF media type of an image URL when it
// is one of the four Harbor's models accept, read from a data URL
// prefix or a file extension, with a bare extensionless URL taken as
// PNG. It returns "" for a type Harbor refuses, such as SVG or HEIC,
// so the caller can degrade the part rather than emit a document that
// fails to load later.
func imageMediaType(url string) string {
	lower := strings.ToLower(url)
	if strings.HasPrefix(lower, "data:") {
		mt, _, _ := strings.Cut(strings.TrimPrefix(lower, "data:"), ";")
		mt, _, _ = strings.Cut(mt, ",")
		if mt == "image/jpg" {
			mt = "image/jpeg"
		}
		for _, known := range atif.ImageMediaTypes {
			if mt == known {
				return mt
			}
		}
		return ""
	}
	path := lower
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	switch ext := path[strings.LastIndex(path, ".")+1:]; {
	case !strings.Contains(path[strings.LastIndex(path, "/")+1:], "."):
		return "image/png" // no extension to go on
	case ext == "jpg", ext == "jpeg":
		return "image/jpeg"
	case ext == "png":
		return "image/png"
	case ext == "gif":
		return "image/gif"
	case ext == "webp":
		return "image/webp"
	}
	return ""
}

// describeRef shortens a data URL for a text placeholder.
func describeRef(ref string) string {
	if strings.HasPrefix(strings.ToLower(ref), "data:") {
		mt, _, _ := strings.Cut(strings.TrimPrefix(ref, "data:"), ";")
		return "data URL " + mt
	}
	return ref
}

// parseArguments decodes a function call's arguments into an object.
// Arguments that are not a JSON object ride under "_arguments".
func parseArguments(s string) map[string]any {
	var m map[string]any
	if s != "" && json.Unmarshal([]byte(s), &m) == nil && m != nil {
		return m
	}
	if strings.TrimSpace(s) == "" {
		return map[string]any{}
	}
	return map[string]any{"_arguments": s}
}

// toolDefinitions renders tools in the OpenAI function-calling shape
// ATIF expects; extension tools are passed through as they are.
func toolDefinitions(tools openresponses.Tools) []json.RawMessage {
	if len(tools) == 0 {
		return nil
	}
	out := make([]json.RawMessage, 0, len(tools))
	for _, t := range tools {
		switch v := t.(type) {
		case *openresponses.FunctionTool:
			fn := map[string]any{"name": v.Name, "description": v.Description}
			if len(v.Parameters) > 0 {
				fn["parameters"] = json.RawMessage(v.Parameters)
			}
			if v.Strict != nil {
				fn["strict"] = *v.Strict
			}
			data, _ := json.Marshal(map[string]any{"type": "function", "function": fn})
			out = append(out, data)
		default:
			data, _ := json.Marshal(t)
			out = append(out, data)
		}
	}
	return out
}

// toolChange describes the difference between two tool lists by name,
// or nil when there is none.
func toolChange(before, after openresponses.Tools) map[string]any {
	names := func(ts openresponses.Tools) map[string]bool {
		m := map[string]bool{}
		for _, t := range ts {
			m[agentsession.ToolName(t)] = true
		}
		return m
	}
	b, a := names(before), names(after)
	var added, removed []string
	for n := range a {
		if !b[n] {
			added = append(added, n)
		}
	}
	for n := range b {
		if !a[n] {
			removed = append(removed, n)
		}
	}
	if len(added) == 0 && len(removed) == 0 {
		return nil
	}
	change := map[string]any{}
	if len(added) > 0 {
		sortStrings(added)
		change["added"] = added
	}
	if len(removed) > 0 {
		sortStrings(removed)
		change["removed"] = removed
	}
	return change
}

func envExtra(e *agentsession.EnvEntry) map[string]any {
	env := map[string]any{"entry_id": e.ID}
	if e.CWD != "" {
		env["cwd"] = e.CWD
	}
	if e.VCS != nil {
		env["vcs"] = e.VCS
	}
	if e.Files != nil {
		env["files"] = e.Files
	}
	if len(e.Tools) > 0 {
		env["tools"] = e.Tools
	}
	if e.Workspace != nil {
		env["workspace"] = e.Workspace
	}
	if e.Place != nil {
		env["place"] = e.Place
	}
	if e.Checkouts != nil {
		env["checkouts"] = e.Checkouts
	}
	return copyUnknown(env, e.Unknown)
}

// copyUnknown passes an entry's undefined members through to the
// record built from its defined ones, as the format's forward
// compatibility requires of a consumer. Members are copied under their
// own names, never promoted or renamed. It returns rec.
func copyUnknown(rec map[string]any, unknown map[string]json.RawMessage) map[string]any {
	for k, raw := range unknown {
		rec[k] = json.RawMessage(raw)
	}
	return rec
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// omittedEntries returns the entry IDs an extra lists under
// [ExtraOmitted], as the exporter writes them or as they read back from
// JSON.
func omittedEntries(extra map[string]any) map[string]bool {
	var out map[string]bool
	add := func(id any) {
		if s, ok := id.(string); ok && s != "" {
			if out == nil {
				out = map[string]bool{}
			}
			out[s] = true
		}
	}
	switch l := extra[ExtraOmitted].(type) {
	case []map[string]any:
		for _, m := range l {
			add(m["entry_id"])
		}
	case []any:
		for _, v := range l {
			if m, ok := v.(map[string]any); ok {
				add(m["entry_id"])
			}
		}
	}
	return out
}

// entryIDs returns a step's item_entry_ids as the exporter writes them
// or as they read back from JSON.
func entryIDs(v any) []string {
	switch l := v.(type) {
	case []string:
		return l
	case []any:
		out := make([]string, 0, len(l))
		for _, id := range l {
			s, _ := id.(string)
			out = append(out, s)
		}
		return out
	}
	return nil
}

// ErrNoRawItems is returned by [Items] for a document that was not
// written by this package.
var ErrNoRawItems = errors.New("export: document carries no raw items")

// Items rebuilds the item list of the path a document was exported
// from, reading the raw items every step carries under
// extra.openresponses, and leaving out those a step lists under
// [ExtraOmitted], an item the request sends with a placeholder read as
// sent ([ExtraReplaced]): the list is the request's input, as the
// context algorithm builds it. Steps without raw items are skipped; a document
// with none at all yields ErrNoRawItems.
func Items(doc *atif.Trajectory) (openresponses.Items, error) {
	var items openresponses.Items
	found := false
	for _, s := range doc.Steps {
		or, ok := s.Extra[ExtraOpenResponses].(map[string]any)
		if !ok {
			continue
		}
		left := omittedEntries(s.Extra)
		var raws []any
		if item, ok := or["item"]; ok {
			found = true // the document carries raw items, though this one is left out
			if sent, ok := or["sent"]; ok {
				item = sent
			}
			if len(left) == 0 {
				raws = append(raws, item)
			}
		}
		// A fold's pinned items follow its summary, which is the order
		// the context algorithm places them in.
		if list, ok := or["pinned"]; ok {
			switch l := list.(type) {
			case []any:
				raws = append(raws, l...)
			case []json.RawMessage:
				for _, r := range l {
					raws = append(raws, r)
				}
			}
		}
		if list, ok := or["items"]; ok {
			var group []any
			switch l := list.(type) {
			case []any:
				group = l
			case []json.RawMessage:
				for _, r := range l {
					group = append(group, r)
				}
			}
			// The group's entries are named in the order its items are.
			ids := entryIDs(s.Extra["item_entry_ids"])
			for i, raw := range group {
				if i < len(ids) && left[ids[i]] {
					found = true
					continue
				}
				raws = append(raws, raw)
			}
		}
		for _, raw := range raws {
			found = true
			data, err := json.Marshal(raw)
			if err != nil {
				return nil, fmt.Errorf("export: step %d: %w", s.StepID, err)
			}
			item, err := openresponses.UnmarshalItem(data)
			if err != nil {
				return nil, fmt.Errorf("export: step %d: %w", s.StepID, err)
			}
			items = append(items, item)
		}
		// Function call outputs attached as observations come after the
		// call's items, in result order.
		if s.Observation != nil {
			for _, r := range s.Observation.Results {
				or, ok := r.Extra[ExtraOpenResponses].(map[string]any)
				if !ok {
					continue
				}
				raw, ok := or["item"]
				if !ok {
					continue
				}
				if sent, ok := or["sent"]; ok {
					raw = sent
				}
				found = true
				if len(omittedEntries(r.Extra)) > 0 {
					continue
				}
				data, err := json.Marshal(raw)
				if err != nil {
					return nil, fmt.Errorf("export: step %d: %w", s.StepID, err)
				}
				item, err := openresponses.UnmarshalItem(data)
				if err != nil {
					return nil, fmt.Errorf("export: step %d: %w", s.StepID, err)
				}
				items = append(items, item)
			}
		}
	}
	if !found {
		return nil, ErrNoRawItems
	}
	return items, nil
}

// presentationRecord is a presentation as a step's extra holds it: its
// entry, the entries it names, who made it and the items sent, raw. A
// withdrawal has no items member and an empty presentation an empty one.
func presentationRecord(p *agentsession.PresentationEntry) map[string]any {
	rec := map[string]any{"entry_id": p.ID, "of": p.Of}
	if p.By != "" {
		rec["by"] = p.By
	}
	if p.Items != nil {
		items := make([]any, 0, len(p.Items))
		for _, it := range p.Items {
			items = append(items, rawItem(it))
		}
		rec["items"] = items
	}
	return copyUnknown(rec, p.Unknown)
}
