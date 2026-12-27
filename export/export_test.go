package export

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ChristopherDavenport/agentsession"
	"github.com/ChristopherDavenport/agentsession/atif"
	"github.com/ChristopherDavenport/openresponses"
)

var update = flag.Bool("update", false, "rewrite golden files")

// lid returns the id of the fixture entry whose legacy_id is name; the
// fixtures are generated from 0.4 sources by migration, so every entry
// carries the readable id its source gave it.
func lid(t *testing.T, s *agentsession.Session, name string) string {
	t.Helper()
	for _, e := range s.Entries() {
		if e.Base().LegacyID == name {
			return e.Base().ID
		}
	}
	t.Fatalf("no fixture entry with legacy id %s", name)
	return ""
}

// legacyOf returns the legacy id of a fixture entry, for golden file
// names, which stay readable.
func legacyOf(s *agentsession.Session, id string) string {
	if e, ok := s.Entry(id); ok && e.Base().LegacyID != "" {
		return e.Base().LegacyID
	}
	// A native fixture has hashes for ids, which are not fit for a file
	// name as they are: the first twelve hex digits name the leaf.
	if hex := strings.TrimPrefix(id, "sha256:"); hex != id && len(hex) >= 12 {
		return hex[:12]
	}
	return id
}

func loadFixture(t *testing.T, name string) *agentsession.Session {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "testdata", "sessions", name+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s, err := agentsession.Read(f)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func checkGolden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden: %v (run with -update to create it)", err)
	}
	if !bytes.Equal(want, got) {
		t.Errorf("golden %s differs\nwant:\n%s\ngot:\n%s", path, want, got)
	}
}

func assertSameJSON(t *testing.T, want, got []byte) {
	t.Helper()
	var w, g any
	if err := json.Unmarshal(want, &w); err != nil {
		t.Fatalf("want is not JSON: %v", err)
	}
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("got is not JSON: %v", err)
	}
	if !reflect.DeepEqual(w, g) {
		t.Errorf("documents differ\nwant: %s\ngot:  %s", want, got)
	}
}

func encode(t *testing.T, v any) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestATIFGolden exports every leaf of every fixture and compares the
// documents against testdata/export. Every document must validate,
// and the raw items it carries must rebuild the path's item list byte
// for byte.
func TestATIFGolden(t *testing.T) {
	for _, name := range []string{"basic", "compaction", "branch", "extensions", "runs", "interleaved", "instructions", "queued", "resume", "pinned", "converge",
		"empty-resume", "bad-resume", "handback", "bad-handback", "omit", "omit-absent", "bad-omit", "omit-folded", "bad-handback-folded", "judged", "peer",
		"refold", "no-response-id", "withdrawn", "late-report", "placeholders",
		"copied", "copied-answer", "delivered", "returned", "trust", "instruction-layers", "instruction-trust", "instruction-layers-list", "queued-members", "requested-fold", "continued-parts",
		"env-place", "late-result", "late-represented", "summary-request", "callee-events"} {
		t.Run(name, func(t *testing.T) {
			s := loadFixture(t, name)
			n := 0
			for tr, err := range Trajectories(s) {
				if err != nil {
					t.Fatal(err)
				}
				n++
				doc, err := ToATIF(tr, Options{})
				if err != nil {
					t.Fatalf("ToATIF(%s): %v", tr.LeafID, err)
				}
				if err := doc.Validate(); err != nil {
					t.Errorf("%s: invalid document: %v", tr.LeafID, err)
				}
				if doc.HasUnknown() {
					t.Errorf("%s: document has unknown members", tr.LeafID)
				}
				got := encode(t, doc)
				checkGolden(t, filepath.Join("..", "testdata", "export", name+"."+legacyOf(s, tr.LeafID)+".json"), got)

				// Lossless: the items ride in the extras, byte for byte.
				items, err := Items(doc)
				if err != nil {
					t.Fatalf("Items: %v", err)
				}
				wantItems, _ := json.Marshal(tr.Context.Items)
				gotItems, _ := json.Marshal(items)
				if !bytes.Equal(wantItems, gotItems) {
					t.Errorf("%s: items changed\nwant %s\ngot  %s", tr.LeafID, wantItems, gotItems)
				}
				// And structurally after a trip through the file form.
				var back atif.Trajectory
				if err := json.Unmarshal(got, &back); err != nil {
					t.Fatal(err)
				}
				items, err = Items(&back)
				if err != nil {
					t.Fatalf("Items after decode: %v", err)
				}
				gotItems, _ = json.Marshal(items)
				assertSameJSON(t, wantItems, gotItems)
				if err := back.Validate(); err != nil {
					t.Errorf("decoded document invalid: %v", err)
				}
			}
			if n != len(s.Leaves()) {
				t.Errorf("%d trajectories for %d leaves", n, len(s.Leaves()))
			}
		})
	}
}

func TestBasicMapping(t *testing.T) {
	s := loadFixture(t, "basic")
	var tr Trajectory
	for x, err := range Trajectories(s) {
		if err != nil {
			t.Fatal(err)
		}
		tr = x
	}
	doc, err := ToATIF(tr, Options{Cost: func(model string, u openresponses.Usage) (float64, bool) {
		return float64(u.InputTokens)*0.001 + float64(u.OutputTokens)*0.002, true
	}})
	if err != nil {
		t.Fatal(err)
	}
	if doc.SessionID != s.ID() || doc.TrajectoryID != lid(t, s, "o0000001") || doc.SchemaVersion != atif.SchemaVersion {
		t.Errorf("root = %+v", doc)
	}
	if doc.Agent.Name != "fixture" || doc.Agent.Version != "1" || doc.Agent.ModelName != "gpt-5" || len(doc.Agent.ToolDefinitions) != 1 {
		t.Errorf("agent = %+v", doc.Agent)
	}
	if !strings.Contains(string(doc.Agent.ToolDefinitions[0]), `"function":{"description":"Look something up","name":"lookup","parameters":{`) {
		t.Errorf("tool definition = %s", doc.Agent.ToolDefinitions[0])
	}
	if len(doc.Steps) != 3 {
		t.Fatalf("steps = %d", len(doc.Steps))
	}
	user, call, final := doc.Steps[0], doc.Steps[1], doc.Steps[2]
	if user.Source != atif.SourceUser || user.Message.String() != "What is 2+2?" || user.Timestamp != "2026-09-17T12:00:01Z" {
		t.Errorf("user step = %+v", user)
	}
	if call.Source != atif.SourceAgent || call.ModelName != "gpt-5" || call.ReasoningEffort != "low" || call.ReasoningContent != "Arithmetic, but the tool is there." {
		t.Errorf("call step = %+v", call)
	}
	if len(call.ToolCalls) != 1 || call.ToolCalls[0].ToolCallID != "call_1" || call.ToolCalls[0].FunctionName != "lookup" || call.ToolCalls[0].Arguments["q"] != "2+2" {
		t.Errorf("tool calls = %+v", call.ToolCalls)
	}
	if call.Observation == nil || len(call.Observation.Results) != 1 || call.Observation.Results[0].SourceCallID != "call_1" || call.Observation.Results[0].Content.String() != "4" {
		t.Errorf("observation = %+v", call.Observation)
	}
	if *call.Metrics.PromptTokens != 40 || *call.Metrics.CompletionTokens != 12 || *call.Metrics.CachedTokens != 0 || *call.Metrics.CostUSD != 40*0.001+12*0.002 {
		t.Errorf("metrics = %+v", call.Metrics)
	}
	if call.Metrics.Extra["reasoning_tokens"] != 5 || *call.LLMCallCount != 1 || call.Timestamp != "2026-09-17T12:00:02.5Z" {
		t.Errorf("call step = %+v", call)
	}
	if final.Message.String() != "2+2 is 4." || *final.Metrics.CachedTokens != 40 || !reflect.DeepEqual(final.Extra["phases"], []string{"final_answer"}) {
		t.Errorf("final step = %+v", final)
	}
	if final.Extra[ExtraOutcome] == nil {
		t.Error("outcome not attached to its target step")
	}
	fm := doc.FinalMetrics
	// total_steps is the path's two model calls, not its three steps,
	// and the notes say so.
	if *fm.TotalPromptTokens != 100 || *fm.TotalCompletionTokens != 20 || *fm.TotalCachedTokens != 40 || *fm.TotalSteps != 2 || fm.TotalCostUSD == nil {
		t.Errorf("final metrics = %+v", fm)
	}
	if !strings.Contains(doc.Notes, "total_steps counts the path's 2 model call(s)") || !strings.Contains(doc.Notes, "not its 3 steps") {
		t.Errorf("notes = %q", doc.Notes)
	}
	if fm.Extra[ExtraOutcome] == nil {
		t.Error("outcome missing from final metrics")
	}
	as := doc.Extra[ExtraAgentSession].(map[string]any)
	if as["cwd"] != "/home/u/proj" || as["leaf"] != lid(t, s, "o0000001") || as["format"] != s.Header().Format {
		t.Errorf("root agentsession extra = %v", as)
	}
	// Without a price source there is no cost.
	doc, err = ToATIF(tr, Options{AgentName: "custom", AgentVersion: "9"})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Steps[1].Metrics.CostUSD != nil || doc.FinalMetrics.TotalCostUSD != nil || doc.Agent.Name != "custom" || doc.Agent.Version != "9" {
		t.Errorf("doc without cost = %+v", doc)
	}
}

func TestCompactionMapping(t *testing.T) {
	s := loadFixture(t, "compaction")
	var tr Trajectory
	for x, err := range Trajectories(s) {
		if err != nil {
			t.Fatal(err)
		}
		tr = x
	}
	doc, err := ToATIF(tr, Options{})
	if err != nil {
		t.Fatal(err)
	}
	boundary := doc.Steps[0]
	if boundary.Source != atif.SourceSystem || boundary.IsCopiedContext == nil || !*boundary.IsCopiedContext {
		t.Errorf("boundary = %+v", boundary)
	}
	cm, _ := boundary.Extra[ExtraContextMgmt].(map[string]any)
	if cm["type"] != "compaction" || cm["boundary"] != "replace" || boundary.Extra["tokens_before"] != 5000 {
		t.Errorf("context management = %v", boundary.Extra)
	}
	if boundary.Observation.Results[0].Content.String() != "Summary: the user said first and the assistant said one." {
		t.Errorf("boundary observation = %+v", boundary.Observation)
	}
	// Kept entries are copied context; entries after the compaction are
	// not.
	var copied, fresh int
	for _, st := range doc.Steps[1:] {
		if st.IsCopiedContext != nil && *st.IsCopiedContext {
			copied++
		} else {
			fresh++
		}
	}
	if copied != 3 || fresh != 2 {
		t.Errorf("copied %d fresh %d", copied, fresh)
	}
	// The agent block reflects the checkpoint; the config replay after
	// the compaction reaches the last step.
	if doc.Agent.ModelName != "gpt-5-mini" {
		t.Errorf("agent model = %s", doc.Agent.ModelName)
	}
	last := doc.Steps[len(doc.Steps)-1]
	if last.Source != atif.SourceUser || last.Extra["config_entries"] == nil {
		t.Errorf("last step = %+v", last)
	}
}

func TestPreferencePairs(t *testing.T) {
	s := loadFixture(t, "branch")
	got := map[string]Trajectory{}
	for tr, err := range Trajectories(s) {
		if err != nil {
			t.Fatal(err)
		}
		got[tr.LeafID] = tr
	}
	if len(got) != 2 {
		t.Fatalf("trajectories = %v", got)
	}
	abandoned, continued := got[lid(t, s, "r0000002")], got[lid(t, s, "n0000001")]
	if abandoned.AbandonedAt != lid(t, s, "r0000001") || len(abandoned.PreferredOver) != 0 || abandoned.Main {
		t.Errorf("abandoned = %+v", abandoned)
	}
	if continued.AbandonedAt != "" || !reflect.DeepEqual(continued.PreferredOver, []string{lid(t, s, "r0000002")}) || !continued.Main {
		t.Errorf("continued = %+v", continued)
	}
	if continued.Name != "Branching demo" || continued.Labels[lid(t, s, "r0000001")] != "fork" {
		t.Errorf("name %q labels %v", continued.Name, continued.Labels)
	}
	doc, err := ToATIF(continued, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(doc.Extra[ExtraPreferredOver], []string{lid(t, s, "r0000002")}) {
		t.Errorf("preferred_over = %v", doc.Extra[ExtraPreferredOver])
	}
	var summary *atif.Step
	for i := range doc.Steps {
		if doc.Steps[i].Extra[ExtraBranchFrom] != nil {
			summary = &doc.Steps[i]
		}
	}
	if summary == nil || summary.Source != atif.SourceSystem || summary.Extra[ExtraBranchFrom] != lid(t, s, "r0000002") || summary.IsCopiedContext == nil {
		t.Errorf("branch summary step = %+v", summary)
	}
	// Labels and info land on the next step or the root.
	last := doc.Steps[len(doc.Steps)-1]
	if last.Extra["labels"] != nil {
		t.Error("labels after the last item should be on the root")
	}
	if doc.Extra["labels"] == nil || doc.Extra["info"] == nil {
		t.Errorf("root extra = %v", doc.Extra)
	}
	doc, err = ToATIF(abandoned, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Extra[ExtraAbandonedAt] != lid(t, s, "r0000001") {
		t.Errorf("abandoned_at = %v", doc.Extra[ExtraAbandonedAt])
	}
}

func TestExtensionsMapping(t *testing.T) {
	s := loadFixture(t, "extensions")
	var tr Trajectory
	for x, err := range Trajectories(s) {
		if err != nil {
			t.Fatal(err)
		}
		tr = x
	}
	doc, err := ToATIF(tr, Options{})
	if err != nil {
		t.Fatal(err)
	}
	// user, namespaced item, agent, failed agent
	if len(doc.Steps) != 4 {
		t.Fatalf("steps = %d", len(doc.Steps))
	}
	ns := doc.Steps[1]
	if ns.Source != atif.SourceSystem || ns.Extra["item_type"] != "agentturn:note" || ns.Message.String() != "<hi> & bye" || ns.Extra["visible"] != false {
		t.Errorf("namespaced item step = %+v", ns)
	}
	if ns.Extra["extensions"] == nil {
		t.Error("extension entry not attached to the next step")
	}
	agent := doc.Steps[2]
	if agent.Extra["custom"] == nil || agent.Extra[ExtraEnvironment] != nil {
		t.Errorf("agent step extra = %v", agent.Extra)
	}
	env, _ := doc.Extra[ExtraEnvironment].(map[string]any)
	if env == nil || env["cwd"] != "/home/u/proj" {
		t.Errorf("root environment = %v", doc.Extra[ExtraEnvironment])
	}
	failed := doc.Steps[3]
	if failed.Source != atif.SourceAgent || failed.Extra["status"] != "failed" || failed.Extra["error"] == nil || failed.Metrics != nil {
		t.Errorf("failed step = %+v", failed)
	}
	// The unresolved subsession link becomes a file reference on the
	// root because its call is not in this path.
	links, _ := doc.Extra["links"].([]any)
	if len(links) != 1 {
		t.Fatalf("links = %v", doc.Extra["links"])
	}
	ref := links[0].(map[string]any)["subagent_trajectory_ref"].(atif.SubagentTrajectoryRef)
	if ref.SessionID != "01995b2a-0000-7000-8000-0000000000aa" || ref.TrajectoryPath != "01995b2a-0000-7000-8000-0000000000aa.json" {
		t.Errorf("ref = %+v", ref)
	}
}

// TestEnvPlaceExports: an env entry's place statement is exported beside
// its workspace in the root's environment, as the object it is; an env
// entry that carries none exports no place.
func TestEnvPlaceExports(t *testing.T) {
	ts := time.Date(2026, 9, 17, 12, 0, 0, 0, time.UTC)
	const place = `{"isolation":{"source":"made","runtime":"runc","user":"1000:1000"},"notes":[{"source":"declared","text":"Module downloads go through the proxy."}]}`
	for _, tt := range []struct {
		name  string
		place json.RawMessage
	}{
		{"with a place", json.RawMessage(place)},
		{"without a place", nil},
	} {
		s := agentsession.New(agentsession.Header{ID: "placed", CreatedAt: ts})
		env := agentsession.NewEnvEntry("/w")
		env.SetWorkspace(agentsession.WorkspaceContainer, "sha256:ab")
		if tt.place != nil {
			if err := env.SetPlace(tt.place); err != nil {
				t.Fatal(err)
			}
		}
		mustAppend(t, s, env)
		mustAppend(t, s, &agentsession.ConfigEntry{Model: "gpt-5"})
		mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserText("hello")))
		var tr Trajectory
		for x, err := range Trajectories(s) {
			if err != nil {
				t.Fatal(err)
			}
			tr = x
		}
		doc, err := ToATIF(tr, Options{})
		if err != nil {
			t.Fatal(err)
		}
		got, kept := doc.Extra[ExtraEnvironment].(map[string]any)["place"].(json.RawMessage)
		if tt.place == nil {
			if kept || doc.Extra[ExtraEnvironment].(map[string]any)["workspace"] == nil {
				t.Errorf("%s: environment = %v, want no place beside the workspace", tt.name, doc.Extra[ExtraEnvironment])
			}
			continue
		}
		if !kept || !bytes.Equal(got, tt.place) {
			t.Errorf("%s: environment place = %s, want %s", tt.name, got, tt.place)
		}
	}
}

// TestSubsessions builds a parent session whose tool call spawned a
// child session and checks the child is embedded and referenced from
// the call's observation.
func TestSubsessions(t *testing.T) {
	ts := time.Date(2026, 9, 17, 12, 0, 0, 0, time.UTC)
	child := agentsession.New(agentsession.Header{ID: "child", CreatedAt: ts, ParentSession: "parent"})
	mustAppend(t, child, &agentsession.ConfigEntry{Model: "gpt-5-mini"})
	mustAppend(t, child, agentsession.NewItemEntry(openresponses.UserText("sub task")))
	mustAppend(t, child, &agentsession.ItemEntry{Item: openresponses.AssistantText("sub done"), ResponseID: "resp_c"})
	mustAppend(t, child, &agentsession.ResponseEntry{ResponseID: "resp_c", Status: openresponses.ResponseStatusCompleted,
		Usage: &openresponses.Usage{InputTokens: 3, OutputTokens: 2, TotalTokens: 5}})

	parent := agentsession.New(agentsession.Header{ID: "parent", CreatedAt: ts})
	mustAppend(t, parent, &agentsession.ConfigEntry{Model: "gpt-5"})
	mustAppend(t, parent, agentsession.NewItemEntry(openresponses.UserText("delegate")))
	mustAppend(t, parent, &agentsession.ItemEntry{Item: &openresponses.FunctionCall{CallID: "call_1", Name: "spawn", Arguments: `{"task":"sub"}`}, ResponseID: "resp_p"})
	mustAppend(t, parent, &agentsession.ResponseEntry{ResponseID: "resp_p", Status: openresponses.ResponseStatusCompleted})
	mustAppend(t, parent, agentsession.NewSubsessionLink("child", "call_1"))
	mustAppend(t, parent, agentsession.NewItemEntry(openresponses.NewFunctionCallOutput("call_1", "sub done")))
	mustAppend(t, parent, agentsession.NewSubsessionLink("missing", "call_1"))
	mustAppend(t, parent, agentsession.NewLinkEntry(agentsession.RelContinuedIn, "later"))

	var tr Trajectory
	for x, err := range Trajectories(parent) {
		if err != nil {
			t.Fatal(err)
		}
		tr = x
	}
	resolver := func(id string) (*agentsession.Session, error) {
		if id == "child" {
			return child, nil
		}
		return nil, nil
	}
	doc, err := ToATIF(tr, Options{Subsessions: resolver, Notes: "n"})
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	// The caller's notes come first; the exporter's line on total_steps,
	// one model call to two steps here, follows them.
	if !strings.HasPrefix(doc.Notes, "n\ntotal_steps counts") || len(doc.SubagentTrajectories) != 1 {
		t.Fatalf("doc = %+v", doc)
	}
	sub := doc.SubagentTrajectories[0]
	if sub.SessionID != "child" || !strings.HasPrefix(sub.TrajectoryID, "child/") || len(sub.Steps) != 2 || !strings.HasPrefix(sub.Notes, "total_steps counts") {
		t.Errorf("embedded = %+v", sub)
	}
	call := doc.Steps[1]
	if len(call.Observation.Results) != 1 {
		t.Fatalf("observation = %+v", call.Observation)
	}
	refs := call.Observation.Results[0].SubagentTrajectoryRef
	if len(refs) != 2 || refs[0].TrajectoryID != sub.TrajectoryID || refs[0].SessionID != "child" || refs[1].TrajectoryPath != "missing.json" {
		t.Errorf("refs = %+v", refs)
	}
	links, _ := doc.Extra["links"].([]any)
	if len(links) != 1 || links[0].(map[string]any)["rel"] != agentsession.RelContinuedIn {
		t.Errorf("links = %v", links)
	}
	// A link whose call has no observation yet still attaches.
	if call.Observation.Results[0].Content.String() != "sub done" {
		t.Errorf("observation content = %q", call.Observation.Results[0].Content.String())
	}
	// Without a resolver the reference is a file path, and writing the
	// parent and the child with WriteATIF makes that path exist.
	doc, err = ToATIF(tr, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ref := doc.Steps[1].Observation.Results[0].SubagentTrajectoryRef[0]
	if len(doc.SubagentTrajectories) != 0 || ref.TrajectoryPath != "child.json" {
		t.Errorf("unresolved doc = %+v", doc.Steps[1].Observation.Results[0])
	}
	dir := t.TempDir()
	var childDocs []*atif.Trajectory
	for ct, err := range Trajectories(child) {
		if err != nil {
			t.Fatal(err)
		}
		cd, err := ToATIF(ct, Options{})
		if err != nil {
			t.Fatal(err)
		}
		childDocs = append(childDocs, cd)
	}
	if err := WriteATIF(dir, func(yield func(*atif.Trajectory) bool) {
		if !yield(doc) {
			return
		}
		for _, cd := range childDocs {
			if !yield(cd) {
				return
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, ref.TrajectoryPath))
	if err != nil {
		t.Fatalf("referenced child document: %v", err)
	}
	found, err := atif.Parse(data)
	if err != nil || found.SessionID != "child" || !isMain(found) {
		t.Errorf("referenced document = %+v, %v", found, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "parent.json")); err != nil {
		t.Errorf("parent main document: %v", err)
	}
}

// readBackWith returns the session with line appended to its JSONL
// form. It is how a test gets hold of an entry a conforming writer does
// not produce and a reader must still accept, which is also how such an
// entry arrives in life: in a file someone else wrote.
func readBackWith(t *testing.T, s *agentsession.Session, line string) *agentsession.Session {
	t.Helper()
	var buf bytes.Buffer
	if err := agentsession.Write(&buf, s); err != nil {
		t.Fatal(err)
	}
	// The line's id must be its hash for the file to read; whatever id
	// the caller wrote is a placeholder.
	id, _, err := agentsession.EntryHashes([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal([]byte(line), &all); err != nil {
		t.Fatal(err)
	}
	all["id"], _ = json.Marshal(id)
	fixed, err := json.Marshal(all)
	if err != nil {
		t.Fatal(err)
	}
	buf.Write(fixed)
	buf.WriteString("\n")
	again, err := agentsession.Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	return again
}

func TestOrphanOutputAndMultimodal(t *testing.T) {
	ts := time.Date(2026, 9, 17, 12, 0, 0, 0, time.UTC)
	s := agentsession.New(agentsession.Header{ID: "mm", CreatedAt: ts})
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.NewFunctionCallOutput("call_x", "orphan")))
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserMessage(
		&openresponses.InputText{Text: "look"},
		&openresponses.InputImage{ImageURL: "data:image/png;base64,iVBORw0KGgo="},
		&openresponses.InputFile{Filename: "a.pdf"},
	)))
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.DeveloperText("dev note")))
	mustAppend(t, s, &agentsession.ItemEntry{Item: &openresponses.Message{Role: openresponses.RoleAssistant,
		Content: openresponses.Contents{&openresponses.Refusal{Refusal: "no"}}}})
	mustAppend(t, s, &agentsession.ItemEntry{Item: &openresponses.FunctionCall{CallID: "call_y", Name: "f", Arguments: "not json"}})
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.NewFunctionCallOutput("call_y", "")))
	// An item_reference cannot be appended: the ingress rule forbids a
	// writer from naming an item in the provider's store instead of
	// carrying it. A reader still accepts one, and the export must
	// still project one, so it arrives the only way it now can —
	// read back from a file some other writer produced.
	s = readBackWith(t, s, `{"type":"item","id":"iref","parent":"`+s.Leaf()+
		`","ts":"2026-09-17T12:00:00Z","item":{"type":"item_reference","id":"msg_9"}}`)
	var tr Trajectory
	for x, err := range Trajectories(s) {
		if err != nil {
			t.Fatal(err)
		}
		tr = x
	}
	doc, err := ToATIF(tr, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(doc.Steps) != 5 {
		t.Fatalf("steps = %d: %+v", len(doc.Steps), doc.Steps)
	}
	orphan := doc.Steps[0]
	if orphan.Source != atif.SourceSystem || orphan.Extra["orphan_call_id"] != "call_x" || orphan.Observation.Results[0].Content.String() != "orphan" {
		t.Errorf("orphan = %+v", orphan)
	}
	user := doc.Steps[1]
	if user.Message.Parts == nil || len(user.Message.Parts) != 3 || user.Message.Parts[1].Type != atif.PartImage || user.Message.Parts[1].Source.MediaType != "image/png" || user.Message.Parts[2].Text != "[file: a.pdf]" {
		t.Errorf("multimodal user = %+v", user.Message)
	}
	if !doc.HasMultimodalContent() {
		t.Error("HasMultimodalContent = false")
	}
	dev := doc.Steps[2]
	if dev.Source != atif.SourceSystem || dev.Extra["role"] != "developer" {
		t.Errorf("developer step = %+v", dev)
	}
	agent := doc.Steps[3]
	if agent.Source != atif.SourceAgent || agent.Message.String() != "[refusal] no" || agent.Metrics != nil || agent.Timestamp == "" {
		t.Errorf("agent without response = %+v", agent)
	}
	if agent.ToolCalls[0].Arguments["_arguments"] != "not json" || agent.Observation.Results[0].SourceCallID != "call_y" {
		t.Errorf("agent call = %+v", agent)
	}
	ref := doc.Steps[4]
	if ref.Extra["item_type"] != "item_reference" {
		t.Errorf("reference step = %+v", ref)
	}
	if got, _ := Items(doc); len(got) != 7 {
		t.Errorf("Items = %d", len(got))
	}
}

func TestItemsErrors(t *testing.T) {
	if _, err := Items(&atif.Trajectory{Steps: []atif.Step{{StepID: 1}}}); !errors.Is(err, ErrNoRawItems) {
		t.Errorf("Items(no raw) = %v", err)
	}
	bad := &atif.Trajectory{Steps: []atif.Step{{StepID: 1, Extra: map[string]any{ExtraOpenResponses: map[string]any{"item": "nope"}}}}}
	if _, err := Items(bad); err == nil {
		t.Error("Items accepted a non-object item")
	}
}

func TestRedactors(t *testing.T) {
	s := loadFixture(t, "extensions")
	var tr Trajectory
	for x, err := range Trajectories(s) {
		if err != nil {
			t.Fatal(err)
		}
		tr = x
	}
	doc, err := ToATIF(tr, Options{Redactors: []Redactor{
		Secrets("hello", "", "hi"),
		HomePaths("/home/u"),
		Environment(),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(doc)
	text := string(out)
	for _, forbidden := range []string{`"hello"`, `"hi"`, "/home/u", "sha256:aaaa", `"environment"`} {
		if strings.Contains(text, forbidden) {
			t.Errorf("document still contains %s:\n%s", forbidden, text)
		}
	}
	if !strings.Contains(text, `[REDACTED]`) {
		t.Errorf("replacements missing:\n%s", text)
	}
	// HomePaths alone rewrites the working directory and file paths.
	homeOnly, err := ToATIF(tr, Options{Redactors: []Redactor{HomePaths("/home/u")}})
	if err != nil {
		t.Fatal(err)
	}
	out, _ = json.Marshal(homeOnly)
	if strings.Contains(string(out), "/home/u") || !strings.Contains(string(out), `"~/proj"`) {
		t.Errorf("HomePaths:\n%s", out)
	}
	if doc.Steps[0].Message.String() != Replacement {
		t.Errorf("user message = %q", doc.Steps[0].Message.String())
	}
	// The raw item in the extras is redacted too, so Items yields the
	// redacted text.
	items, err := Items(doc)
	if err != nil {
		t.Fatal(err)
	}
	if items[0].(*openresponses.Message).Text() != Replacement {
		t.Errorf("raw item text = %q", items[0].(*openresponses.Message).Text())
	}
	// Longer secrets win over their substrings.
	d := &atif.Trajectory{SchemaVersion: atif.SchemaVersion, Agent: atif.Agent{Name: "a", Version: "1"},
		Steps: []atif.Step{{StepID: 1, Source: atif.SourceUser, Message: atif.Text("key=abc123 and abc")}}}
	if err := Redact(d, Secrets("abc", "abc123")); err != nil {
		t.Fatal(err)
	}
	if d.Steps[0].Message.String() != "key=[REDACTED] and [REDACTED]" {
		t.Errorf("message = %q", d.Steps[0].Message.String())
	}
	if err := Redact(d, HomePaths(""), HomePaths("/"), Secrets()); err != nil {
		t.Errorf("no-op redactors: %v", err)
	}
	failing := RedactorFunc(func(*atif.Trajectory) error { return errors.New("boom") })
	if _, err := ToATIF(tr, Options{Redactors: []Redactor{failing}}); err == nil {
		t.Error("ToATIF ignored a redactor error")
	}
}

func TestWriteATIF(t *testing.T) {
	ts := time.Date(2026, 9, 17, 12, 0, 0, 0, time.UTC)
	s := agentsession.New(agentsession.Header{ID: "media/sess", CreatedAt: ts})
	png := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserMessage(
		&openresponses.InputText{Text: "see"},
		&openresponses.InputImage{ImageURL: png},
		&openresponses.InputImage{ImageURL: "https://example.com/pic.jpg"},
	)))
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserMessage(&openresponses.InputImage{ImageURL: png})))
	var docs []*atif.Trajectory
	for tr, err := range Trajectories(s) {
		if err != nil {
			t.Fatal(err)
		}
		doc, err := ToATIF(tr, Options{})
		if err != nil {
			t.Fatal(err)
		}
		docs = append(docs, doc)
	}
	// An audio part written by hand, since Open Responses has no audio
	// input part.
	docs[0].Steps[0].Observation = &atif.Observation{Results: []atif.ObservationResult{{Content: atif.Content{Parts: []atif.ContentPart{
		{Type: atif.PartAudio, Source: &atif.MediaSource{MediaType: "audio/wav", Path: "data:audio/wav;base64,UklGRg=="}},
	}}}}}
	dir := t.TempDir()
	if err := WriteATIF(dir, func(yield func(*atif.Trajectory) bool) {
		for _, d := range docs {
			if !yield(d) {
				return
			}
		}
		yield(nil)
	}); err != nil {
		t.Fatalf("WriteATIF: %v", err)
	}
	name := DocumentName(docs[0])
	if name != "media-sess.json" {
		t.Errorf("main document name = %s", name)
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	back, err := atif.Parse(data)
	if err != nil {
		t.Fatalf("written document: %v", err)
	}
	parts := back.Steps[0].Message.Parts
	if !strings.HasPrefix(parts[1].Source.Path, "images/") || !strings.HasSuffix(parts[1].Source.Path, ".png") {
		t.Errorf("image path = %s", parts[1].Source.Path)
	}
	if parts[2].Source.Path != "https://example.com/pic.jpg" || parts[2].Source.MediaType != "image/jpeg" {
		t.Errorf("remote image = %+v", parts[2].Source)
	}
	if back.Steps[1].Message.Parts[0].Source.Path != parts[1].Source.Path {
		t.Error("identical media should share one file")
	}
	img, err := os.ReadFile(filepath.Join(dir, parts[1].Source.Path))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(img, []byte("\x89PNG")) {
		t.Errorf("image bytes = %q", img[:8])
	}
	audio := back.Steps[0].Observation.Results[0].Content.Parts[0].Source.Path
	if !strings.HasPrefix(audio, "audio/") || !strings.HasSuffix(audio, ".wav") {
		t.Errorf("audio path = %s", audio)
	}
	if strings.Contains(string(data), "base64,") {
		t.Error("data URL left in the document")
	}
	// The in-memory document was rewritten too.
	if docs[0].Steps[0].Message.Parts[1].Source.Path != parts[1].Source.Path {
		t.Error("in-memory document not rewritten")
	}

	// Errors: a malformed data URL and an invalid document.
	bad := &atif.Trajectory{SchemaVersion: atif.SchemaVersion, Agent: atif.Agent{Name: "a", Version: "1"},
		Steps: []atif.Step{{StepID: 1, Source: atif.SourceUser, Message: atif.Content{Parts: []atif.ContentPart{
			{Type: atif.PartImage, Source: &atif.MediaSource{MediaType: "image/png", Path: "data:image/png;base64,***"}}}}}}}
	if err := WriteATIF(dir, one(bad)); err == nil {
		t.Error("WriteATIF accepted a malformed data URL")
	}
	invalid := &atif.Trajectory{SchemaVersion: atif.SchemaVersion, Agent: atif.Agent{Name: "a"}}
	if err := WriteATIF(dir, one(invalid)); err == nil {
		t.Error("WriteATIF accepted an invalid document")
	}
	if DocumentName(&atif.Trajectory{}) != "trajectory.json" || DocumentName(&atif.Trajectory{TrajectoryID: "a b"}) != "a-b.json" {
		t.Error("DocumentName")
	}
	side := &atif.Trajectory{SessionID: "s", TrajectoryID: "leaf"}
	if DocumentName(side) != "s_leaf.json" || MainDocumentName("s/x") != "s-x.json" {
		t.Errorf("DocumentName(side) = %s", DocumentName(side))
	}
	if extensionFor("image/svg+xml") != ".svg-xml" || extensionFor("weird") != ".bin" || extensionFor("audio/mpeg") != ".mp3" {
		t.Error("extensionFor")
	}
	if _, _, err := decodeDataURL("data:nope"); err == nil {
		t.Error("decodeDataURL accepted a URL without a comma")
	}
	if mt, d, err := decodeDataURL("data:text/plain,hi"); err != nil || mt != "text/plain" || string(d) != "hi" {
		t.Errorf("plain data URL = %s %q %v", mt, d, err)
	}
}

func one(doc *atif.Trajectory) func(func(*atif.Trajectory) bool) {
	return func(yield func(*atif.Trajectory) bool) { yield(doc) }
}

// TestWriteDocument: a document is written under the name the caller
// chooses, the one Harbor reads, with its media spilled beside it and
// the directories to it made; an invalid document and no document are
// refused (#145).
func TestWriteDocument(t *testing.T) {
	ts := time.Date(2026, 9, 17, 12, 0, 0, 0, time.UTC)
	s := agentsession.New(agentsession.Header{ID: "harbor", CreatedAt: ts})
	png := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserMessage(&openresponses.InputText{Text: "see"}, &openresponses.InputImage{ImageURL: png})))
	tr, err := At(s, s.Leaf())
	if err != nil {
		t.Fatal(err)
	}
	doc, err := ToATIF(tr, Options{})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "agent", "trajectory.json")
	if err := WriteDocument(path, doc); err != nil {
		t.Fatalf("WriteDocument: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "base64,") {
		t.Error("data URL left in the document")
	}
	back, err := atif.Parse(data)
	if err != nil {
		t.Fatalf("written document: %v", err)
	}
	img := back.Steps[0].Message.Parts[1].Source.Path
	if !strings.HasPrefix(img, "images/") || !strings.HasSuffix(img, ".png") {
		t.Errorf("image path = %s", img)
	}
	if _, err := os.Stat(filepath.Join(dir, "agent", img)); err != nil {
		t.Errorf("the image is not beside the document: %v", err)
	}
	if doc.Steps[0].Message.Parts[1].Source.Path != img {
		t.Error("in-memory document not rewritten")
	}
	if err := WriteDocument(filepath.Join(dir, "none.json"), nil); err == nil {
		t.Error("WriteDocument wrote no document")
	}
	invalid := &atif.Trajectory{SchemaVersion: atif.SchemaVersion, Agent: atif.Agent{Name: "a"}}
	if err := WriteDocument(filepath.Join(dir, "invalid.json"), invalid); err == nil {
		t.Error("WriteDocument accepted an invalid document")
	}
}

func TestTrajectoriesErrors(t *testing.T) {
	// A compaction whose first_kept is off the path yields an error for
	// that leaf but the iteration continues.
	f, err := os.Open(filepath.Join("..", "testdata", "sessions", "bad-first-kept.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s, err := agentsession.Read(f)
	if err != nil {
		t.Fatal(err)
	}
	var errs int
	for _, err := range Trajectories(s) {
		if err != nil {
			errs++
		}
	}
	if errs != 1 {
		t.Errorf("errors = %d", errs)
	}
	// An empty session has no trajectories.
	for range Trajectories(agentsession.New(agentsession.Header{})) {
		t.Error("empty session yielded a trajectory")
	}
}

func mustAppend(t *testing.T, s *agentsession.Session, e agentsession.Entry) {
	t.Helper()
	if _, err := s.Append(e); err != nil {
		t.Fatal(err)
	}
}

func TestPreferences(t *testing.T) {
	// The branch fixture forks at r0000001: i0000003 leads to leaf
	// r0000002 and b0000001 to leaf n0000001, the last appended.
	named := loadFixture(t, "branch")
	fork, sideA, sideB := lid(t, named, "r0000001"), lid(t, named, "i0000003"), lid(t, named, "b0000001")
	children := []string{sideA, sideB}
	tests := []struct {
		name    string
		prepare func(t *testing.T, s *agentsession.Session)
		prefs   []Preference
		want    string // the continued child
		opinion string // what the first preference alone answers
	}{
		{name: "default", want: sideB},
		{name: "latest", prefs: []Preference{PreferLatest}, want: sideB, opinion: sideB},
		{name: "no opinion falls back", prefs: []Preference{func(*agentsession.Session, string, []string) string { return "" }}, want: sideB},
		{name: "unknown child falls back", prefs: []Preference{func(*agentsession.Session, string, []string) string { return "zz" }}, want: sideB, opinion: "zz"},
		{name: "current leaf", prefs: []Preference{PreferCurrentLeaf}, want: sideB, opinion: sideB},
		{
			name:    "current leaf after switching back",
			prepare: func(t *testing.T, s *agentsession.Session) { mustDo(t, s.Branch(lid(t, s, "r0000002"))) },
			prefs:   []Preference{PreferCurrentLeaf},
			want:    sideA, opinion: sideA,
		},
		{name: "label absent", prefs: []Preference{PreferLabel("best")}, want: sideB},
		{
			name: "label",
			prepare: func(t *testing.T, s *agentsession.Session) {
				_, err := s.Append(agentsession.NewLabelEntry(lid(t, s, "i0000004"), "best"))
				mustDo(t, err)
			},
			prefs: []Preference{PreferLabel("best")},
			want:  sideA, opinion: sideA,
		},
		{
			name: "label on both sides",
			prepare: func(t *testing.T, s *agentsession.Session) {
				_, err := s.Append(agentsession.NewLabelEntry(lid(t, s, "i0000004"), "best"))
				mustDo(t, err)
				_, err = s.Append(agentsession.NewLabelEntry(lid(t, s, "i0000006"), "best"))
				mustDo(t, err)
			},
			prefs: []Preference{PreferLabel("best")},
			want:  sideB,
		},
		{name: "score absent", prefs: []Preference{PreferScore}, want: sideB},
		{
			name: "score",
			prepare: func(t *testing.T, s *agentsession.Session) {
				_, err := s.Append(agentsession.NewOutcomeEntry("test", lid(t, s, "r0000002")).WithScore(1))
				mustDo(t, err)
				_, err = s.Append(agentsession.NewOutcomeEntry("test", lid(t, s, "r0000003")).WithScore(0.5))
				mustDo(t, err)
			},
			prefs: []Preference{PreferScore},
			want:  sideA, opinion: sideA,
		},
		{
			name: "score tie",
			prepare: func(t *testing.T, s *agentsession.Session) {
				_, err := s.Append(agentsession.NewOutcomeEntry("test", lid(t, s, "r0000002")).WithScore(1))
				mustDo(t, err)
				_, err = s.Append(agentsession.NewOutcomeEntry("test", "").WithScore(1)) // its own position, side B
				mustDo(t, err)
			},
			prefs: []Preference{PreferScore},
			want:  sideB,
		},
		{
			name: "first opinion wins",
			prepare: func(t *testing.T, s *agentsession.Session) {
				_, err := s.Append(agentsession.NewLabelEntry(lid(t, s, "i0000004"), "best"))
				mustDo(t, err)
			},
			prefs: []Preference{PreferScore, PreferLabel("best"), PreferLatest},
			want:  sideA,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := loadFixture(t, "branch")
			if tt.prepare != nil {
				tt.prepare(t, s)
			}
			if len(tt.prefs) > 0 {
				if got := tt.prefs[0](s, fork, children); got != tt.opinion {
					t.Errorf("preference answered %q, want %q", got, tt.opinion)
				}
			}
			got := map[string]Trajectory{}
			for tr, err := range Trajectories(s, tt.prefs...) {
				if err != nil {
					t.Fatal(err)
				}
				got[tr.LeafID] = tr
			}
			// The leaf under the continued child has no AbandonedAt and
			// lists the other side; the other leaf names the fork.
			for leaf, tr := range got {
				under := childHolding(s, children, leaf)
				if under == tt.want {
					if tr.AbandonedAt != "" || len(tr.PreferredOver) == 0 {
						t.Errorf("continued leaf %s = %+v", leaf, tr)
					}
				} else if tr.AbandonedAt != fork || len(tr.PreferredOver) != 0 {
					t.Errorf("abandoned leaf %s = %+v", leaf, tr)
				}
			}
			// Main follows the file, not the preference.
			if last := s.Entries()[s.Len()-1].Base().ID; !got[last].Main {
				t.Errorf("main trajectory is not at the last appended entry %s", last)
			}
		})
	}
}

func mustDo(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// TestExportKeepsUnknownMembers pushes one undefined member through
// every entry type and expects each to reach the document, since the
// format's forward compatibility is worthless to a consumer that reads
// the export rather than the file.
func TestExportKeepsUnknownMembers(t *testing.T) {
	s := agentsession.New(agentsession.Header{ID: "unk", Records: agentsession.AllRecords})
	fc := &openresponses.FunctionCall{ID: "fc_1", CallID: "call_1", Name: "t", Arguments: "{}"}
	entries := []agentsession.Entry{
		&agentsession.ConfigEntry{Model: "m"},
		&agentsession.InfoEntry{Name: "n"},
		agentsession.NewEnvEntry("/w"),
		agentsession.NewRunStart("r", agentsession.SourceInput, ""),
		agentsession.NewItemEntry(openresponses.UserText("hi")),
		&agentsession.ItemEntry{Item: fc, ResponseID: "resp"},
		&agentsession.ResponseEntry{ResponseID: "resp", Status: "completed"},
		agentsession.NewDecision("call_1", "fc-entry", agentsession.VerdictProceed, agentsession.ByPolicy),
		agentsession.NewDispatch("call_1", "fc-entry"),
		agentsession.NewItemEntry(openresponses.NewFunctionCallOutput("call_1", "ok")),
		agentsession.NewRunEnd("r", agentsession.ReasonStopped, "", nil),
		agentsession.NewLabelEntry("", "bookmark"),
		&agentsession.CustomEntry{NS: "acme", Data: json.RawMessage(`1`)},
		agentsession.NewOutcomeEntry(agentsession.OutcomeTest, ""),
		agentsession.NewLinkEntry(agentsession.RelForkOf, "other"),
	}
	var want []string
	var fcEntry string
	for i, e := range entries {
		key := fmt.Sprintf("acme:probe_%s_%d", e.EntryType(), i)
		val := fmt.Sprintf(`"v%d"`, i)
		e.Base().Unknown = map[string]json.RawMessage{key: json.RawMessage(val)}
		// The decision and dispatch name the function call's entry,
		// whose id is its hash and is known only once it is appended.
		switch v := e.(type) {
		case *agentsession.DecisionEntry:
			v.Target = fcEntry
		case *agentsession.DispatchEntry:
			v.Target = fcEntry
		}
		id, err := s.Append(e)
		if err != nil {
			t.Fatalf("%s: %v", e.EntryType(), err)
		}
		if item, ok := e.(*agentsession.ItemEntry); ok && item.Item == fc {
			fcEntry = id
		}
		want = append(want, fmt.Sprintf(`%q:%s`, key, val))
	}
	var doc *atif.Trajectory
	for tr, err := range Trajectories(s) {
		if err != nil {
			t.Fatal(err)
		}
		d, err := ToATIF(tr, Options{})
		if err != nil {
			t.Fatal(err)
		}
		doc = d
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range want {
		if !strings.Contains(string(out), w) {
			t.Errorf("document lacks %s", w)
		}
	}
}

// docRuns reads every run record out of a document in document order:
// each step's extra, then the root's, which is where a run that
// produced no step of its own ends up.
func docRuns(t *testing.T, doc *atif.Trajectory) []map[string]any {
	t.Helper()
	var out []map[string]any
	add := func(v any) {
		list, ok := v.([]any)
		if !ok {
			t.Fatalf("extra.%s is %T, want a list", ExtraRun, v)
		}
		for _, r := range list {
			m, ok := r.(map[string]any)
			if !ok {
				t.Fatalf("a run record is %T", r)
			}
			out = append(out, m)
		}
	}
	var decoded atif.Trajectory
	if err := json.Unmarshal(encode(t, doc), &decoded); err != nil {
		t.Fatal(err)
	}
	for _, s := range decoded.Steps {
		if v, ok := s.Extra[ExtraRun]; ok {
			add(v)
		}
	}
	if v, ok := decoded.Extra[ExtraRun]; ok {
		add(v)
	}
	return out
}

// TestRunRecordsAreAList: a run that produces no step, which is what a
// refusal on resume is, used to lose its record to the next run's.
func TestRunRecordsAreAList(t *testing.T) {
	s := loadFixture(t, "resume")
	tr, err := At(s, s.Leaf())
	if err != nil {
		t.Fatal(err)
	}
	doc, err := ToATIF(tr, Options{})
	if err != nil {
		t.Fatal(err)
	}
	runs, err := s.Runs(s.Leaf())
	if err != nil {
		t.Fatal(err)
	}
	records := docRuns(t, doc)
	if len(records) != len(runs) {
		t.Fatalf("the document carries %d run record(s) for %d run(s)", len(records), len(runs))
	}
	for i, r := range runs {
		if records[i]["run_id"] != r.RunID() {
			t.Errorf("record %d is run %v, want %s", i, records[i]["run_id"], r.RunID())
		}
		if r.End != nil && records[i]["reason"] != r.End.Reason {
			t.Errorf("run %s reads as %v, want %s", r.RunID(), records[i]["reason"], r.End.Reason)
		}
	}
	// The refusing run produced no step of its own, and its cause is
	// in the document.
	if !bytes.Contains(encode(t, doc), []byte("refused")) {
		t.Error("the refusing run's cause is nowhere in the document")
	}
}

// TestTotalsCoverThePath: a compacted run's steps are the context
// after compaction, and its totals must still be the run's.
func TestTotalsCoverThePath(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		folded  bool
	}{
		{"a run that folded", "compaction", true},
		{"a run that did not", "basic", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := loadFixture(t, tt.fixture)
			tr, err := At(s, s.Leaf())
			if err != nil {
				t.Fatal(err)
			}
			doc, err := ToATIF(tr, Options{Cost: func(string, openresponses.Usage) (float64, bool) { return 0.5, true }})
			if err != nil {
				t.Fatal(err)
			}
			// What the path spent, which is what the run cost, and the
			// model calls it made, which is what total_steps counts.
			prompt, completion, priced, calls := 0, 0, 0, 0
			for _, e := range tr.Path {
				var u *openresponses.Usage
				switch v := e.(type) {
				case *agentsession.ResponseEntry:
					u = v.Usage
				case *agentsession.CompactionEntry:
					u = v.Usage
				default:
					continue
				}
				calls++
				if u == nil {
					continue
				}
				priced++
				prompt += u.InputTokens
				completion += u.OutputTokens
			}
			fm := doc.FinalMetrics
			if fm == nil || fm.TotalPromptTokens == nil || *fm.TotalPromptTokens != prompt {
				t.Errorf("total_prompt_tokens = %v, want %d", fm.TotalPromptTokens, prompt)
			}
			if *fm.TotalCompletionTokens != completion {
				t.Errorf("total_completion_tokens = %d, want %d", *fm.TotalCompletionTokens, completion)
			}
			if fm.TotalCostUSD == nil || *fm.TotalCostUSD != 0.5*float64(priced) {
				t.Errorf("total_cost_usd = %v, want %g for %d priced calls", fm.TotalCostUSD, 0.5*float64(priced), priced)
			}
			if *fm.TotalSteps != calls {
				t.Errorf("total_steps = %d, want the path's %d model calls", *fm.TotalSteps, calls)
			}
			if calls != len(doc.Steps) != strings.Contains(doc.Notes, "total_steps counts") {
				t.Errorf("notes = %q for %d model calls and %d steps", doc.Notes, calls, len(doc.Steps))
			}
			if tt.folded != strings.Contains(doc.Notes, "after compaction") {
				t.Errorf("notes = %q for a run whose steps leave model calls out: %v", doc.Notes, tt.folded)
			}
			if err := doc.Validate(); err != nil {
				t.Errorf("invalid document: %v", err)
			}
		})
	}
}

// TestTotalsCountCustomUsage: a custom entry whose data carries usage
// records a model call the path paid for that produced no response,
// which is how a failed fold's summary calls are recorded, and the
// totals count it, priced at the model it names or else the model in
// force; a custom entry without usage, or whose data is no object,
// changes nothing (#184).
func TestTotalsCountCustomUsage(t *testing.T) {
	usage := func(in, out int) *openresponses.Usage {
		return &openresponses.Usage{InputTokens: in, OutputTokens: out, InputTokensDetails: openresponses.InputTokensDetails{CachedTokens: in / 2}}
	}
	tests := []struct {
		name                       string
		data                       []string // the data of the custom entries between the two responses
		prompt, completion, cached int
		models                     []string // the models the price source is asked for, in path order
		calls                      int      // the model calls total_steps counts: attempts beside a usage
	}{
		{"naming a model, with attempts", []string{`{"attempts":2,"model":"m2","usage":{"input_tokens":100,"output_tokens":50,"input_tokens_details":{"cached_tokens":50}}}`}, 130, 53, 65, []string{"m1", "m2", "m1"}, 4},
		{"naming no model", []string{`{"usage":{"input_tokens":100,"output_tokens":50}}`}, 130, 53, 15, []string{"m1", "m1", "m1"}, 3},
		{"attempts in another form", []string{`{"usage":{"input_tokens":100,"output_tokens":50},"attempts":"2"}`, `{"usage":{"input_tokens":1,"output_tokens":1},"attempts":0}`}, 131, 54, 15, []string{"m1", "m1", "m1", "m1"}, 4},
		{"two of them", []string{`{"usage":{"input_tokens":100,"output_tokens":50}}`, `{"usage":{"input_tokens":1,"output_tokens":1},"model":"m3"}`}, 131, 54, 15, []string{"m1", "m1", "m3", "m1"}, 4},
		{"no usage", []string{`{"attempts":2,"model":"m2"}`}, 30, 3, 15, []string{"m1", "m1"}, 2},
		{"no object", []string{`"paid"`, `[1]`, `null`, `7`}, 30, 3, 15, []string{"m1", "m1"}, 2},
		{"usage of another shape", []string{`{"usage":"lots"}`, `{"usage":[1]}`}, 30, 3, 15, []string{"m1", "m1"}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := agentsession.New(agentsession.Header{})
			mustAppend(t, s, &agentsession.ConfigEntry{Model: "m1"})
			mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserText("hi")))
			mustAppend(t, s, &agentsession.ItemEntry{Item: openresponses.AssistantText("one"), ResponseID: "resp-1"})
			mustAppend(t, s, &agentsession.ResponseEntry{ResponseID: "resp-1", Model: "m1", Status: "completed", Usage: usage(10, 1)})
			for _, d := range tt.data {
				mustAppend(t, s, &agentsession.CustomEntry{NS: "x:paid", Data: json.RawMessage(d)})
			}
			mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserText("more")))
			mustAppend(t, s, &agentsession.ItemEntry{Item: openresponses.AssistantText("two"), ResponseID: "resp-2"})
			mustAppend(t, s, &agentsession.ResponseEntry{ResponseID: "resp-2", Model: "m1", Status: "completed", Usage: usage(20, 2)})
			tr, err := At(s, s.Leaf())
			if err != nil {
				t.Fatal(err)
			}
			var models []string
			doc, err := ToATIF(tr, Options{Cost: func(model string, u openresponses.Usage) (float64, bool) {
				models = append(models, model)
				return float64(u.InputTokens), true
			}})
			if err != nil {
				t.Fatal(err)
			}
			fm := doc.FinalMetrics
			if *fm.TotalPromptTokens != tt.prompt || *fm.TotalCompletionTokens != tt.completion || *fm.TotalCachedTokens != tt.cached {
				t.Errorf("totals = %d+%d (%d cached), want %d+%d (%d cached)", *fm.TotalPromptTokens, *fm.TotalCompletionTokens, *fm.TotalCachedTokens, tt.prompt, tt.completion, tt.cached)
			}
			if fm.TotalCostUSD == nil || *fm.TotalCostUSD != float64(tt.prompt) {
				t.Errorf("total_cost_usd = %v, want %d", fm.TotalCostUSD, tt.prompt)
			}
			// The steps priced the responses first, and a price is asked
			// once per entry, so the order the source is asked in is not
			// the path's.
			slices.Sort(models)
			want := slices.Clone(tt.models)
			slices.Sort(want)
			if !slices.Equal(models, want) {
				t.Errorf("priced %v, want %v", models, want)
			}
			// Each counted custom entry is as many model calls as the
			// attempts beside its usage say, one without them, which
			// total_steps counts, and the notes say what it counts where
			// that is not the number of steps; none was folded away, so
			// they say nothing of that.
			calls := tt.calls
			if *fm.TotalSteps != calls {
				t.Errorf("total_steps = %d, want %d", *fm.TotalSteps, calls)
			}
			if calls != len(doc.Steps) != strings.Contains(doc.Notes, fmt.Sprintf("total_steps counts the path's %d model call(s)", calls)) || strings.Contains(doc.Notes, "folded away") {
				t.Errorf("notes = %q for %d model calls and %d steps, none folded away", doc.Notes, calls, len(doc.Steps))
			}
			if err := doc.Validate(); err != nil {
				t.Errorf("invalid document: %v", err)
			}
		})
	}
}

// TestOptionsModelName: the document reports the name Harbor needs
// while the session keeps the name the provider answered to.
func TestOptionsModelName(t *testing.T) {
	s := loadFixture(t, "basic")
	tr, err := At(s, s.Leaf())
	if err != nil {
		t.Fatal(err)
	}
	var priced []string
	doc, err := ToATIF(tr, Options{
		ModelName: "ollama/qwen3.5:9b",
		Cost: func(model string, _ openresponses.Usage) (float64, bool) {
			priced = append(priced, model)
			return 1, true
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Agent.ModelName != "ollama/qwen3.5:9b" {
		t.Errorf("agent.model_name = %q", doc.Agent.ModelName)
	}
	agents := 0
	for _, step := range doc.Steps {
		if step.Source != atif.SourceAgent {
			continue
		}
		agents++
		if step.ModelName != "ollama/qwen3.5:9b" {
			t.Errorf("step %d model_name = %q", step.StepID, step.ModelName)
		}
	}
	if agents == 0 {
		t.Fatal("no agent steps")
	}
	// The price table is asked about the model that was sent.
	for _, model := range priced {
		if model != "gpt-5" {
			t.Errorf("priced under %q, want the model the request carried", model)
		}
	}
	// And without the option nothing moves.
	plain, err := ToATIF(tr, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if plain.Agent.ModelName != "gpt-5" {
		t.Errorf("agent.model_name without the option = %q", plain.Agent.ModelName)
	}
}

// TestAtEntry: a judged trajectory's document can be built again once
// the outcomes a judge appended have moved the leaf.
func TestAtEntry(t *testing.T) {
	s := loadFixture(t, "runs")
	target := s.Leaf()
	before, err := At(s, target)
	if err != nil {
		t.Fatal(err)
	}
	first, err := ToATIF(before, Options{})
	if err != nil {
		t.Fatal(err)
	}
	// The runner appends a score per judge, which moves the leaf.
	for _, label := range []string{"judge-a", "judge-b"} {
		score := 1.0
		if _, err := s.Append(&agentsession.OutcomeEntry{Kind: agentsession.OutcomeEval, Target: target, Score: &score, Label: label}); err != nil {
			t.Fatal(err)
		}
	}
	for tr, err := range Trajectories(s) {
		if err != nil {
			t.Fatal(err)
		}
		if tr.LeafID == target {
			t.Fatalf("the judged path is still a leaf; the test proves nothing")
		}
	}
	after, err := At(s, target)
	if err != nil {
		t.Fatal(err)
	}
	again, err := ToATIF(after, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if again.TrajectoryID != target {
		t.Errorf("trajectory_id = %q, want %q", again.TrajectoryID, target)
	}
	assertSameJSON(t, encode(t, first.Steps), encode(t, again.Steps))
	// The document a score names carries the scores: the outcomes below
	// it that target its path join the one it already held.
	if len(after.Outcomes) != 2 {
		t.Fatalf("At carries %d outcomes below the target, want 2", len(after.Outcomes))
	}
	var labels []string
	for _, o := range again.FinalMetrics.Extra[ExtraOutcome].([]any) {
		labels = append(labels, o.(map[string]any)["label"].(string))
	}
	if want := []string{"judge-v1", "judge-a", "judge-b"}; !slices.Equal(labels, want) {
		t.Errorf("outcomes on the document at the target = %v, want %v", labels, want)
	}
	first.FinalMetrics.Extra[ExtraOutcome] = again.FinalMetrics.Extra[ExtraOutcome]
	assertSameJSON(t, encode(t, first.FinalMetrics), encode(t, again.FinalMetrics))
	// An outcome below the target that judges something off its path is
	// another document's.
	off := &agentsession.OutcomeEntry{Kind: agentsession.OutcomeEval, Target: s.Leaf(), Label: "judge-c"}
	if _, err := s.Append(off); err != nil {
		t.Fatal(err)
	}
	if again, err := At(s, target); err != nil || len(again.Outcomes) != 2 {
		t.Errorf("At after an outcome judging a later entry: %d outcomes, %v", len(again.Outcomes), err)
	}

	if _, err := At(s, "nope"); !errors.Is(err, agentsession.ErrNoEntry) {
		t.Errorf("At an unknown entry = %v", err)
	}
	// Trajectories is At over the leaves.
	for tr, err := range Trajectories(s) {
		if err != nil {
			t.Fatal(err)
		}
		one, err := At(s, tr.LeafID)
		if err != nil {
			t.Fatal(err)
		}
		if one.Main != tr.Main || one.AbandonedAt != tr.AbandonedAt || len(one.Context.Items) != len(tr.Context.Items) {
			t.Errorf("At(%s) differs from the trajectory of that leaf", tr.LeafID)
		}
	}
}

// TestAtAForkPoint: At is for an entry that is no longer a leaf, so
// the entry it ends at has children, and those children are not
// branches this path was abandoned at.
func TestAtAForkPoint(t *testing.T) {
	s := loadFixture(t, "basic")
	fork := s.Leaf()
	before, err := At(s, fork)
	if err != nil {
		t.Fatal(err)
	}
	if before.AbandonedAt != "" || len(before.PreferredOver) != 0 {
		t.Fatalf("a leaf reads as abandoned at %q, preferred over %v", before.AbandonedAt, before.PreferredOver)
	}
	// Two children below it, as a judge's two outcomes would be.
	score := 1.0
	for _, label := range []string{"judge-a", "judge-b"} {
		e := &agentsession.OutcomeEntry{Kind: agentsession.OutcomeEval, Target: fork, Score: &score, Label: label}
		e.Parent = fork
		if _, err := s.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(s.Children(fork)); n < 2 {
		t.Fatalf("%d children under the fork; the test proves nothing", n)
	}
	after, err := At(s, fork)
	if err != nil {
		t.Fatal(err)
	}
	if after.AbandonedAt != "" {
		t.Errorf("At(%s) reads as abandoned at %s", fork, after.AbandonedAt)
	}
	if len(after.PreferredOver) != 0 {
		t.Errorf("At(%s) is preferred over %v", fork, after.PreferredOver)
	}
	doc, err := ToATIF(after, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := doc.Extra[ExtraAbandonedAt]; ok {
		t.Errorf("the document says the path was abandoned at its own end")
	}
	assertSameJSON(t, encode(t, mustDoc(t, before).Steps), encode(t, doc.Steps))
}

func mustDoc(t *testing.T, tr Trajectory) *atif.Trajectory {
	t.Helper()
	doc, err := ToATIF(tr, Options{})
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// TestCostAskedOncePerEntry: a price source may count or charge for
// what it is asked, so the builder asks it once per model call.
func TestCostAskedOncePerEntry(t *testing.T) {
	for _, name := range []string{"basic", "compaction"} {
		t.Run(name, func(t *testing.T) {
			s := loadFixture(t, name)
			tr, err := At(s, s.Leaf())
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			priced := 0
			for _, e := range tr.Path {
				switch v := e.(type) {
				case *agentsession.ResponseEntry:
					if v.Usage != nil {
						priced++
					}
				case *agentsession.CompactionEntry:
					if v.Usage != nil {
						priced++
					}
				}
			}
			if _, err := ToATIF(tr, Options{Cost: func(string, openresponses.Usage) (float64, bool) {
				calls++
				return 1, true
			}}); err != nil {
				t.Fatal(err)
			}
			if calls != priced {
				t.Errorf("the price source was asked %d times for %d model calls", calls, priced)
			}
		})
	}
}

// TestSubagentLeafFromTheRecord covers the other half of the subagent
// round trip. A link names the child session, and at the moment it is
// written the child has no point to name; the output entry names the
// leaf the answer was taken from, which is the first moment the parent
// knows it. Where the record says, the document follows it. Where it
// does not, the projection picks the child's main path, and the
// document then turns on that choice.
//
// The child here branched and the parent took the answer from the
// branch that is not main, so the two answers differ and the test can
// tell which one produced the document.
func TestSubagentLeafFromTheRecord(t *testing.T) {
	ts := time.Date(2026, 9, 17, 12, 0, 0, 0, time.UTC)
	newChild := func() (*agentsession.Session, string, string) {
		child := agentsession.New(agentsession.Header{ID: "child", CreatedAt: ts, ParentSession: "parent"})
		mustAppend(t, child, &agentsession.ConfigEntry{Model: "gpt-5-mini"})
		fork, err := child.Append(agentsession.NewItemEntry(openresponses.UserText("sub task")))
		if err != nil {
			t.Fatal(err)
		}
		mustAppend(t, child, &agentsession.ItemEntry{Item: openresponses.AssistantText("took it"), ResponseID: "resp_a"})
		mustAppend(t, child, &agentsession.ResponseEntry{ResponseID: "resp_a", Status: openresponses.ResponseStatusCompleted})
		taken := child.Leaf()
		// A second attempt, appended later, so it is the child's main
		// path and the projection would choose it.
		if err := child.Branch(fork); err != nil {
			t.Fatal(err)
		}
		mustAppend(t, child, &agentsession.ItemEntry{Item: openresponses.AssistantText("left it"), ResponseID: "resp_b"})
		mustAppend(t, child, &agentsession.ResponseEntry{ResponseID: "resp_b", Status: openresponses.ResponseStatusCompleted})
		return child, taken, child.Leaf()
	}
	child, taken, main := newChild()
	if taken == main {
		t.Fatal("the child did not branch")
	}
	resolver := func(id string) (*agentsession.Session, error) {
		if id == "child" {
			return child, nil
		}
		return nil, nil
	}

	// from builds the parent, recording answeredFrom on the output
	// entry when it is not empty, and returns the call's reference.
	from := func(t *testing.T, answeredFrom string, opts Options) (atif.SubagentTrajectoryRef, *atif.Trajectory) {
		t.Helper()
		parent := agentsession.New(agentsession.Header{ID: "parent", CreatedAt: ts})
		mustAppend(t, parent, &agentsession.ConfigEntry{Model: "gpt-5"})
		mustAppend(t, parent, agentsession.NewItemEntry(openresponses.UserText("delegate")))
		mustAppend(t, parent, &agentsession.ItemEntry{Item: &openresponses.FunctionCall{CallID: "call_1", Name: "spawn", Arguments: `{"task":"sub"}`}, ResponseID: "resp_p"})
		mustAppend(t, parent, &agentsession.ResponseEntry{ResponseID: "resp_p", Status: openresponses.ResponseStatusCompleted})
		mustAppend(t, parent, agentsession.NewSubsessionLink("child", "call_1"))
		out := agentsession.NewItemEntry(openresponses.NewFunctionCallOutput("call_1", "took it"))
		if answeredFrom != "" {
			out.Parents = []agentsession.EntryRef{{Session: "child", Entry: answeredFrom}}
		}
		mustAppend(t, parent, out)

		var tr Trajectory
		for x, err := range Trajectories(parent) {
			if err != nil {
				t.Fatal(err)
			}
			tr = x
		}
		// The library's own view of the same fact, which is what the
		// export reads.
		calls := agentsession.Calls(parent.Path(parent.Leaf()))
		if len(calls) != 1 {
			t.Fatalf("calls = %d", len(calls))
		}
		if answeredFrom == "" {
			if got := calls[0].From(); got != nil {
				t.Errorf("Call.From() on an output with no record = %+v", got)
			}
		} else if got := calls[0].From(); len(got) != 1 || got[0].Entry != answeredFrom {
			t.Errorf("Call.From() = %+v, want the recorded leaf %s", got, answeredFrom)
		}

		doc, err := ToATIF(tr, opts)
		if err != nil {
			t.Fatal(err)
		}
		if err := doc.Validate(); err != nil {
			t.Fatal(err)
		}
		refs := doc.Steps[1].Observation.Results[0].SubagentTrajectoryRef
		if len(refs) != 1 {
			t.Fatalf("refs = %+v", refs)
		}
		return refs[0], doc
	}

	t.Run("the record names the branch that answered", func(t *testing.T) {
		ref, doc := from(t, taken, Options{Subsessions: resolver})
		if ref.TrajectoryID != "child/"+taken {
			t.Errorf("trajectory_id = %q, want the recorded leaf child/%s", ref.TrajectoryID, taken)
		}
		if ref.Extra["child_leaf"] != taken {
			t.Errorf("child_leaf = %v, want %s", ref.Extra["child_leaf"], taken)
		}
		if len(doc.SubagentTrajectories) != 1 {
			t.Fatalf("embedded %d trajectories", len(doc.SubagentTrajectories))
		}
		sub := doc.SubagentTrajectories[0]
		if sub.TrajectoryID != "child/"+taken {
			t.Errorf("embedded %s, want the branch the answer came from", sub.TrajectoryID)
		}
		// The branch that answered, not the one appended later.
		last := sub.Steps[len(sub.Steps)-1]
		if got := last.Message.String(); got != "took it" {
			t.Errorf("embedded document ends %q, so the wrong branch was embedded", got)
		}
	})

	t.Run("without a record the projection takes the resume leaf", func(t *testing.T) {
		ref, doc := from(t, "", Options{Subsessions: resolver})
		if ref.TrajectoryID != "child/"+main {
			t.Errorf("trajectory_id = %q, want the resume leaf child/%s", ref.TrajectoryID, main)
		}
		if ref.Extra["child_leaf"] != main || ref.Extra["child_leaf_named"] != false {
			// child_leaf_named false is what says the document turns on
			// a choice rather than on the record.
			t.Errorf("an output that recorded no leaf: child_leaf %v, named %v", ref.Extra["child_leaf"], ref.Extra["child_leaf_named"])
		}
		sub := doc.SubagentTrajectories[0]
		if last := sub.Steps[len(sub.Steps)-1]; last.Message.String() != "left it" {
			t.Errorf("embedded document ends %q, want the main branch", last.Message.String())
		}
	})

	t.Run("a record naming an unresolvable leaf embeds nothing", func(t *testing.T) {
		ref, doc := from(t, "no-such-entry", Options{Subsessions: resolver})
		if len(doc.SubagentTrajectories) != 0 {
			t.Errorf("embedded %d trajectories, want none rather than a different branch in its place", len(doc.SubagentTrajectories))
		}
		if ref.TrajectoryID != "child/no-such-entry" {
			t.Errorf("trajectory_id = %q, want what the record said", ref.TrajectoryID)
		}
		if ref.TrajectoryPath != "child.json" {
			t.Errorf("trajectory_path = %q", ref.TrajectoryPath)
		}
	})

	t.Run("the record survives a child that cannot be loaded at all", func(t *testing.T) {
		ref, doc := from(t, taken, Options{})
		if len(doc.SubagentTrajectories) != 0 {
			t.Errorf("embedded %d trajectories without a resolver", len(doc.SubagentTrajectories))
		}
		if ref.TrajectoryID != "child/"+taken || ref.Extra["child_leaf"] != taken {
			t.Errorf("ref = %+v, want the recorded leaf even with no resolver", ref)
		}
	})
}

// TestKeptWindowConfigIsNotReplayed: a config entry inside the kept
// window after a compaction applies to the window alone, since the
// checkpoint stands in for every config entry up to the compaction.
// A call after the compaction takes the checkpoint's settings, then
// later deltas; a call inside the window takes what the config entries
// before it on the path said; and the price asked for a response that
// names no model agrees with the totals in both cases.
func TestKeptWindowConfigIsNotReplayed(t *testing.T) {
	s := agentsession.New(agentsession.Header{})
	mustAppend(t, s, &agentsession.ConfigEntry{Model: "model-A", Reasoning: &openresponses.ReasoningConfig{Effort: "low"}})
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserText("one")))
	first := s.Leaf()
	mustAppend(t, s, &agentsession.ConfigEntry{Model: "model-B", Reasoning: &openresponses.ReasoningConfig{Effort: "high"}})
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserText("two")))
	mustAppend(t, s, &agentsession.ItemEntry{ResponseID: "resp_2", Item: &openresponses.Message{Role: openresponses.RoleAssistant,
		Content: openresponses.Contents{&openresponses.OutputText{Text: "under B"}}}})
	mustAppend(t, s, &agentsession.ResponseEntry{ResponseID: "resp_2", Status: openresponses.ResponseStatusCompleted,
		Usage: &openresponses.Usage{InputTokens: 2, OutputTokens: 2}})
	mustAppend(t, s, &agentsession.CompactionEntry{FirstKept: first, Summary: openresponses.SystemText("summary"),
		Config: agentsession.Settings{Model: "model-A", Reasoning: openresponses.ReasoningConfig{Effort: "medium"}}, Usage: &openresponses.Usage{InputTokens: 5, OutputTokens: 5}})
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserText("three")))
	mustAppend(t, s, &agentsession.ItemEntry{ResponseID: "resp_9", Item: &openresponses.Message{Role: openresponses.RoleAssistant,
		Content: openresponses.Contents{&openresponses.OutputText{Text: "under the checkpoint"}}}})
	mustAppend(t, s, &agentsession.ResponseEntry{ResponseID: "resp_9", Status: openresponses.ResponseStatusCompleted,
		Usage: &openresponses.Usage{InputTokens: 999, OutputTokens: 9}})

	tr, err := At(s, s.Leaf())
	if err != nil {
		t.Fatal(err)
	}
	asked := map[int][]string{}
	doc, err := ToATIF(tr, Options{Cost: func(model string, u openresponses.Usage) (float64, bool) {
		asked[u.InputTokens] = append(asked[u.InputTokens], model)
		return 1, true
	}})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Agent.ModelName != "model-A" {
		t.Errorf("agent.model_name = %q, want the checkpoint's model-A", doc.Agent.ModelName)
	}
	var agents []atif.Step
	for _, step := range doc.Steps {
		if step.Source == atif.SourceAgent {
			agents = append(agents, step)
		}
	}
	if len(agents) != 2 {
		t.Fatalf("%d agent steps, want the kept window's and the one after the compaction", len(agents))
	}
	// The kept-window call ran under model-B, which the path says; the
	// call after the compaction ran under the checkpoint.
	if agents[0].ModelName != "model-B" || agents[0].ReasoningEffort != "high" {
		t.Errorf("kept-window step = %s/%s, want model-B/high", agents[0].ModelName, agents[0].ReasoningEffort)
	}
	if agents[1].ModelName != "model-A" || agents[1].ReasoningEffort != "medium" {
		t.Errorf("step after the compaction = %s/%s, want the checkpoint's model-A/medium", agents[1].ModelName, agents[1].ReasoningEffort)
	}
	for _, m := range asked[999] {
		if m != "model-A" {
			t.Errorf("resp_9 priced under %q, want model-A", m)
		}
	}
	for _, m := range asked[2] {
		if m != "model-B" {
			t.Errorf("resp_2, which ran before the compaction under model-B, priced under %q", m)
		}
	}
}

// TestItemlessResponseInTheKeptWindow: a response with no output items,
// a failed or empty call, opens its own group when it arrives, and one
// inside the kept window takes the window's settings like any other.
func TestItemlessResponseInTheKeptWindow(t *testing.T) {
	s := agentsession.New(agentsession.Header{})
	mustAppend(t, s, &agentsession.ConfigEntry{Model: "model-A"})
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserText("one")))
	first := s.Leaf()
	mustAppend(t, s, &agentsession.ConfigEntry{Model: "model-B", Reasoning: &openresponses.ReasoningConfig{Effort: "high"}})
	mustAppend(t, s, &agentsession.ResponseEntry{ResponseID: "resp_2", Status: openresponses.ResponseStatusFailed,
		Usage: &openresponses.Usage{InputTokens: 2, OutputTokens: 0}})
	mustAppend(t, s, &agentsession.CompactionEntry{FirstKept: first, Summary: openresponses.SystemText("summary"),
		Config: agentsession.Settings{Model: "model-C"}})
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserText("two")))
	for _, withPath := range []bool{true, false} {
		tr, err := At(s, s.Leaf())
		if err != nil {
			t.Fatal(err)
		}
		if !withPath {
			tr.Path = nil
		}
		asked := map[string]bool{}
		doc, err := ToATIF(tr, Options{Cost: func(model string, u openresponses.Usage) (float64, bool) { asked[model] = true; return 1, true }})
		if err != nil {
			t.Fatal(err)
		}
		var agent *atif.Step
		for i := range doc.Steps {
			if doc.Steps[i].Source == atif.SourceAgent {
				agent = &doc.Steps[i]
			}
		}
		if agent == nil {
			t.Fatalf("path=%v: no agent step", withPath)
		}
		if agent.ModelName != "model-B" || agent.ReasoningEffort != "high" {
			t.Errorf("path=%v: itemless step = %s/%s, want model-B/high", withPath, agent.ModelName, agent.ReasoningEffort)
		}
		if asked["model-C"] {
			t.Errorf("path=%v: the window's response was priced under the checkpoint's model", withPath)
		}
	}
}

// TestCopiedContextFollowsTheGroup: a kept-window group the first entry
// after the compaction flushes is still copied context, priced under
// the window's settings and marked as copied.
func TestCopiedContextFollowsTheGroup(t *testing.T) {
	s := agentsession.New(agentsession.Header{})
	mustAppend(t, s, &agentsession.ConfigEntry{Model: "model-A"})
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserText("one")))
	first := s.Leaf()
	mustAppend(t, s, &agentsession.ConfigEntry{Model: "model-B"})
	mustAppend(t, s, &agentsession.ItemEntry{ResponseID: "resp_2", Item: &openresponses.Message{Role: openresponses.RoleAssistant,
		Content: openresponses.Contents{&openresponses.OutputText{Text: "in the window"}}}})
	mustAppend(t, s, &agentsession.CompactionEntry{FirstKept: first, Summary: openresponses.SystemText("summary"),
		Config: agentsession.Settings{Model: "model-C"}})
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserText("two")))
	tr, err := At(s, s.Leaf())
	if err != nil {
		t.Fatal(err)
	}
	doc, err := ToATIF(tr, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range doc.Steps {
		if step.Source != atif.SourceAgent {
			continue
		}
		if step.ModelName != "model-B" || step.IsCopiedContext == nil || !*step.IsCopiedContext {
			t.Errorf("window step flushed after the compaction = %s copied=%v, want model-B and copied", step.ModelName, step.IsCopiedContext)
		}
	}
}

// TestWindowGroupClosesAtTheBoundary: a model output in the kept window
// with no response_id cannot take the first output after the
// compaction into its group; the window closes where it ends.
func TestWindowGroupClosesAtTheBoundary(t *testing.T) {
	s := agentsession.New(agentsession.Header{})
	mustAppend(t, s, &agentsession.ConfigEntry{Model: "model-A"})
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserText("one")))
	first := s.Leaf()
	mustAppend(t, s, &agentsession.ConfigEntry{Model: "model-B"})
	mustAppend(t, s, &agentsession.ItemEntry{Item: &openresponses.Message{Role: openresponses.RoleAssistant,
		Content: openresponses.Contents{&openresponses.OutputText{Text: "in the window"}}}})
	mustAppend(t, s, &agentsession.CompactionEntry{FirstKept: first, Summary: openresponses.SystemText("summary"),
		Config: agentsession.Settings{Model: "model-C"}})
	mustAppend(t, s, &agentsession.ItemEntry{ResponseID: "resp_3", Item: &openresponses.Message{Role: openresponses.RoleAssistant,
		Content: openresponses.Contents{&openresponses.OutputText{Text: "after"}}}})
	mustAppend(t, s, &agentsession.ResponseEntry{ResponseID: "resp_3", Status: openresponses.ResponseStatusCompleted})
	tr, err := At(s, s.Leaf())
	if err != nil {
		t.Fatal(err)
	}
	doc, err := ToATIF(tr, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var agents []atif.Step
	for _, step := range doc.Steps {
		if step.Source == atif.SourceAgent {
			agents = append(agents, step)
		}
	}
	if len(agents) != 2 {
		t.Fatalf("%d agent steps, want the window's and the one after", len(agents))
	}
	if agents[0].ModelName != "model-B" || agents[0].IsCopiedContext == nil || !*agents[0].IsCopiedContext {
		t.Errorf("window step = %s copied=%v, want model-B and copied", agents[0].ModelName, agents[0].IsCopiedContext)
	}
	if agents[1].ModelName != "model-C" || agents[1].IsCopiedContext != nil {
		t.Errorf("step after = %s copied=%v, want model-C and not copied", agents[1].ModelName, agents[1].IsCopiedContext)
	}
}

// TestExportCarriesTriggerAndRecordCall: a run start's structured
// trigger and a record's call reach the document, beside what the
// document already carried under the same run.
func TestExportCarriesTriggerAndRecordCall(t *testing.T) {
	s := agentsession.New(agentsession.Header{ID: "trig"})
	start := agentsession.NewRunStart("r", agentsession.SourceInput, "nightly")
	start.Trigger = &agentsession.Trigger{Kind: "schedule", Ref: "nightly", Source: "cron"}
	for _, e := range []agentsession.Entry{
		&agentsession.ConfigEntry{Model: "m"},
		start,
		agentsession.NewItemEntry(openresponses.UserText("go")),
		&agentsession.CustomEntry{NS: "acme", Data: json.RawMessage(`{"pane":2}`), CallID: "call_1"},
	} {
		if _, err := s.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	tr, err := At(s, s.Leaf())
	if err != nil {
		t.Fatal(err)
	}
	doc := encode(t, mustDoc(t, tr))
	for _, want := range []string{`"trigger": "nightly"`, `"trigger_parts": {`, `"kind": "schedule"`, `"source": "cron"`, `"call_id": "call_1"`} {
		if !bytes.Contains(doc, []byte(want)) {
			t.Errorf("document lacks %s:\n%s", want, doc)
		}
	}
}

// TestLLMCallCountFromAttempts: a response that took retries records
// attempts, and its step's llm_call_count is that count rather than one,
// so a latency-per-call analysis reads a flaky provider as flaky (#93).
// A response without it made one call.
func TestLLMCallCountFromAttempts(t *testing.T) {
	s := agentsession.New(agentsession.Header{ID: "retries"})
	answer := func(id, text string, attempts int) []agentsession.Entry {
		item := agentsession.NewItemEntry(&openresponses.Message{ID: "msg_" + id, Status: "completed", Role: openresponses.RoleAssistant, Content: openresponses.Contents{&openresponses.OutputText{Text: text, Annotations: []openresponses.Annotation{}}}})
		item.ResponseID = id
		return []agentsession.Entry{item, &agentsession.ResponseEntry{ResponseID: id, Status: "completed", Attempts: attempts}}
	}
	entries := []agentsession.Entry{&agentsession.ConfigEntry{Model: "m"}, agentsession.NewItemEntry(openresponses.UserText("one"))}
	entries = append(entries, answer("resp_1", "first", 3)...)
	entries = append(entries, agentsession.NewItemEntry(openresponses.UserText("two")))
	entries = append(entries, answer("resp_2", "second", 0)...)
	for _, e := range entries {
		if _, err := s.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := agentsession.Write(&buf, s); err != nil {
		t.Fatal(err)
	}
	back, err := agentsession.Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := At(back, back.Leaf())
	if err != nil {
		t.Fatal(err)
	}
	var got []int
	for _, step := range mustDoc(t, tr).Steps {
		if step.Source == atif.SourceAgent {
			got = append(got, *step.LLMCallCount)
		}
	}
	if !reflect.DeepEqual(got, []int{3, 1}) {
		t.Errorf("llm_call_count = %v, want [3 1]", got)
	}
	// total_steps counts a response as its attempts, so it is the sum of
	// the agent steps' llm_call_count when nothing else called the model.
	if n := *mustDoc(t, tr).FinalMetrics.TotalSteps; n != 4 {
		t.Errorf("total_steps = %d, want 4", n)
	}
}

// TestAtLegacyID: a report written before its session's file was
// migrated names entries by their old IDs. At accepts one and builds
// the document at the entry's current ID, which is what the document
// is named by.
func TestAtLegacyID(t *testing.T) {
	s := loadFixture(t, "basic")
	var legacy, current string
	for _, e := range s.Entries() {
		if b := e.Base(); b.LegacyID != "" {
			legacy, current = b.LegacyID, b.ID
		}
	}
	if legacy == "" {
		t.Fatal("the fixture keeps no legacy id; the test proves nothing")
	}
	byOld, err := At(s, legacy)
	if err != nil {
		t.Fatalf("At(%s) = %v", legacy, err)
	}
	byNew, err := At(s, current)
	if err != nil {
		t.Fatal(err)
	}
	if byOld.LeafID != current {
		t.Errorf("LeafID = %s, want the current id %s", byOld.LeafID, current)
	}
	assertSameJSON(t, encode(t, mustDoc(t, byNew)), encode(t, mustDoc(t, byOld)))
}

// TestDispatchesAndAnswer: a call run again after a crash keeps its
// first dispatch under "dispatch" and lists both hand-offs, each with
// its key, under "dispatches", so the count survives the projection; a
// call answered without running again carries its answer among its
// decisions and one dispatch (#99, #100).
func TestDispatchesAndAnswer(t *testing.T) {
	s := loadFixture(t, "replay")
	var at string
	for _, e := range s.Entries() {
		if r, ok := e.(*agentsession.RunEntry); ok && r.IsEnd() && r.RunID == "run-2" {
			at = r.ID
		}
	}
	tr, err := At(s, at)
	if err != nil {
		t.Fatal(err)
	}
	var calls map[string]struct {
		Dispatch   map[string]any   `json:"dispatch"`
		Dispatches []map[string]any `json:"dispatches"`
		Decisions  []map[string]any `json:"decisions"`
	}
	for _, step := range mustDoc(t, tr).Steps {
		if raw, ok := step.Extra[ExtraCalls]; ok {
			data, err := json.Marshal(raw)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(data, &calls); err != nil {
				t.Fatal(err)
			}
		}
	}
	deploy, notify := calls["call_deploy"], calls["call_notify"]
	if len(deploy.Dispatches) != 2 || deploy.Dispatch["entry_id"] != deploy.Dispatches[0]["entry_id"] || deploy.Dispatches[1]["idempotency_key"] != "idem-deploy-1" {
		t.Errorf("call_deploy = %+v", deploy)
	}
	if notify.Dispatch == nil || notify.Dispatches != nil || len(notify.Decisions) != 1 || notify.Decisions[0]["verdict"] != agentsession.VerdictAnswer || notify.Decisions[0]["by"] != agentsession.ByPolicy {
		t.Errorf("call_notify = %+v", notify)
	}
}

// TestJudgedByLinkExported: a judged_by link is not a subagent, so it is
// recorded under the root's links with its target, as a fork_of link is.
func TestJudgedByLinkExported(t *testing.T) {
	ts := time.Date(2026, 9, 17, 12, 0, 0, 0, time.UTC)
	s := agentsession.New(agentsession.Header{ID: "judged", CreatedAt: ts})
	mustAppend(t, s, &agentsession.ConfigEntry{Model: "gpt-5"})
	mustAppend(t, s, agentsession.NewItemEntry(openresponses.UserText("task")))
	answer, err := s.Append(&agentsession.ItemEntry{Item: openresponses.AssistantText("done"), ResponseID: "resp_1"})
	if err != nil {
		t.Fatal(err)
	}
	mustAppend(t, s, &agentsession.ResponseEntry{ResponseID: "resp_1", Status: openresponses.ResponseStatusCompleted})
	mustAppend(t, s, agentsession.NewJudgedByLink("judge", answer))
	var tr Trajectory
	for x, err := range Trajectories(s) {
		if err != nil {
			t.Fatal(err)
		}
		tr = x
	}
	doc, err := ToATIF(tr, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	links, _ := doc.Extra["links"].([]any)
	if len(links) != 1 {
		t.Fatalf("links = %v", doc.Extra["links"])
	}
	rec := links[0].(map[string]any)
	if rec["rel"] != agentsession.RelJudgedBy || rec["session"] != "judge" || rec["target"] != answer || len(doc.SubagentTrajectories) != 0 {
		t.Errorf("link = %v", rec)
	}
}

// TestOmittedItemsExported: an item entry the omit setting leaves out
// of the request is still a step of the document, since the model
// produced it, and the step says so under omitted with the reason; the
// raw items rebuild the request, with the omitted ones out, and still
// do after the document is written and read back.
func TestOmittedItemsExported(t *testing.T) {
	s := loadFixture(t, "omit")
	var tr Trajectory
	for x, err := range Trajectories(s) {
		if err != nil {
			t.Fatal(err)
		}
		tr = x
	}
	if len(tr.Context.OmittedItems) != 2 {
		t.Fatalf("the fixture's request leaves out %d items, want 2", len(tr.Context.OmittedItems))
	}
	doc, err := ToATIF(tr, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	reasons := map[string]string{}
	for _, st := range doc.Steps {
		list, _ := st.Extra[ExtraOmitted].([]map[string]any)
		for _, o := range list {
			reasons[o["entry_id"].(string)] = o["reason"].(string)
		}
	}
	for _, o := range tr.Context.OmittedItems {
		if got := reasons[o.Entry.ID]; got != o.Reason {
			t.Errorf("entry %s is omitted as %q in the document, want %q", o.Entry.ID, got, o.Reason)
		}
	}
	if len(reasons) != 2 {
		t.Errorf("the document lists %d omitted entries, want 2: %v", len(reasons), reasons)
	}
	want, _ := json.Marshal(tr.Context.Items)
	items, err := Items(doc)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(items); !bytes.Equal(got, want) {
		t.Errorf("Items rebuilt\n%s\nwant\n%s", got, want)
	}
	// Written and read back, the extras are generic JSON and the list
	// is the same.
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var back atif.Trajectory
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	items, err = Items(&back)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(items); !bytes.Equal(got, want) {
		t.Errorf("Items after a round trip rebuilt\n%s\nwant\n%s", got, want)
	}
}
