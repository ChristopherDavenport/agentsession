package agentsession

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/ChristopherDavenport/agentsession/internal/jcs"
	"github.com/ChristopherDavenport/openresponses"
)

// Settings are the request settings in force at a point on a path: the
// result of replaying config entries. The JSON form is the full-config
// checkpoint a compaction entry carries.
type Settings struct {
	Model        string                        `json:"model,omitempty"`
	Instructions string                        `json:"instructions,omitempty"`
	Reasoning    openresponses.ReasoningConfig `json:"reasoning,omitzero"`
	Text         openresponses.TextConfig      `json:"text,omitzero"`
	// InstructionsParts are the parts the instructions are composed
	// of, in order, when the path named them, each carrying its text.
	// Instructions is always their texts joined with [PartSeparator],
	// so a reader that does not care about the composition reads the
	// string as before. It is empty for a path that set the
	// instructions as one string.
	InstructionsParts []InstructionPart `json:"instructions_parts,omitempty"`
	// InstructionsOmitted are the parts left out of the instructions
	// that are in force: the list the last config entry carrying one
	// wrote, each keep in it resolved against the list before it,
	// cleared by an empty list or a replace without one. A keep the
	// path could not satisfy stays in the list as written: see
	// [OmittedPart.Unresolved]. It
	// reaches no request, so [Settings.Request] leaves it out and the
	// request hash does not cover it; a compaction checkpoint carries
	// it so the list survives the fold. A checkpoint member that does
	// not decode as a list of parts, which a file from before 0.8 may
	// hold, is kept as written and InstructionsOmitted is nil.
	InstructionsOmitted []OmittedPart `json:"instructions_omitted,omitempty"`
	// Omit is what a request leaves out of the context, in force as the
	// path's config entries set it: see [Omit]. The checkpoint of a
	// compaction carries it. A checkpoint member that does not decode as
	// the object, which a file from before 0.11 may hold, is kept as
	// written and Omit is zero.
	Omit  Omit                `json:"omit,omitzero"`
	Tools openresponses.Tools `json:"tools,omitempty"`
	// Extra carries request members beyond the named ones, keyed by
	// their wire name.
	Extra map[string]json.RawMessage `json:"extra,omitempty"`

	// left holds the parts that have left force since the replay
	// began, a compaction's checkpoint or a replace, which a later
	// delta may still name by hash; see applyInstructionParts.
	left *partHistory

	// lists holds the omitted list each config entry put in force since
	// the replay began, a compaction's checkpoint or a replace, which a
	// later keep may name by of; see applyOmitted.
	lists *omittedHistory
}

// omittedHistory is the omitted list each config entry that carried the
// member put in force, as the list resolved at that entry, one node per
// entry, newest first. A node is never changed once built, so settings
// copied by value share it. It holds every such list since the last
// replace or checkpoint, since an of may name any of them, so a replay
// of a long session whose lists are long holds their sum.
type omittedHistory struct {
	entry string
	list  []OmittedPart
	prev  *omittedHistory
}

// find returns the list the config entry put in force, and whether the
// history has one.
func (h *omittedHistory) find(entry string) ([]OmittedPart, bool) {
	for ; h != nil; h = h.prev {
		if h.entry == entry {
			return h.list, true
		}
	}
	return nil, false
}

// partHistory is the parts that left force, one node per config entry
// that moved any, newest first. A node is never changed once built, so
// settings copied by value share it.
type partHistory struct {
	byID map[string][]InstructionPart
	prev *partHistory
}

// leave returns the history after a delta took the parts in force from
// prev to now: each part of prev, with its text, that now does not hold
// as it was. A part left unresolved has no text to name.
func (h *partHistory) leave(prev, now []InstructionPart) *partHistory {
	if len(prev) == 0 {
		return h
	}
	kept := make(map[InstructionPart]bool, len(now))
	for _, p := range now {
		kept[p] = true
	}
	var byID map[string][]InstructionPart
	for _, p := range prev {
		if p.ID == "" || p.Unresolved() || kept[p] {
			continue
		}
		if byID == nil {
			byID = make(map[string][]InstructionPart)
		}
		byID[p.ID] = append(byID[p.ID], p)
	}
	if byID == nil {
		return h
	}
	return &partHistory{byID: byID, prev: h}
}

// find returns the part that most recently left force under id with
// the text hash names.
func (h *partHistory) find(id, hash string) (InstructionPart, bool) {
	for ; h != nil; h = h.prev {
		for _, p := range h.byID[id] {
			if HashText(p.Text) == hash {
				return p, true
			}
		}
	}
	return InstructionPart{}, false
}

// has reports whether the history holds p's text and source under its
// ID, as a hash alone resolves it: the part that most recently left
// force under p.ID with that text is p, source included.
func (h *partHistory) has(p InstructionPart) bool {
	q, ok := h.find(p.ID, HashText(p.Text))
	return ok && q.Source == p.Source && sameTrust(q.Trust, p.Trust)
}

// UnmarshalJSON decodes a checkpoint, taking instructions_omitted only
// when the member is spelled exactly and holds a list of parts that
// encodes back to what the line holds, extra members aside, as a
// member promoted into a typed field is taken. Anything else, such as
// a part whose id is spelled "ID", is left for the rewrite to keep as
// written.
func (s *Settings) UnmarshalJSON(data []byte) error {
	type plain Settings
	var aux struct {
		plain
		// Shadow the typed fields, which are decoded below from the
		// exactly spelled member alone.
		Omitted json.RawMessage `json:"instructions_omitted"`
		Omit    json.RawMessage `json:"omit"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*s = Settings(aux.plain)
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	var omitted []OmittedPart
	if raw, ok := all["instructions_omitted"]; ok && holdsExactly(raw, &omitted) && len(omitted) > 0 {
		s.InstructionsOmitted = omitted
	}
	var omit Omit
	if raw, ok := all["omit"]; ok && holdsExactly(raw, &omit) && !omit.IsZero() {
		// An empty id names no entry; the line keeps it as written.
		omit.Items = slices.DeleteFunc(omit.Items, func(id string) bool { return id == "" })
		if omit.Outputs != nil {
			omit.Outputs.Items = slices.DeleteFunc(omit.Outputs.Items, func(id string) bool { return id == "" })
			for i := range omit.Outputs.Groups {
				omit.Outputs.Groups[i].Items = slices.DeleteFunc(omit.Outputs.Groups[i].Items, func(id string) bool { return id == "" })
			}
		}
		s.Omit = omit
	}
	return nil
}

// ExtraValue decodes the passthrough member key into v. It reports
// false, and leaves v alone, when the settings carry no such member.
func (s Settings) ExtraValue(key string, v any) (bool, error) {
	raw, ok := s.Extra[key]
	if !ok {
		return false, nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return true, fmt.Errorf("agentsession: settings extra %q: %w", key, err)
	}
	return true, nil
}

// Apply returns the settings after the delta c. The receiver is not
// modified.
func (s Settings) Apply(c *ConfigEntry) Settings {
	out := s
	if c.Replace {
		out = Settings{}
	} else {
		out.Tools = append(openresponses.Tools(nil), s.Tools...)
		out.Extra = cloneRaw(s.Extra)
		out.InstructionsParts = cloneParts(s.InstructionsParts)
		out.InstructionsOmitted = cloneOmitted(s.InstructionsOmitted)
		out.Omit = s.Omit.clone()
	}
	if c.InstructionsOmitted != nil {
		// The entry carries the member, so it replaces the list in
		// force; an empty one clears it. Its keeps count over the list
		// before it, which a replace discards.
		prev := s.InstructionsOmitted
		if c.Replace {
			prev = nil
		}
		out.InstructionsOmitted = cloneOmitted(applyOmitted(prev, c.InstructionsOmitted, out.lists))
		if c.ID != "" {
			// The entry's list can be named by a later keep. A replace
			// started the lists afresh, so out.lists is empty then.
			out.lists = &omittedHistory{entry: c.ID, list: cloneOmitted(out.InstructionsOmitted), prev: out.lists}
		}
	}
	if c.Omit != nil {
		out.Omit = out.Omit.merged(*c.Omit)
	}
	if c.Model != "" {
		out.Model = c.Model
	}
	switch {
	case len(c.InstructionsParts) > 0:
		// The delta carries the whole ordered list, so it decides both
		// the order and which parts are in force; a part it leaves out
		// is removed. A replace discards the parts in force with the
		// rest, so nothing a hash names survives it.
		prev := s.InstructionsParts
		if c.Replace {
			prev = nil
		}
		out.InstructionsParts = applyInstructionParts(prev, c.InstructionsParts, out.left)
		out.left = out.left.leave(prev, out.InstructionsParts)
		out.Instructions = JoinInstructions(out.InstructionsParts)
		if c.Instructions != nil && unresolvedParts(out.InstructionsParts) {
			// A part the path cannot resolve has no text to join, so
			// the string the writer put beside the parts is the only
			// record of what the model was sent.
			out.Instructions = *c.Instructions
		}
	case c.Instructions != nil:
		// One string replaces the composition: the parts no longer
		// describe what is in force.
		out.Instructions = *c.Instructions
		out.left = out.left.leave(out.InstructionsParts, nil)
		out.InstructionsParts = nil
	}
	if c.Reasoning != nil {
		out.Reasoning = *c.Reasoning
	}
	if c.Text != nil {
		out.Text = *c.Text
	}
	for _, name := range c.ToolsRemoved {
		out.Tools = removeTool(out.Tools, name)
	}
	for _, t := range c.ToolsAdded {
		if name := ToolName(t); name != "" {
			out.Tools = removeTool(out.Tools, name)
		}
		out.Tools = append(out.Tools, t)
	}
	if len(c.Extra) > 0 && out.Extra == nil {
		out.Extra = make(map[string]json.RawMessage)
	}
	for k, v := range c.Extra {
		if isNull(v) {
			delete(out.Extra, k)
			continue
		}
		out.Extra[k] = append(json.RawMessage(nil), v...)
	}
	if len(out.Extra) == 0 {
		out.Extra = nil
	}
	if len(out.Tools) == 0 {
		out.Tools = nil
	}
	return out
}

// PartSeparator joins the instruction parts into the instructions
// string. The rule is the format's, so a writer that records parts
// and a reader that rebuilds the string produce the same bytes and
// the request hash verifies.
const PartSeparator = "\n\n"

// JoinInstructions returns the instructions the parts compose: their
// texts joined with [PartSeparator], in order.
func JoinInstructions(parts []InstructionPart) string {
	texts := make([]string, 0, len(parts))
	for _, p := range parts {
		texts = append(texts, p.Text)
	}
	return strings.Join(texts, PartSeparator)
}

// applyInstructionParts resolves a delta's ordered list against the
// parts in force: a part carrying text sets it, a part carrying a
// hash alone takes the text the path has given its id with that hash,
// in force or, from left, one that has since left force, a keep takes
// the next parts in force as they are, and a part the list leaves out
// is gone. A hash no text of its id on the path has is kept as it was
// written, and so is a keep that runs past the parts in force or takes
// one the list names elsewhere, so a reader can see that the text is
// missing rather than read an empty part as empty text.
//
// A keep counts from a cursor into the parts in force: an element
// naming a part in force moves it to just after that part, a keep
// moves it past the parts it takes, and a new id leaves it alone. A
// part named with neither text nor hash has empty text, which is how
// a writer spells one. An element with neither an id nor a keep, or a
// hash or keep over a part the path itself could not rebuild, leaves
// the part unresolved.
func applyInstructionParts(prev, delta []InstructionPart, left *partHistory) []InstructionPart {
	byID := make(map[string]InstructionPart, len(prev))
	at := make(map[string]int, len(prev))
	for i, p := range prev {
		byID[p.ID] = p
		at[p.ID] = i
	}
	named := make(map[string]bool, len(delta))
	for _, p := range delta {
		if p.ID != "" {
			named[p.ID] = true
		}
	}
	out := make([]InstructionPart, 0, len(delta))
	cursor := 0
	for _, p := range delta {
		if p.ID == "" && p.Keep > 0 {
			run := prev[min(cursor, len(prev)):min(cursor+p.Keep, len(prev))]
			ok := len(run) == p.Keep
			for _, q := range run {
				ok = ok && !named[q.ID]
			}
			cursor += p.Keep
			if !ok {
				out = append(out, InstructionPart{Keep: p.Keep})
				continue
			}
			// A part kept as it is stays unresolved if it was.
			out = append(out, run...)
			continue
		}
		if p.ID == "" {
			// Neither a part nor a keep: nothing to rebuild.
			out = append(out, InstructionPart{Keep: p.Keep, unresolved: true})
			continue
		}
		if i, ok := at[p.ID]; ok {
			cursor = i + 1
		}
		next := InstructionPart{ID: p.ID, Text: p.Text, Source: p.Source, Trust: p.Trust.clone()}
		if p.Text == "" && p.Hash != "" {
			old, ok := byID[p.ID]
			if !ok || !old.Unresolved() && HashText(old.Text) != p.Hash {
				// Not the text in force: a text the id had before, or
				// none.
				old, ok = left.find(p.ID, p.Hash)
			}
			switch {
			case ok && !old.Unresolved():
				next.Text = old.Text
				if next.Source == "" {
					next.Source = old.Source
				}
				if next.Trust == nil {
					// The hash form keeps the trust it had, as it keeps
					// its source.
					next.Trust = old.Trust.clone()
				}
			default:
				// No text of the id's on the path has the hash, or the
				// part in force has none: the hash resolves against
				// nothing.
				next.Hash = p.Hash
			}
		}
		out = append(out, next)
	}
	return out
}

// applyOmitted resolves a delta's omitted list against the list in
// force by the cursor applyInstructionParts counts keeps from: an
// element naming a part in force moves it to just after that part, a
// keep takes the next parts in force as they are and moves it past
// them, and a new id leaves it alone. A keep that runs past the list
// in force or takes a part the delta names elsewhere is kept as it was
// written, and so is an element with neither an id nor a keep, so a
// reader can see that a part is missing. An element that names a part
// carries all of it.
//
// A keep that carries of counts over the list the config entry it names
// put in force, found in lists, which holds the entries on the path
// since the last replace or checkpoint, instead of over the list in
// force. Each list a delta counts over has a cursor of its own: a keep
// moves the cursor of its own list alone, and an element naming a part
// moves the cursor of every list that names it. A keep whose of names
// no entry lists holds is kept as written, as is one that runs past that
// entry's list or takes a part the delta names elsewhere.
func applyOmitted(prev, delta []OmittedPart, lists *omittedHistory) []OmittedPart {
	out, _ := resolveOmitted(prev, delta, lists)
	return out
}

// resolveOmitted is applyOmitted, and reports whether a keep carrying
// of was kept as written because it could not be resolved: the of names
// no list lists holds, or the keep runs past that list or takes a part
// the delta names elsewhere.
func resolveOmitted(prev, delta []OmittedPart, lists *omittedHistory) (out []OmittedPart, unresolvedOf bool) {
	// cursors holds a cursor per list the delta counts over, keyed by
	// the entry an of names, and "" for the list in force. A list is
	// found up front, so an element naming a part before the first
	// keep over it has already moved its cursor.
	type cursor struct {
		list []OmittedPart
		at   map[string]int
		next int
	}
	newCursor := func(list []OmittedPart) *cursor {
		c := &cursor{list: list, at: make(map[string]int, len(list))}
		for i, p := range list {
			if _, dup := c.at[p.ID]; p.ID != "" && !dup {
				c.at[p.ID] = i
			}
		}
		return c
	}
	cursors := map[string]*cursor{"": newCursor(prev)}
	named := make(map[string]bool, len(delta))
	for _, p := range delta {
		if p.ID != "" {
			named[p.ID] = true
		}
		if p.ID == "" && p.Keep > 0 && p.Of != "" && cursors[p.Of] == nil {
			if list, ok := lists.find(p.Of); ok {
				cursors[p.Of] = newCursor(list)
			}
		}
	}
	out = make([]OmittedPart, 0, len(delta))
	for _, p := range delta {
		switch {
		case p.ID == "" && p.Keep > 0:
			cur := cursors[p.Of]
			if cur == nil {
				// An of that names no list this path holds takes
				// nothing, and moves no cursor.
				out = append(out, OmittedPart{Keep: p.Keep, Of: p.Of})
				unresolvedOf = true
				continue
			}
			run := cur.list[min(cur.next, len(cur.list)):min(cur.next+p.Keep, len(cur.list))]
			ok := len(run) == p.Keep
			for _, q := range run {
				ok = ok && !named[q.ID]
			}
			cur.next += p.Keep
			if !ok {
				out = append(out, OmittedPart{Keep: p.Keep, Of: p.Of})
				unresolvedOf = unresolvedOf || p.Of != ""
				continue
			}
			// A part kept as it is stays unresolved if it was.
			out = append(out, run...)
		case p.ID == "":
			// Neither a part nor a keep: kept as written.
			out = append(out, p)
		default:
			for _, cur := range cursors {
				if i, ok := cur.at[p.ID]; ok {
					cur.next = i + 1
				}
			}
			p.Keep, p.Of = 0, "" // a keep or an of beside an id means nothing
			out = append(out, p)
		}
	}
	return out, unresolvedOf
}

// UnresolvedOf returns the config entries on a root-first path that
// carry a keep with an of the path cannot resolve, in path order: the
// of names no entry on the path whose list is still in force to name,
// since a replace or a compaction's checkpoint, or the keep runs past
// that list or takes a part the delta names elsewhere. The format keeps
// such an element as written and it reaches no request, so nothing but
// a tool that checks a file reports it; this is that check, replaying
// the path as the context algorithm does.
func UnresolvedOf(path []Entry) []*ConfigEntry {
	var out []*ConfigEntry
	var settings Settings
	for _, e := range path {
		switch v := e.(type) {
		case *CompactionEntry:
			// The checkpoint writes what was in force whole and starts the
			// lists afresh.
			settings = v.Config
			settings.left, settings.lists = nil, nil
		case *ConfigEntry:
			if v.InstructionsOmitted != nil {
				prev, lists := settings.InstructionsOmitted, settings.lists
				if v.Replace {
					prev, lists = nil, nil
				}
				if _, bad := resolveOmitted(prev, v.InstructionsOmitted, lists); bad {
					out = append(out, v)
				}
			}
			settings = settings.Apply(v)
		}
	}
	return out
}

// UnresolvedOf returns the config entries on the path to leaf that carry
// a keep with an of the path cannot resolve; see [UnresolvedOf].
func (s *Session) UnresolvedOf(leaf string) ([]*ConfigEntry, error) {
	path := s.Path(leaf)
	if path == nil {
		return nil, fmt.Errorf("agentsession: %w: %s", ErrNoEntry, leaf)
	}
	return UnresolvedOf(path), nil
}

// maxOmittedLists is how many of the lists earlier entries put in
// force [Settings.OmittedDelta] tries a delta against, newest first,
// beside the list in force. A list equal to the one in force, which the
// keeps over it already cover, is not tried and is not counted. A
// hand-back names the list of the last time that agent ran, so it is
// among the few most recent; the bound keeps the work of one call from
// growing with the length of the session.
const maxOmittedLists = 16

// OmittedDelta returns the instructions_omitted member that takes the
// omitted parts in force in these settings to omitted, for
// [ConfigEntry.InstructionsOmitted]: nil when omitted is the list in
// force, so a writer that renders its omissions every turn writes
// nothing when nothing moved; an empty, non-nil list, written as [],
// when omitted is empty and a list is in force; and otherwise the
// shortest of three, as encoded: omitted whole; omitted with every run
// of parts in force, unchanged and in the order they are in force,
// named by a keep, so a part moving across a budget costs that part and
// not the whole list; and omitted with every run of parts that an
// earlier entry on the path put in force, unchanged and in that list's
// order, named by a keep carrying of, so a hand-back to an agent whose
// list another agent replaced costs one element and not the list. Each
// of the sixteen lists put in force most recently before the one in
// force is tried, newest first, and one is used only when it is shorter
// than the best so far, so a list in force that the keeps already
// cover is never named by of. A part that changed, is new or is out of
// the order of the list a delta counts over is written whole. omitted
// names each ID once; when it does not, omitted is returned whole, and
// a list a delta would count over that names an ID twice is not counted
// over.
//
// The lists an of can name are those the settings recorded as they were
// replayed, so settings from [Session.Context] or [BuildContext] have
// them, back to the last replace or compaction; settings built by hand
// have none, and the result is the first two. An of is the ID of the
// config entry, so a recorder writes the delta for the entry it is about
// to append and nothing else.
//
// A delta with Replace set discards the lists in force and earlier
// ones, so its keeps would resolve against nothing: such a delta
// carries omitted itself.
func (s Settings) OmittedDelta(omitted []OmittedPart) []OmittedPart {
	prev := s.InstructionsOmitted
	if slices.Equal(prev, omitted) {
		return nil
	}
	if len(omitted) == 0 {
		return []OmittedPart{}
	}
	seen := make(map[string]bool, len(omitted))
	for _, p := range omitted {
		if p.ID == "" || p.Keep != 0 || p.Of != "" || seen[p.ID] {
			return append([]OmittedPart{}, omitted...)
		}
		seen[p.ID] = true
	}
	whole := append([]OmittedPart{}, omitted...)
	best, ok := omittedRuns(prev, "", omitted)
	if !ok {
		best = whole
	}
	size := encodedSize(best)
	if n := encodedSize(whole); n < size {
		best, size = whole, n
	}
	tried := 0
	for h := s.lists; h != nil && tried < maxOmittedLists; h = h.prev {
		if h == s.lists && slices.Equal(h.list, prev) {
			continue // the list in force, which the keeps over it already cover
		}
		tried++
		if d, ok := omittedRuns(h.list, h.entry, omitted); ok {
			if n := encodedSize(d); n < size {
				best, size = d, n
			}
		}
	}
	return best
}

// encodedSize is the length of the JSON a list encodes to, which an
// element that fails to encode, none here, counts as nothing.
func encodedSize(list []OmittedPart) int {
	b, _ := json.Marshal(list)
	return len(b)
}

// omittedRuns returns omitted with each run of parts that list holds,
// unchanged and in list's order, named by a keep, carrying of when it
// is not empty. It reports false when list cannot be counted over: it
// names no part, or names an ID twice. An element of list that names no
// part is not counted. omitted names each ID once and holds no keep.
func omittedRuns(list []OmittedPart, of string, omitted []OmittedPart) ([]OmittedPart, bool) {
	at := make(map[string]int, len(list))
	for i, p := range list {
		if p.ID == "" {
			continue // an element naming nothing is never kept by a delta
		}
		if _, dup := at[p.ID]; dup {
			return nil, false
		}
		at[p.ID] = i
	}
	if len(at) == 0 {
		return nil, false
	}
	out := make([]OmittedPart, 0, len(omitted))
	cursor, run := 0, 0
	flush := func() {
		if run > 0 {
			out = append(out, OmittedPart{Keep: run, Of: of})
			cursor += run
			run = 0
		}
	}
	for _, p := range omitted {
		j, ok := at[p.ID]
		if ok && list[j] == p && j == cursor+run {
			run++
			continue
		}
		flush()
		out = append(out, p)
		if ok {
			cursor = j + 1
		}
	}
	flush()
	return out, true
}

// OmitDelta returns the omit member that takes the omit in force in
// these settings to want, for [ConfigEntry.Omit], and whether one does.
// It is nil, and true, when want is what is in force, so a recorder
// that states its rule at every model switch writes it once; the rule,
// the entries and the outputs not yet in force, the outputs' text when
// it changed, and the images rule when it changed, when want only adds
// to what is, a rule other than the one in force included, which a
// delta replaces; and an empty, non-nil object, which clears, when want
// is empty and something is in force. A want that drops the rule, an
// entry, an output or the images rule in force and keeps something is
// no single member: a delta only adds, and clears everything with {},
// so it returns nil and false, and the writer clears in one entry and
// writes what it keeps in the next. So does a want whose rule is not
// one the format defines, which no delta sets.
//
// A config entry with Replace set discards the omit in force with the
// rest of the settings, so the member it carries is want itself, not
// this delta: a replace that wrote nothing, because the rule was in
// force, would clear it.
func (s Settings) OmitDelta(want Omit) (*Omit, bool) {
	have := s.Omit
	listed, wanted := idSet(have.Items), idSet(want.Items)
	sameOutputs := sameOutputsInForce(have.Outputs, want.Outputs)
	sameImages := have.Images == nil && want.Images == nil || have.Images != nil && want.Images != nil && *have.Images == *want.Images
	if have.Reasoning == want.Reasoning && sameSet(listed, wanted) && sameOutputs && sameImages {
		return nil, true
	}
	if want.IsZero() {
		return &Omit{}, true
	}
	if want.Reasoning != "" && want.Reasoning != OmitOtherModels || have.Reasoning != "" && want.Reasoning == "" {
		return nil, false
	}
	outputs, ok := outputsDelta(have.Outputs, want.Outputs)
	if !subset(listed, wanted) || !ok || have.Images != nil && want.Images == nil {
		return nil, false
	}
	var d Omit
	if want.Reasoning != have.Reasoning {
		d.Reasoning = want.Reasoning
	}
	for _, id := range want.Items {
		if id != "" && !listed[id] {
			listed[id] = true
			d.Items = append(d.Items, id)
		}
	}
	if !sameOutputs {
		d.Outputs = outputs
	}
	if !sameImages {
		images := *want.Images
		d.Images = &images
	}
	return &d, true
}

// sameOutputsInForce reports whether two outputs members send the same
// outputs with the same texts: the same default group, its text and its
// set of items, and the same named groups, each its set of items.
func sameOutputsInForce(a, b *OmitOutputs) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if a.hasDefault() != b.hasDefault() || a.hasDefault() && (a.Text != b.Text || !sameSet(idSet(a.Items), idSet(b.Items))) {
		return false
	}
	if len(a.Groups) != len(b.Groups) {
		return false
	}
	for _, g := range a.Groups {
		i := slices.IndexFunc(b.Groups, func(h OmitOutputGroup) bool { return h.Text == g.Text })
		if i < 0 || !sameSet(idSet(g.Items), idSet(b.Groups[i].Items)) {
			return false
		}
	}
	return true
}

// outputsDelta returns the outputs a delta over have writes to put want
// in force, and false when no delta can: one that would drop the
// outputs, the default group's items or a group, take an item from a
// group, or put an entry in two groups.
func outputsDelta(have, want *OmitOutputs) (*OmitOutputs, bool) {
	if want == nil {
		return nil, have == nil
	}
	if !outputsWellFormed(want) {
		return nil, false
	}
	var d OmitOutputs
	var haveDefault []string
	if have != nil && have.hasDefault() {
		haveDefault = have.Items
	}
	listed := idSet(haveDefault)
	if want.hasDefault() {
		if !subset(listed, idSet(want.Items)) {
			return nil, false
		}
		for _, id := range want.Items {
			if id != "" && !listed[id] {
				listed[id] = true
				d.Items = append(d.Items, id)
			}
		}
		if have == nil || !have.hasDefault() || have.Text != want.Text || len(d.Items) > 0 {
			d.Text, d.textSet = want.Text, true
		} else {
			d.Items = nil
		}
	} else if len(listed) > 0 {
		return nil, false
	}
	var haveGroups []OmitOutputGroup
	if have != nil {
		haveGroups = have.Groups
	}
	for _, g := range haveGroups {
		i := slices.IndexFunc(want.Groups, func(h OmitOutputGroup) bool { return h.Text == g.Text })
		if i < 0 || !subset(idSet(g.Items), idSet(want.Groups[i].Items)) {
			return nil, false
		}
	}
	for _, g := range want.Groups {
		i := slices.IndexFunc(haveGroups, func(h OmitOutputGroup) bool { return h.Text == g.Text })
		var held map[string]bool
		if i >= 0 {
			held = idSet(haveGroups[i].Items)
		}
		added := []string{}
		for _, id := range g.Items {
			if id != "" && !held[id] {
				held = setAdd(held, id)
				added = append(added, id)
			}
		}
		if i < 0 || len(added) > 0 {
			d.Groups = append(d.Groups, OmitOutputGroup{Text: g.Text, Items: added})
		}
	}
	if outputsOverlap(have, &d) {
		return nil, false
	}
	return &d, true
}

// setAdd adds id to set, making it when it is nil.
func setAdd(set map[string]bool, id string) map[string]bool {
	if set == nil {
		set = map[string]bool{}
	}
	set[id] = true
	return set
}

// idSet is the set of the non-empty IDs in ids.
func idSet(ids []string) map[string]bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id != "" {
			set[id] = true
		}
	}
	return set
}

// subset reports whether every member of a is in b.
func subset(a, b map[string]bool) bool {
	for id := range a {
		if !b[id] {
			return false
		}
	}
	return true
}

// sameSet reports whether a and b hold the same members.
func sameSet(a, b map[string]bool) bool { return len(a) == len(b) && subset(a, b) }

// unresolvedParts reports whether any part is one the path could not
// rebuild: see [InstructionPart.Unresolved].
func unresolvedParts(parts []InstructionPart) bool {
	for _, p := range parts {
		if p.Unresolved() {
			return true
		}
	}
	return false
}

// InstructionsDelta returns the config delta that takes the
// instructions from these settings to parts: the whole ordered list,
// with the text of every part that is new or whose text or source
// changed, a keep for every run of unchanged parts in the order they
// are in force, and the hash alone of an unchanged part out of that
// order, so a change to one layer costs that layer and not the whole
// prompt, however many parts it has. A part in force that parts leaves
// out is removed by its absence. parts names each ID once.
//
// A part that is not in force, or is in force with other resolved text,
// is named by its hash alone when the path has given its ID that text
// and source and the part has since left force, as format 0.11 lets a
// writer: an agent handed the session back after another replaced its
// parts costs the parts that changed, and not its whole prompt. A part
// in force with its text and another source, and one in force the path
// could not resolve, carry their text, since a hash resolves against
// the part in force first, and so does a part the path never had under
// its ID. A replace and
// a compaction's checkpoint start the path's parts afresh, so a part
// that left force before one carries its text again. A delta written
// this way is read by a reader of 0.11, which resolves a hash against
// the parts that have left force; the library writes 0.11 headers, so
// a reader of 0.10 that cannot has refused the file.
//
// It returns nil when parts are exactly the ones in force, so a
// harness that re-renders its layers every turn writes nothing when
// nothing moved.
func (s Settings) InstructionsDelta(parts []InstructionPart) *ConfigEntry {
	if len(parts) == 0 {
		if len(s.InstructionsParts) == 0 && s.Instructions == "" {
			return nil
		}
		empty := ""
		return &ConfigEntry{Instructions: &empty}
	}
	at := make(map[string]int, len(s.InstructionsParts))
	for i, p := range s.InstructionsParts {
		at[p.ID] = i
	}
	same := len(parts) == len(s.InstructionsParts)
	out := make([]InstructionPart, 0, len(parts))
	cursor, run := 0, 0
	flush := func() {
		if run > 0 {
			out = append(out, InstructionPart{Keep: run})
			cursor += run
			run = 0
		}
	}
	for i, p := range parts {
		j, ok := at[p.ID]
		// A part named by its hash or kept inherits the source it had,
		// so a part whose source moved, cleared above all, carries its
		// text even when the text did not change: neither form can say
		// "this part has no source now".
		// A part in force the path could not rebuild is written out, so
		// the delta resolves it rather than keeping what is missing.
		if !ok || s.InstructionsParts[j].Unresolved() || s.InstructionsParts[j].Text != p.Text || s.InstructionsParts[j].Source != p.Source || !sameTrust(s.InstructionsParts[j].Trust, p.Trust) {
			flush()
			// A hash resolves against the part in force first, and only
			// when that has other text, or there is none, against what
			// left force. So a part in force with this text and another
			// source, or one the path could not resolve, is written out.
			if (!ok || !s.InstructionsParts[j].Unresolved() && s.InstructionsParts[j].Text != p.Text) && s.left.has(p) {
				// The path has this text under this ID and it left force:
				// its hash resolves it, and a hash is all it costs.
				out = append(out, InstructionPart{ID: p.ID, Hash: HashText(p.Text)})
			} else {
				out = append(out, InstructionPart{ID: p.ID, Text: p.Text, Source: p.Source, Trust: p.Trust.clone()})
			}
			if ok {
				cursor = j + 1
			}
			same = false
			continue
		}
		if j != i {
			same = false
		}
		if j == cursor+run {
			run++
			continue
		}
		flush()
		out = append(out, InstructionPart{ID: p.ID, Hash: HashText(p.Text)})
		cursor = j + 1
	}
	if same {
		return nil
	}
	flush()
	return &ConfigEntry{InstructionsParts: out}
}

// RequestJSON builds the canonical request for these settings over
// items as the JSON object the request hash is taken over: store false
// and no previous_response_id, as the context algorithm requires, the
// named settings, and every Extra member exactly as recorded, a member
// the settings set by name winning over an Extra member of the same
// name. It is what [Session.Verify] hashes, and it holds what
// [Settings.Request] cannot: a declared member recorded empty, such as
// "stream":false or "include":[], or with a value its typed field
// cannot hold, such as "metadata":{"n":1}.
func (s Settings) RequestJSON(items openresponses.Items) ([]byte, error) {
	store := false
	data, err := json.Marshal(openresponses.Request{
		Model:        s.Model,
		Instructions: s.Instructions,
		Reasoning:    s.Reasoning,
		Text:         s.Text,
		Tools:        s.Tools,
		Input:        items,
		Store:        &store,
	})
	if err != nil {
		return nil, fmt.Errorf("agentsession: encode request: %w", err)
	}
	if len(s.Extra) == 0 {
		return data, nil
	}
	var merged map[string]json.RawMessage
	if err := json.Unmarshal(data, &merged); err != nil {
		return nil, fmt.Errorf("agentsession: decode request: %w", err)
	}
	for k, raw := range s.Extra {
		if _, set := merged[k]; !set {
			merged[k] = raw
		}
	}
	if data, err = json.Marshal(merged); err != nil {
		return nil, fmt.Errorf("agentsession: settings extra: %w", err)
	}
	return data, nil
}

// Request is [Settings.RequestJSON] as an openresponses.Request, the
// form a harness sends. An Extra member the request type declares, such
// as temperature, fills its field, since openresponses never takes a
// declared member from Request.Extra, and every other member rides in
// Request.Extra, number literals as written. The struct is lossier than
// the JSON: a declared member recorded empty is dropped on encode, and
// one whose value its field cannot hold is an error, so the request
// hash and a continuation are taken from RequestJSON, never from this.
func (s Settings) Request(items openresponses.Items) (openresponses.Request, error) {
	data, err := s.RequestJSON(items)
	if err != nil {
		return openresponses.Request{}, err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return openresponses.Request{}, fmt.Errorf("agentsession: decode request: %w", err)
	}
	for k, raw := range all {
		if requestMembers[k] && !settingsKeys[k] && k != "input" {
			// A typed field takes the value's canonical spelling, so an
			// integer written 1e2 still decodes.
			if all[k], err = jcs.Transform(raw); err != nil {
				return openresponses.Request{}, fmt.Errorf("agentsession: settings extra %q: %w", k, err)
			}
		}
	}
	if data, err = json.Marshal(all); err != nil {
		return openresponses.Request{}, fmt.Errorf("agentsession: encode request: %w", err)
	}
	var out openresponses.Request
	if err := json.Unmarshal(data, &out); err != nil {
		return openresponses.Request{}, fmt.Errorf("agentsession: settings extra: %w", err)
	}
	return out, nil
}

// requestMembers are the members openresponses.Request declares.
var requestMembers = func() map[string]bool {
	out := map[string]bool{}
	t := reflect.TypeFor[openresponses.Request]()
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		if name != "" && name != "-" {
			out[name] = true
		}
	}
	return out
}()

// ToolName returns the name of a tool: the function name for a function
// tool, the "name" member of an extension tool when it has one, else "".
func ToolName(t openresponses.Tool) string {
	switch v := t.(type) {
	case *openresponses.FunctionTool:
		return v.Name
	case *openresponses.UnknownTool:
		var probe struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(v.Raw, &probe)
		return probe.Name
	}
	return ""
}

func removeTool(tools openresponses.Tools, name string) openresponses.Tools {
	out := tools[:0:0]
	for _, t := range tools {
		if ToolName(t) != name {
			out = append(out, t)
		}
	}
	return out
}

// cloneParts copies the parts so two Settings never share one array,
// nor one part's trust: a Settings taken from a compaction checkpoint
// would otherwise alias the entry's own slice, which is immutable once
// appended.
func cloneParts(parts []InstructionPart) []InstructionPart {
	if parts == nil {
		return nil
	}
	out := append([]InstructionPart(nil), parts...)
	for i := range out {
		out[i].Trust = out[i].Trust.clone()
	}
	return out
}

// cloneOmitted copies the omitted parts, nil for none.
func cloneOmitted(parts []OmittedPart) []OmittedPart {
	if len(parts) == 0 {
		return nil
	}
	return append([]OmittedPart(nil), parts...)
}

func cloneRaw(m map[string]json.RawMessage) map[string]json.RawMessage {
	if m == nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(m))
	for k, v := range m {
		out[k] = append(json.RawMessage(nil), v...)
	}
	return out
}

func isNull(raw json.RawMessage) bool {
	return len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null"
}

// Context is what a model call at a point on a path receives: the
// replayed settings, the item list ready to be the request input and
// the entries the list was built from, for renderers.
type Context struct {
	Settings Settings
	Items    openresponses.Items
	// Entries are the entries selected by the context algorithm, in
	// order: after a compaction, the compaction itself, then the kept
	// entries from FirstKept up to it, then everything after. Entries
	// that contribute no item are included so a renderer can show them.
	Entries []Entry
	// ItemEntries is aligned with Items: ItemEntries[i] is the entry
	// that contributed Items[i], so an index into the request input
	// maps back to the entry that produced it. Since 0.26 an item a
	// [PresentationEntry] sends is contributed by the presentation, which
	// repeats as many times as it sent items, and the item entries it
	// names are in Entries and in no slot here. After a compaction the
	// compaction entry fills one slot for its summary and one for each
	// of its pinned items, so it repeats as many times as it
	// contributed: Items[0] is its summary and the next len(Pinned)
	// items are its pins.
	ItemEntries []Entry
	// OmittedItems are the item entries on the path that the request
	// leaves out, each with the reason, in path order: the entries the
	// context algorithm selected whose items [Settings.Omit] excludes.
	// They are in Entries, so a renderer can show them as omitted and
	// not as absent, and in neither Items nor ItemEntries, so Request
	// is what the model was sent. It is empty for a path with no omit
	// in force.
	OmittedItems []OmittedItem
	// ReplacedItems are the item entries whose items the request sends
	// with a placeholder in place of part of them, as [Omit.Outputs] and
	// [Omit.Images] say, in path order, an entry both reach once for
	// each. Items holds the item as sent, and the entry the item as
	// recorded.
	ReplacedItems []ReplacedItem
	// Trust is the trust of the path the context was built from, folds
	// included ([PathTrust]): nil when nothing on it carries trust.
	// Presentation items carry none of their own.
	Trust *Trust
	// named holds, for each presentation whose items Items carries, the
	// item entries it names that the context algorithm selected, which
	// the omit setting reads: a presentation all of whose entries it
	// leaves out sends nothing.
	named map[*PresentationEntry][]*ItemEntry
}

// ReplacedItem is an item entry a request sends with a placeholder in
// place of part of its item, and why.
type ReplacedItem struct {
	// Entry is the item entry as recorded.
	Entry *ItemEntry
	// Reason is [OmitOutputsReason] for an output sent as the
	// placeholder text, and [OmitImagesReason] for image parts sent as
	// text parts.
	Reason string
	// Parts is the number of image parts replaced; zero for an output.
	Parts int
}

// OmittedItem is an item entry a request leaves out of the context, and
// why.
type OmittedItem struct {
	// Entry is the item entry whose item contributes nothing.
	Entry *ItemEntry
	// Reason is [OmitOtherModels] when the entry holds a reasoning item
	// written under another model than the request's, and [OmitItems]
	// when the omit in force lists it. An entry both rules reach is
	// reported as listed.
	Reason string
}

// Request returns the canonical request for the context. It equals the
// request the model was sent under canonical JSON (RFC 8785), not in
// bytes: member order inside opaque JSON, such as a tool's parameter
// schema, is what the store gives back. A jsonl file gives members as
// they were written and a cas store gives them in canonical order, so
// the same session rebuilds different bytes from each, with one request
// hash. A renderer that turns the request into tokens passes it, and the
// live request it compares with, through [CanonicalRequest] first.
func (c Context) Request() (openresponses.Request, error) {
	return c.Settings.Request(c.Items)
}

// RequestJSON returns the canonical request for the context as the JSON
// its request hash is taken over, every recorded setting exactly as
// recorded; see [Settings.RequestJSON].
func (c Context) RequestJSON() ([]byte, error) {
	return c.Settings.RequestJSON(c.Items)
}

// InstructionsOmitted returns the parts left out of the instructions
// in force: [Settings.InstructionsOmitted]. The list stays in force
// until a later config entry carries the member, so a writer writes it
// only when it changed, and a compaction checkpoint carries it.
func (c Context) InstructionsOmitted() []OmittedPart {
	return c.Settings.InstructionsOmitted
}

// BuildContext runs the context algorithm over a root-first path. Only
// the last compaction on the path is applied. FirstKept must name an
// entry on the path before the compaction. An item entry that the omit
// in force at the end of the path excludes contributes nothing and is
// reported in [Context.OmittedItems].
func BuildContext(path []Entry) (Context, error) {
	return buildContext(path, true)
}

// buildContext is BuildContext with the omit setting applied when
// omit is set, and left out otherwise: the request that would have
// been built had nothing been left out, which Verify compares with a
// recorded hash to say why one does not match.
func buildContext(path []Entry, omit bool) (Context, error) {
	var ctx Context
	var settings Settings
	start := 0
	compIdx := -1
	for i, e := range path {
		if _, ok := e.(*CompactionEntry); ok {
			compIdx = i
		}
	}
	if compIdx >= 0 {
		comp := path[compIdx].(*CompactionEntry)
		kept := -1
		for i := 0; i < compIdx; i++ {
			if path[i].Base().ID == comp.FirstKept {
				kept = i
				break
			}
		}
		if kept < 0 {
			return Context{}, fmt.Errorf("agentsession: compaction %s: first_kept %q is not on the path before it", comp.ID, comp.FirstKept)
		}
		settings = checkpointSettings(comp)
		ctx.Entries = append(ctx.Entries, comp)
		ctx.Items = append(ctx.Items, comp.Summary)
		ctx.ItemEntries = append(ctx.ItemEntries, comp)
		for _, item := range comp.Pinned {
			ctx.Items = append(ctx.Items, item)
			ctx.ItemEntries = append(ctx.ItemEntries, comp)
		}
		for _, e := range path[kept:compIdx] {
			ctx.Entries = append(ctx.Entries, e)
			if item := contextItem(e); item != nil {
				ctx.Items = append(ctx.Items, item)
				ctx.ItemEntries = append(ctx.ItemEntries, e)
			}
		}
		start = compIdx + 1
	}
	// The checkpoint stands in for every config entry up to the
	// compaction, kept window included; only entries after it replay.
	for _, e := range path[start:] {
		if c, ok := e.(*ConfigEntry); ok {
			settings = settings.Apply(c)
		}
		ctx.Entries = append(ctx.Entries, e)
		if item := contextItem(e); item != nil {
			ctx.Items = append(ctx.Items, item)
			ctx.ItemEntries = append(ctx.ItemEntries, e)
		}
	}
	ctx.Settings = settings
	if omit && !settings.Omit.IsZero() {
		ctx.leaveOut(path)
		ctx.replaceParts(path)
	}
	ctx.Trust = PathTrust(path)
	return ctx, nil
}

// checkpointSettings returns the settings a compaction's checkpoint
// puts in force, as context building takes them: written whole, so no
// entry before it is named by a later keep or hash.
func checkpointSettings(c *CompactionEntry) Settings {
	s := c.Config
	s.InstructionsParts = cloneParts(c.Config.InstructionsParts)
	s.InstructionsOmitted = cloneOmitted(c.Config.InstructionsOmitted)
	s.Omit = c.Config.Omit.clone()
	s.left, s.lists = nil, nil
	return s
}

// leaveOut removes from the items the entries the omit in force
// excludes, and records them in OmittedItems. The entries stay in
// Entries.
func (c *Context) leaveOut(path []Entry) {
	om := c.Settings.Omit
	listed := make(map[string]bool, len(om.Items))
	for _, id := range om.Items {
		listed[id] = true
	}
	var models map[string]string
	if om.Reasoning == OmitOtherModels {
		models = modelsOfOutput(path)
	}
	reasonOf := func(ie *ItemEntry) string {
		if listed[ie.ID] {
			return OmitItems
		}
		if m, ok := models[ie.ID]; ok && c.Settings.Model != "" && m != c.Settings.Model {
			return OmitOtherModels
		}
		return ""
	}
	items := make(openresponses.Items, 0, len(c.Items))
	entries := make([]Entry, 0, len(c.ItemEntries))
	gone := map[*PresentationEntry]bool{}
	for i, e := range c.ItemEntries {
		if ie, ok := e.(*ItemEntry); ok {
			if reason := reasonOf(ie); reason != "" {
				c.OmittedItems = append(c.OmittedItems, OmittedItem{Entry: ie, Reason: reason})
				continue
			}
		}
		if p, ok := e.(*PresentationEntry); ok {
			// Omit reaches item entries alone: a presentation sends its
			// items unless every entry it names is left out.
			if g, seen := gone[p]; seen {
				if g {
					continue
				}
			} else {
				var reasons []OmittedItem
				for _, ie := range c.named[p] {
					if reason := reasonOf(ie); reason != "" {
						reasons = append(reasons, OmittedItem{Entry: ie, Reason: reason})
					}
				}
				gone[p] = len(reasons) > 0 && len(reasons) == len(c.named[p])
				if gone[p] {
					c.OmittedItems = append(c.OmittedItems, reasons...)
					continue
				}
			}
		}
		items = append(items, c.Items[i])
		entries = append(entries, e)
	}
	c.Items, c.ItemEntries = items, entries
}

// replaceParts sends the outputs and the image parts the omit in force
// reaches with its placeholders in their place, among the items of item
// entries left after leaveOut: first each output Outputs lists, then
// the image parts Images reaches, counted over what remains. The
// session's items are not modified; Items holds copies.
func (c *Context) replaceParts(path []Entry) {
	om := c.Settings.Omit
	if om.Outputs != nil {
		for i, e := range c.ItemEntries {
			ie, ok := e.(*ItemEntry)
			if !ok {
				continue
			}
			text, listed := om.Outputs.TextFor(ie.ID)
			if !listed {
				continue
			}
			out, ok := c.Items[i].(*openresponses.FunctionCallOutput)
			if !ok {
				continue
			}
			sent := *out
			sent.Output = openresponses.FunctionCallOutputData{Text: text}
			c.Items[i] = &sent
			c.ReplacedItems = append(c.ReplacedItems, ReplacedItem{Entry: ie, Reason: OmitOutputsReason})
		}
	}
	im := om.Images
	if im == nil {
		return
	}
	// reached says whether the n-th image part, counted in request order
	// over item entries' items, at the i-th item, is replaced.
	var reached func(i, n int) bool
	if im.Before != "" {
		at := map[string]int{}
		for i, e := range path {
			at[e.Base().ID] = i
		}
		before, ok := at[im.Before]
		if !ok {
			return // names nothing
		}
		reached = func(i, _ int) bool {
			pos, ok := at[c.ItemEntries[i].Base().ID]
			return ok && pos < before
		}
	} else {
		total := 0
		for i, e := range c.ItemEntries {
			if _, ok := e.(*ItemEntry); ok {
				total += len(imageParts(c.Items[i]))
			}
		}
		reached = func(_, n int) bool { return n < total-im.Keep }
	}
	n := 0
	for i, e := range c.ItemEntries {
		ie, ok := e.(*ItemEntry)
		if !ok {
			continue
		}
		parts := imageParts(c.Items[i])
		replace := map[int]bool{}
		for _, p := range parts {
			if reached(i, n) {
				replace[p] = true
			}
			n++
		}
		if len(replace) == 0 {
			continue
		}
		c.Items[i] = withPlaceholders(c.Items[i], replace, im.Placeholder)
		c.ReplacedItems = append(c.ReplacedItems, ReplacedItem{Entry: ie, Reason: OmitImagesReason, Parts: len(replace)})
	}
}

// contentOf returns the parts of an item that may hold an input_image:
// a message's content, and a function call output's output when it is
// a list of parts.
func contentOf(item openresponses.Item) openresponses.Contents {
	switch v := item.(type) {
	case *openresponses.Message:
		return v.Content
	case *openresponses.FunctionCallOutput:
		return v.Output.Parts
	}
	return nil
}

// imageParts returns the indexes of the input_image parts of an item, in
// order.
func imageParts(item openresponses.Item) []int {
	var out []int
	for i, p := range contentOf(item) {
		if _, ok := p.(*openresponses.InputImage); ok {
			out = append(out, i)
		}
	}
	return out
}

// withPlaceholders returns a copy of item whose parts at the indexes
// replace are input_text parts holding text.
func withPlaceholders(item openresponses.Item, replace map[int]bool, text string) openresponses.Item {
	parts := slices.Clone(contentOf(item))
	for i := range parts {
		if replace[i] {
			parts[i] = &openresponses.InputText{Text: text}
		}
	}
	switch v := item.(type) {
	case *openresponses.Message:
		sent := *v
		sent.Content = parts
		return &sent
	case *openresponses.FunctionCallOutput:
		sent := *v
		sent.Output = openresponses.FunctionCallOutputData{Parts: parts}
		return &sent
	}
	return item
}

// modelsOfOutput returns, for each item entry on the path that holds a
// reasoning item and names the response that produced it, the model in
// force at the entry: the model the settings hold there, the path from
// its root replayed as the context algorithm replays it, with a
// compaction's checkpoint standing for what it folded. A response
// entry's own model is not read: it is the provider's name for the model
// that answered, a snapshot of the alias the request named, and is not
// comparable with the model a request carries. An item written with no
// model in force has no entry in the map: an empty name attributes
// nothing.
func modelsOfOutput(path []Entry) map[string]string {
	models := map[string]string{}
	model := ""
	for _, e := range path {
		switch v := e.(type) {
		case *ConfigEntry:
			if v.Replace {
				model = ""
			}
			if v.Model != "" {
				model = v.Model
			}
		case *CompactionEntry:
			model = v.Config.Model
		case *ItemEntry:
			// An empty model name attributes nothing: an item produced
			// under no named model is sent to every model.
			if _, ok := v.Item.(*openresponses.ReasoningItem); ok && v.ResponseID != "" && model != "" {
				models[v.ID] = model
			}
		}
	}
	return models
}

// contextItem returns the item an entry contributes to the context, or
// nil. A compaction is handled by BuildContext, not here, because only
// the last one on the path applies.
func contextItem(e Entry) openresponses.Item {
	switch v := e.(type) {
	case *ItemEntry:
		return v.Item
	case *BranchSummaryEntry:
		return v.Summary
	}
	return nil
}

// Context builds the context at the current leaf. With no leaf it is
// empty.
func (s *Session) Context() (Context, error) {
	return s.ContextAt(s.Leaf())
}

// ContextAt builds the context at entry id, the request a model call
// appended after that entry would receive. An empty id yields an empty
// context.
func (s *Session) ContextAt(id string) (Context, error) {
	if id == "" {
		return Context{}, nil
	}
	path := s.Path(id)
	if path == nil {
		return Context{}, fmt.Errorf("agentsession: %w: %s", ErrNoEntry, id)
	}
	return BuildContext(path)
}

// OutputEntries returns the item entries on path that hold the output
// of resp, in path order. It is the format's rule for finding a
// response's own output items, stated in RFC 0001 under "Request
// context of a response", and it is the one implementation: a reader
// that needs those items, and one that needs to exclude them, must
// agree or the same file rebuilds two different requests.
//
// Walking back from the end of path: an entry that is not an item
// entry is skipped, an item entry whose Response names resp is one of
// its output items, and the walk stops at the first item entry that
// names another response or none. A response with no ResponseID has
// no output items.
//
// path is resp's path with resp itself at the end, or that path
// without it; either gives the same answer, since an entry that is
// not an item entry is skipped. It MUST NOT run past resp: a path
// that continues beyond the response ends in the next call's items,
// the walk stops on the first of them, and the result is an empty
// slice rather than an error. Only the matching item entries are
// returned, never the entries skipped between them: those are on the
// path for their own reasons and stay there.
//
// The returned entries are the session's own, not copies. A caller
// that serves their items to something that records must clone them;
// a caller that only reads the path need not.
func OutputEntries(path []Entry, resp *ResponseEntry) []*ItemEntry {
	if resp == nil || resp.ResponseID == "" {
		return nil
	}
	var output []*ItemEntry
	for i := len(path) - 1; i >= 0; i-- {
		item, ok := path[i].(*ItemEntry)
		if !ok {
			continue
		}
		if item.ResponseID == "" || item.ResponseID != resp.ResponseID {
			break
		}
		output = append(output, item)
	}
	// The walk runs backward; the result is in path order, which is
	// the order the model produced the items in.
	slices.Reverse(output)
	return output
}

// RequestContext rebuilds the context of the request that produced the
// response entry id: the path to the entry with the response's own
// output items removed, as [OutputEntries] finds them. Only those item
// entries are removed; everything else on the path stays, so an entry
// another layer wrote between two output items of one response, which
// contributes nothing to context, leaves the rebuilt request and its
// hash alone. For a compaction or a branch summary it is the context of
// the request that wrote the summary, as the entry's [SummaryRequest] has
// it, and [ErrNoHash] for an entry that records none.
func (s *Session) RequestContext(id string) (Context, error) {
	return s.requestContext(id, true)
}

// PathRequestContext is [Session.RequestContext] for a reader holding a
// root-first path and not its session, a projection among them: the
// context of the request that produced the response entry the path ends
// at, the path before it with the response's own output items removed.
func PathRequestContext(path []Entry) (Context, error) {
	if len(path) == 0 {
		return Context{}, errors.New("agentsession: empty path")
	}
	resp, ok := path[len(path)-1].(*ResponseEntry)
	if !ok {
		return Context{}, fmt.Errorf("agentsession: entry %s is a %s, not a response", path[len(path)-1].Base().ID, path[len(path)-1].EntryType())
	}
	return requestContextAt(path[:len(path)-1], resp, true)
}

// requestContext is RequestContext with the omit setting applied when
// omit is set; see buildContext.
func (s *Session) requestContext(id string, omit bool) (Context, error) {
	e, ok := s.Entry(id)
	if !ok {
		return Context{}, fmt.Errorf("agentsession: %w: %s", ErrNoEntry, id)
	}
	if isSummary(e) {
		return s.summaryContext(e.Base().Parent, e, omit, false)
	}
	resp, ok := e.(*ResponseEntry)
	if !ok {
		return Context{}, fmt.Errorf("agentsession: entry %s is a %s, which made no request", id, e.EntryType())
	}
	path := s.Path(id)
	return requestContextAt(path[:len(path)-1], resp, omit) // drop the response entry itself
}

// requestContextAt rebuilds the context of the request that produced
// resp, a response whose parent is the last entry of path: path with
// the response's own output items removed, as [OutputEntries] finds
// them, and the omit setting applied when omit is set. resp need not
// be in the session: [Session.RequestHashFor] rebuilds the request of
// one about to be appended through it, and [Session.Verify] the request
// of one the session holds, so the two cannot disagree.
func requestContextAt(path []Entry, resp *ResponseEntry, omit bool) (Context, error) {
	output := OutputEntries(path, resp)
	if len(output) == 0 {
		return buildContext(path, omit)
	}
	drop := make(map[*ItemEntry]struct{}, len(output))
	for _, item := range output {
		drop[item] = struct{}{}
	}
	request := make([]Entry, 0, len(path))
	for _, e := range path {
		if item, ok := e.(*ItemEntry); ok {
			if _, skip := drop[item]; skip {
				continue
			}
		}
		request = append(request, e)
	}
	return buildContext(request, omit)
}

// ErrHashMismatch is returned by [Session.Verify] when the rebuilt
// request does not hash to the recorded value.
var ErrHashMismatch = errors.New("agentsession: request hash mismatch")

// ErrOmitDivergence is wrapped, beside [ErrHashMismatch], by the error
// that [Session.Verify] returns when the response's recorded hash is the
// request built with the items the omit in force leaves out: the writer
// sent, or hashed, what the record says a request leaves out. It is a
// divergence between the record and its own rule, and not a response
// that recorded no hash.
var ErrOmitDivergence = errors.New("agentsession: the recorded hash is the request without the omit setting applied")

// ErrOmitOverlap is returned by an append of a config entry whose omit
// outputs would put an entry in two groups of placeholder text: two of
// its own, or one of its own and one in force of another text (RFC
// 0001, Items left out of the context, since 0.16). A reader takes such
// a member as a form the format does not define, which changes nothing.
var ErrOmitOverlap = errors.New("agentsession: an omit outputs would put an entry in two groups")

// ErrNoHash is returned by [Session.Verify] for a response entry that
// recorded no request hash, and for a compaction or a branch summary whose
// request recorded none, or that recorded no request, as none did before
// 0.28. The entry is not verified and not
// mismatched: there was nothing to check. A writer records no hash
// when it cannot stand behind one, which is what a layer that edits
// the request outside the transcript leaves behind, so a caller that
// accepts unverified requests opts in with [errors.Is] rather than by
// reading err == nil.
var ErrNoHash = errors.New("agentsession: no request hash recorded")

// Verify rebuilds the request for the response entry id, or the one that
// wrote the summary of the compaction or the branch summary id, and checks
// that it hashes to the RequestHash recorded. nil means it does,
// [ErrHashMismatch] that it does not, and [ErrNoHash] that there was
// nothing to check it against. A branch summary in a fork's prefix, whose
// branch the fork does not hold, is [ErrNoEntry]: its origin checks it. A
// redacted session is held to it as any other: its responses' hashes
// are its own, which a redactor sets with [Session.SetRequestHash], so
// a mismatch on a redacted entry is one like any other (RFC 0001,
// Redaction).
func (s *Session) Verify(id string) error {
	ctx, err := s.RequestContext(id)
	if err != nil {
		return err
	}
	e, _ := s.Entry(id)
	recorded := ""
	if resp, ok := e.(*ResponseEntry); ok {
		recorded = resp.RequestHash
	} else {
		recorded = SummaryRequestOf(e).RequestHash
	}
	if recorded == "" {
		return fmt.Errorf("%w: %s %s", ErrNoHash, e.EntryType(), id)
	}
	got, err := contextHash(ctx)
	if err != nil {
		return err
	}
	if got != recorded {
		if len(ctx.OmittedItems) > 0 || len(ctx.ReplacedItems) > 0 {
			// The record leaves items out of this request, or sends
			// placeholders for parts of them. A hash that is the request
			// as the path holds it says the writer disagreed with the
			// rule it wrote down.
			if bare, err := s.requestContext(id, false); err == nil {
				if h, err := contextHash(bare); err == nil && h == recorded {
					return fmt.Errorf("%w: %s %s recorded %s, the request without the %d item(s) the omit setting leaves out or the %d it sends placeholders in: %w", ErrHashMismatch, e.EntryType(), id, recorded, len(ctx.OmittedItems), len(ctx.ReplacedItems), ErrOmitDivergence)
				}
			}
		}
		return fmt.Errorf("%w: %s %s recorded %s, rebuilt %s", ErrHashMismatch, e.EntryType(), id, recorded, got)
	}
	return nil
}

// contextHash is the request hash of the request ctx builds, as
// [Session.Verify] and [Session.RequestHashFor] both compute it.
func contextHash(ctx Context) (string, error) {
	data, err := ctx.RequestJSON()
	if err != nil {
		return "", err
	}
	return HashRequestJSON(data)
}

// RequestHashFor computes the request_hash r would verify with were it
// appended under parent: the hash of the request the session rebuilds
// for it, the path to parent with r's own output items removed, as
// [Session.Verify] rebuilds and hashes it, through the same code, so a
// response that carries the value verifies. r's output items are the
// items on that path that name its ResponseID, which a writer appends
// before r. An empty parent is the session's leaf, where [Session.Append]
// and [Session.Commit] put an entry whose Parent is empty. A parent the
// session does not hold is [ErrNoEntry]. r is not changed, and its own
// RequestHash plays no part.
//
// It is how a redactor gives a redacted response its request_hash (RFC
// 0001, Redaction): a redacted session hashes independently, so the
// value is the one its own request rebuilds to, never the original's,
// which no longer matches once anything on the path was redacted.
// Commit the entries the response's path holds first, in the session
// the response will be committed to. A redacted response gets a
// request_hash only when the entry it was made from carried one; one
// whose original recorded none gets none, since nothing vouches that
// the request was sent as recorded. [Session.SetRequestHash] applies
// that rule.
func (s *Session) RequestHashFor(parent string, r *ResponseEntry) (string, error) {
	if r == nil {
		return "", fmt.Errorf("agentsession: nil response")
	}
	s.mu.RLock()
	if parent == "" {
		parent = s.leaf
	}
	var path []Entry
	if parent != "" {
		if path = s.path(parent); path == nil {
			s.mu.RUnlock()
			return "", fmt.Errorf("agentsession: %w: %s", ErrNoEntry, parent)
		}
	}
	s.mu.RUnlock()
	ctx, err := requestContextAt(path, r, true)
	if err != nil {
		return "", err
	}
	return contextHash(ctx)
}

// SetRequestHash sets r's RequestHash to [Session.RequestHashFor] under
// r's Parent, empty meaning the leaf, as Commit fills it, when r carries
// one, and leaves r without one when it carries none. A redactor calls
// it on each response it has rewritten and remapped, which still holds
// the original's request_hash or none, just before committing it: the
// original's is replaced, and a response whose original recorded none
// gets none (RFC 0001, Redaction). A response made from one whose
// request_hash did not verify in the original must get none, so a
// redaction never certifies a request the original could not: the
// redactor clears RequestHash on such a response before calling, since
// only it has the original. On an error r is not changed.
func (s *Session) SetRequestHash(r *ResponseEntry) error {
	if r == nil {
		return fmt.Errorf("agentsession: nil response")
	}
	if r.RequestHash == "" {
		return nil
	}
	h, err := s.RequestHashFor(r.Base().Parent, r)
	if err != nil {
		return err
	}
	r.RequestHash = h
	return nil
}

// ContextHash computes the context hash at entry id, as RFC 0002
// defines it: the key a store can compute as it appends and a router can
// key a provider's cached prefix on. It is defined over the path ending
// at the entry by the entry's type and not by any later leaf. An item,
// config, compaction or branch_summary contributes; a response, a record
// entry and an extension entry do not. The value before any
// contributing entry is the hash of the canonical null; a
// non-contributing entry takes its parent's; a contributing entry hashes
// the three-element array of its parent's context hash, its type and
// its content hash as the section defines, with the per-run provenance
// members removed from the body first and a compaction's first_kept
// replaced by the context hash and type of the entry it names.
//
// It excludes ts and parents, it is incremental, and two sessions whose
// contributing entries are byte-identical share it. It is not
// request_hash: on a path with no compaction the two identify the same
// request, and after a fold they part.
func (s *Session) ContextHash(id string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	path := s.path(id)
	if path == nil {
		return "", fmt.Errorf("%w: %s", ErrNoEntry, id)
	}
	ctx, err := HashRequestJSON([]byte("null"))
	if err != nil {
		return "", err
	}
	at := map[string]string{} // context hash at each entry on the path
	types := map[string]string{}
	for _, e := range path {
		b := e.Base()
		types[b.ID] = e.EntryType()
		if !contributes(e) {
			at[b.ID] = ctx
			continue
		}
		content, err := contextContentHash(e, at, types)
		if err != nil {
			return "", err
		}
		step, err := json.Marshal([]string{ctx, e.EntryType(), content})
		if err != nil {
			return "", err
		}
		ctx, err = HashRequestJSON(step)
		if err != nil {
			return "", err
		}
		at[b.ID] = ctx
	}
	return ctx, nil
}

// contributes reports whether an entry enters the context hash: the
// four types that carry context, by type and not by whether a later
// leaf's compaction would select them.
func contributes(e Entry) bool {
	switch e.EntryType() {
	case TypeItem, TypeConfig, TypeCompaction, TypeBranchSummary:
		return true
	}
	return false
}

// contextContentHash is the content hash the context hash uses for one
// contributing entry: the body with legacy_id, normalised and redacted,
// in whatever form, removed for every type, response, source and queued_from removed from an
// item, and from_link, failed, copied_from, trust and instructions_part where the format defines them, an
// instructions part's trust from a config and a compaction's checkpoint, from removed from a branch_summary, trust
// and request (0.28) removed from a branch_summary and a compaction where defined, requested and instructions from a
// compaction where defined (0.21), and a compaction's
// first_kept replaced by [context hash, type] of the entry it names
// when that entry is on the path and by null otherwise.
func contextContentHash(e Entry, at, types map[string]string) (string, error) {
	data, err := MarshalEntry(e)
	if err != nil {
		return "", err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return "", err
	}
	body := make(map[string]json.RawMessage, len(all))
	for k, v := range all {
		if isEnvelopeKey(k) || IsHistoryMember(k) {
			// History members record how the line came to be written,
			// in whatever form, and never reach a request.
			continue
		}
		body[k] = v
	}
	if SummaryRequestOf(e) != nil {
		// What the summary was made from reaches no request after it.
		delete(body, "request")
	}
	switch e.EntryType() {
	case TypeItem:
		delete(body, "response")
		delete(body, "source")
		delete(body, "queued_from")
		if e.(*ItemEntry).FromLink != "" {
			delete(body, "from_link")
		}
		if e.(*ItemEntry).Failed {
			// A record member that reaches no request.
			delete(body, "failed")
		}
		if e.(*ItemEntry).CopiedFrom != nil {
			// Provenance, which reaches no request.
			delete(body, "copied_from")
		}
		if e.(*ItemEntry).Trust != nil {
			delete(body, "trust")
		}
		if e.(*ItemEntry).Layers() != nil {
			// A record member that reaches no request (0.17), in either
			// of its forms (0.18).
			delete(body, "instructions_part")
		}
	case TypeConfig:
		// A part's trust, as an item's, reaches no request (0.17).
		if raw, ok := body["instructions_parts"]; ok {
			body["instructions_parts"] = withoutPartTrust(raw)
		}
	case TypeBranchSummary:
		delete(body, "from")
		if e.(*BranchSummaryEntry).Trust != nil {
			// A record member that reaches no request.
			delete(body, "trust")
		}
	case TypeCompaction:
		if e.(*CompactionEntry).Trust != nil {
			delete(body, "trust")
		}
		if e.(*CompactionEntry).Requested {
			// Record members that reach no request (0.21).
			delete(body, "requested")
			if e.(*CompactionEntry).Instructions != "" {
				delete(body, "instructions")
			}
		}
		var checkpoint map[string]json.RawMessage
		if raw, ok := body["config"]; ok && json.Unmarshal(raw, &checkpoint) == nil {
			if parts, ok := checkpoint["instructions_parts"]; ok {
				checkpoint["instructions_parts"] = withoutPartTrust(parts)
				if out, err := json.Marshal(checkpoint); err == nil {
					body["config"] = out
				}
			}
		}
		var named string
		if raw, ok := body["first_kept"]; ok {
			_ = json.Unmarshal(raw, &named)
		}
		if ctx, ok := at[named]; ok {
			sub, _ := json.Marshal([]string{ctx, types[named]})
			body["first_kept"] = sub
		} else {
			body["first_kept"] = json.RawMessage("null")
		}
	}
	bodyJSON, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	return HashRequestJSON(bodyJSON)
}

// withoutPartTrust returns a list of instructions parts with each
// element's trust removed where it is in the form the format defines
// (0.17), for the context hash; anything else is returned as it is.
func withoutPartTrust(raw json.RawMessage) json.RawMessage {
	var parts []map[string]json.RawMessage
	if json.Unmarshal(raw, &parts) != nil {
		return raw
	}
	changed := false
	for _, p := range parts {
		if t, ok := p["trust"]; ok && trustForm(t) {
			delete(p, "trust")
			changed = true
		}
	}
	if !changed {
		return raw
	}
	out, err := json.Marshal(parts)
	if err != nil {
		return raw
	}
	return out
}
