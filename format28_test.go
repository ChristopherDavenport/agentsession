package agentsession

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ChristopherDavenport/openresponses"
)

// fixtures028 are the 0.28 conformance fixtures, each built natively by
// its function, as for fixtures026.
var fixtures028 = map[string]func(t *testing.T) *Session{
	"summary-request":     func(t *testing.T) *Session { return summaryRequestFixture(t, "Summarise the conversation.") },
	"callee-events":       calleeEventsFixture,
	"bad-summary-request": func(t *testing.T) *Session { return summaryRequestFixture(t, "Summarise the conversation!") },
}

// writeFixtures028 writes the 0.28 fixtures.
func writeFixtures028(t *testing.T) {
	t.Helper()
	for name, build := range fixtures028 {
		var buf bytes.Buffer
		if err := Write(&buf, build(t)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join("testdata", "sessions", name+".jsonl"), buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const summaryPrompt = "Summarise the conversation."

// sentHash is the hash of the request a summariser was sent, written out
// here item by item, so a fixture's hash does not come from the rebuild it
// is to check.
func sentHash(t *testing.T, input ...openresponses.Item) string {
	t.Helper()
	store, limit := false, 8192
	h, err := RequestHash(openresponses.Request{
		Model: "gpt-5-nano", Reasoning: openresponses.ReasoningConfig{Effort: openresponses.ReasoningEffortNone},
		MaxOutputTokens: &limit, Input: input, Store: &store,
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// summaryRequest is the request recorded for a summary, sent with input.
func summaryRequest(t *testing.T, prompt string, omit Omit, input ...openresponses.Item) *SummaryRequest {
	t.Helper()
	return &SummaryRequest{
		Config: Settings{
			Model: "gpt-5-nano", Reasoning: openresponses.ReasoningConfig{Effort: openresponses.ReasoningEffortNone},
			Omit: omit, Extra: map[string]json.RawMessage{"max_output_tokens": json.RawMessage("8192")},
		},
		Items:       openresponses.Items{openresponses.UserText(prompt)},
		RequestHash: sentHash(t, append(input, openresponses.UserText(summaryPrompt))...),
	}
}

// summaryRequestFixture builds the session summary-request.jsonl holds: a
// conversation with an image and a reasoning item, a first fold whose
// request left the one out and sent a placeholder for the other, a second
// whose input holds the first's summary and pin, a third that records no
// request. prompt is what each request is recorded to have added, and each
// hash is of one that added summaryPrompt.
func summaryRequestFixture(t *testing.T, prompt string) *Session {
	t.Helper()
	s, must, _ := fixtureSession(t, Header{ID: "01995b2a-0000-7000-8000-0000000000f8"}, "2026-12-26T09:00:00Z")
	user, model := openresponses.UserText, openresponses.AssistantText
	say := func(id, text string) {
		t.Helper()
		sent := fixtureHash(t, s)
		must(&ItemEntry{Item: model(text), ResponseID: id})
		must(&ResponseEntry{ResponseID: id, Model: "gpt-5", Status: openresponses.ResponseStatusCompleted, RequestHash: sent})
	}
	fold := func(firstKept, summary string, pinned openresponses.Items, req *SummaryRequest) string {
		t.Helper()
		ctx, err := s.Context()
		if err != nil {
			t.Fatal(err)
		}
		return must(&CompactionEntry{FirstKept: firstKept, Summary: user(summary), Pinned: pinned, Config: ctx.Settings, Request: req})
	}
	image := func(part openresponses.Content) *openresponses.Message {
		return &openresponses.Message{Role: openresponses.RoleUser, Content: openresponses.Contents{&openresponses.InputText{Text: "What is this?"}, part}}
	}
	must(&ConfigEntry{Model: "gpt-5", Instructions: ptr("Be brief.")})
	must(NewItemEntry(image(&openresponses.InputImage{ImageURL: "data:image/png;base64,iVBORw0KGgo="})))
	sent := fixtureHash(t, s)
	reasoning := must(&ItemEntry{Item: &openresponses.ReasoningItem{ID: "rs_1", EncryptedContent: "opaque"}, ResponseID: "resp_1"})
	must(&ItemEntry{Item: model("A cat."), ResponseID: "resp_1"})
	must(&ResponseEntry{ResponseID: "resp_1", Model: "gpt-5", Status: openresponses.ResponseStatusCompleted, RequestHash: sent})
	second := must(NewItemEntry(user("And its colour?")))
	say("resp_2", "Black.")
	said := "[image not shown]"
	fold(second, "Summary: a cat.", openresponses.Items{user("Pinned.")}, summaryRequest(t, prompt,
		Omit{Items: []string{reasoning}, Images: &OmitImages{Placeholder: said}},
		image(&openresponses.InputText{Text: said}), model("A cat.")))
	third := must(NewItemEntry(user("Its name?")))
	say("resp_3", "Unknown.")
	fold(third, "Summary: a black cat.", nil, summaryRequest(t, prompt, Omit{},
		user("Summary: a cat."), user("Pinned."), user("And its colour?"), model("Black.")))
	fourth := must(NewItemEntry(user("Thanks.")))
	fold(fourth, "Summary: a black cat, unnamed.", nil, nil)
	say("resp_4", "Done.")
	return s
}

// calleeEventsFixture builds the session callee-events.jsonl holds: a call
// to an agent in another system and a child the host started, each of which
// says something in an event while it works, named by from_link, before the
// call's late output brings the first's result.
func calleeEventsFixture(t *testing.T) *Session {
	t.Helper()
	s, must, say := fixtureSession(t, Header{ID: "01995b2a-0000-7000-8000-0000000000fa"}, "2026-12-27T09:00:00Z")
	event := func(id, link string) {
		t.Helper()
		item, err := openresponses.UnmarshalItem(fmt.Appendf(nil, `{"type":"agenttool:event","id":%q,"name":"a2a.message","data":{"text":"Halfway."}}`, id))
		if err != nil {
			t.Fatal(err)
		}
		e := NewItemEntry(item)
		e.FromLink, e.Source = link, &Trigger{Kind: "source-event", Ref: id, Source: "agents"}
		must(e)
	}
	must(&ConfigEntry{Model: "gpt-5", Instructions: ptr("Delegate.")})
	child := must(NewSpawnLink("01995b2a-0000-7000-8000-0000000000fb", "helper"))
	must(NewItemEntry(openresponses.UserText("Have the research agent look into order 7.")))
	sent := fixtureHash(t, s)
	call := must(&ItemEntry{Item: &openresponses.FunctionCall{ID: "fc_1", CallID: "call_research", Name: "agent_send", Arguments: `{"message":"order 7"}`}, ResponseID: "resp_1"})
	must(&ResponseEntry{ResponseID: "resp_1", Model: "gpt-5", Status: openresponses.ResponseStatusCompleted, RequestHash: sent})
	must(NewDispatch("call_research", call))
	link := must(NewCalleeSubsessionLink("call_research", Callee{URL: "https://research.example/a2a", Task: "task-r1", Context: "ctx-r1"}))
	started := openresponses.NewFunctionCallOutput("call_research", "started")
	MarkInterim(started, "task-r1")
	must(NewItemEntry(started))
	say("resp_2", "The research agent is on it.")
	event("research/task-r1/1", link)
	event("helper/task-h1/1", child)
	say("resp_3", "Both are halfway.")
	result := openresponses.NewFunctionCallOutput("call_research", "Order 7 was refunded twice.")
	MarkLate(result, LateCompleted, "task-r1")
	late := NewItemEntry(result)
	late.Source = NewCalleeTrigger("call_research", "task-r1")
	must(late)
	say("resp_4", "Order 7 was refunded twice.")
	return s
}

// TestCalleeEventsFixture: each event leads by its link to where its trail
// ends, the call is answered by its output alone, and an event is the
// person's words to nobody and no input of a turn.
func TestCalleeEventsFixture(t *testing.T) {
	checkBuilt(t, "callee-events")
	s := loadFixture(t, "callee-events")
	path := s.Path(s.Leaf())
	if err := s.VerifyRecords(s.Leaf()); err != nil {
		t.Error(err)
	}
	for _, e := range path {
		if r, ok := e.(*ResponseEntry); ok {
			if err := s.Verify(r.ID); err != nil {
				t.Errorf("%s: %v", r.ResponseID, err)
			}
		}
	}
	steps, err := Trace(s, s.Leaf(), nil, TraceWords{})
	if err != nil {
		t.Fatal(err)
	}
	var got []error
	for _, st := range steps[1:] {
		got = append(got, st.Err)
	}
	// The late output, the host's child, the call's event, the interim.
	want := []error{ErrChildElsewhere, ErrNoSession, ErrChildElsewhere, ErrChildElsewhere}
	if !slices.EqualFunc(got, want, errors.Is) {
		t.Errorf("the trail stops with %v, want %v", got, want)
	}
	if c := Callees(path); len(c) != 1 || !c[0].Answered {
		t.Errorf("callees = %+v", c)
	}
	turns, _ := PathInputs(path)
	inputs := 0
	for _, turn := range turns {
		inputs += len(turn.Inputs)
	}
	if inputs != 1 {
		t.Errorf("inputs = %d, want the person's alone", inputs)
	}
	// An event names its callee's link and is no delegation of its own.
	child := New(Header{ID: "01995b2a-0000-7000-8000-0000000000fb"})
	if _, err := child.Append(&ResponseEntry{ResponseID: "r", Status: openresponses.ResponseStatusCompleted}); err != nil {
		t.Fatal(err)
	}
	children, unread := DelegatedWork(path, func(string) (*Session, error) { return child, nil })
	if len(children) != 1 || len(children[0].Calls) != 1 || len(unread) != 0 {
		t.Errorf("delegated %+v, unread %+v, want the host's child once", children, unread)
	}
}

// compactions returns the compactions of s.
func compactions(s *Session) []*CompactionEntry {
	var out []*CompactionEntry
	for _, e := range s.Entries() {
		if c, ok := e.(*CompactionEntry); ok {
			out = append(out, c)
		}
	}
	return out
}

// TestSummaryRequestFixture reads the fixtures: each summary's request
// rebuilds to the hash of what was sent, the fold that records none has
// nothing to check, and where the prompt recorded is not the one sent each
// is a mismatch. The responses verify in both.
func TestSummaryRequestFixture(t *testing.T) {
	for name, want := range map[string]error{"summary-request": nil, "bad-summary-request": ErrHashMismatch} {
		checkBuilt(t, name)
		s := loadFixture(t, name)
		for i, e := range compactions(s) {
			want := want
			if i == 2 {
				want = ErrNoHash
			}
			if err := s.Verify(e.ID); !errors.Is(err, want) || errors.Is(err, ErrOmitDivergence) {
				t.Errorf("%s: summary %d: %v, want %v", name, i, err, want)
			}
		}
		for _, e := range s.Entries() {
			if r, ok := e.(*ResponseEntry); ok {
				if err := s.Verify(r.ID); err != nil {
					t.Errorf("%s: %s: %v", name, r.ResponseID, err)
				}
			}
		}
		if err := s.VerifyRecords(s.Leaf()); err != nil {
			t.Errorf("%s: VerifyRecords: %v", name, err)
		}
	}
	// What was left out and replaced is told from what was sent.
	s := loadFixture(t, "summary-request")
	ctx, err := s.RequestContext(compactions(s)[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ctx.OmittedItems) != 1 || len(ctx.ReplacedItems) != 1 || ctx.ReplacedItems[0].Reason != OmitImagesReason {
		t.Errorf("left out %+v, replaced %+v", ctx.OmittedItems, ctx.ReplacedItems)
	}
	if ctx.Settings.Instructions != "" || ctx.Settings.Model != "gpt-5-nano" {
		t.Errorf("settings of the path were inherited: %+v", ctx.Settings)
	}
}

// foldWith is a session of a reasoning item, an answer and an image folded
// by req, and the compaction's ID.
func foldWith(t *testing.T, req func(ids map[string]string) *SummaryRequest) (*Session, string) {
	t.Helper()
	w := &traceWorld{t: t, names: map[string]string{}, ids: map[string]string{}, held: map[string]*Session{}}
	s := w.session(Header{ID: "s"})
	w.add(s, "config", &ConfigEntry{Model: "gpt-5"})
	w.add(s, "image", NewItemEntry(&openresponses.Message{Role: openresponses.RoleUser, Content: openresponses.Contents{&openresponses.InputImage{ImageURL: "https://x/a.png"}}}))
	w.add(s, "reasoning", NewItemEntry(&openresponses.ReasoningItem{ID: "rs", EncryptedContent: "opaque"}))
	w.add(s, "answer", NewItemEntry(openresponses.AssistantText("answer")))
	kept := w.say(s, "kept")
	return s, w.add(s, "fold", &CompactionEntry{FirstKept: kept, Summary: openresponses.UserText("sum"), Config: Settings{Model: "gpt-5"}, Request: req(w.ids)})
}

// TestVerifySummary: each way a request can differ from what the path
// holds, and each answer Verify gives.
func TestVerifySummary(t *testing.T) {
	image := &openresponses.Message{Role: openresponses.RoleUser, Content: openresponses.Contents{&openresponses.InputImage{ImageURL: "https://x/a.png"}}}
	shown := &openresponses.Message{Role: openresponses.RoleUser, Content: openresponses.Contents{&openresponses.InputText{Text: "[image]"}}}
	reasoning := &openresponses.ReasoningItem{ID: "rs", EncryptedContent: "opaque"}
	answer := openresponses.AssistantText("answer")
	images := &OmitImages{Placeholder: "[image]"}
	tests := []struct {
		name string
		req  func(ids map[string]string) *SummaryRequest
		want error
	}{
		{"the whole context", func(map[string]string) *SummaryRequest {
			return summaryRequest(t, summaryPrompt, Omit{}, image, reasoning, answer)
		}, nil},
		{"a reasoning item left out", func(ids map[string]string) *SummaryRequest {
			return summaryRequest(t, summaryPrompt, Omit{Items: []string{ids["reasoning"]}}, image, answer)
		}, nil},
		{"a reasoning item left out and not said", func(map[string]string) *SummaryRequest {
			return summaryRequest(t, summaryPrompt, Omit{}, image, answer)
		}, ErrHashMismatch},
		{"an image replaced", func(map[string]string) *SummaryRequest {
			return summaryRequest(t, summaryPrompt, Omit{Images: images}, shown, reasoning, answer)
		}, nil},
		{"an image replaced and not said", func(map[string]string) *SummaryRequest {
			return summaryRequest(t, summaryPrompt, Omit{}, shown, reasoning, answer)
		}, ErrHashMismatch},
		{"an image sent and said replaced", func(map[string]string) *SummaryRequest {
			return summaryRequest(t, summaryPrompt, Omit{Images: images}, image, reasoning, answer)
		}, ErrOmitDivergence},
		{"a byte of the prompt changed", func(map[string]string) *SummaryRequest {
			return summaryRequest(t, "summarise the conversation.", Omit{}, image, reasoning, answer)
		}, ErrHashMismatch},
		{"a request with no hash", func(map[string]string) *SummaryRequest {
			r := summaryRequest(t, summaryPrompt, Omit{}, image, reasoning, answer)
			r.RequestHash = ""
			return r
		}, ErrNoHash},
		{"no request, as before 0.28", func(map[string]string) *SummaryRequest { return nil }, ErrNoHash},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, fold := foldWith(t, tt.req)
			for _, s := range []*Session{s, reread(t, s)} {
				err := s.Verify(fold)
				if !errors.Is(err, tt.want) {
					t.Errorf("Verify = %v, want %v", err, tt.want)
				}
				if errors.Is(err, ErrHashMismatch) && errors.Is(err, ErrNoHash) {
					t.Errorf("Verify = %v: a mismatch and nothing to check", err)
				}
			}
		})
	}
}

// TestSummaryOfAnEarlierWindow: a fold whose first kept entry is before an
// earlier fold on the path was sent that fold's summary and what the two
// windows share, and nothing from its own first_kept on.
func TestSummaryOfAnEarlierWindow(t *testing.T) {
	w := &traceWorld{t: t, names: map[string]string{}, ids: map[string]string{}, held: map[string]*Session{}}
	s := w.session(Header{ID: "s"})
	for _, name := range []string{"a", "b", "c"} {
		w.say(s, name)
	}
	user := openresponses.UserText
	w.add(s, "one", &CompactionEntry{FirstKept: w.ids["b"], Summary: user("one")})
	w.say(s, "d")
	two := w.add(s, "two", &CompactionEntry{FirstKept: w.ids["c"], Summary: user("two"), Request: summaryRequest(t, summaryPrompt, Omit{}, user("one"), user("b"))})
	if err := s.Verify(two); err != nil {
		t.Error(err)
	}
}

// TestSummaryRequestPresented: an item sent to the summariser in another
// form is what a presentation says, and the hash is of the items as the
// path holds them.
func TestSummaryRequestPresented(t *testing.T) {
	w := &traceWorld{t: t, names: map[string]string{}, ids: map[string]string{}, held: map[string]*Session{}}
	s := w.session(Header{ID: "s"})
	event := w.say(s, "event")
	w.add(s, "form", NewPresentation("harness", []string{event}, openresponses.Items{openresponses.UserText("framed")}))
	kept := w.say(s, "kept")
	fold := w.add(s, "fold", &CompactionEntry{FirstKept: kept, Summary: openresponses.UserText("sum"), Request: summaryRequest(t, summaryPrompt, Omit{}, openresponses.UserText("event"))})
	if err := s.Verify(fold); err != nil {
		t.Error(err)
	}
	sent, err := s.PresentedFor(fold)
	if err != nil {
		t.Fatal(err)
	}
	if got := texts(sent.Items); !reflect.DeepEqual(got, []string{"framed", summaryPrompt}) {
		t.Errorf("sent %q", got)
	}
}

// TestSummaryRequestMember: the member is taken by its form in a file of
// any minor, keeps what the format does not define in it, is kept as
// written in another form, and leaves the context hash alone.
func TestSummaryRequestMember(t *testing.T) {
	const entry = `"type":"compaction","first_kept":"%s","summary":{"type":"message","role":"user","content":[{"type":"input_text","text":"sum"}]},"config":{}`
	first := `"type":"item","item":{"type":"message","role":"user","content":[{"type":"input_text","text":"a"}]}`
	line := `{` + first + `,"parent":null,"ts":"2026-12-26T09:00:01Z"}`
	kept, _, err := EntryHashes([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]string{}
	for name, tt := range map[string]struct {
		member string
		typed  bool
	}{
		"none":            {"", false},
		"typed":           {`,"request":{"config":{"model":"m"},"request_hash":"sha256:x"}`, true},
		"an extra member": {`,"request":{"config":{"model":"m"},"acme:why":[1]}`, true},
		"no config":       {`,"request":{"items":[]}`, false},
		"a string":        {`,"request":"r"`, false},
	} {
		in, _ := hashedLines(t, "agentsession/0.27", first, strings.Replace(entry, "%s", kept, 1)+tt.member)
		s, err := Read(strings.NewReader(in))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		e, _ := s.Entry(s.Leaf())
		if got := e.(*CompactionEntry).Request != nil; got != tt.typed {
			t.Errorf("%s: typed %v, want %v", name, got, tt.typed)
		}
		back, err := MarshalEntry(e)
		if err != nil {
			t.Fatal(err)
		}
		if id, _, err := EntryHashes(back); err != nil || id != s.Leaf() {
			t.Errorf("%s: written back as another entry: %s", name, back)
		}
		if keys[name], err = s.ContextHash(s.Leaf()); err != nil {
			t.Fatal(err)
		}
		if tt.typed && keys[name] != keys["none"] && keys["none"] != "" {
			t.Errorf("%s: the member moves the context hash", name)
		}
	}
	if keys["typed"] != keys["none"] || keys["an extra member"] != keys["none"] {
		t.Errorf("context hashes %v", keys)
	}
	s := New(Header{})
	first, err = s.Append(NewItemEntry(openresponses.UserText("a")))
	if err != nil {
		t.Fatal(err)
	}
	for name, r := range map[string]*SummaryRequest{
		"parts":  {Config: Settings{InstructionsParts: []InstructionPart{{ID: "a", Text: "b"}}}},
		"a hole": {Items: openresponses.Items{nil}},
	} {
		if _, err := s.Append(&CompactionEntry{FirstKept: first, Summary: openresponses.UserText("s"), Request: r}); err == nil {
			t.Errorf("%s: appended", name)
		}
	}
}

// TestSummaryRequestRedacted: a rewrite reaches the prompt and removes the
// original's hash, a remap re-points the entries the omit names, and the
// hash the redacted session rebuilds verifies there.
func TestSummaryRequestRedacted(t *testing.T) {
	s, fold := foldWith(t, func(ids map[string]string) *SummaryRequest {
		return &SummaryRequest{
			Config:      Settings{Model: "m", Omit: Omit{Items: []string{ids["reasoning"]}, Images: &OmitImages{Before: ids["answer"], Placeholder: "[image]"}}},
			Items:       openresponses.Items{openresponses.UserText("keep the secret")},
			RequestHash: HashPrefix + "original",
		}
	})
	r := NewRewriter(func(in string) string { return strings.ReplaceAll(in, "secret", "[gone]") })
	out := New(Header{ID: "r"})
	ids := map[string]string{}
	for _, e := range s.Entries() {
		id := e.Base().ID
		w, err := r.Rewrite(e)
		if err != nil {
			t.Fatal(err)
		}
		to := func(id string) (string, bool) { return ids[id], ids[id] != "" }
		m, err := RemapRefs(w, Remap{Entry: func(_, id string) (string, bool) { return to(id) }, Bound: to})
		if err != nil {
			t.Fatal(err)
		}
		w = m.Entry
		w.Base().ID = ""
		if id == fold {
			req := w.(*CompactionEntry).Request
			if req.RequestHash != "" || req.Items[0].(*openresponses.Message).Text() != "keep the [gone]" {
				t.Errorf("rewritten request %+v", req)
			}
			if req.Config.Omit.Items[0] != ids[id0(s, 2)] || req.Config.Omit.Images.Before != ids[id0(s, 3)] {
				t.Errorf("omit %+v names no redacted entry", req.Config.Omit)
			}
			if req.RequestHash, err = out.SummaryHashFor("", w.(*CompactionEntry)); err != nil {
				t.Fatal(err)
			}
		}
		if ids[id], err = out.Append(w); err != nil {
			t.Fatal(err)
		}
	}
	if err := out.Verify(ids[fold]); err != nil {
		t.Error(err)
	}
}

func id0(s *Session, i int) string { return s.Entries()[i].Base().ID }
