package agentsession

import (
	"errors"
	"strings"
	"testing"

	"github.com/ChristopherDavenport/openresponses"
)

// TestIsErrorMember: MarkError and IsErrorOf round-trip, compose with
// interim and late in either order, and read false for anything else.
func TestIsErrorMember(t *testing.T) {
	plain := openresponses.NewFunctionCallOutput("c", "ok")
	if IsErrorOf(plain) {
		t.Error("IsErrorOf an output with no member")
	}
	if IsErrorOf(openresponses.UserText("hi")) {
		t.Error("IsErrorOf a message")
	}
	a := openresponses.NewFunctionCallOutput("c", "boom")
	MarkError(a)
	MarkLate(a, LateCompleted, "t1")
	b := openresponses.NewFunctionCallOutput("c", "boom")
	MarkLate(b, LateCompleted, "t1")
	MarkError(b)
	c := openresponses.NewFunctionCallOutput("c", "boom")
	MarkInterim(c, "t1")
	MarkError(c)
	for name, o := range map[string]*openresponses.FunctionCallOutput{"error then late": a, "late then error": b, "interim and error": c} {
		if !IsErrorOf(o) {
			t.Errorf("%s: IsErrorOf = false", name)
		}
		e := NewItemEntry(o)
		e.ID, e.Timestamp = "x", fixedTime
		data, err := MarshalEntry(e)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), `"`+MemberIsError+`":true`) {
			t.Errorf("%s: %s lacks is_error true", name, data)
		}
		back, err := UnmarshalEntry(data)
		if err != nil {
			t.Fatal(err)
		}
		if !IsErrorOf(back.(*ItemEntry).Item) || back.(*ItemEntry).Unknown != nil {
			t.Errorf("%s: read back lost the member", name)
		}
	}
	if l, ok := LateOf(a); !ok || l.Status != LateCompleted {
		t.Error("an error result is late and completed at once")
	}
	if _, ok := InterimOf(c); !ok {
		t.Error("InterimOf lost beside is_error")
	}
	// It is part of the item, so of its hash.
	p := NewItemEntry(openresponses.NewFunctionCallOutput("c", "boom"))
	q := NewItemEntry(func() openresponses.Item {
		o := openresponses.NewFunctionCallOutput("c", "boom")
		MarkError(o)
		return o
	}())
	p.ID, q.ID, p.Timestamp, q.Timestamp = "x", "x", fixedTime, fixedTime
	pd, _ := MarshalEntry(p)
	qd, _ := MarshalEntry(q)
	ph, _, _ := EntryHashes(pd)
	qh, _, _ := EntryHashes(qd)
	if ph == qh {
		t.Error("is_error does not move the hash")
	}
}

// TestIsErrorForm: false reads as absent and is allowed; a value that is
// no boolean, or the member on an item that is no output, is refused on
// append and reported by the checker with ErrBadIsError.
func TestIsErrorForm(t *testing.T) {
	outJSON := `"item":{"type":"function_call_output","call_id":"call_build","output":"x"`
	msgJSON := `"item":{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]`
	for name, tt := range map[string]struct {
		body  string
		valid bool
		isErr bool
	}{
		"true":         {outJSON + `,"` + MemberIsError + `":true}`, true, true},
		"false":        {outJSON + `,"` + MemberIsError + `":false}`, true, false},
		"string":       {outJSON + `,"` + MemberIsError + `":"true"}`, false, false},
		"number":       {outJSON + `,"` + MemberIsError + `":1}`, false, false},
		"object":       {outJSON + `,"` + MemberIsError + `":{}}`, false, false},
		"null":         {outJSON + `,"` + MemberIsError + `":null}`, false, false},
		"on a message": {msgJSON + `,"` + MemberIsError + `":true}`, false, false},
	} {
		line := `{"type":"item","id":"x","parent":null,"ts":"2026-12-18T10:00:00Z",` + tt.body + `}`
		got, err := UnmarshalEntry([]byte(line))
		if err != nil {
			t.Fatalf("%s: read failed: %v", name, err)
		}
		if IsErrorOf(got.(*ItemEntry).Item) != tt.isErr {
			t.Errorf("%s: IsErrorOf = %v", name, !tt.isErr)
		}
		got.(*ItemEntry).ID, got.(*ItemEntry).Parent = "", ""
		_, err = New(Header{}).Append(got)
		if (err == nil) != tt.valid || (!tt.valid && !errors.Is(err, ErrBadIsError)) {
			t.Errorf("%s: Append = %v, valid %v", name, err, tt.valid)
		}
		in, _ := hashedLines(t, Format, `"type":"item","item":{"type":"function_call","id":"fc","call_id":"call_build","name":"b","arguments":"{}"}`, `"type":"item",`+tt.body)
		sess, err := Read(strings.NewReader(in))
		if err != nil {
			t.Fatalf("%s: Read: %v", name, err)
		}
		verr := sess.VerifyRecords(sess.Leaf())
		// The file declares no dispatch, so only this error is at issue.
		if errors.Is(verr, ErrBadIsError) == tt.valid {
			t.Errorf("%s: VerifyRecords = %v, valid %v", name, verr, tt.valid)
		}
	}
}

// TestIsErrorSession: an inline error output and an error late output
// verify clean and survive a write and read.
func TestIsErrorSession(t *testing.T) {
	s, must, say := fixtureSession(t, Header{ID: "01995b2a-0000-7000-8000-0000000000f7"}, "2026-12-18T09:00:00Z")
	must(NewItemEntry(openresponses.UserText("Run both.")))
	callTurn(t, s, must, "resp_1",
		&openresponses.FunctionCall{ID: "fc_1", Status: "completed", CallID: "call_a", Name: "a", Arguments: "{}"})
	inline := openresponses.NewFunctionCallOutput("call_a", "a: no such file")
	MarkError(inline)
	inlineID := must(NewItemEntry(inline))
	must(NewItemEntry(&openresponses.FunctionCall{ID: "fc_2", Status: "completed", CallID: "call_build", Name: "build", Arguments: "{}"}))
	interim := openresponses.NewFunctionCallOutput("call_build", "started")
	MarkInterim(interim, "t1")
	must(NewItemEntry(interim))
	say("resp_2", "Both are under way.")
	late := openresponses.NewFunctionCallOutput("call_build", "build: 3 errors")
	MarkLate(late, LateCompleted, "t1")
	MarkError(late)
	e := NewItemEntry(late)
	e.Source = NewCalleeTrigger("call_build", "t1")
	lateID := must(e)
	if err := s.VerifyRecords(s.Leaf()); err != nil {
		t.Fatalf("VerifyRecords: %v", err)
	}
	back := reread(t, s)
	if err := back.VerifyRecords(back.Leaf()); err != nil {
		t.Fatalf("VerifyRecords after reread: %v", err)
	}
	for _, id := range []string{inlineID, lateID} {
		en, ok := back.Entry(id)
		if !ok {
			t.Fatalf("%s missing", id)
		}
		if !IsErrorOf(en.(*ItemEntry).Item) {
			t.Errorf("%s lost is_error", id)
		}
	}
}
