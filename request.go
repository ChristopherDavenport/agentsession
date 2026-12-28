package agentsession

import (
	"errors"
	"fmt"
	"slices"

	"github.com/ChristopherDavenport/openresponses"
)

// SummaryRequest is the request of the model call that wrote a
// compaction's summary (RFC 0001, Request of a summary, since 0.28). Its
// input is the context the summary replaces, which the path holds, so the
// member holds the rest of it: the settings, among them what was left out
// or replaced, and the items added. [Session.RequestContext] rebuilds it
// and [Session.Verify] checks it.
type SummaryRequest struct {
	// Config is the settings the request was sent under, whole: none in
	// force on the path is inherited. Its Omit is of the items before the
	// summary, as a config entry's is of a request's. Instructions are
	// the one string, without parts.
	Config Settings `json:"config"`
	// Items follow the context: the prompt that asked for the summary.
	// There are none for a server's compaction, whose prompt is its own.
	Items openresponses.Items `json:"items,omitempty"`
	// RequestHash is the hash of the request, as a [ResponseEntry]'s is,
	// empty when the writer cannot vouch that the path rebuilds it.
	RequestHash string `json:"request_hash,omitempty"`
}

// checkSummaryRequest reports a request a writer may not write.
func checkSummaryRequest(r *SummaryRequest) error {
	if r == nil {
		return nil
	}
	if len(r.Config.InstructionsParts) > 0 || len(r.Config.InstructionsOmitted) > 0 {
		return errors.New("agentsession: a summary's request writes its instructions as one string")
	}
	if slices.Contains(r.Items, nil) {
		return errors.New("agentsession: a summary's request holds an empty item")
	}
	return nil
}

// summaryContext rebuilds the context of the request that wrote the
// summary of c, a compaction under the entry parent: the context of the
// path it was written after, up to its first_kept, under the settings the
// request records, and then its items. The omit setting is applied when
// omit is set, and the presentations in force on that path when present is.
func (s *Session) summaryContext(parent string, c *CompactionEntry, omit, present bool) (Context, error) {
	req := c.Request
	if req == nil {
		return Context{}, fmt.Errorf("%w: compaction %s records no request", ErrNoHash, c.ID)
	}
	path := s.Path(parent)
	if path == nil {
		return Context{}, fmt.Errorf("agentsession: %w: %s", ErrNoEntry, parent)
	}
	ctx, err := buildContext(path, false)
	if err != nil {
		return Context{}, err
	}
	at := slices.IndexFunc(path, func(e Entry) bool { return e.Base().ID == c.FirstKept })
	if at < 0 {
		return Context{}, fmt.Errorf("agentsession: compaction %s: first_kept %q is not on the path before it", c.ID, c.FirstKept)
	}
	ctx.Settings = checkpointSettings(&CompactionEntry{Config: req.Config})
	ctx.cut(path[at:])
	if present {
		ctx.present(path)
	}
	if omit && !ctx.Settings.Omit.IsZero() {
		ctx.leaveOut(path)
		ctx.replaceParts(path)
	}
	ctx.Entries = append(ctx.Entries, c)
	for _, item := range req.Items {
		ctx.Items = append(ctx.Items, item)
		ctx.ItemEntries = append(ctx.ItemEntries, c)
	}
	return ctx, nil
}

// cut removes the entries of tail, and what they contribute, but for an
// earlier compaction's: its summary and its pins stand for entries before
// the ones it kept, wherever on the path it was written.
func (c *Context) cut(tail []Entry) {
	gone := make(map[string]bool, len(tail))
	for _, e := range tail {
		if _, ok := e.(*CompactionEntry); !ok {
			gone[e.Base().ID] = true
		}
	}
	items, entries := openresponses.Items(nil), []Entry(nil)
	for i, e := range c.ItemEntries {
		if !gone[e.Base().ID] {
			items, entries = append(items, c.Items[i]), append(entries, e)
		}
	}
	c.Items, c.ItemEntries = items, entries
	c.Entries = slices.DeleteFunc(c.Entries, func(e Entry) bool { return gone[e.Base().ID] })
}

// SummaryHashFor computes the request_hash the request of c, a compaction,
// would verify with were it appended under parent, the session's leaf when
// empty, as [Session.RequestHashFor] does for a response. A writer compares
// it with the hash of the request it sent and records it only when they are
// the same; a redactor gives it to an entry whose original's request
// verified. c is not changed.
func (s *Session) SummaryHashFor(parent string, c *CompactionEntry) (string, error) {
	if parent == "" {
		parent = s.Leaf()
	}
	ctx, err := s.summaryContext(parent, c, true, false)
	if err != nil {
		return "", err
	}
	return contextHash(ctx)
}
