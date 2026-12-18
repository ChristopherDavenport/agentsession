package agentsession

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ChristopherDavenport/openresponses"
)

// fixtures026 are the 0.26 conformance fixtures, each built natively by
// its function, as for fixtures022.
var fixtures026 = map[string]func(t *testing.T) *Session{
	"late-result": lateResultFixture,
	"late-owed":   lateOwedFixture,
}

// writeFixtures026 writes the 0.26 fixtures.
func writeFixtures026(t *testing.T) {
	t.Helper()
	for name, build := range fixtures026 {
		var buf bytes.Buffer
		if err := Write(&buf, build(t)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join("testdata", "sessions", name+".jsonl"), buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// lateFixtureRun builds the fixtures' common start: a call answered by
// its interim output, a turn that goes on, and the late output as a
// branch off the interim output.
func lateFixtureRun(t *testing.T, id string) (s *Session, must func(Entry) string, say func(string, string), late string) {
	t.Helper()
	s, must, say = fixtureSession(t, Header{ID: id, CWD: "/work"}, "2026-12-17T09:00:00Z")
	must(&ConfigEntry{Model: "gpt-5", Instructions: ptr("Work in the project.")})
	must(NewItemEntry(openresponses.UserText("Start the build and carry on.")))
	call := &openresponses.FunctionCall{ID: "fc_1", Status: "completed", CallID: "call_build", Name: "build", Arguments: "{}"}
	call.Extra = nil
	callEntry := NewItemEntry(call)
	callEntry.ResponseID = "resp_1"
	must(callEntry)
	out := NewItemEntry(openresponses.NewFunctionCallOutput("call_build", "Started as task t1; its result follows."))
	out.Interim = &Interim{Task: "t1"}
	interim := must(out)
	say("resp_1", "The build runs; meanwhile nothing else is open.")
	l := NewItemEntry(openresponses.NewFunctionCallOutput("call_build", "build ok, 0 errors"))
	l.Late = &Late{Status: LateCompleted, Task: "t1"}
	l.Parent = interim
	late = must(l)
	return s, must, say, late
}

// lateResultFixture builds the session late-result.jsonl holds (RFC
// 0001, item, since 0.26): the call's interim output on the path, the
// late output beside it as a branch, and the input that carries the
// result to the model, a user message under the callee trigger that
// names the late output in parents, then the turn that answers it.
func lateResultFixture(t *testing.T) *Session {
	t.Helper()
	s, must, say, late := lateFixtureRun(t, "01995b2a-0000-7000-8000-0000000000f1")
	in := NewItemEntry(openresponses.UserText("[The late result of your call call_build (build), task t1: build ok, 0 errors.]"))
	in.Source = NewCalleeTrigger("call_build", "t1")
	in.Parents = []EntryRef{{Entry: late}}
	must(in)
	say("resp_2", "The build passed.")
	return s
}

// lateOwedFixture builds the session late-owed.jsonl holds: the same
// run cut off after the late output, which is the file's last line, so
// the session resumes at the turn before it and the input is owed.
func lateOwedFixture(t *testing.T) *Session {
	t.Helper()
	s, _, _, _ := lateFixtureRun(t, "01995b2a-0000-7000-8000-0000000000f2")
	return s
}

// TestLateFixtures reads the 0.26 fixtures: the delivered result
// verifies and owes nothing, the cut-off one resumes before its branch
// and owes the input.
func TestLateFixtures(t *testing.T) {
	for _, name := range []string{"late-result", "late-owed"} {
		checkBuilt(t, name)
		s := loadFixture(t, name)
		if err := s.VerifyRecords(s.Leaf()); err != nil {
			t.Errorf("%s: VerifyRecords: %v", name, err)
		}
		if err := s.Verify(s.Leaf()); err != nil {
			t.Errorf("%s: Verify: %v", name, err)
		}
		owed, err := s.LateOwed(s.Leaf())
		if err != nil {
			t.Fatal(err)
		}
		if want := name == "late-owed"; (len(owed) == 1) != want || len(owed) > 1 {
			t.Errorf("%s: %d late outputs owed", name, len(owed))
		}
		if last := s.Entries()[len(s.Entries())-1].Base().ID; name == "late-owed" && s.Leaf() == last {
			t.Errorf("%s: resumes at the branch", name)
		}
	}
}

// lateRun is a session holding a call answered by an interim output, a
// turn that goes on, and, written as a branch off the interim output,
// the call's late output.
type lateRun struct {
	s                                   *Session
	user, call, interim, answer, lateID string
	merged                              string // the input naming the late output, "" before it is appended
	mustAppend                          func(Entry) string
}

// newLateRun builds the session up to the interim output and the
// assistant's next turn, with no late output yet.
func newLateRun(t *testing.T) *lateRun {
	t.Helper()
	s, must, say := fixtureSession(t, Header{ID: "01995b2a-0000-7000-8000-0000000000e1"}, "2026-12-17T09:00:00Z")
	r := &lateRun{s: s, mustAppend: must}
	r.user = must(NewItemEntry(openresponses.UserText("Start the build and go on.")))
	r.call = must(NewItemEntry(&openresponses.FunctionCall{ID: "fc_1", CallID: "c1", Name: "build", Arguments: "{}"}))
	out := NewItemEntry(openresponses.NewFunctionCallOutput("c1", "Started as task t1."))
	out.Interim = &Interim{Task: "t1"}
	r.interim = must(out)
	say("resp_1", "Going on while it builds.")
	r.answer = s.Leaf()
	return r
}

// lateOutput is the call's late output, to hang under parent.
func lateOutput(parent string) *ItemEntry {
	e := NewItemEntry(openresponses.NewFunctionCallOutput("c1", "built, 0 errors"))
	e.Late = &Late{Status: LateCompleted, Task: "t1"}
	e.Parent = parent
	return e
}

// lateInput is the input that carries the late output to the model.
func lateInput(late string) *ItemEntry {
	e := NewItemEntry(openresponses.UserText("[The result of your call c1, task t1: built, 0 errors.]"))
	e.Source = NewCalleeTrigger("c1", "t1")
	if late != "" {
		e.Parents = []EntryRef{{Entry: late}}
	}
	return e
}

// appendLate appends the late output as a branch off the interim output.
func (r *lateRun) appendLate(t *testing.T) {
	t.Helper()
	res, err := r.s.Commit(lateOutput(r.interim))
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != Branched {
		t.Fatalf("outcome = %v, want Branched", res.Outcome)
	}
	r.lateID = res.ID
}

// reread writes the session and reads it back.
func reread(t *testing.T, s *Session) *Session {
	t.Helper()
	var buf bytes.Buffer
	if err := Write(&buf, s); err != nil {
		t.Fatal(err)
	}
	back, err := Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	return back
}

// TestInterimAndLateMembers: both members round-trip with a stable id,
// read back typed, and one in a form the format does not define, or on
// an item that is no output, is kept as written and not typed.
func TestInterimAndLateMembers(t *testing.T) {
	e := lateOutput("")
	e.Interim = &Interim{}
	e.ID, e.Parent = "x", ""
	e.Timestamp = fixedTime
	data, err := MarshalEntry(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"interim":{}`, `"late":{"status":"completed","task":"t1"}`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("%s lacks %s", data, want)
		}
	}
	back, err := UnmarshalEntry(data)
	if err != nil {
		t.Fatal(err)
	}
	it := back.(*ItemEntry)
	if it.Interim == nil || it.Late == nil || it.Late.Status != LateCompleted || it.Late.Task != "t1" || it.Unknown != nil {
		t.Errorf("read back %+v, unknown %v", it, it.Unknown)
	}
	again, err := MarshalEntry(back)
	if err != nil || !bytes.Equal(again, data) {
		t.Errorf("rewrite = %s, %v; want %s", again, err, data)
	}
	hash, _, err := EntryHashes(data)
	if err != nil {
		t.Fatal(err)
	}
	// A member of one form with a task the entry does not hash apart is
	// a different line: the members are hashed.
	plain := lateOutput("")
	plain.Late = nil
	plain.Timestamp, plain.ID = fixedTime, "x"
	other, err := MarshalEntry(plain)
	if err != nil {
		t.Fatal(err)
	}
	if a, _, _ := EntryHashes(other); a == hash {
		t.Error("an entry with no late hashes as one with it")
	}

	out := `"item":{"type":"function_call_output","call_id":"c1","output":"x"}`
	msg := `"item":{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}`
	for name, tt := range map[string]struct {
		body    string
		member  string
		unknown bool
	}{
		"late status unknown":    {out + `,"late":{"status":"weird"}`, "late", true},
		"late no status":         {out + `,"late":{"task":"t1"}`, "late", true},
		"late not an object":     {out + `,"late":"completed"`, "late", true},
		"interim task a number":  {out + `,"interim":{"task":3}`, "interim", true},
		"interim not an object":  {out + `,"interim":true`, "interim", true},
		"late on a message":      {msg + `,"late":{"status":"failed"}`, "late", true},
		"interim on a message":   {msg + `,"interim":{}`, "interim", true},
		"late failed, extra key": {out + `,"late":{"status":"failed","x":1}`, "late", false},
	} {
		line := `{"type":"item","id":"x","parent":null,"ts":"2026-12-17T10:00:00Z",` + tt.body + `}`
		got, err := UnmarshalEntry([]byte(line))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		it := got.(*ItemEntry)
		_, kept := it.Unknown[tt.member]
		if kept != tt.unknown {
			t.Errorf("%s: kept as unknown = %v, want %v", name, kept, tt.unknown)
		}
		if tt.unknown && (it.Interim != nil || it.Late != nil) {
			t.Errorf("%s: typed %+v %+v", name, it.Interim, it.Late)
		}
		back, err := MarshalEntry(got)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !sameJSON(t, members(t, back)[tt.member], members(t, []byte(line))[tt.member]) {
			t.Errorf("%s: rewrite changed %s: %s", name, tt.member, back)
		}
	}
}

// TestRead025By026: a file naming 0.25 reads as it stands and is raised
// when appended to.
func TestRead025By026(t *testing.T) {
	in := `{"type":"session","format":"agentsession/0.25","id":"x","created_at":"2026-09-17T16:00:00Z","payload":"openresponses/2026-04-24"}` + "\n"
	s, err := Read(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if s.DeclaredFormat() != "agentsession/0.25" || s.Header().Format != Format || Format != "agentsession/0.26" {
		t.Errorf("declared %s, header %s, writes %s", s.DeclaredFormat(), s.Header().Format, Format)
	}
	if _, err := s.Append(lateOutput("")); err != nil {
		t.Fatal(err)
	}
}

// TestLateAsBranch: only a late output whose call has an output before
// it on its own path is a branch.
func TestLateAsBranch(t *testing.T) {
	r := newLateRun(t)
	r.appendLate(t)
	if !r.s.LateAsBranch(r.lateID) {
		t.Error("the late output off the interim output is not a branch")
	}
	for name, id := range map[string]string{"interim": r.interim, "call": r.call, "unknown id": "nope"} {
		if r.s.LateAsBranch(id) {
			t.Errorf("%s reports as a branch", name)
		}
	}
	// A late output for a call with no output is the call's answer.
	s, must, _ := fixtureSession(t, Header{ID: "01995b2a-0000-7000-8000-0000000000e2"}, "2026-12-17T09:00:00Z")
	must(NewItemEntry(openresponses.UserText("go")))
	must(NewItemEntry(&openresponses.FunctionCall{ID: "fc_1", CallID: "c1", Name: "build", Arguments: "{}"}))
	id := must(lateOutput(""))
	if s.LateAsBranch(id) {
		t.Error("a late output answering its call reports as a branch")
	}
}

// TestLateAnswersAnOpenCall: a late output appended under the leaf for a
// call with no output answers the call and is a normal leaf.
func TestLateAnswersAnOpenCall(t *testing.T) {
	s, must, _ := fixtureSession(t, Header{ID: "01995b2a-0000-7000-8000-0000000000e3"}, "2026-12-17T09:00:00Z")
	must(NewItemEntry(openresponses.UserText("go")))
	must(NewItemEntry(&openresponses.FunctionCall{ID: "fc_1", CallID: "c1", Name: "build", Arguments: "{}"}))
	if p, err := s.PendingCalls(s.Leaf()); err != nil || len(p) != 1 {
		t.Fatalf("pending before = %d, %v", len(p), err)
	}
	res, err := s.Commit(lateOutput(""))
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != Continued || s.Leaf() != res.ID {
		t.Errorf("outcome %v, leaf %s, want Continued and %s", res.Outcome, s.Leaf(), res.ID)
	}
	if p, _ := s.PendingCalls(s.Leaf()); len(p) != 0 {
		t.Errorf("the call is still pending after its late output")
	}
	back := reread(t, s)
	if back.Leaf() != res.ID {
		t.Errorf("resumes at %s, want the late output %s", back.Leaf(), res.ID)
	}
	if owed, err := back.LateOwed(back.Leaf()); err != nil || len(owed) != 0 {
		t.Errorf("owed = %d, %v; an answering late output is no branch", len(owed), err)
	}
	if err := back.VerifyRecords(back.Leaf()); err != nil {
		t.Errorf("VerifyRecords: %v", err)
	}
}

// TestLateBranchLeaf: a late output written as a branch never moves the
// leaf, in the session that wrote it and in the one read from its file,
// whether it is the last line, with a leaf label in force or not.
func TestLateBranchLeaf(t *testing.T) {
	r := newLateRun(t)
	r.appendLate(t)
	if r.s.Leaf() != r.answer {
		t.Errorf("leaf after the branch = %s, want %s", r.s.Leaf(), r.answer)
	}
	if es := r.s.Entries(); es[len(es)-1].Base().ID != r.lateID {
		t.Fatal("the late output is not the last line")
	}
	back := reread(t, r.s)
	if back.Leaf() != r.answer {
		t.Errorf("a file ending with the branch resumes at %s, want %s", back.Leaf(), r.answer)
	}
	// The next append continues the path, not the branch.
	id, err := back.Append(lateInput(r.lateID))
	if err != nil {
		t.Fatal(err)
	}
	if back.Leaf() != id {
		t.Errorf("leaf = %s, want %s", back.Leaf(), id)
	}

	// A leaf label in force: the mark names the entry before the
	// interim output's successors; entries under it after the mark are
	// candidates, the branch is passed over.
	m := newLateRun(t)
	label := NewLabelEntry(m.answer, LeafLabel)
	label.Parent = m.answer
	m.mustAppend(label)
	m.appendLate(t)
	if m.s.Leaf() != m.answer {
		t.Errorf("live leaf with a label = %s, want %s", m.s.Leaf(), m.answer)
	}
	if got := reread(t, m.s).Leaf(); got != m.answer {
		t.Errorf("label in force and the branch last: resumes at %s, want %s", got, m.answer)
	}
	// A label cannot rest the leaf on a branch late output.
	if m.s.mayRestOn(m.lateID) {
		t.Error("the leaf may rest on a late output written as a branch")
	}
	// Extend, as a follower of a store applies it, takes the same rule.
	var buf bytes.Buffer
	if err := Write(&buf, r.s); err != nil {
		t.Fatal(err)
	}
	es := r.s.Entries()
	head := New(r.s.Header())
	for _, e := range es {
		if _, err := head.Extend(e); err != nil {
			t.Fatal(err)
		}
	}
	if head.Leaf() != r.answer {
		t.Errorf("Extend leaf = %s, want %s", head.Leaf(), r.answer)
	}
	if need := r.s.LeafMarkNeeded(); need != nil {
		t.Errorf("a branch late output needs a leaf mark: %+v", need)
	}
}

// TestLateRefusals: nothing is appended under a late output written as
// a branch, interim and late are refused on an item that is no output,
// and a late status is one of three.
func TestLateRefusals(t *testing.T) {
	r := newLateRun(t)
	r.appendLate(t)
	child := NewItemEntry(openresponses.UserText("under the branch"))
	child.Parent = r.lateID
	if _, err := r.s.Append(child); !errors.Is(err, ErrLateHasChild) {
		t.Errorf("a child of the branch: %v, want ErrLateHasChild", err)
	}
	// An answering late output may have a child.
	s, must, _ := fixtureSession(t, Header{ID: "01995b2a-0000-7000-8000-0000000000e4"}, "2026-12-17T09:00:00Z")
	must(NewItemEntry(&openresponses.FunctionCall{ID: "fc_1", CallID: "c1", Name: "build", Arguments: "{}"}))
	must(lateOutput(""))
	must(NewItemEntry(openresponses.UserText("go on")))
	if err := s.VerifyRecords(s.Leaf()); err != nil {
		t.Errorf("a child of an answering late output: %v", err)
	}

	for name, e := range map[string]*ItemEntry{
		"late on a message":    {Item: openresponses.UserText("x"), Late: &Late{Status: LateFailed}},
		"interim on a message": {Item: openresponses.UserText("x"), Interim: &Interim{}},
		"late, odd status":     {Item: openresponses.NewFunctionCallOutput("c9", "x"), Late: &Late{Status: "done"}},
		"late, no status":      {Item: openresponses.NewFunctionCallOutput("c9", "x"), Late: &Late{}},
	} {
		if _, err := r.s.Append(e); !errors.Is(err, ErrBadLate) {
			t.Errorf("%s: Append = %v, want ErrBadLate", name, err)
		}
		if _, err := MarshalEntry(e); !errors.Is(err, ErrBadLate) {
			t.Errorf("%s: MarshalEntry = %v, want ErrBadLate", name, err)
		}
	}
	for _, st := range []string{LateCompleted, LateFailed, LateCancelled} {
		e := lateOutput(r.interim)
		e.Late.Status = st
		if _, err := r.s.Append(e); err != nil {
			t.Errorf("status %s: %v", st, err)
		}
	}
}

// TestLateChecker: VerifyRecords reports a late output naming no call
// before it, a branch with a child, and an input naming a late output
// of another call than its callee trigger's.
func TestLateChecker(t *testing.T) {
	line := func(body, parent string) string {
		l := `{` + body + `,"parent":` + parent + `,"ts":"2026-12-17T10:00:00Z"}`
		id, _, err := EntryHashes([]byte(l))
		if err != nil {
			t.Fatal(err)
		}
		return `{"id":"` + id + `",` + l[1:]
	}
	idOf := func(l string) string {
		var m struct{ ID string }
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatal(err)
		}
		return `"` + m.ID + `"`
	}
	head := `{"type":"session","format":"agentsession/0.26","id":"s","created_at":"2026-12-17T09:00:00Z","payload":"openresponses/2026-04-24"}`
	call := line(`"type":"item","item":{"type":"function_call","id":"fc","call_id":"c1","name":"b","arguments":"{}"}`, "null")
	out := line(`"type":"item","item":{"type":"function_call_output","call_id":"c1","output":"started"},"interim":{"task":"t1"}`, idOf(call))
	lateBody := func(c string) string {
		return `"type":"item","item":{"type":"function_call_output","call_id":"` + c + `","output":"done"},"late":{"status":"completed","task":"t1"}`
	}
	input := func(late, ref string) string {
		return `"type":"item","item":{"type":"message","role":"user","content":[{"type":"input_text","text":"[done]"}]},"source":{"kind":"callee","ref":"` + ref + `"},"parents":[{"entry":` + late + `}]`
	}
	good := line(lateBody("c1"), idOf(out))
	call2 := line(`"type":"item","item":{"type":"function_call","id":"fc2","call_id":"c2","name":"b","arguments":"{}"}`, idOf(out))
	out2 := line(`"type":"item","item":{"type":"function_call_output","call_id":"c2","output":"started"},"interim":{}`, idOf(call2))
	late2 := line(lateBody("c2"), idOf(out2))
	for name, tt := range map[string]struct {
		lines []string
		want  error
	}{
		"branch, merged":                     {[]string{call, out, good, line(input(idOf(good), "c1"), idOf(out))}, nil},
		"late names no call":                 {[]string{call, out, line(lateBody("c9"), idOf(out))}, ErrBadLateCall},
		"late before its call":               {[]string{line(lateBody("c1"), "null"), call}, ErrBadLateCall},
		"branch with a child":                {[]string{call, out, good, line(`"type":"item","item":{"type":"message","role":"user","content":[{"type":"input_text","text":"x"}]}`, idOf(good))}, ErrLateHasChild},
		"parents name another call's late":   {[]string{call, out, call2, out2, late2, line(input(idOf(late2), "c1"), idOf(out2))}, ErrBadLateParents},
		"parents name it, no callee trigger": {[]string{call, out, good, line(`"type":"item","item":{"type":"message","role":"user","content":[{"type":"input_text","text":"x"}]},"parents":[{"entry":`+idOf(good)+`}]`, idOf(out))}, ErrBadLateParents},
	} {
		in := head + "\n" + strings.Join(tt.lines, "\n") + "\n"
		s, err := Read(strings.NewReader(in))
		if err != nil {
			t.Fatalf("%s: Read: %v", name, err)
		}
		if err := s.VerifyRecords(s.Leaf()); !errors.Is(err, tt.want) {
			t.Errorf("%s: VerifyRecords = %v, want %v", name, err, tt.want)
		}
	}
}

// TestLateOwed: a late output written as a branch is owed its input
// until an item on the path names it in parents; LateOf finds it from
// the input.
func TestLateOwed(t *testing.T) {
	r := newLateRun(t)
	if owed, _ := r.s.LateOwed(r.s.Leaf()); len(owed) != 0 {
		t.Errorf("owed before any late output: %d", len(owed))
	}
	r.appendLate(t)
	for _, s := range []*Session{r.s, reread(t, r.s)} {
		owed, err := s.LateOwed(s.Leaf())
		if err != nil || len(owed) != 1 || owed[0].ID != r.lateID {
			t.Fatalf("owed = %v, %v; want the late output %s", owed, err, r.lateID)
		}
		if owed[0].Late == nil || owed[0].Late.Status != LateCompleted {
			t.Errorf("owed entry %+v", owed[0])
		}
	}
	if _, err := r.s.LateOwed("nope"); !errors.Is(err, ErrNoEntry) {
		t.Errorf("unknown leaf: %v", err)
	}
	in := lateInput(r.lateID)
	id := r.mustAppend(in)
	if owed, _ := r.s.LateOwed(r.s.Leaf()); len(owed) != 0 {
		t.Errorf("owed after the input: %d", len(owed))
	}
	// The input is seen from a leaf that is not under it: still owed.
	if owed, _ := r.s.LateOwed(r.answer); len(owed) != 1 {
		t.Errorf("owed on the path before the input: %d, want 1", len(owed))
	}
	merged, _ := r.s.Entry(id)
	if got := r.s.LateOf(merged.(*ItemEntry)); got == nil || got.ID != r.lateID {
		t.Errorf("LateOf = %v, want %s", got, r.lateID)
	}
	plain := NewItemEntry(openresponses.UserText("hi"))
	if r.s.LateOf(plain) != nil || r.s.LateOf(nil) != nil {
		t.Error("LateOf of an input naming none")
	}
	if err := r.s.VerifyRecords(r.s.Leaf()); err != nil {
		t.Errorf("VerifyRecords: %v", err)
	}
	if err := reread(t, r.s).VerifyRecords(r.s.Leaf()); err != nil {
		t.Errorf("VerifyRecords after a reread: %v", err)
	}
}

// TestLateBranchReachesNoRequest: parents are never walked and a branch
// late output is on no path a request is built from, so the request is
// the one the session builds without the branch and without parents.
func TestLateBranchReachesNoRequest(t *testing.T) {
	with := newLateRun(t)
	with.appendLate(t)
	with.mustAppend(lateInput(with.lateID))
	without := newLateRun(t)
	without.mustAppend(lateInput(""))

	request := func(s *Session) []byte {
		ctx, err := s.Context()
		if err != nil {
			t.Fatal(err)
		}
		req, err := ctx.Request()
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	a, b := request(with.s), request(without.s)
	if !bytes.Equal(a, b) {
		t.Errorf("requests differ\nwith    %s\nwithout %s", a, b)
	}
	ctxWith, _ := with.s.Context()
	for _, e := range ctxWith.Entries {
		if e.Base().ID == with.lateID {
			t.Error("the branch late output is in the context")
		}
	}
	if !reflect.DeepEqual(len(with.s.Path(with.s.Leaf())), len(without.s.Path(without.s.Leaf()))) {
		t.Error("the paths differ in length")
	}
	// The sent form is the context's last item.
	items := ctxWith.Items
	if m, ok := items[len(items)-1].(*openresponses.Message); !ok || m.Role != openresponses.RoleUser {
		t.Errorf("last item = %T, want the user message", items[len(items)-1])
	}
}
