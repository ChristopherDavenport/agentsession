package agentsession

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/ChristopherDavenport/agentsession/internal/jcs"
	"github.com/ChristopherDavenport/openresponses"
)

// entryOf decodes one entry line, failing the test if it does not.
func entryOf(t *testing.T, line string) Entry {
	t.Helper()
	e, err := UnmarshalEntry([]byte(line))
	if err != nil {
		t.Fatalf("UnmarshalEntry %s: %v", line, err)
	}
	return e
}

// canonicalEntry is e as MarshalEntry writes it, canonicalised.
func canonicalEntry(t *testing.T, e Entry) string {
	t.Helper()
	data, err := MarshalEntry(e)
	if err != nil {
		t.Fatal(err)
	}
	c, err := jcs.Transform(data)
	if err != nil {
		t.Fatal(err)
	}
	return string(c)
}

// withValues is line canonicalised with each pointer in set given its
// value, every pointer naming a string that is there.
func withValues(t *testing.T, line string, set map[string]string) string {
	t.Helper()
	v, err := parseValue([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	for ptr, val := range set {
		steps := strings.Split(strings.TrimPrefix(ptr, "/"), "/")
		cur := v
		for i, s := range steps {
			last := i == len(steps)-1
			switch c := cur.(type) {
			case map[string]any:
				if _, ok := c[s].(string); last && !ok {
					t.Fatalf("%s: no string at %s", line, ptr)
				}
				if last {
					c[s] = val
				}
				cur = c[s]
			case []any:
				n, err := strconv.Atoi(s)
				if err != nil || n >= len(c) {
					t.Fatalf("%s: no element at %s", line, ptr)
				}
				if last {
					c[n] = val
				}
				cur = c[n]
			default:
				t.Fatalf("%s: nothing at %s", line, ptr)
			}
		}
	}
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	c, err := jcs.Transform(data)
	if err != nil {
		t.Fatal(err)
	}
	return string(c)
}

// prefixRemap maps every entry ID starting o- to n- and every session ID
// starting s- to t-, and leaves the rest.
var prefixRemap = Remap{
	Entry: func(_, entry string) (string, bool) {
		rest, ok := strings.CutPrefix(entry, "o-")
		return "n-" + rest, ok
	},
	Session: func(id string) (string, bool) {
		rest, ok := strings.CutPrefix(id, "s-")
		return "t-" + rest, ok
	},
}

const tsLine = `"ts":"2026-10-16T09:00:00Z"`

// TestRemapRefsEveryMember: every member RFC 0001 has name an entry or a
// session is re-pointed, kept extras beside it stay where they were, and
// nothing else in the entry changes, a member in a form or on a relation
// that does not define it least of all.
func TestRemapRefsEveryMember(t *testing.T) {
	msg := `{"type":"message","role":"user","content":[{"type":"input_text","text":"o-text"}]}`
	for _, tt := range []struct {
		name, line string
		// moved maps each pointer that must be re-pointed to its new value.
		moved  map[string]string
		opaque bool
	}{
		{
			"item: parent, parents with an extra, queued_from",
			`{"type":"item","id":"x","parent":"o-p",` + tsLine + `,"parents":[{"entry":"o-a"},{"entry":"o-b","session":"s-1","x:note":"o-keep"}],"item":` + msg + `,"response":"o-resp","queued_from":"o-q","x:ref":"o-unknown","redacted":[1,[3,4]]}`,
			map[string]string{"/parent": "n-p", "/parents/0/entry": "n-a", "/parents/1/entry": "n-b", "/parents/1/session": "t-1", "/queued_from": "n-q"},
			false,
		},
		{
			"item: from_link, and one in another form left as body",
			`{"type":"item","id":"x","parent":"o-p",` + tsLine + `,"item":` + msg + `,"from_link":"o-link"}`,
			map[string]string{"/parent": "n-p", "/from_link": "n-link"},
			false,
		},
		{
			"item: from_link that is not a string",
			`{"type":"item","id":"x","parent":"o-p",` + tsLine + `,"item":` + msg + `,"from_link":["o-link"]}`,
			map[string]string{"/parent": "n-p"},
			false,
		},
		{
			"config: omit outputs items and images before",
			`{"type":"config","id":"x","parent":"o-p",` + tsLine + `,"omit":{"outputs":{"text":"o-cleared","items":["o-1","o-2"]},"images":{"before":"o-3","placeholder":"o-image"}}}`,
			map[string]string{"/parent": "n-p", "/omit/outputs/items/0": "n-1", "/omit/outputs/items/1": "n-2", "/omit/images/before": "n-3"},
			false,
		},
		{
			"config: omit images keep names no entry, and images in another form is body",
			`{"type":"config","id":"x","parent":"o-p",` + tsLine + `,"omit":{"items":["o-1"],"outputs":{"items":["o-2"]},"images":{"keep":2,"before":"o-3","placeholder":"p"}}}`,
			map[string]string{"/parent": "n-p", "/omit/items/0": "n-1"},
			false,
		},
		{
			"config: omit items and omitted parts' of",
			`{"type":"config","id":"x","parent":"o-p",` + tsLine + `,"omit":{"reasoning":"other_models","items":["o-1","o-2"]},"instructions_omitted":[{"keep":2,"of":"o-3","x:note":"o-keep"},{"id":"o-name","reason":"budget","size":1}],"instructions_parts":[{"id":"o-part","hash":"sha256:0000000000000000000000000000000000000000000000000000000000000000"}]}`,
			map[string]string{"/parent": "n-p", "/omit/items/0": "n-1", "/omit/items/1": "n-2", "/instructions_omitted/0/of": "n-3"},
			false,
		},
		{
			"config: an omit in another form names nothing",
			`{"type":"config","id":"x","parent":null,` + tsLine + `,"omit":{"items":["o-1"],"reasoning":5}}`,
			nil,
			false,
		},
		{
			"compaction: first_kept and the checkpoint's omit",
			`{"type":"compaction","id":"x","parent":"o-p",` + tsLine + `,"first_kept":"o-f","summary":` + msg + `,"config":{"model":"m","omit":{"items":["o-i"]},"instructions_omitted":[{"id":"o-name","reason":"r"}]}}`,
			map[string]string{"/parent": "n-p", "/first_kept": "n-f", "/config/omit/items/0": "n-i"},
			false,
		},
		{
			"compaction: the checkpoint's omit outputs and images",
			`{"type":"compaction","id":"x","parent":"o-p",` + tsLine + `,"first_kept":"o-f","summary":` + msg + `,"config":{"model":"m","omit":{"outputs":{"text":"o-t","items":["o-i"]},"images":{"before":"o-b","placeholder":"o-x"}}}}`,
			map[string]string{"/parent": "n-p", "/first_kept": "n-f", "/config/omit/outputs/items/0": "n-i", "/config/omit/images/before": "n-b"},
			false,
		},
		{
			"branch_summary: from",
			`{"type":"branch_summary","id":"x","parent":"o-p",` + tsLine + `,"from":"o-f","summary":` + msg + `}`,
			map[string]string{"/parent": "n-p", "/from": "n-f"},
			false,
		},
		{
			"label: target, and a redacted in another form names nothing",
			`{"type":"label","id":"x","parent":"o-p",` + tsLine + `,"target":"o-t","label":"o-label","redacted":["o-r",{"entry":"o-e"}]}`,
			map[string]string{"/parent": "n-p", "/target": "n-t"},
			false,
		},
		{
			"outcome: target",
			`{"type":"outcome","id":"x","parent":"o-p",` + tsLine + `,"kind":"eval","target":"o-t","details":{"target":"o-d"}}`,
			map[string]string{"/parent": "n-p", "/target": "n-t"},
			false,
		},
		{
			"dispatch: target",
			`{"type":"dispatch","id":"x","parent":"o-p",` + tsLine + `,"call_id":"o-call","target":"o-t"}`,
			map[string]string{"/parent": "n-p", "/target": "n-t"},
			false,
		},
		{
			"decision: target",
			`{"type":"decision","id":"x","parent":"o-p",` + tsLine + `,"call_id":"o-call","target":"o-t","verdict":"proceed"}`,
			map[string]string{"/parent": "n-p", "/target": "n-t"},
			false,
		},
		{
			"judged_by link: target and session",
			`{"type":"link","id":"x","parent":"o-p",` + tsLine + `,"rel":"judged_by","session":"s-judge","target":"o-t"}`,
			map[string]string{"/parent": "n-p", "/target": "n-t", "/session": "t-judge"},
			false,
		},
		{
			"cancel notice: target and session",
			`{"type":"link","id":"x","parent":"o-p",` + tsLine + `,"rel":"subsession","session":"s-child","call_id":"o-call","target":"o-link","cancel":"sent"}`,
			map[string]string{"/parent": "n-p", "/target": "n-link", "/session": "t-child"},
			false,
		},
		{
			"subsession link: a target it does not define names nothing",
			`{"type":"link","id":"x","parent":"o-p",` + tsLine + `,"rel":"subsession","session":"s-child","call_id":"o-call","target":"o-t"}`,
			map[string]string{"/parent": "n-p", "/session": "t-child"},
			false,
		},
		{
			"fork_of link: session",
			`{"type":"link","id":"x","parent":"o-p",` + tsLine + `,"rel":"fork_of","session":"s-origin","target":"o-t"}`,
			map[string]string{"/parent": "n-p", "/session": "t-origin"},
			false,
		},
		{
			"peer link with no session",
			`{"type":"link","id":"x","parent":"o-p",` + tsLine + `,"rel":"peer","session":"","call_id":"o-call","url":"https://o-host"}`,
			map[string]string{"/parent": "n-p"},
			false,
		},
		{
			"extension entry: its envelope alone",
			`{"type":"x:thing","id":"x","parent":"o-p",` + tsLine + `,"parents":[{"entry":"o-a","session":"s-1"}],"x:ref":"o-inside","redacted":[2]}`,
			map[string]string{"/parent": "n-p", "/parents/0/entry": "n-a", "/parents/0/session": "t-1"},
			true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := entryOf(t, tt.line)
			before := canonicalEntry(t, e)
			r, err := RemapRefs(e, prefixRemap)
			if err != nil {
				t.Fatal(err)
			}
			if got := canonicalEntry(t, e); got != before {
				t.Errorf("the input changed:\n%s\n%s", before, got)
			}
			want := withValues(t, before, tt.moved)
			if got := canonicalEntry(t, r.Entry); got != want {
				t.Errorf("remapped\n got %s\nwant %s", got, want)
			}
			if r.Opaque != tt.opaque {
				t.Errorf("Opaque = %v, want %v", r.Opaque, tt.opaque)
			}
			if len(r.Unmapped) > 0 {
				t.Errorf("Unmapped = %v, want none", r.Unmapped)
			}
			if b := r.Entry.Base(); b.ID != e.Base().ID || !b.Timestamp.Equal(e.Base().Timestamp) || b.ContentHash() != "" {
				t.Errorf("envelope: id %q ts %v content %q", b.ID, b.Timestamp, b.ContentHash())
			}
			// redacted names entries of the original by position: it is
			// no reference, and keeps its standing.
			in, inOK := RedactedOf(e)
			out, outOK := RedactedOf(r.Entry)
			if inOK != outOK || !slices.Equal(in, out) {
				t.Errorf("redacted %v %v, input %v %v", out, outOK, in, inOK)
			}
		})
	}
}

// TestRemapRefsUnmapped: a reference a callback leaves is written as it
// was and reported with its member, a reference of a kind with no
// callback is neither re-pointed nor reported, and an empty one names
// nothing.
func TestRemapRefsUnmapped(t *testing.T) {
	e := entryOf(t, `{"type":"item","id":"x","parent":"o-p",`+tsLine+`,"parents":[{"entry":"o-a"},{"entry":"x-b","session":"s-1"}],"item":{"type":"message","role":"user","content":[]},"queued_from":""}`)
	r, err := RemapRefs(e, Remap{Entry: prefixRemap.Entry})
	if err != nil {
		t.Fatal(err)
	}
	want := []Reference{{At: "/parents/1/entry", Session: "s-1", Entry: "x-b"}}
	if !reflect.DeepEqual(r.Unmapped, want) {
		t.Errorf("Unmapped = %+v, want %+v", r.Unmapped, want)
	}
	got := r.Entry.Base()
	if got.Parent != "n-p" || got.Parents[0] != (EntryRef{Entry: "n-a"}) || got.Parents[1] != (EntryRef{Session: "s-1", Entry: "x-b"}) {
		t.Errorf("parent %s parents %+v", got.Parent, got.Parents)
	}

	r, err = RemapRefs(e, Remap{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Unmapped) > 0 || canonicalEntry(t, r.Entry) != canonicalEntry(t, e) {
		t.Errorf("an empty Remap changed %s or reported %v", canonicalEntry(t, r.Entry), r.Unmapped)
	}
}

// TestRemapRefsSortsParents: re-pointed parents are written in the order
// the format has a writer write them, and a migration, which reads and
// does not write, keeps the order the line had.
func TestRemapRefsSortsParents(t *testing.T) {
	e := entryOf(t, `{"type":"item","id":"x","parent":"p",`+tsLine+`,"parents":[{"entry":"o-a"},{"entry":"o-b","x:note":1}],"item":{"type":"message","role":"user","content":[]}}`)
	swap := Remap{Entry: func(_, entry string) (string, bool) {
		switch entry {
		case "o-a":
			return "z", true
		case "o-b":
			return "a", true
		}
		return "", false
	}}
	r, err := RemapRefs(e, swap)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := canonicalEntry(t, r.Entry), withValues(t, `{"type":"item","id":"x","parent":"p",`+tsLine+`,"parents":[{"entry":"a","x:note":1},{"entry":"z"}],"item":{"type":"message","role":"user","content":[]}}`, nil); got != want {
		t.Errorf("sorted\n got %s\nwant %s", got, want)
	}
	r, err = remapRefs(e, swap, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Entry.Base().Parents; got[0].Entry != "z" || got[1].Entry != "a" {
		t.Errorf("a migration reordered parents: %+v", got)
	}
}

// TestRemapRefsKeepsLine: an entry whose typed fields do not write its
// line back is written as its line, with the references changed, rather
// than as what the fields would add, once its id is cleared for a
// commit; parent re-pointed here is what keeps it so.
func TestRemapRefsKeepsLine(t *testing.T) {
	// A response the typed fields would give "response_id":"".
	line := `{"type":"response","id":"x","parent":"o-p",` + tsLine + `,"status":"completed","model":"m"}`
	e := entryOf(t, line)
	if e.Base().line == nil {
		t.Fatal("the fixture line is one the fields write back; pick another")
	}
	s := New(Header{ID: "s", Format: Format, Payload: Payload})
	root := entryOf(t, `{"type":"item","id":"y","parent":null,`+tsLine+`,"item":{"type":"message","role":"user","content":[]}}`)
	root.Base().ID = ""
	if _, err := s.Commit(root); err != nil {
		t.Fatal(err)
	}
	p := s.Leaf()
	r, err := RemapRefs(e, Remap{Entry: func(_, entry string) (string, bool) { return p, entry == "o-p" }})
	if err != nil {
		t.Fatal(err)
	}
	r.Entry.Base().ID = ""
	if _, err := s.Commit(r.Entry); err != nil {
		t.Fatal(err)
	}
	got := canonicalEntry(t, r.Entry)
	if strings.Contains(got, "response_id") {
		t.Errorf("the fields' encoding was written, not the line: %s", got)
	}
	if want := withValues(t, line, map[string]string{"/parent": p, "/id": r.Entry.Base().ID}); got != want {
		t.Errorf("committed\n got %s\nwant %s", got, want)
	}
}

// TestRemapHeaderRefs: base names an entry of this file, parent_session
// a session, and redacted_from the original, which stays.
func TestRemapHeaderRefs(t *testing.T) {
	h := Header{ID: "s", Base: "o-b", ParentSession: "s-parent", Redacted: true, RedactedFrom: &RedactedFrom{Session: "s-orig", Profile: "p"}}
	got, unmapped := RemapHeaderRefs(h, prefixRemap)
	if got.Base != "n-b" || got.ParentSession != "t-parent" || got.RedactedFrom.Session != "s-orig" || len(unmapped) > 0 {
		t.Errorf("base %s parent_session %s redacted_from %s unmapped %v", got.Base, got.ParentSession, got.RedactedFrom.Session, unmapped)
	}
	if h.Base != "o-b" {
		t.Error("the input changed")
	}
	_, unmapped = RemapHeaderRefs(Header{Base: "x", ParentSession: "y"}, prefixRemap)
	want := []Reference{{At: "/base", Entry: "x"}, {At: "/parent_session", Session: "y"}}
	if !reflect.DeepEqual(unmapped, want) {
		t.Errorf("unmapped %+v, want %+v", unmapped, want)
	}
}

// TestMigrationRewritesEveryEntryNamingMember: a file before 0.5 holding
// the members later minors define as entry-naming has them rewritten too,
// as RFC 0001's versioning section has every entry-naming member
// rewritten, and one it cannot rewrite is unresolved.
func TestMigrationRewritesEveryEntryNamingMember(t *testing.T) {
	head := `{"type":"session","format":"agentsession/0.4","id":"01995b2a-0000-7000-8000-0000000000f1","created_at":"2026-09-17T12:00:00Z","payload":"openresponses/2026-04-24"}`
	lines := []string{
		head,
		`{"type":"config","id":"c1","parent":null,"ts":"2026-09-17T12:00:00Z","model":"m","instructions_omitted":[{"id":"a","reason":"r","size":1}]}`,
		`{"type":"item","id":"i1","parent":"c1","ts":"2026-09-17T12:00:01Z","item":{"type":"message","role":"user","content":[]}}`,
		`{"type":"config","id":"c2","parent":"i1","ts":"2026-09-17T12:00:02Z","omit":{"items":["i1"]},"instructions_omitted":[{"keep":1,"of":"c1"}]}`,
		`{"type":"link","id":"l1","parent":"c2","ts":"2026-09-17T12:00:03Z","rel":"judged_by","session":"judge","target":"i1"}`,
	}
	s, err := Read(strings.NewReader(strings.Join(lines, "\n") + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if _, unresolved := s.Migrated(); len(unresolved) > 0 {
		t.Fatalf("unresolved %v", unresolved)
	}
	c1, i1 := lid(t, s, "c1"), lid(t, s, "i1")
	e, _ := s.Entry(lid(t, s, "c2"))
	c2 := e.(*ConfigEntry)
	if c2.Omit.Items[0] != i1 || c2.InstructionsOmitted[0].Of != c1 {
		t.Errorf("omit %v omitted %+v", c2.Omit.Items, c2.InstructionsOmitted)
	}
	if l, _ := s.Entry(lid(t, s, "l1")); l.(*LinkEntry).Target != i1 {
		t.Errorf("judged_by target %s, want %s", l.(*LinkEntry).Target, i1)
	}

	lines[3] = `{"type":"config","id":"c2","parent":"i1","ts":"2026-09-17T12:00:02Z","omit":{"items":["nowhere"]}}`
	s, err = Read(strings.NewReader(strings.Join(lines[:4], "\n") + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if _, unresolved := s.Migrated(); !slices.Equal(unresolved, []string{"c2"}) {
		t.Errorf("unresolved %v, want [c2]", unresolved)
	}
}

// coreStringMembers are the members of each core type holding strings
// that are body text: what neither names an entry or a session nor holds
// a hash. With the table RemapRefs and RewriteStrings share, they
// classify every string member of every core type, at any depth through
// the package's own structs, so TestRewriteTableClassifiesEveryMember
// fails when a type gains one that neither lists. Paths are as the table
// writes them, joined by "/".
var coreStringMembers = map[string][]string{
	TypeItem:          {"response", "source/ref", "source/source", "instructions_part/id", "instructions_part/[]/id"},
	TypeResponse:      {"response_id", "model"},
	TypeConfig:        {"model", "instructions", "instructions_parts/[]/id", "instructions_parts/[]/text", "instructions_omitted/[]/id", "instructions_omitted/[]/reason", "tools_removed/[]", "omit/outputs/text", "omit/outputs/groups/[]/text", "omit/images/placeholder"},
	TypeCompaction:    {"instructions", "config/model", "config/instructions", "config/instructions_parts/[]/id", "config/instructions_parts/[]/text", "config/instructions_omitted/[]/id", "config/instructions_omitted/[]/reason", "config/instructions_omitted/[]/of", "config/omit/outputs/text", "config/omit/outputs/groups/[]/text", "config/omit/images/placeholder", "request/config/model", "request/config/instructions", "request/config/instructions_parts/[]/id", "request/config/instructions_parts/[]/text", "request/config/instructions_omitted/[]/id", "request/config/instructions_omitted/[]/reason", "request/config/instructions_omitted/[]/of", "request/config/omit/outputs/text", "request/config/omit/outputs/groups/[]/text", "request/config/omit/images/placeholder"},
	TypeBranchSummary: {"request/config/model", "request/config/instructions", "request/config/instructions_parts/[]/id", "request/config/instructions_parts/[]/text", "request/config/instructions_omitted/[]/id", "request/config/instructions_omitted/[]/reason", "request/config/instructions_omitted/[]/of", "request/config/omit/outputs/text", "request/config/omit/outputs/groups/[]/text", "request/config/omit/images/placeholder"},
	TypeRun:           {"run_id", "ref", "trigger/ref", "trigger/source"},
	TypeDispatch:      {"idempotency_key"},
	TypeDecision:      {"reason"},
	TypeQueued:        {"trigger/ref", "trigger/source", "ref", "instructions_part/id", "instructions_part/[]/id"},
	TypeLabel:         {"label"},
	TypeInfo:          {"name"},
	TypeEnv:           {"cwd", "vcs/system", "vcs/revision", "tools/*", "workspace/ref", "workspace/host", "workspace/instance", "checkouts/[]/path", "checkouts/[]/repo", "checkouts/[]/branch", "checkouts/[]/vcs/system", "checkouts/[]/vcs/revision", "checkouts/[]/upstream/name", "checkouts/[]/upstream/revision"},
	TypeOutcome:       {"label"},
	TypeLink:          {"url", "task", "context"},
	TypeCustom:        {"ns"},
}

// TestRewriteTableClassifiesEveryMember walks every core type's struct
// and the package's structs it holds, and requires each member holding a
// string to be classified: in the table of members that are not body
// text, or listed as body text above. A member added to a type is a
// failure here until whoever adds it says which it is, so a new
// entry-naming member cannot reach RewriteStrings as text or be missed
// by RemapRefs. Members of the payload profile's types (openresponses)
// are body text and are not walked.
func TestRewriteTableClassifiesEveryMember(t *testing.T) {
	pkg := reflect.TypeOf(Session{}).PkgPath()
	for name, mk := range coreEntries {
		typ := reflect.TypeOf(mk()).Elem()
		got, payload := map[string]bool{}, map[string]bool{}
		stringMembers(typ, nil, pkg, got, payload)
		known, conditional := map[string]bool{}, map[string]bool{}
		for _, sp := range bodyMembers[name] {
			m := strings.Join(sp.path, "/")
			if sp.role == roleDataKeys {
				// An object keyed by data: its keys are not a member
				// the walk finds, its values are.
				if !got[m+"/*"] {
					t.Errorf("%s: the table keys %s by data, and it is no object of the type", name, m)
				}
				continue
			}
			known[m] = true
			if sp.when != nil {
				// An ID only under a condition (a callee trigger's ref is
				// a call ID; another kind's is text): body text too.
				conditional[m] = true
			}
		}
		listed := map[string]bool{}
		for _, m := range coreStringMembers[name] {
			listed[m] = true
			if known[m] && !conditional[m] {
				t.Errorf("%s: %s is both in the table and listed as body text", name, m)
			}
			if !got[m] {
				t.Errorf("%s: %s is listed as body text and is no member of the type", name, m)
			}
		}
		for _, m := range sortedSet(got) {
			if !known[m] && !listed[m] {
				t.Errorf("%s: member %s holds a string and is unclassified: add it to bodyMembers if it names an entry or a session or holds a hash, and to coreStringMembers if it is text", name, m)
			}
		}
	table:
		for m := range known {
			for p := range payload {
				if inside(m, p) {
					continue table // a member of an item, or of another value the payload defines
				}
			}
			if !got[m] {
				t.Errorf("%s: the table names %s, which is no member of the type", name, m)
			}
		}
	}
}

// inside reports whether the table path m is a member below the path p,
// where a * step of p stands for any one member, so a member of a map p
// names is inside it.
func inside(m, p string) bool {
	ms, ps := strings.Split(m, "/"), strings.Split(p, "/")
	if len(ms) < len(ps) || len(ms) == len(ps) && ps[len(ps)-1] != "*" {
		return false
	}
	for i := range ps {
		if ps[i] != "*" && ps[i] != ms[i] {
			return false
		}
	}
	return true
}

// stringMembers adds to out the path of every member of typ that holds a
// string, walking the structs of package pkg, and to payload the path of
// every member holding a payload item or another payload value, or a
// JSON value such as a request member of extra, whose members the
// payload defines.
func stringMembers(typ reflect.Type, path []string, pkg string, out, payload map[string]bool) {
	if typ.Kind() == reflect.Struct && typ.PkgPath() == payloadPkg {
		payload[strings.Join(path, "/")] = true
		return
	}
	switch typ.Kind() {
	case reflect.Interface:
		payload[strings.Join(path, "/")] = true
		return
	case reflect.String:
		out[strings.Join(path, "/")] = true
		return
	case reflect.Pointer:
		stringMembers(typ.Elem(), path, pkg, out, payload)
		return
	case reflect.Slice, reflect.Array:
		if typ == rawType {
			payload[strings.Join(path, "/")] = true
			return // a JSON value, whose strings are text but where the payload closes them
		}
		stringMembers(typ.Elem(), append(path, "[]"), pkg, out, payload)
		return
	case reflect.Map:
		stringMembers(typ.Elem(), append(path, "*"), pkg, out, payload)
		return
	case reflect.Struct:
		if typ.PkgPath() != pkg {
			return
		}
	default:
		return
	}
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if f.Anonymous || !f.IsExported() {
			continue
		}
		name, ok := memberName(f)
		if !ok {
			continue // Unknown: members the format does not define
		}
		stringMembers(f.Type, append(slices.Clone(path), name), pkg, out, payload)
	}
}

func sortedSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// rfcMember is a member of the table, by entry type ("" for every
// entry's envelope, "header" for RemapHeaderRefs) and path.
type rfcMember struct {
	typ, path string
	role      memberRole
}

// rfcNames maps each name RFC 0001 uses in its lists of references to
// the members of the table it stands for. A name the RFC adds and this
// map does not hold fails TestRewriteTableCoversRFC, and so does a row
// this map holds and the table does not.
var rfcNames = func() map[string][]rfcMember {
	targets := []rfcMember{{TypeDispatch, "target", roleEntry}, {TypeDecision, "target", roleEntry}, {TypeLabel, "target", roleEntry}, {TypeOutcome, "target", roleEntry}, {TypeLink, "target", roleEntry}}
	omit := []rfcMember{{TypeConfig, "omit/items/[]", roleEntry}, {TypeCompaction, "config/omit/items/[]", roleEntry}}
	outputs := []rfcMember{{TypeConfig, "omit/outputs/items/[]", roleEntry}, {TypeCompaction, "config/omit/outputs/items/[]", roleEntry}}
	groups := []rfcMember{{TypeConfig, "omit/outputs/groups/[]/items/[]", roleEntry}, {TypeCompaction, "config/omit/outputs/groups/[]/items/[]", roleEntry}}
	images := []rfcMember{{TypeConfig, "omit/images/before", roleEntry}, {TypeCompaction, "config/omit/images/before", roleEntry}}
	of := []rfcMember{{TypeConfig, "instructions_omitted/[]/of", roleEntry}}
	session := []rfcMember{{TypeLink, "session", roleSession}}
	var request []rfcMember // the omit of a summary's request, on either entry
	for _, typ := range []string{TypeCompaction, TypeBranchSummary} {
		for _, at := range []string{"items/[]", "outputs/items/[]", "outputs/groups/[]/items/[]", "images/before"} {
			request = append(request, rfcMember{typ, "request/config/omit/" + at, roleEntry})
		}
	}
	return map[string][]rfcMember{
		"request":              request,
		"parent":               {{"", "parent", roleEntry}},
		"parents":              {{"", "parents/[]/entry", roleEntry}, {"", "parents/[]/session", roleSession}},
		"target":               targets,
		"first_kept":           {{TypeCompaction, "first_kept", roleEntry}},
		"from":                 {{TypeBranchSummary, "from", roleEntry}},
		"queued_from":          {{TypeItem, "queued_from", roleEntry}},
		"from_link":            {{TypeItem, "from_link", roleEntry}},
		"copied_from":          {{TypeItem, "copied_from/entry", roleEntry}, {TypeItem, "copied_from/session", roleSession}},
		"outputs":              outputs,
		"groups":               groups,
		"images":               images,
		"before":               images,
		"omit":                 omit,
		"items":                omit,
		"config":               append(append([]rfcMember{}, omit[:1]...), of...),
		"instructions_omitted": of,
		"of":                   append(append([]rfcMember{}, of...), rfcMember{TypePresentation, "of/[]", roleEntry}),
		"presentation":         {{TypePresentation, "of/[]", roleEntry}},
		"keep":                 of,  // of beside a positive keep
		"id":                   nil, // "names it by id", "and no id"
		"base":                 {{"header", "base", roleEntry}},
		"parent_session":       {{"header", "parent_session", roleSession}},
		"session":              session,
		"link":                 session,
		"url":                  nil, // "a `link` without `url`"
	}
}()

// TestRewriteTableCoversRFC: every member RFC 0001 lists as naming an
// entry or a session is a row of the table, at its path and in its role,
// and the member it says keeps data in its member names is one the
// table keys by data. The lists are read from the RFC itself, so a name
// added there fails until rfcNames maps it, and a row dropped from the
// table fails.
func TestRewriteTableCoversRFC(t *testing.T) {
	rfc, err := os.ReadFile(filepath.Join("docs", "rfcs", "0001-agent-session-format.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(rfc)), " ")
	has := func(m rfcMember) bool {
		switch m.typ {
		case "header":
			h, _ := RemapHeaderRefs(Header{Base: "o-b", ParentSession: "s-p"}, prefixRemap)
			return m.path == "base" && h.Base == "n-b" || m.path == "parent_session" && h.ParentSession == "t-p"
		case "":
			return slices.ContainsFunc(envelopeMembers, func(sp special) bool { return strings.Join(sp.path, "/") == m.path && sp.role == m.role })
		}
		return slices.ContainsFunc(bodyMembers[m.typ], func(sp special) bool { return strings.Join(sp.path, "/") == m.path && sp.role == m.role })
	}
	tick := regexp.MustCompile("`([a-z_]+)`")
	for _, span := range [][2]string{
		{"Wherever this document has a member name an entry", "it names it by `id`"},
		{"rewrite `parent` and every entry-naming member", "A member of one of those names"},
		{"MUST rewrite every reference into another session to name that session's redaction", "An entry such a reference names"},
	} {
		i := strings.Index(text, span[0])
		j := strings.Index(text[max(i, 0):], span[1])
		if i < 0 || j < 0 {
			t.Fatalf("RFC 0001 no longer says %q ... %q; find the list again", span[0], span[1])
		}
		for _, m := range tick.FindAllStringSubmatch(text[i:i+j], -1) {
			rows, ok := rfcNames[m[1]]
			if !ok {
				t.Errorf("RFC 0001 names %s in a list of references (%q) that rfcNames does not map to the table", m[1], span[0])
			}
			for _, row := range rows {
				if !has(row) {
					t.Errorf("RFC 0001 names %s (%q) and the table has no %s %s as %d", m[1], span[0], row.typ, row.path, row.role)
				}
			}
		}
	}
	// of is defined beside a positive keep and no id, and the table says
	// so.
	for _, sp := range bodyMembers[TypeConfig] {
		if strings.Join(sp.path, "/") == "instructions_omitted/[]/of" && sp.holds == nil {
			t.Error("the table takes of on every omitted part, and the RFC defines it beside a positive keep and no id")
		}
	}
	// The data the format keeps in member names, which RewriteStrings
	// reaches: the RFC names the type and the member, and the table keys
	// a member of that type by data.
	const keys = "MUST reach data the format keeps in member names:"
	i := strings.Index(text, keys)
	j := strings.Index(text[max(i, 0):], "MUST NOT both be kept")
	if i < 0 || j < 0 {
		t.Fatalf("RFC 0001 no longer says %q; find the rule again", keys)
	}
	names := tick.FindAllStringSubmatch(text[i:i+j], -1)
	if len(names) < 3 {
		t.Fatalf("the rule names no member: %s", text[i:i+j])
	}
	typ := names[0][1]
	for _, member := range []string{names[1][1], names[2][1]} {
		found := false
		for _, sp := range bodyMembers[typ] {
			found = found || sp.role == roleDataKeys && sp.path[0] == member
		}
		if !found {
			t.Errorf("RFC 0001 keeps data in the member names of %s's %s and the table does not key it by data", typ, member)
		}
	}
}

// TestRemapRefsOfWhereDefined: an omitted part's of names an entry beside
// a positive keep and no id, and in no other place, so one beside an id
// or a keep that is not positive is neither re-pointed nor reported.
func TestRemapRefsOfWhereDefined(t *testing.T) {
	line := `{"type":"config","id":"x","parent":null,` + tsLine + `,"instructions_omitted":[{"id":"AGENTS.md","reason":"r","of":"o-1"},{"keep":0,"of":"o-2"},{"keep":"3","of":"o-3"},{"keep":2,"of":"o-4"}]}`
	r, err := RemapRefs(entryOf(t, line), prefixRemap)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := canonicalEntry(t, r.Entry), withValues(t, line, map[string]string{"/instructions_omitted/3/of": "n-4"}); got != want {
		t.Errorf("remapped\n got %s\nwant %s", got, want)
	}
	r, err = RemapRefs(entryOf(t, line), Remap{Entry: func(string, string) (string, bool) { return "", false }})
	if err != nil {
		t.Fatal(err)
	}
	if want := []Reference{{At: "/instructions_omitted/3/of", Entry: "o-4"}}; !reflect.DeepEqual(r.Unmapped, want) {
		t.Errorf("Unmapped %+v, want %+v", r.Unmapped, want)
	}
}

// TestMigrationLeavesOfBesideAnID: a file before 0.5 whose omitted part
// carries of beside an id, a member the format does not define there,
// reads and writes as it did before RemapRefs: not unresolved, the
// member as written.
func TestMigrationLeavesOfBesideAnID(t *testing.T) {
	file := `{"type":"session","format":"agentsession/0.4","id":"01995b2a-0000-7000-8000-0000000000f2","created_at":"2026-09-17T12:00:00Z","payload":"openresponses/2026-04-24"}
{"type":"item","id":"root","parent":null,"ts":"2026-09-17T12:00:00Z","item":{"type":"message","role":"user","content":[]}}
{"type":"config","id":"c1","parent":"root","ts":"2026-09-17T12:00:01Z","instructions_omitted":[{"id":"x","reason":"r","of":"root"}]}
`
	s, err := Read(strings.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if _, unresolved := s.Migrated(); len(unresolved) > 0 {
		t.Errorf("unresolved %v", unresolved)
	}
	e, _ := s.Entry(lid(t, s, "c1"))
	if got := e.(*ConfigEntry).InstructionsOmitted[0]; got.ID != "x" || !strings.Contains(canonicalEntry(t, e), `"of":"root"`) {
		t.Errorf("omitted %+v in %s", got, canonicalEntry(t, e))
	}
	var buf strings.Builder
	if err := Write(&buf, s); err != nil {
		t.Errorf("Write: %v", err)
	}
}

// TestRemapRefsSortsExtensionParents: an extension entry's re-pointed
// parents are sorted as a core entry's are, since a commit does not
// sort a read entry's.
func TestRemapRefsSortsExtensionParents(t *testing.T) {
	e := entryOf(t, `{"type":"x:thing","id":"x","parent":"p",`+tsLine+`,"parents":[{"entry":"o-a"},{"entry":"o-b"}]}`)
	r, err := RemapRefs(e, Remap{Entry: func(_, entry string) (string, bool) {
		return map[string]string{"o-a": "z", "o-b": "a"}[entry], strings.HasPrefix(entry, "o-")
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Entry.Base().Parents; got[0].Entry != "a" || got[1].Entry != "z" {
		t.Errorf("parents %+v", got)
	}
	if got := canonicalEntry(t, r.Entry); !strings.Contains(got, `"parents":[{"entry":"a"},{"entry":"z"}]`) {
		t.Errorf("line %s", got)
	}
	if e.Base().Parents[0].Entry != "o-a" {
		t.Error("the input changed")
	}
}

// leftOutRemap is prefixRemap with every entry ID starting gone- left out
// and nothing standing in its place.
var leftOutRemap = Remap{
	Entry: func(session, entry string) (string, bool) {
		if strings.HasPrefix(entry, "gone-") {
			return "", true
		}
		return prefixRemap.Entry(session, entry)
	},
	Session: prefixRemap.Session,
}

// TestRemapRefsLeftOut: RFC 0001's rules for leaving entries out, member
// by member. A member naming one element of a set loses it, a list so
// emptied goes, and an omit left naming nothing goes with it, since an
// empty one would clear what is in force; parent names the universal
// root; and a member naming one predecessor, which must name what stands
// in the place, is refused.
func TestRemapRefsLeftOut(t *testing.T) {
	msg := `{"type":"message","role":"user","content":[]}`
	for _, tt := range []struct {
		name, line, want string
		dropped          []string
	}{
		{
			"item: a parents element, queued_from and from_link",
			`{"type":"item","id":"x","parent":"o-p",` + tsLine + `,"parents":[{"entry":"gone-a"},{"entry":"o-b"}],"item":` + msg + `,"queued_from":"gone-q","from_link":"gone-l"}`,
			`{"type":"item","id":"x","parent":"n-p",` + tsLine + `,"parents":[{"entry":"n-b"}],"item":` + msg + `}`,
			[]string{"/from_link", "/parents/0/entry", "/queued_from"},
		},
		{
			"item: every parents element, and parent to the root",
			`{"type":"item","id":"x","parent":"gone-p",` + tsLine + `,"parents":[{"entry":"gone-a","session":"s-1"}],"item":` + msg + `}`,
			`{"type":"item","id":"x","parent":null,` + tsLine + `,"item":` + msg + `}`,
			[]string{"/parents/0/entry"},
		},
		{
			"config: an omit that only added what was left out",
			`{"type":"config","id":"x","parent":"o-p",` + tsLine + `,"model":"m","omit":{"items":["gone-1","gone-2"]}}`,
			`{"type":"config","id":"x","parent":"n-p",` + tsLine + `,"model":"m"}`,
			[]string{"/omit/items/0", "/omit/items/1"},
		},
		{
			"config: omit keeps the rest, and outputs its text",
			`{"type":"config","id":"x","parent":"o-p",` + tsLine + `,"omit":{"reasoning":"other_models","items":["o-1","gone-2","o-3"],"outputs":{"text":"t","items":["gone-4"]}}}`,
			`{"type":"config","id":"x","parent":"n-p",` + tsLine + `,"omit":{"reasoning":"other_models","items":["n-1","n-3"],"outputs":{"text":"t"}}}`,
			[]string{"/omit/items/1", "/omit/outputs/items/0"},
		},
		{
			"config: an outputs group emptied goes, and the omit with it",
			`{"type":"config","id":"x","parent":"o-p",` + tsLine + `,"model":"m","omit":{"outputs":{"groups":[{"text":"q","items":["gone-1"]}]}}}`,
			`{"type":"config","id":"x","parent":"n-p",` + tsLine + `,"model":"m"}`,
			[]string{"/omit/outputs/groups/0/items/0"},
		},
		{
			"config: outputs groups keep the rest",
			`{"type":"config","id":"x","parent":"o-p",` + tsLine + `,"omit":{"outputs":{"text":"t","items":["o-1"],"groups":[{"text":"q","items":["gone-2","o-3"]},{"text":"r","items":["gone-4"]}]}}}`,
			`{"type":"config","id":"x","parent":"n-p",` + tsLine + `,"omit":{"outputs":{"text":"t","items":["n-1"],"groups":[{"text":"q","items":["n-3"]}]}}}`,
			[]string{"/omit/outputs/groups/0/items/0", "/omit/outputs/groups/1/items/0"},
		},
		{
			"config: a malformed outputs is left as written",
			`{"type":"config","id":"x","parent":"o-p",` + tsLine + `,"omit":{"items":["gone-1"],"outputs":{"groups":[{"text":"q"}]}}}`,
			`{"type":"config","id":"x","parent":"n-p",` + tsLine + `,"omit":{"outputs":{"groups":[{"text":"q"}]}}}`,
			[]string{"/omit/items/0"},
		},
		{
			"config: an omit that clears stays",
			`{"type":"config","id":"x","parent":"o-p",` + tsLine + `,"omit":{}}`,
			`{"type":"config","id":"x","parent":"n-p",` + tsLine + `,"omit":{}}`,
			nil,
		},
		{
			"compaction: the checkpoint's omit",
			`{"type":"compaction","id":"x","parent":"o-p",` + tsLine + `,"first_kept":"o-f","summary":` + msg + `,"config":{"model":"m","omit":{"items":["gone-i"],"outputs":{"text":"t","items":["o-j","gone-k"]}}}}`,
			`{"type":"compaction","id":"x","parent":"n-p",` + tsLine + `,"first_kept":"n-f","summary":` + msg + `,"config":{"model":"m","omit":{"outputs":{"text":"t","items":["n-j"]}}}}`,
			[]string{"/config/omit/items/0", "/config/omit/outputs/items/1"},
		},
		{
			"extension entry: its parents",
			`{"type":"x:thing","id":"x","parent":"o-p",` + tsLine + `,"parents":[{"entry":"gone-a"},{"entry":"o-b"}]}`,
			`{"type":"x:thing","id":"x","parent":"n-p",` + tsLine + `,"parents":[{"entry":"n-b"}]}`,
			[]string{"/parents/0/entry"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, err := RemapRefs(entryOf(t, tt.line), leftOutRemap)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := canonicalEntry(t, r.Entry), withValues(t, tt.want, nil); got != want {
				t.Errorf("remapped\n got %s\nwant %s", got, want)
			}
			var dropped []string
			for _, d := range r.Dropped {
				dropped = append(dropped, d.At)
			}
			sort.Strings(dropped)
			if !slices.Equal(dropped, tt.dropped) {
				t.Errorf("Dropped %v, want %v", dropped, tt.dropped)
			}
		})
	}
	for _, line := range []string{
		`{"type":"label","id":"x","parent":"o-p",` + tsLine + `,"target":"gone-t","label":"l"}`,
		`{"type":"outcome","id":"x","parent":"o-p",` + tsLine + `,"kind":"eval","target":"gone-t"}`,
		`{"type":"branch_summary","id":"x","parent":"o-p",` + tsLine + `,"from":"gone-f","summary":` + msg + `}`,
		`{"type":"compaction","id":"x","parent":"o-p",` + tsLine + `,"first_kept":"gone-f","summary":` + msg + `,"config":{"model":"m"}}`,
		`{"type":"config","id":"x","parent":"o-p",` + tsLine + `,"omit":{"images":{"before":"gone-b","placeholder":"p"}}}`,
		`{"type":"config","id":"x","parent":"o-p",` + tsLine + `,"instructions_omitted":[{"keep":1,"of":"gone-c"}]}`,
		`{"type":"dispatch","id":"x","parent":"o-p",` + tsLine + `,"call_id":"c","target":"gone-call"}`,
		`{"type":"link","id":"x","parent":"o-p",` + tsLine + `,"rel":"peer","session":"s-1","call_id":"c","target":"gone-l","cancel":"sent"}`,
	} {
		if _, err := RemapRefs(entryOf(t, line), leftOutRemap); !errors.Is(err, ErrNoPlace) {
			t.Errorf("%s: err %v, want ErrNoPlace", line, err)
		}
	}
}

// TestRemapRefsLeafLabelToRoot: a leaf label's target may name the
// universal root, so when what stands in its target's place is the
// root, the label names it, null, rather than being refused with
// ErrNoPlace; any other label's target still is (B2 follow-up).
func TestRemapRefsLeafLabelToRoot(t *testing.T) {
	leaf := `{"type":"label","id":"x","parent":"o-p",` + tsLine + `,"target":"gone-t","label":"leaf"}`
	r, err := RemapRefs(entryOf(t, leaf), leftOutRemap)
	if err != nil {
		t.Fatalf("a leaf label whose target has the root in its place: %v", err)
	}
	if l := r.Entry.(*LabelEntry); l.Target != "" {
		t.Errorf("target %q, want the root", l.Target)
	}
	data, err := MarshalEntry(r.Entry)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"target":null`) {
		t.Errorf("written as %s", data)
	}
	other := `{"type":"label","id":"x","parent":"o-p",` + tsLine + `,"target":"gone-t","label":"checkpoint"}`
	if _, err := RemapRefs(entryOf(t, other), leftOutRemap); !errors.Is(err, ErrNoPlace) {
		t.Errorf("another label: err %v, want ErrNoPlace", err)
	}
}

// TestRemapRefsBound: a left-out entry has two places (RFC 0001, Leaving
// entries out). parent and a target name the entry kept above it; a
// compaction's first_kept and images' before, which bound a range from
// below, name the first entry written after it, through Remap.Bound, or
// the entry above would be put back into every later request. A, B
// (left out), C, then a compaction keeping from B: first_kept is C, not
// A.
func TestRemapRefsBound(t *testing.T) {
	m := Remap{
		Entry: func(_, entry string) (string, bool) {
			return map[string]string{"o-a": "n-a", "o-b": "n-a", "o-c": "n-c"}[entry], true
		},
		Bound: func(entry string) (string, bool) {
			return map[string]string{"o-a": "n-a", "o-b": "n-c", "o-c": "n-c"}[entry], true
		},
	}
	msg := `{"type":"message","role":"user","content":[]}`
	for _, tt := range []struct{ line, want string }{
		{
			`{"type":"compaction","id":"x","parent":"o-b",` + tsLine + `,"first_kept":"o-b","summary":` + msg + `,"config":{"model":"m","omit":{"images":{"before":"o-b","placeholder":"p"}}}}`,
			`{"type":"compaction","id":"x","parent":"n-a",` + tsLine + `,"first_kept":"n-c","summary":` + msg + `,"config":{"model":"m","omit":{"images":{"before":"n-c","placeholder":"p"}}}}`,
		},
		{
			`{"type":"config","id":"x","parent":"o-b",` + tsLine + `,"omit":{"images":{"before":"o-b","placeholder":"p"}}}`,
			`{"type":"config","id":"x","parent":"n-a",` + tsLine + `,"omit":{"images":{"before":"n-c","placeholder":"p"}}}`,
		},
	} {
		r, err := RemapRefs(entryOf(t, tt.line), m)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := canonicalEntry(t, r.Entry), withValues(t, tt.want, nil); got != want {
			t.Errorf("remapped\n got %s\nwant %s", got, want)
		}
	}
	// Nothing written after it: refused.
	m.Bound = func(string) (string, bool) { return "", true }
	if _, err := RemapRefs(entryOf(t, `{"type":"compaction","id":"x","parent":"o-a",`+tsLine+`,"first_kept":"o-b","summary":`+msg+`,"config":{"model":"m"}}`), m); !errors.Is(err, ErrNoPlace) {
		t.Errorf("err %v, want ErrNoPlace", err)
	}
}

// TestRemapRefsBase: in a file with a base, an own entry whose own
// ancestors were all left out hangs from the base, which is above it on
// its path, and not from the universal root, which the base rule
// forbids (RFC 0001, Leaving entries out).
func TestRemapRefsBase(t *testing.T) {
	line := `{"type":"item","id":"x","parent":"gone-p",` + tsLine + `,"item":{"type":"message","role":"user","content":[]}}`
	m := leftOutRemap
	m.Base = "n-base"
	r, err := RemapRefs(entryOf(t, line), m)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Entry.Base().Parent; got != "n-base" {
		t.Errorf("parent %q, want the base", got)
	}
	if r, err := RemapRefs(entryOf(t, line), leftOutRemap); err != nil || r.Entry.Base().Parent != "" {
		t.Errorf("without a base: parent %q, %v; want the root", r.Entry.Base().Parent, err)
	}
}

// TestRemapRefsBaseExtension: an extension entry, whose envelope alone
// RemapRefs reads, hangs from the base as a core entry does when its
// ancestors were all left out in a file with a base.
func TestRemapRefsBaseExtension(t *testing.T) {
	line := `{"type":"x:thing","id":"x","parent":"gone-p",` + tsLine + `,"x:ref":"o-inside"}`
	m := leftOutRemap
	m.Base = "n-base"
	r, err := RemapRefs(entryOf(t, line), m)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Entry.Base().Parent; got != "n-base" {
		t.Errorf("parent %q, want the base", got)
	}
	if r, err := RemapRefs(entryOf(t, line), leftOutRemap); err != nil || r.Entry.Base().Parent != "" {
		t.Errorf("without a base: parent %q, %v; want the root", r.Entry.Base().Parent, err)
	}
}

// TestRemapRefsCopiedAlongside: a remap that re-points a copied item's
// copied_from session, which says that session is redacted alongside,
// and leaves its entry as written would name an entry of the original
// inside the redaction, so RemapRefs refuses it; a remap that leaves
// both as written reports both.
func TestRemapRefsCopiedAlongside(t *testing.T) {
	e := &ItemEntry{Item: openresponses.UserText("hi"), CopiedFrom: &CopiedFrom{Session: "parent", Entry: "sha256:e"}}
	e.ID, e.Timestamp = "x", fixedTime
	alongside := Remap{
		Entry:   func(session, entry string) (string, bool) { return "", false },
		Session: func(id string) (string, bool) { return "red-" + id, id == "parent" },
	}
	if _, err := RemapRefs(e, alongside); !errors.Is(err, ErrUnmappedCopy) {
		t.Errorf("RemapRefs = %v, want ErrUnmappedCopy", err)
	}
	r, err := RemapRefs(e, Remap{Entry: alongside.Entry, Session: func(string) (string, bool) { return "", false }})
	if err != nil || len(r.Unmapped) != 2 {
		t.Errorf("not alongside: %v, unmapped %v", err, r.Unmapped)
	}
}
