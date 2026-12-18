package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/ChristopherDavenport/agentsession"
	"github.com/ChristopherDavenport/openresponses"
)

// textWidth bounds the free text shown for an entry or item.
const textWidth = 72

// describeEntry renders one entry on one line. With full set, the
// entries that carry opaque data print it instead of its size.
func describeEntry(e agentsession.Entry, full bool) string {
	switch v := e.(type) {
	case *agentsession.ItemEntry:
		s := describeItem(v.Item)
		if v.ResponseID != "" {
			s += " (" + v.ResponseID + ")"
		}
		if v.Source != nil {
			s += " from " + describeTrigger(v.Source)
		}
		if v.Visible != nil && !*v.Visible {
			s = "hidden " + s
		}
		return s
	case *agentsession.ResponseEntry:
		parts := []string{v.ResponseID, orDash(v.Model), string(v.Status)}
		if v.Usage != nil {
			parts = append(parts, fmt.Sprintf("%d+%d tokens", v.Usage.InputTokens, v.Usage.OutputTokens))
		}
		if v.RequestHash != "" {
			parts = append(parts, "hash "+shorten(v.RequestHash, 19))
		}
		if v.Attempts > 1 {
			parts = append(parts, fmt.Sprintf("%d attempts", v.Attempts))
		}
		if v.Error != nil {
			parts = append(parts, "error "+describeText(v.Error.Message))
		}
		return strings.Join(parts, " ")
	case *agentsession.ConfigEntry:
		var parts []string
		if v.Replace {
			parts = append(parts, "replace")
		}
		if v.Model != "" {
			parts = append(parts, "model "+v.Model)
		}
		if v.Instructions != nil {
			parts = append(parts, "instructions "+describeText(*v.Instructions))
		}
		if len(v.InstructionsParts) > 0 {
			parts = append(parts, "instructions "+describeParts(v.InstructionsParts))
		}
		if n := len(v.InstructionsOmitted); n > 0 {
			ids := make([]string, 0, n)
			for _, o := range v.InstructionsOmitted {
				if o.ID == "" && o.Keep > 0 {
					if o.Of != "" {
						ids = append(ids, fmt.Sprintf("+%d of %s", o.Keep, shortID(o.Of)))
						continue
					}
					ids = append(ids, fmt.Sprintf("+%d", o.Keep))
					continue
				}
				ids = append(ids, o.ID+" ("+o.Reason+")")
			}
			parts = append(parts, fmt.Sprintf("omitted %s", strings.Join(ids, ", ")))
		} else if v.InstructionsOmitted != nil {
			parts = append(parts, "omitted cleared")
		}
		if v.Omit != nil {
			parts = append(parts, describeOmit(*v.Omit))
		}
		if v.Reasoning != nil {
			parts = append(parts, "reasoning")
		}
		if v.Text != nil {
			parts = append(parts, "text")
		}
		for _, t := range v.ToolsAdded {
			parts = append(parts, "+"+orDash(agentsession.ToolName(t)))
		}
		for _, n := range v.ToolsRemoved {
			parts = append(parts, "-"+n)
		}
		for _, k := range sortedKeys(v.Extra) {
			parts = append(parts, "extra."+k)
		}
		if len(parts) == 0 {
			return "no change"
		}
		return strings.Join(parts, ", ")
	case *agentsession.CompactionEntry:
		s := "first kept " + shortID(v.FirstKept) + "; " + describeItem(v.Summary)
		if n := len(v.Pinned); n > 0 {
			s += fmt.Sprintf("; %d pinned", n)
		}
		if v.TokensBefore > 0 {
			s += fmt.Sprintf(" (%d tokens before)", v.TokensBefore)
		}
		return s
	case *agentsession.BranchSummaryEntry:
		return "from " + shortID(v.From) + "; " + describeItem(v.Summary)
	case *agentsession.PresentationEntry:
		switch {
		case v.Withdraws():
			return fmt.Sprintf("withdraws %d", len(v.Of))
		case len(v.Items) == 0:
			return fmt.Sprintf("%d sent as nothing", len(v.Of))
		}
		return fmt.Sprintf("%d sent as %d item(s)", len(v.Of), len(v.Items))
	case *agentsession.LabelEntry:
		if v.Label == nil {
			return shortID(v.Target) + " cleared"
		}
		return shortID(v.Target) + " = " + *v.Label
	case *agentsession.InfoEntry:
		if v.Name != "" {
			return "name " + describeText(v.Name)
		}
		return "info"
	case *agentsession.EnvEntry:
		var parts []string
		if v.CWD != "" {
			parts = append(parts, "cwd "+v.CWD)
		}
		if v.VCS != nil {
			s := v.VCS.System + " " + shorten(v.VCS.Revision, 12)
			if v.VCS.Dirty {
				s += " dirty"
			}
			parts = append(parts, s)
		}
		if v.Files != nil {
			parts = append(parts, fmt.Sprintf("%d read, %d written", len(v.Files.Read), len(v.Files.Written)))
		}
		if len(v.Tools) > 0 {
			parts = append(parts, fmt.Sprintf("%d tool(s)", len(v.Tools)))
		}
		if v.Workspace != nil {
			w := strings.TrimSpace(v.Workspace.Kind + " " + shorten(v.Workspace.Ref, 20))
			for _, m := range [][2]string{{"host", v.Workspace.Host}, {"instance", v.Workspace.Instance}} {
				if m[1] != "" {
					w += " " + m[0] + " " + shorten(m[1], 20)
				}
			}
			parts = append(parts, w)
		}
		if v.Place != nil {
			parts = append(parts, describePlace(v.Place))
		}
		switch n := len(v.Checkouts); {
		case v.Checkouts == nil:
		case n == 0:
			parts = append(parts, "no checkouts")
		case n == 1:
			parts = append(parts, "1 checkout")
		default:
			parts = append(parts, fmt.Sprintf("%d checkouts", n))
		}
		return strings.Join(parts, ", ")
	case *agentsession.OutcomeEntry:
		parts := []string{v.Kind}
		if v.Target != "" {
			parts = append(parts, "on "+shortID(v.Target))
		}
		if v.Score != nil {
			parts = append(parts, fmt.Sprintf("score %g", *v.Score))
		}
		if v.Pass != nil {
			if *v.Pass {
				parts = append(parts, "pass")
			} else {
				parts = append(parts, "fail")
			}
		}
		if v.Label != "" {
			parts = append(parts, v.Label)
		}
		return strings.Join(parts, " ")
	case *agentsession.LinkEntry:
		s := v.Rel + " " + v.Session
		if v.CallID != "" {
			s += " via " + v.CallID
		}
		if v.Target != "" && v.Cancel == "" {
			s += " judging " + shortID(v.Target)
		}
		if v.URL != "" {
			s += " at " + v.URL
		}
		if v.Task != "" {
			s += " task " + v.Task
		}
		if v.Context != "" {
			s += " context " + v.Context
		}
		if v.Cancel != "" {
			s += " cancel " + v.Cancel + " for " + shortID(v.Target)
		}
		return s
	case *agentsession.RunEntry:
		parts := []string{v.Phase, v.RunID}
		if v.IsStart() {
			parts = append(parts, v.Source)
		} else {
			parts = append(parts, v.Reason)
			if len(v.Pending) > 0 {
				parts = append(parts, fmt.Sprintf("pending %s", strings.Join(v.Pending, ",")))
			}
		}
		if v.Ref != "" {
			parts = append(parts, "ref "+describeText(v.Ref))
		}
		return strings.Join(parts, " ")
	case *agentsession.DispatchEntry:
		if v.IdempotencyKey != "" {
			return v.CallID + " to tool, key " + describeText(v.IdempotencyKey)
		}
		return v.CallID + " to tool"
	case *agentsession.ResultEntry:
		s := v.CallID + " returned " + describeItem(v.Item)
		if v.Failed {
			s += ", failed"
		}
		return s
	case *agentsession.DecisionEntry:
		parts := []string{v.Verdict, v.CallID}
		if v.By != "" {
			parts = append(parts, "by "+v.By)
		}
		if v.Reason != "" {
			parts = append(parts, describeText(v.Reason))
		}
		if len(v.Args) > 0 {
			parts = append(parts, "args rewritten")
		}
		return strings.Join(parts, " ")
	case *agentsession.QueuedEntry:
		s := v.Mode + " " + describeItem(v.Item)
		if v.Deliver {
			s = "delivered " + s
		}
		if v.Trigger != nil {
			s += " from " + describeTrigger(v.Trigger)
		}
		if v.Ref != "" {
			s += " ref " + describeText(v.Ref)
		}
		return s
	case *agentsession.CustomEntry:
		// The namespace is the whole point of a custom entry: it is what
		// says which application wrote it and what its data means.
		return v.NS + " " + describeData(v.Data, full)
	case *agentsession.UnknownEntry:
		// An extension type, which a reader preserves without
		// understanding. The type is in the type column.
		return "extension " + describeData(v.Raw, full)
	default:
		return "(unknown entry type)"
	}
}

// describeData renders an opaque payload: its size, or the data
// itself when the caller asked for it.
func describeData(data []byte, full bool) string {
	if len(data) == 0 {
		return "(no data)"
	}
	if full {
		return collapse(string(data))
	}
	return fmt.Sprintf("(%d bytes)", len(data))
}

// describeParts renders a config entry's instruction parts: the ID of
// every part in order, with the size of the ones that carry their
// text, "=" for the ones a delta names by hash alone, and "+n" for a
// run of n parts a delta keeps as they are.
func describeParts(parts []agentsession.InstructionPart) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		switch {
		case p.ID == "" && p.Keep > 0:
			out = append(out, fmt.Sprintf("+%d", p.Keep))
		case p.Text == "" && p.Hash != "":
			out = append(out, p.ID+"=")
		default:
			out = append(out, fmt.Sprintf("%s(%dB)", p.ID, len(p.Text)))
		}
	}
	return "[" + strings.Join(out, " ") + "]"
}

// describeTrigger renders what brought an input in.
func describeTrigger(t *agentsession.Trigger) string {
	s := t.Kind
	if t.Ref != "" {
		s = strings.TrimSpace(s + " " + shorten(t.Ref, 24))
	}
	if t.Source != "" {
		s += " via " + t.Source
	}
	return s
}

// describeItem renders one Open Responses item on one line.
func describeItem(it openresponses.Item) string {
	switch v := it.(type) {
	case nil:
		return "-"
	case *openresponses.Message:
		text := v.Content.Text()
		if text == "" {
			return string(v.Role) + ": " + partTypes(v.Content)
		}
		return string(v.Role) + ": " + describeText(text)
	case *openresponses.FunctionCall:
		return "call " + v.Name + "(" + describeText(v.Arguments) + ")"
	case *openresponses.FunctionCallOutput:
		text := v.Output.Text
		if v.Output.Parts != nil {
			text = v.Output.Parts.Text()
			if text == "" {
				text = partTypes(v.Output.Parts)
			}
		}
		return "output " + v.CallID + ": " + describeText(text)
	case *openresponses.ReasoningItem:
		text := v.Summary.Text()
		if text == "" {
			text = v.Content.Text()
		}
		if text == "" && v.EncryptedContent != "" {
			return "reasoning (encrypted)"
		}
		return "reasoning: " + describeText(text)
	case *openresponses.Compaction:
		return "compaction (encrypted)"
	case *openresponses.ItemReference:
		return "reference " + v.ID
	default:
		return it.ItemType()
	}
}

// partTypes lists the content types of parts without text.
func partTypes(c openresponses.Contents) string {
	if len(c) == 0 {
		return "(empty)"
	}
	types := make([]string, len(c))
	for i, p := range c {
		types[i] = p.ContentType()
	}
	return "[" + strings.Join(types, ", ") + "]"
}

// describePlace renders an env entry's place statement by the names of
// its top-level members, sorted. The statement is the format's opaque
// object, so the listing says which members it carries and not what
// they hold; a statement with no members says so. The names are quoted
// and bounded as any text is, since a member name is data the writer
// chose.
func describePlace(place json.RawMessage) string {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(place, &members); err != nil {
		return "place " + describeText(string(place))
	}
	if len(members) == 0 {
		return "place with no members"
	}
	return "place " + describeText(strings.Join(sortedKeys(members), ", "))
}

// describeText collapses whitespace and bounds the length, quoting
// the result so its edges are visible.
func describeText(s string) string {
	fields := strings.FieldsFunc(s, unicode.IsSpace)
	s = strings.Join(fields, " ")
	if s == "" {
		return `""`
	}
	return fmt.Sprintf("%q", shorten(s, textWidth))
}

// collapse puts a value on one line without bounding its length.
func collapse(s string) string {
	return strings.Join(strings.FieldsFunc(s, unicode.IsSpace), " ")
}

func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// describeOmit is how a config entry's omit member reads in a listing.
func describeOmit(o agentsession.Omit) string {
	if o.IsZero() {
		return "omit cleared"
	}
	var bits []string
	if o.Reasoning != "" {
		bits = append(bits, "reasoning "+o.Reasoning)
	}
	if n := len(o.Items); n > 0 {
		bits = append(bits, fmt.Sprintf("%d item(s)", n))
	}
	if o.Outputs != nil {
		if n := len(o.Outputs.Items); n > 0 || len(o.Outputs.Groups) == 0 {
			bits = append(bits, fmt.Sprintf("%d output(s) as %q", n, shorten(o.Outputs.Text, 20)))
		}
		for _, g := range o.Outputs.Groups {
			bits = append(bits, fmt.Sprintf("%d output(s) as %q", len(g.Items), shorten(g.Text, 20)))
		}
	}
	if i := o.Images; i != nil && i.Before != "" {
		bits = append(bits, "images before "+shortID(i.Before))
	} else if i != nil {
		bits = append(bits, fmt.Sprintf("images but the last %d", i.Keep))
	}
	return "omit " + strings.Join(bits, ", ")
}

// describeCheckout renders a checkout's state on one line: its path,
// then its branch, revision and dirtiness, and its upstream.
func describeCheckout(c *agentsession.Checkout) string {
	parts := []string{c.Path}
	if c.Branch != "" {
		parts = append(parts, "on "+c.Branch)
	}
	if c.VCS == nil {
		parts = append(parts, "unread")
	} else {
		v := strings.TrimSpace(c.VCS.System + " " + shorten(c.VCS.Revision, 12))
		if c.VCS.Dirty {
			v += " dirty"
		}
		parts = append(parts, v)
	}
	if u := c.Upstream; u != nil {
		parts = append(parts, strings.TrimSpace("upstream "+u.Name+" "+shorten(u.Revision, 12)))
	}
	return strings.Join(parts, " ")
}

// describeCheckoutChange renders one change [agentsession.CheckoutChanges]
// found, as the line printed under the env entry that made it.
func describeCheckoutChange(c agentsession.CheckoutChange) string {
	rev := func(co *agentsession.Checkout) string {
		if co.VCS == nil || co.VCS.Revision == "" {
			return "-"
		}
		return shorten(co.VCS.Revision, 12)
	}
	upstream := func(co *agentsession.Checkout) string {
		if co.Upstream == nil {
			return "-"
		}
		return strings.TrimSpace(co.Upstream.Name + " " + shorten(co.Upstream.Revision, 12))
	}
	switch c.Kind {
	case agentsession.CheckoutAdded:
		return "+ " + describeCheckout(c.After)
	case agentsession.CheckoutRemoved:
		return "- " + c.Path
	case agentsession.CheckoutRevision:
		return fmt.Sprintf("~ %s revision %s -> %s", c.Path, rev(c.Before), rev(c.After))
	case agentsession.CheckoutBranch:
		return fmt.Sprintf("~ %s branch %s -> %s", c.Path, orDash(c.Before.Branch), orDash(c.After.Branch))
	case agentsession.CheckoutUpstream:
		return fmt.Sprintf("~ %s upstream %s -> %s", c.Path, upstream(c.Before), upstream(c.After))
	case agentsession.CheckoutDirty:
		if c.After.VCS != nil && c.After.VCS.Dirty {
			return "~ " + c.Path + " dirty"
		}
		return "~ " + c.Path + " clean"
	default:
		return "~ " + c.Path + " changed"
	}
}
