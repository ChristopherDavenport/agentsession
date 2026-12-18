package agentsession

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ChristopherDavenport/openresponses"
)

// fixtures026 are the 0.26 conformance fixtures, each built natively by
// its function, as for fixtures022.
var fixtures026 = map[string]func(t *testing.T) *Session{
	"late-result":      lateResultFixture,
	"late-represented": lateRepresentedFixture,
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

// lateRun is a session holding a call answered by an interim output, a
// turn that goes on, and the call's late output as an input under the
// callee trigger, as RFC 0001 (item, since 0.26) has it.
type lateRun struct {
	s       *Session
	must    func(Entry) string
	say     func(responseID, text string)
	cfg     string
	user    string
	call    string
	interim string
	late    string // "" until appendLate
}

// callTurn appends a model call that made fc, with its response entry:
// the request hash is the context before the call.
func callTurn(t *testing.T, s *Session, must func(Entry) string, respID string, fc *openresponses.FunctionCall) string {
	t.Helper()
	sent := fixtureHash(t, s)
	e := NewItemEntry(fc)
	e.ResponseID = respID
	id := must(e)
	must(&ResponseEntry{ResponseID: respID, Model: "gpt-5", Status: openresponses.ResponseStatusCompleted, RequestHash: sent})
	return id
}

// newLateRun builds the session up to the interim output and a turn that
// goes on, with no late output yet.
func newLateRun(t *testing.T, id string) *lateRun {
	t.Helper()
	s, must, say := fixtureSession(t, Header{ID: id, CWD: "/work"}, "2026-12-17T09:00:00Z")
	r := &lateRun{s: s, must: must, say: say}
	r.cfg = must(&ConfigEntry{Model: "gpt-5", Instructions: ptr("Work in the project.")})
	r.user = must(NewItemEntry(openresponses.UserText("Start the build and carry on.")))
	r.call = callTurn(t, s, must, "resp_1", &openresponses.FunctionCall{ID: "fc_1", Status: "completed", CallID: "call_build", Name: "build", Arguments: "{}"})
	r.interim = must(interimOutput("Started as task t1; its result follows."))
	say("resp_2", "The build runs; nothing else is open.")
	return r
}

// lateOutput is the call's late output, an input under the callee
// trigger.
func lateOutput() *ItemEntry { return lateOutput2("call_build") }

// interimOutput is the output a call returned in its turn while its
// work went on.
func interimOutput(text string) *ItemEntry {
	out := openresponses.NewFunctionCallOutput("call_build", text)
	MarkInterim(out, "t1")
	return NewItemEntry(out)
}

// appendLate appends the late output under the leaf.
func (r *lateRun) appendLate() { r.late = r.must(lateOutput()) }

// asMessage is the late output as the harness sends it to a provider
// that takes one output for a call, in the call's turn.
func asMessage(text string) openresponses.Items {
	return openresponses.Items{openresponses.UserText(text)}
}

const lateFrame1 = "[The late result of your call call_build, task t1: build ok, 0 errors.]"

// lateResultFixture builds the session late-result.jsonl holds (RFC
// 0001, item and presentation, since 0.26): a call answered in its turn
// by an interim output, a turn that goes on, the call's late output on
// the path under the callee trigger, the presentation that says it was
// sent as a user message, and the response that was sent it. The
// request_hash is that of the request the path builds, which holds the
// true late output: no hash covers a presentation.
func lateResultFixture(t *testing.T) *Session {
	t.Helper()
	r := newLateRun(t, "01995b2a-0000-7000-8000-0000000000f1")
	r.appendLate()
	r.must(NewPresentation("dax", []string{r.late}, asMessage(lateFrame1)))
	r.say("resp_3", "The build passed.")
	return r.s
}

// lateRepresentedFixture builds late-represented.jsonl: the same, then
// the session moves to a provider that takes the late result otherwise,
// a second presentation of the same entry replaces the first from there
// on, and another response is sent it. The first response still verifies
// against the first presentation.
func lateRepresentedFixture(t *testing.T) *Session {
	t.Helper()
	r := newLateRun(t, "01995b2a-0000-7000-8000-0000000000f2")
	r.appendLate()
	r.must(NewPresentation("dax", []string{r.late}, asMessage(lateFrame1)))
	r.say("resp_3", "The build passed.")
	r.must(NewPresentation("claudecli", []string{r.late}, asMessage("<task_notification task=\"t1\" status=\"completed\">build ok, 0 errors</task_notification>")))
	r.must(NewItemEntry(openresponses.UserText("Now run the tests.")))
	r.say("resp_4", "Running them.")
	return r.s
}

// TestLateFixtures reads the 0.26 fixtures: each verifies, every
// response's request_hash holds for the request the path builds, which
// holds the true late output whatever presentations are in force, and
// the late output is on the path, an input.
func TestLateFixtures(t *testing.T) {
	for _, name := range []string{"late-result", "late-represented"} {
		checkBuilt(t, name)
		s := loadFixture(t, name)
		if err := s.VerifyRecords(s.Leaf()); err != nil {
			t.Errorf("%s: VerifyRecords: %v", name, err)
		}
		n := 0
		for _, e := range s.Entries() {
			if _, ok := e.(*ResponseEntry); ok {
				n++
				if err := s.Verify(e.Base().ID); err != nil {
					t.Errorf("%s: Verify %s: %v", name, e.Base().ID, err)
				}
			}
		}
		if n < 3 {
			t.Errorf("%s: %d responses", name, n)
		}
		in := PresentationsInForce(s.Path(s.Leaf()))
		if len(in) != 1 {
			t.Errorf("%s: %d presentations in force, want 1", name, len(in))
		}
	}
}

// TestInterimAndLateMembers: both members are members of the item: they
// round-trip with the entry under a stable id, the accessors read them,
// the item's hash covers them, and one in a form the format does not
// define, or on an item that is no output, reads as written, has no
// accessor value, is refused on append and is reported by the checker.
func TestInterimAndLateMembers(t *testing.T) {
	out := openresponses.NewFunctionCallOutput("call_build", "done")
	MarkInterim(out, "")
	MarkLate(out, LateCompleted, "t1")
	e := NewItemEntry(out)
	e.ID, e.Parent = "x", ""
	e.Timestamp = fixedTime
	data, err := MarshalEntry(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"openresponses-experimental.interim":{}`, `"openresponses-experimental.late":{"status":"completed","task":"t1"}`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("%s lacks %s", data, want)
		}
	}
	back, err := UnmarshalEntry(data)
	if err != nil {
		t.Fatal(err)
	}
	it := back.(*ItemEntry)
	if i, ok := InterimOf(it.Item); !ok || i.Task != "" {
		t.Errorf("InterimOf = %+v, %v", i, ok)
	}
	if l, ok := LateOf(it.Item); !ok || l.Status != LateCompleted || l.Task != "t1" || it.Unknown != nil {
		t.Errorf("LateOf = %+v, %v, unknown %v", l, ok, it.Unknown)
	}
	again, err := MarshalEntry(back)
	if err != nil || !bytes.Equal(again, data) {
		t.Errorf("rewrite = %s, %v; want %s", again, err, data)
	}
	hash, _, err := EntryHashes(data)
	if err != nil {
		t.Fatal(err)
	}
	plain := NewItemEntry(openresponses.NewFunctionCallOutput("call_build", "done"))
	plain.Timestamp, plain.ID = fixedTime, "x"
	other, err := MarshalEntry(plain)
	if err != nil {
		t.Fatal(err)
	}
	if a, _, _ := EntryHashes(other); a == hash {
		t.Error("an item with no members hashes as one with them")
	}
	if _, ok := LateOf(plain.Item); ok {
		t.Error("LateOf an item with none")
	}
	// The members are in the request: they are the item's.
	if ctx, err := New(Header{}).Context(); err != nil || len(ctx.Items) != 0 {
		t.Fatal("empty context", err)
	}

	outJSON := `"item":{"type":"function_call_output","call_id":"call_build","output":"x"`
	msgJSON := `"item":{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]`
	for name, tt := range map[string]struct {
		body   string
		member string
		valid  bool
	}{
		"late status unknown":    {outJSON + `,"` + MemberLate + `":{"status":"weird"}}`, MemberLate, false},
		"late no status":         {outJSON + `,"` + MemberLate + `":{"task":"t1"}}`, MemberLate, false},
		"late not an object":     {outJSON + `,"` + MemberLate + `":"completed"}`, MemberLate, false},
		"interim task a number":  {outJSON + `,"` + MemberInterim + `":{"task":3}}`, MemberInterim, false},
		"interim not an object":  {outJSON + `,"` + MemberInterim + `":true}`, MemberInterim, false},
		"late on a message":      {msgJSON + `,"` + MemberLate + `":{"status":"failed"}}`, MemberLate, false},
		"interim on a message":   {msgJSON + `,"` + MemberInterim + `":{}}`, MemberInterim, false},
		"late failed, extra key": {outJSON + `,"` + MemberLate + `":{"status":"failed","x":1}}`, MemberLate, true},
	} {
		line := `{"type":"item","id":"x","parent":null,"ts":"2026-12-17T10:00:00Z",` + tt.body + `}`
		got, err := UnmarshalEntry([]byte(line))
		if err != nil {
			t.Fatalf("%s: read failed: %v", name, err)
		}
		it := got.(*ItemEntry)
		_, isLate := LateOf(it.Item)
		_, isInterim := InterimOf(it.Item)
		if (isLate || isInterim) != tt.valid {
			t.Errorf("%s: accessors say late %v interim %v, want valid %v", name, isLate, isInterim, tt.valid)
		}
		back, err := MarshalEntry(got)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !sameJSON(t, members(t, back)["item"], members(t, []byte(line))["item"]) {
			t.Errorf("%s: rewrite changed the item: %s", name, back)
		}
		it.ID, it.Parent = "", ""
		_, err = New(Header{}).Append(got)
		if (err == nil) != tt.valid {
			t.Errorf("%s: Append = %v, valid %v", name, err, tt.valid)
		}
		if !tt.valid && !errors.Is(err, ErrBadLate) {
			t.Errorf("%s: Append = %v, want ErrBadLate", name, err)
		}
		// A read file holding it is reported by the checker.
		in, _ := hashedLines(t, Format, `"type":"item","item":{"type":"function_call","id":"fc","call_id":"call_build","name":"b","arguments":"{}"}`, strings.TrimPrefix(`"type":"item",`+tt.body, ""))
		sess, err := Read(strings.NewReader(in))
		if err != nil {
			t.Fatalf("%s: Read: %v", name, err)
		}
		verr := sess.VerifyRecords(sess.Leaf())
		if !tt.valid && !errors.Is(verr, ErrBadLate) {
			t.Errorf("%s: VerifyRecords = %v, want ErrBadLate", name, verr)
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
	if s.DeclaredFormat() != "agentsession/0.25" || s.Header().Format != Format || Format != "agentsession/0.27" {
		t.Errorf("declared %s, header %s, writes %s", s.DeclaredFormat(), s.Header().Format, Format)
	}
	if _, err := s.Append(lateOutput()); err != nil {
		t.Fatal(err)
	}
}

// TestLateAnswersAnOpenCall: a late output appended under the leaf for a
// call with no output answers the call and is a normal leaf.
func TestLateAnswersAnOpenCall(t *testing.T) {
	s, must, _ := fixtureSession(t, Header{ID: "01995b2a-0000-7000-8000-0000000000e3"}, "2026-12-17T09:00:00Z")
	must(NewItemEntry(openresponses.UserText("go")))
	must(NewItemEntry(&openresponses.FunctionCall{ID: "fc_1", CallID: "call_build", Name: "build", Arguments: "{}"}))
	if p, err := s.PendingCalls(s.Leaf()); err != nil || len(p) != 1 {
		t.Fatalf("pending before = %d, %v", len(p), err)
	}
	res, err := s.Commit(lateOutput())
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
	if err := back.VerifyRecords(back.Leaf()); err != nil {
		t.Errorf("VerifyRecords: %v", err)
	}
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

// texts returns the text of each message in items and the type of any
// other item, in order.
func texts(items openresponses.Items) []string {
	var out []string
	for _, it := range items {
		switch v := it.(type) {
		case *openresponses.Message:
			var b strings.Builder
			for _, c := range v.Content {
				switch p := c.(type) {
				case *openresponses.InputText:
					b.WriteString(p.Text)
				case *openresponses.OutputText:
					b.WriteString(p.Text)
				}
			}
			out = append(out, b.String())
		case *openresponses.FunctionCallOutput:
			out = append(out, "output:"+v.Output.Text)
		case *openresponses.FunctionCall:
			out = append(out, "call:"+v.CallID)
		default:
			out = append(out, "?")
		}
	}
	return out
}

// requestTexts is what was sent at the entry: the request with the
// presentations in force applied.
func requestTexts(t *testing.T, s *Session, id string) []string {
	t.Helper()
	ctx, err := s.PresentedAt(id)
	if err != nil {
		t.Fatal(err)
	}
	return texts(ctx.Items)
}

// TestPresentationEntry: the entry round-trips with a stable hash, an
// absent items member withdraws and an empty one sends nothing, the two
// hash apart, and a malformed entry fails as a branch_summary's does.
func TestPresentationEntry(t *testing.T) {
	line := func(members string) string {
		return `{"type":"presentation","id":"x","parent":null,"ts":"2026-12-17T10:00:00Z",` + members + `}`
	}
	ids := map[string]string{}
	for name, tt := range map[string]struct {
		members   string
		withdraws bool
		n         int
	}{
		"items":     {`"of":["a","b"],"items":[{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}],"by":"dax"`, false, 1},
		"empty":     {`"of":["a"],"items":[]`, false, 0},
		"withdrawn": {`"of":["a"]`, true, 0},
	} {
		raw := line(tt.members)
		e, err := UnmarshalEntry([]byte(raw))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		p := e.(*PresentationEntry)
		if p.Withdraws() != tt.withdraws || len(p.Items) != tt.n || (p.Items == nil) != tt.withdraws {
			t.Errorf("%s: withdraws %v, %d items, nil %v", name, p.Withdraws(), len(p.Items), p.Items == nil)
		}
		back, err := MarshalEntry(e)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !sameJSON(t, back, []byte(raw)) {
			t.Errorf("%s: rewrite = %s, want %s", name, back, raw)
		}
		if strings.Contains(string(back), `"items"`) == tt.withdraws {
			t.Errorf("%s: items member in %s", name, back)
		}
		id, _, err := EntryHashes(back)
		if err != nil {
			t.Fatal(err)
		}
		again, _ := MarshalEntry(e)
		if id2, _, _ := EntryHashes(again); id2 != id {
			t.Errorf("%s: hash not stable", name)
		}
		ids[name] = id
	}
	if ids["items"] == ids["empty"] || ids["empty"] == ids["withdrawn"] || ids["items"] == ids["withdrawn"] {
		t.Errorf("absent, empty and present items hash alike: %v", ids)
	}
	// An unknown member is kept.
	e, err := UnmarshalEntry([]byte(line(`"of":["a"],"x:note":{"k":1}`)))
	if err != nil {
		t.Fatal(err)
	}
	if back, _ := MarshalEntry(e); !strings.Contains(string(back), `"x:note":{"k":1}`) {
		t.Errorf("unknown member lost: %s", back)
	}
	// Malformed: of missing or null, items not a list or holding no
	// item, by not a string.
	for name, members := range map[string]string{
		"of missing":   `"items":[]`,
		"of null":      `"of":null`,
		"of not list":  `"of":"a"`,
		"of not ids":   `"of":[1]`,
		"items object": `"of":["a"],"items":{}`,
		"items junk":   `"of":["a"],"items":[3]`,
		"by number":    `"of":["a"],"by":3`,
	} {
		if _, err := UnmarshalEntry([]byte(line(members))); err == nil {
			t.Errorf("%s: read", name)
		}
	}
	// Read as written, never appended: an empty or repeating of.
	for name, members := range map[string]string{"of empty": `"of":[]`, "of twice": `"of":["a","a"]`} {
		e, err := UnmarshalEntry([]byte(line(members)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := New(Header{}).Append(e); !errors.Is(err, ErrBadPresentation) {
			t.Errorf("%s: Append = %v", name, err)
		}
	}
}

// TestPresentationChecks: an append refuses a presentation naming no
// entry, one twice, a record entry, an entry not yet written, and the
// verifier reports the same for a file that holds one.
func TestPresentationChecks(t *testing.T) {
	r := newLateRun(t, "01995b2a-0000-7000-8000-0000000000e5")
	r.appendLate()
	for name, of := range map[string][]string{
		"none":         nil,
		"twice":        {r.late, r.late},
		"a config":     {r.cfg},
		"unknown":      {"sha256:nope"},
		"one good one": {r.late, r.cfg},
	} {
		if _, err := r.s.Append(NewPresentation("claudecli", of, asMessage("x"))); !errors.Is(err, ErrBadPresentation) {
			t.Errorf("%s: Append = %v, want ErrBadPresentation", name, err)
		}
	}
	// No maker: a presentation says by whom.
	if _, err := r.s.Append(NewPresentation("", []string{r.late}, asMessage("x"))); !errors.Is(err, ErrBadPresentation) {
		t.Errorf("no by: Append = %v", err)
	}
	// An entry written after it is no entry before it.
	p := NewPresentation("claudecli", []string{r.late}, asMessage("x"))
	pid := r.must(p)
	later := r.must(NewItemEntry(openresponses.UserText("later")))
	if _, err := r.s.Append(NewPresentation("claudecli", []string{later}, nil)); err != nil {
		t.Errorf("a withdrawal of a later entry: %v", err)
	}
	if err := r.s.VerifyRecords(r.s.Leaf()); err != nil {
		t.Errorf("VerifyRecords: %v", err)
	}
	_ = pid

	for name, body := range map[string]string{
		"names nothing":      `"type":"presentation","of":[]`,
		"names twice":        `"type":"presentation","by":"x","of":["a","a"]`,
		"names nothing real": `"type":"presentation","by":"x","of":["nope"],"items":[]`,
	} {
		in, _ := hashedLines(t, Format, `"type":"item","item":{"type":"message","role":"user","content":[{"type":"input_text","text":"x"}]}`, body)
		s, err := Read(strings.NewReader(in))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := s.VerifyRecords(s.Leaf()); !errors.Is(err, ErrBadPresentation) {
			t.Errorf("%s: VerifyRecords = %v", name, err)
		}
	}
	// A late output for a call no function call precedes.
	in, _ := hashedLines(t, Format, `"type":"item","item":{"type":"function_call_output","call_id":"c9","output":"x","`+MemberLate+`":{"status":"completed"}}`)
	s, err := Read(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.VerifyRecords(s.Leaf()); !errors.Is(err, ErrBadLateCall) {
		t.Errorf("late naming no call: %v", err)
	}
}

// TestPresentationInForce: a presentation holds from its place until
// the next naming any entry it names, which replaces it whole.
func TestPresentationInForce(t *testing.T) {
	s, must, _ := fixtureSession(t, Header{ID: "01995b2a-0000-7000-8000-0000000000e6"}, "2026-12-17T09:00:00Z")
	msg := func(text string) string { return must(NewItemEntry(openresponses.UserText(text))) }
	a, b := msg("a"), msg("b")
	msg("c")
	p1 := must(NewPresentation("claudecli", []string{a, b}, asMessage("X")))
	if got := requestTexts(t, s, s.Leaf()); strings.Join(got, "|") != "X|c" {
		t.Errorf("both named, sent at the last: %v", got)
	}
	p2 := must(NewPresentation("claudecli", []string{b}, asMessage("Y")))
	path := s.Path(s.Leaf())
	in := PresentationsInForce(path)
	if len(in) != 1 || in[0].ID != p2 {
		t.Fatalf("in force = %v, want only %s (%s replaced whole)", in, p2, p1)
	}
	if PresentationFor(path, a) != nil || PresentationFor(path, b) == nil || PresentationFor(path, b).ID != p2 {
		t.Error("a is sent as it is again, b is Y's")
	}
	if got := requestTexts(t, s, s.Leaf()); strings.Join(got, "|") != "a|Y|c" {
		t.Errorf("after the replacement: %v", got)
	}
	if got, err := s.PresentationFor(s.Leaf(), b); err != nil || got == nil || got.ID != p2 {
		t.Errorf("Session.PresentationFor = %v, %v", got, err)
	}
	if list, err := s.PresentationsInForce(s.Leaf()); err != nil || len(list) != 1 {
		t.Errorf("Session.PresentationsInForce = %v, %v", list, err)
	}
	// An earlier leaf still has the first.
	if got := requestTexts(t, s, p1); strings.Join(got, "|") != "X|c" {
		t.Errorf("at the first presentation: %v", got)
	}
	// An empty list sends nothing, a withdrawal sends the entries.
	must(NewPresentation("claudecli", []string{b}, openresponses.Items{}))
	if got := requestTexts(t, s, s.Leaf()); strings.Join(got, "|") != "a|c" {
		t.Errorf("an empty presentation: %v", got)
	}
	must(NewPresentationWithdrawn("claudecli", b))
	if got := requestTexts(t, s, s.Leaf()); strings.Join(got, "|") != "a|b|c" {
		t.Errorf("after the withdrawal: %v", got)
	}
	if len(PresentationsInForce(s.Path(s.Leaf()))) != 0 {
		t.Error("a withdrawal leaves one in force")
	}
	if _, err := s.PresentationFor("nope", a); !errors.Is(err, ErrNoEntry) {
		t.Errorf("unknown leaf: %v", err)
	}
	// Presentations survive a write and a read.
	if got := requestTexts(t, reread(t, s), s.Leaf()); strings.Join(got, "|") != "a|b|c" {
		t.Errorf("after a reread: %v", got)
	}
}

// TestLateRequest: with no presentation the request holds the late
// output itself, a second output of its call; with one, the items it
// holds, once, at the place of the late output.
func TestLateRequest(t *testing.T) {
	r := newLateRun(t, "01995b2a-0000-7000-8000-0000000000e7")
	r.appendLate()
	got := requestTexts(t, r.s, r.s.Leaf())
	want := "Start the build and carry on.|call:call_build|output:Started as task t1; its result follows.|The build runs; nothing else is open.|output:build ok, 0 errors"
	if strings.Join(got, "|") != want {
		t.Errorf("without a presentation: %v", got)
	}
	r.must(NewPresentation("claudecli", []string{r.late}, asMessage(lateFrame1)))
	r.must(NewItemEntry(openresponses.UserText("go on")))
	got = requestTexts(t, r.s, r.s.Leaf())
	want = "Start the build and carry on.|call:call_build|output:Started as task t1; its result follows.|The build runs; nothing else is open.|" + lateFrame1 + "|go on"
	if strings.Join(got, "|") != want {
		t.Errorf("with the presentation: %v", got)
	}
	ctx, _ := r.s.PresentedAt(r.s.Leaf())
	for i, e := range ctx.ItemEntries {
		if _, ok := e.(*PresentationEntry); ok != (i == 4) {
			t.Errorf("slot %d is a %T", i, e)
		}
	}
	// The late output is on the path and the presentation is too.
	var seen int
	for _, e := range ctx.Entries {
		if e.Base().ID == r.late || e.EntryType() == TypePresentation {
			seen++
		}
	}
	if seen != 2 {
		t.Errorf("%d of the late output and the presentation in Entries", seen)
	}
}

// TestPresentationAcrossCompaction: presentations are found along the
// whole path, a fold before the presented entry changes nothing, one
// after it drops the presented items with the entry.
func TestPresentationAcrossCompaction(t *testing.T) {
	for name, tt := range map[string]struct {
		keepFrom string // "late", "after" or "before"
		want     string
	}{
		"fold keeps the presented entry": {"late", "SUMMARY|" + lateFrame1 + "|go on"},
		"fold ends before the entry":     {"before", "SUMMARY|The build runs; nothing else is open.|" + lateFrame1 + "|go on"},
		"fold folds the presented entry": {"after", "SUMMARY|go on"},
	} {
		r := newLateRun(t, "01995b2a-0000-7000-8000-0000000000e8")
		r.appendLate()
		r.must(NewPresentation("claudecli", []string{r.late}, asMessage(lateFrame1)))
		goOn := r.must(NewItemEntry(openresponses.UserText("go on")))
		var first string
		switch tt.keepFrom {
		case "late":
			first = r.late
		case "after":
			first = goOn
		case "before":
			// The turn before the late output.
			for _, e := range r.s.Entries() {
				if it, ok := e.(*ItemEntry); ok && it.ResponseID == "resp_2" {
					first = it.ID
				}
			}
		}
		r.must(&CompactionEntry{FirstKept: first, Summary: openresponses.UserText("SUMMARY"), Config: Settings{Model: "gpt-5"}})
		got := requestTexts(t, r.s, r.s.Leaf())
		if strings.Join(got, "|") != tt.want {
			t.Errorf("%s: %v, want %s", name, got, tt.want)
		}
		if len(PresentationsInForce(r.s.Path(r.s.Leaf()))) != 1 {
			t.Errorf("%s: the fold ended the presentation", name)
		}
	}
}

// TestPresentationAndOmit: omit reaches item entries alone: a
// presentation all of whose entries it leaves out sends nothing, and
// outputs and images placeholders do not reach its items.
func TestPresentationAndOmit(t *testing.T) {
	build := func(t *testing.T, omit string) (*lateRun, Context) {
		r := newLateRun(t, "01995b2a-0000-7000-8000-0000000000e9")
		r.appendLate()
		r.must(NewPresentation("claudecli", []string{r.late}, asMessage(lateFrame1)))
		var o Omit
		if err := json.Unmarshal([]byte(strings.ReplaceAll(strings.ReplaceAll(omit, "LATE", r.late), "INTERIM", r.interim)), &o); err != nil {
			t.Fatal(err)
		}
		r.must(&ConfigEntry{Omit: &o})
		ctx, err := r.s.PresentedAt(r.s.Leaf())
		if err != nil {
			t.Fatal(err)
		}
		return r, ctx
	}
	r, ctx := build(t, `{"items":["LATE"]}`)
	for _, s := range texts(ctx.Items) {
		if s == lateFrame1 {
			t.Error("a presentation of an omitted entry sends its items")
		}
	}
	if len(ctx.OmittedItems) != 1 || ctx.OmittedItems[0].Entry.ID != r.late || ctx.OmittedItems[0].Reason != OmitItems {
		t.Errorf("omitted = %+v", ctx.OmittedItems)
	}
	// Outputs: the interim output is a placeholder, the presentation
	// items are not touched, whether or not the late output is listed.
	_, ctx = build(t, `{"outputs":{"text":"[gone]","items":["INTERIM","LATE"]}}`)
	got := strings.Join(texts(ctx.Items), "|")
	if !strings.Contains(got, "output:[gone]") || !strings.Contains(got, lateFrame1) || strings.Contains(got, "output:build ok") {
		t.Errorf("outputs placeholder: %s", got)
	}
	if len(ctx.ReplacedItems) != 1 || ctx.ReplacedItems[0].Entry.ID == r.late {
		t.Errorf("replaced = %+v", ctx.ReplacedItems)
	}
	// Another entry omitted, the presentation stays.
	_, ctx = build(t, `{"items":["INTERIM"]}`)
	if got := strings.Join(texts(ctx.Items), "|"); !strings.Contains(got, lateFrame1) {
		t.Errorf("omit of another entry: %s", got)
	}
}

// TestPresentationRequestOfResponse: the request a response was built
// from, and its hash, hold the true late output and are the same with
// the presentation entries and without them; what was sent for each
// response is the request with the presentations before it applied, so
// the later one changes nothing earlier.
func TestPresentationRequestOfResponse(t *testing.T) {
	s := lateRepresentedFixture(t)
	var resp []*ResponseEntry
	for _, e := range s.Entries() {
		if r, ok := e.(*ResponseEntry); ok && (r.ResponseID == "resp_3" || r.ResponseID == "resp_4") {
			resp = append(resp, r)
		}
	}
	if len(resp) != 2 {
		t.Fatalf("%d responses", len(resp))
	}
	for _, r := range resp {
		ctx, err := s.RequestContext(r.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(texts(ctx.Items), "|"); !strings.Contains(got, "output:build ok, 0 errors") || strings.Contains(got, "task_notification") || strings.Contains(got, "The late result") {
			t.Errorf("request of %s = %s, want the true late output and no presentation", r.ResponseID, got)
		}
		if err := s.Verify(r.ID); err != nil {
			t.Errorf("Verify %s: %v", r.ResponseID, err)
		}
		// The built request is unchanged by presentations: compare it
		// with the context of the path whose presentations are cut out.
		path := s.Path(r.ID)
		var without []Entry
		for _, e := range path[:len(path)-1] {
			if e.EntryType() != TypePresentation {
				without = append(without, e)
			}
		}
		bareCtx, err := requestContextAt(without, r, true)
		if err != nil {
			t.Fatal(err)
		}
		h1, _ := contextHash(ctx)
		h2, _ := contextHash(bareCtx)
		if h1 != h2 || h1 != r.RequestHash {
			t.Errorf("%s: hash with %s, without %s, recorded %s", r.ResponseID, h1, h2, r.RequestHash)
		}
	}
	m1 := lateFrame1
	m2 := "<task_notification task=\"t1\" status=\"completed\">build ok, 0 errors</task_notification>"
	for i, want := range []struct{ in, notIn string }{{m1, m2}, {m2, m1}} {
		ctx, err := s.PresentedFor(resp[i].ID)
		if err != nil {
			t.Fatal(err)
		}
		all := strings.Join(texts(ctx.Items), "|")
		if !strings.Contains(all, want.in) || strings.Contains(all, want.notIn) || strings.Contains(all, "output:build ok") {
			t.Errorf("sent for %s = %s, want %q and not %q", resp[i].ResponseID, all, want.in, want.notIn)
		}
	}
	if _, err := s.PresentedFor("nope"); !errors.Is(err, ErrNoEntry) {
		t.Errorf("PresentedFor unknown: %v", err)
	}
	if _, err := s.PresentedFor(s.Entries()[0].Base().ID); err == nil {
		t.Error("PresentedFor a non-response")
	}
}

// TestPresentationTrust: presentation items carry no trust, and the
// trust of the path is that of the item entries, a named one included.
func TestPresentationTrust(t *testing.T) {
	r := newLateRun(t, "01995b2a-0000-7000-8000-0000000000ea")
	late := lateOutput()
	late.Trust = &Trust{Reads: []string{"web"}}
	r.late = r.must(late)
	r.must(NewPresentation("claudecli", []string{r.late}, asMessage(lateFrame1)))
	ctx, err := r.s.ContextAt(r.s.Leaf())
	if err != nil {
		t.Fatal(err)
	}
	if ctx.Trust == nil || len(ctx.Trust.Reads) != 1 || ctx.Trust.Reads[0] != "web" {
		t.Errorf("trust = %+v, want the named entry's", ctx.Trust)
	}
	if t2 := PathTrust(r.s.Path(r.s.Leaf())); t2 == nil || len(t2.Reads) != 1 {
		t.Errorf("PathTrust = %+v", t2)
	}
	// With the late output carrying none, a presentation adds none.
	r2 := newLateRun(t, "01995b2a-0000-7000-8000-0000000000eb")
	r2.appendLate()
	r2.must(NewPresentation("claudecli", []string{r2.late}, asMessage(lateFrame1)))
	if ctx, _ := r2.s.ContextAt(r2.s.Leaf()); ctx.Trust != nil {
		t.Errorf("trust = %+v, want none", ctx.Trust)
	}
}

// TestLateIsAnInput: a late output on the path of a call that has an
// output answers nothing and the call stays answered; one for a call
// with no output answers it; as an input under a callee trigger it
// starts a run, as an item or as a queued entry's item; a path holds one
// late output for a call.
func TestLateIsAnInput(t *testing.T) {
	r := newLateRun(t, "01995b2a-0000-7000-8000-0000000000ec")
	r.appendLate()
	pending, err := r.s.PendingCalls(r.s.Leaf())
	if err != nil || len(pending) != 0 {
		t.Errorf("pending = %d, %v", len(pending), err)
	}
	calls, _ := r.s.Calls(r.s.Leaf())
	if len(calls) != 1 || calls[0].Output == nil || calls[0].Output.ID != r.interim {
		t.Errorf("the call's output is not the interim one: %+v", calls)
	}
	if err := r.s.VerifyRecords(r.s.Leaf()); err != nil {
		t.Errorf("VerifyRecords: %v", err)
	}
	// A second late output for the call is refused, and reported in a
	// file that holds it.
	if _, err := r.s.Append(lateOutput()); !errors.Is(err, ErrLateRepeated) {
		t.Errorf("a second late output: %v, want ErrLateRepeated", err)
	}
	in, _ := hashedLines(t, Format,
		`"type":"item","item":{"type":"function_call","id":"fc","call_id":"c1","name":"b","arguments":"{}"}`,
		`"type":"item","item":{"type":"function_call_output","call_id":"c1","output":"a","`+MemberLate+`":{"status":"completed"}}`,
		`"type":"item","item":{"type":"function_call_output","call_id":"c1","output":"b","`+MemberLate+`":{"status":"completed"}}`)
	if sess, err := Read(strings.NewReader(in)); err != nil {
		t.Fatal(err)
	} else if err := sess.VerifyRecords(sess.Leaf()); !errors.Is(err, ErrLateRepeated) {
		t.Errorf("VerifyRecords of two late outputs = %v", err)
	}

	// A run started by the late output, as the item under the trigger.
	r2 := newLateRun(t, "01995b2a-0000-7000-8000-0000000000f3")
	start := NewRunStart("r2", SourceInput, "")
	start.Trigger = NewCalleeTrigger("call_build", "t1")
	r2.must(start)
	r2.must(lateOutput())
	r2.say("resp_5", "Noted.")
	r2.must(NewRunEnd("r2", ReasonDone, "", nil))
	if err := r2.s.VerifyRecords(r2.s.Leaf()); err != nil {
		t.Errorf("a run started by a late output: %v", err)
	}
	runs, _ := r2.s.Runs(r2.s.Leaf())
	if got := ComputeSource(runs[len(runs)-1]); got != SourceInput {
		t.Errorf("source = %s, want input", got)
	}
	if got := ComputeReason(runs[len(runs)-1].Path, runs[len(runs)-1].Segment); got != ReasonDone {
		t.Errorf("reason = %s, want done: a late output answers no call", got)
	}

	// As a queued entry's item, then the item naming it.
	r3 := newLateRun(t, "01995b2a-0000-7000-8000-0000000000f4")
	q := NewQueued(lateOutput().Item, ModeSteer)
	q.Trigger = NewCalleeTrigger("call_build", "t1")
	qid := r3.must(q)
	item := lateOutput()
	item.QueuedFrom = qid
	r3.must(item)
	if pend, _ := r3.s.PendingQueued(r3.s.Leaf()); len(pend) != 0 {
		t.Errorf("queued still waiting: %d", len(pend))
	}
	if err := r3.s.VerifyRecords(r3.s.Leaf()); err != nil {
		t.Errorf("a queued late output: %v", err)
	}

	// The model's last call is answered by the interim output, and the
	// run that holds the late output calls no model again: the segment
	// reads as aborted, not stopped, since the late output answers
	// nothing.
	s3, must3, _ := fixtureSession(t, Header{ID: "01995b2a-0000-7000-8000-0000000000ee"}, "2026-12-17T09:00:00Z")
	must3(&ConfigEntry{Model: "gpt-5"})
	must3(NewItemEntry(openresponses.UserText("go")))
	callTurn(t, s3, must3, "resp_1", &openresponses.FunctionCall{ID: "fc_1", CallID: "call_build", Name: "build", Arguments: "{}"})
	must3(interimOutput("started"))
	st := NewRunStart("r2", SourceInput, "")
	st.Trigger = NewCalleeTrigger("call_build", "t1")
	must3(st)
	must3(lateOutput())
	end := must3(NewRunEnd("r2", ReasonAborted, "", nil))
	if err := s3.VerifyRecords(s3.Leaf()); err != nil {
		t.Errorf("a run of a late output alone: %v", err)
	}
	run3, _ := s3.Runs(s3.Leaf())
	if got := ComputeReason(run3[0].Path, run3[0].Segment); got != ReasonAborted {
		t.Errorf("reason = %s, want aborted", got)
	}
	// Written as stopped, the run is reported: the late output answers
	// nothing.
	wrong, must4, _ := fixtureSession(t, Header{ID: "01995b2a-0000-7000-8000-0000000000ef"}, "2026-12-17T09:00:00Z")
	must4(&ConfigEntry{Model: "gpt-5"})
	must4(NewItemEntry(openresponses.UserText("go")))
	callTurn(t, wrong, must4, "resp_1", &openresponses.FunctionCall{ID: "fc_1", CallID: "call_build", Name: "build", Arguments: "{}"})
	must4(interimOutput("started"))
	st2 := NewRunStart("r2", SourceInput, "")
	st2.Trigger = NewCalleeTrigger("call_build", "t1")
	must4(st2)
	must4(lateOutput())
	must4(NewRunEnd("r2", ReasonStopped, "", nil))
	if err := wrong.VerifyRecords(wrong.Leaf()); !errors.Is(err, ErrReasonMismatch) {
		t.Errorf("stopped over a late output alone: %v, want ErrReasonMismatch", err)
	}
	_ = end

	// A call with no output: the late output answers it, and the run
	// that holds it is the stopped shape.
	s, must, _ := fixtureSession(t, Header{ID: "01995b2a-0000-7000-8000-0000000000ed"}, "2026-12-17T09:00:00Z")
	must(&ConfigEntry{Model: "gpt-5"})
	must(NewItemEntry(openresponses.UserText("go")))
	callTurn(t, s, must, "resp_1", &openresponses.FunctionCall{ID: "fc_1", CallID: "call_build", Name: "build", Arguments: "{}"})
	must(NewRunStart("r2", SourceResume, ""))
	must(lateOutput2("call_build"))
	if p, _ := s.PendingCalls(s.Leaf()); len(p) != 0 {
		t.Error("the late output left the call pending")
	}
	must(NewRunEnd("r2", ReasonStopped, "", nil))
	if err := s.VerifyRecords(s.Leaf()); err != nil {
		t.Errorf("an answering late output: %v", err)
	}
}

// lateOutput2 is a late output of the call.
func lateOutput2(callID string) *ItemEntry {
	out := openresponses.NewFunctionCallOutput(callID, "build ok, 0 errors")
	MarkLate(out, LateCompleted, "t1")
	e := NewItemEntry(out)
	e.Source = NewCalleeTrigger(callID, "t1")
	return e
}

// TestPresentationsInForceTogether: presentations of disjoint entry sets
// are in force together, each at the place of the last entry it names.
func TestPresentationsInForceTogether(t *testing.T) {
	s, must, _ := fixtureSession(t, Header{ID: "01995b2a-0000-7000-8000-0000000000f5"}, "2026-12-17T09:00:00Z")
	msg := func(text string) string { return must(NewItemEntry(openresponses.UserText(text))) }
	a, b, c, d := msg("a"), msg("b"), msg("c"), msg("d")
	p1 := must(NewPresentation("claudecli", []string{a, c}, asMessage("X")))
	p2 := must(NewPresentation("dax", []string{b, d}, asMessage("Y")))
	in := PresentationsInForce(s.Path(s.Leaf()))
	if len(in) != 2 || in[0].ID != p1 || in[1].ID != p2 {
		t.Fatalf("in force = %v", in)
	}
	if got := requestTexts(t, s, s.Leaf()); strings.Join(got, "|") != "X|Y" {
		t.Errorf("sent = %v, want X at c's place and Y at d's", got)
	}
}

// TestPresentedForPlacement: a presentation written between a response's
// output items and its entry applies to that response, and one written
// after the response entry is read as made for the next.
func TestPresentedForPlacement(t *testing.T) {
	s, must, _ := fixtureSession(t, Header{ID: "01995b2a-0000-7000-8000-0000000000f6"}, "2026-12-17T09:00:00Z")
	answer := func(resp, text string) {
		e := NewItemEntry(openresponses.AssistantText(text))
		e.ResponseID = resp
		must(e)
	}
	respond := func(resp string) string {
		return must(&ResponseEntry{ResponseID: resp, Model: "gpt-5", Status: openresponses.ResponseStatusCompleted})
	}
	u1 := must(NewItemEntry(openresponses.UserText("u1")))
	answer("r1", "a1")
	must(NewPresentation("claudecli", []string{u1}, asMessage("P1"))) // between the output and its response
	r1 := respond("r1")
	u2 := must(NewItemEntry(openresponses.UserText("u2")))
	answer("r2", "a2")
	r2 := respond("r2")
	must(NewPresentation("claudecli", []string{u2}, asMessage("P2"))) // after r2's entry
	must(NewItemEntry(openresponses.UserText("u3")))
	answer("r3", "a3")
	r3 := respond("r3")
	sent := func(id string) string {
		ctx, err := s.PresentedFor(id)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(texts(ctx.Items), "|")
	}
	if got := sent(r1); got != "P1" {
		t.Errorf("r1 = %q, want P1: the presentation written before its entry applies", got)
	}
	if got := sent(r2); got != "P1|a1|u2" {
		t.Errorf("r2 = %q: P2 was written after r2's entry and is not in its request", got)
	}
	if got := sent(r3); got != "P1|a1|P2|a2|u3" {
		t.Errorf("r3 = %q, want P2 applied to the next request", got)
	}
}

// TestPinnedCopyOfPresentedEntry: what is sent in place of a pinned copy
// of a presented item is open in the RFC; the library sends the pinned
// copy as it is, and the presented entry, folded, contributes nothing.
func TestPinnedCopyOfPresentedEntry(t *testing.T) {
	r := newLateRun(t, "01995b2a-0000-7000-8000-0000000000f7")
	r.appendLate()
	r.must(NewPresentation("claudecli", []string{r.late}, asMessage(lateFrame1)))
	goOn := r.must(NewItemEntry(openresponses.UserText("go on")))
	r.must(&CompactionEntry{
		FirstKept: goOn,
		Summary:   openresponses.UserText("SUMMARY"),
		Pinned:    openresponses.Items{lateOutput().Item},
		Config:    Settings{Model: "gpt-5"},
	})
	got := strings.Join(requestTexts(t, r.s, r.s.Leaf()), "|")
	if got != "SUMMARY|output:build ok, 0 errors|go on" {
		t.Errorf("sent = %s, want the pinned copy as it is", got)
	}
	if len(PresentationsInForce(r.s.Path(r.s.Leaf()))) != 1 {
		t.Error("the fold ended the presentation")
	}
}

// TestPresentationNamesPrefixEntry: in a fork, a presentation may name
// an entry on the prefix above the base.
func TestPresentationNamesPrefixEntry(t *testing.T) {
	r := newLateRun(t, "01995b2a-0000-7000-8000-0000000000f8")
	r.appendLate()
	fork, err := Fork(r.s, r.s.Leaf(), Header{ID: "01995b2a-0000-7000-8000-0000000000f9", CWD: "/work"})
	if err != nil {
		t.Fatal(err)
	}
	if !fork.Prefix(r.late) {
		t.Fatal("the late output is not on the prefix")
	}
	if _, err := fork.Append(NewPresentation("claudecli", []string{r.late}, asMessage(lateFrame1))); err != nil {
		t.Fatalf("a presentation of a prefix entry: %v", err)
	}
	if err := fork.VerifyRecords(fork.Leaf()); err != nil {
		t.Errorf("VerifyRecords: %v", err)
	}
	if got := requestTexts(t, fork, fork.Leaf()); !strings.Contains(strings.Join(got, "|"), lateFrame1) || strings.Contains(strings.Join(got, "|"), "output:build ok") {
		t.Errorf("sent = %v", got)
	}
}

// TestPresentationRedaction: a presentation naming an entry a redactor
// leaves out is left out with it, never written with a reduced of; one
// whose entries are kept has them re-pointed, its items redacted as any
// item is and its by kept as written.
func TestPresentationRedaction(t *testing.T) {
	p := NewPresentation("claudecli", []string{"o-late", "o-other"}, asMessage("secret frame"))
	p.ID, p.Parent = "o-p", "o-late"
	keep := func(_, id string) (string, bool) { return "n-" + id[2:], true }
	got, err := RemapRefs(p, Remap{Entry: keep})
	if err != nil {
		t.Fatal(err)
	}
	if of := got.Entry.(*PresentationEntry).Of; len(of) != 2 || of[0] != "n-late" || of[1] != "n-other" {
		t.Errorf("of = %v", of)
	}
	// One of its entries left out: the presentation has no place.
	gone := func(_, id string) (string, bool) {
		if id == "o-other" {
			return "", true
		}
		return keep("", id)
	}
	if _, err := RemapRefs(p, Remap{Entry: gone}); !errors.Is(err, ErrNoPlace) {
		t.Errorf("an entry left out: %v, want ErrNoPlace", err)
	}
	// Its items are redacted as items are; by is kept.
	out, err := RewriteStrings(p, func(s string) string { return strings.ReplaceAll(s, "secret", "[X]") })
	if err != nil {
		t.Fatal(err)
	}
	rp := out.(*PresentationEntry)
	if texts(rp.Items)[0] != "[X] frame" || rp.By != "claudecli" {
		t.Errorf("rewritten items %v, by %q", texts(rp.Items), rp.By)
	}
	by := NewPresentation("secret-adapter", []string{"o-late"}, nil)
	by.ID = "o-p2"
	if out, err := RewriteStrings(by, func(s string) string { return strings.ReplaceAll(s, "secret", "[X]") }); err != nil || out.(*PresentationEntry).By != "secret-adapter" {
		t.Errorf("by rewritten: %v, %v", out, err)
	}
	// A late output's status and the late member stay on a redacted output.
	l := lateOutput()
	l.ID = "o-l"
	rl, err := RewriteStrings(l, func(s string) string { return strings.ReplaceAll(s, "ok", "[X]") })
	if err != nil {
		t.Fatal(err)
	}
	if late, ok := LateOf(rl.(*ItemEntry).Item); !ok || late.Status != LateCompleted {
		t.Errorf("late after redaction: %+v, %v", late, ok)
	}
}
