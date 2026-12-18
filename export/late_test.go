package export

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ChristopherDavenport/agentsession"
)

// exportLeaf exports the path to the session's leaf.
func exportLeaf(t *testing.T, s *agentsession.Session) (agentsession.Context, []byte, map[string]any) {
	t.Helper()
	var found bool
	for tr, err := range Trajectories(s) {
		if err != nil {
			t.Fatal(err)
		}
		if tr.LeafID != s.Leaf() {
			continue
		}
		found = true
		doc, err := ToATIF(tr, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if err := doc.Validate(); err != nil {
			t.Fatalf("invalid document: %v", err)
		}
		raw := encode(t, doc)
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		items, err := Items(doc)
		if err != nil {
			t.Fatalf("Items: %v", err)
		}
		want, _ := json.Marshal(tr.Context.Items)
		got, _ := json.Marshal(items)
		if string(want) != string(got) {
			t.Errorf("items changed\nwant %s\ngot  %s", want, got)
		}
		return tr.Context, raw, m
	}
	if !found {
		t.Fatal("no trajectory for the leaf")
	}
	return agentsession.Context{}, nil, nil
}

// TestLateOutputStep: a late output is a step of its own, labelled as
// one and not as an orphan; the true item rides in it, and the step of
// the late output carries the presentation in force for it, which the
// import (Items) leaves out of the item list.
func TestLateOutputStep(t *testing.T) {
	s := loadFixture(t, "late-result")
	_, raw, _ := exportLeaf(t, s)
	text := string(raw)
	if !strings.Contains(text, `"late_call_id": "call_build"`) && !strings.Contains(text, `"late_call_id":"call_build"`) {
		t.Errorf("the late output is not labelled: %s", text)
	}
	if strings.Contains(text, "orphan_call_id") {
		t.Error("a late output is labelled an orphan")
	}
	if !strings.Contains(text, "presented_by") || !strings.Contains(text, "presentations") {
		t.Error("the presentation is not in the document")
	}
	if !strings.Contains(text, "build ok, 0 errors") || !strings.Contains(text, "openresponses-experimental.late") {
		t.Error("the true late item is not in the document")
	}
}

// TestRepeatedCallIDSteps: in a file that repeats a call id, as before
// 0.9, the second call's output goes to the second call's step and is no
// orphan.
func TestRepeatedCallIDSteps(t *testing.T) {
	call := `"type":"item","item":{"type":"function_call","id":"fc","call_id":"c1","name":"b","arguments":"{}"}`
	out := func(text string) string {
		return `"type":"item","item":{"type":"function_call_output","call_id":"c1","output":"` + text + `"}`
	}
	lines := []string{`{"type":"session","format":"` + agentsession.Format + `","id":"s","created_at":"2026-09-17T16:00:00Z","payload":"openresponses/2026-04-24"}`}
	parent := "null"
	for _, body := range []string{call, out("first"), call, out("second")} {
		line := `{` + body + `,"parent":` + parent + `,"ts":"2026-09-17T16:00:01Z"}`
		id, _, err := agentsession.EntryHashes([]byte(line))
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, `{"id":"`+id+`",`+line[1:])
		parent = `"` + id + `"`
	}
	s, err := agentsession.Read(strings.NewReader(strings.Join(lines, "\n") + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	_, raw, _ := exportLeaf(t, s)
	text := string(raw)
	if strings.Contains(text, "orphan_call_id") {
		t.Errorf("an output of a repeated call id is an orphan: %s", text)
	}
	if !strings.Contains(text, "first") || !strings.Contains(text, "second") {
		t.Error("an output is missing")
	}
	if n := strings.Count(text, `"observation"`); n != 2 {
		t.Errorf("%d steps hold an observation, want one for each call", n)
	}
}
