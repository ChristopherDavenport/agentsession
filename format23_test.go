package agentsession

import (
	"errors"
	"strings"
	"testing"

	"github.com/ChristopherDavenport/openresponses"
)

// TestCalleeTrigger: an input whose trigger has the kind callee names,
// by its ref, a function call before it on its path (RFC 0001, queued,
// since 0.23), as an item's source, a queued entry's trigger or a run
// start's; one naming no call, or a call after it, is reported.
func TestCalleeTrigger(t *testing.T) {
	call := `"type":"item","item":{"type":"function_call","id":"fc","call_id":"c1","name":"bash","arguments":"{}"}`
	msg := `"item":{"type":"message","role":"user","content":[{"type":"input_text","text":"[task t1 completed] ok"}]}`
	late := func(ref string) string {
		return `"type":"item",` + msg + `,"source":{"kind":"callee","ref":"` + ref + `","task":"t1"}`
	}
	queued := func(ref string) string {
		return `"type":"queued",` + msg + `,"mode":"steer","deliver":true,"trigger":{"kind":"callee","ref":"` + ref + `"}`
	}
	start := func(ref string) string {
		return `"type":"run","run_id":"r2","phase":"start","source":"input","trigger":{"kind":"callee","ref":"` + ref + `"}`
	}
	for name, tt := range map[string]struct {
		bodies []string
		want   error
	}{
		"item names the call":     {[]string{call, late("c1")}, nil},
		"item names no call":      {[]string{call, late("c9")}, ErrBadCalleeRef},
		"item before the call":    {[]string{late("c1"), call}, ErrBadCalleeRef},
		"queued names the call":   {[]string{call, queued("c1")}, nil},
		"queued names no call":    {[]string{call, queued("c9")}, ErrBadCalleeRef},
		"run start names no call": {[]string{call, start("c9")}, ErrBadCalleeRef},
		"another kind, any ref":   {[]string{call, `"type":"item",` + msg + `,"source":{"kind":"cron","ref":"c9"}`}, nil},
	} {
		in, _ := hashedLines(t, Format, tt.bodies...)
		s, err := Read(strings.NewReader(in))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := s.VerifyRecords(s.Leaf()); !errors.Is(err, tt.want) {
			t.Errorf("%s: VerifyRecords = %v, want %v", name, err, tt.want)
		}
	}
}

// TestNewCalleeTrigger: the helper writes kind, ref and task, reads the
// task back, and a message carrying it is never the person's words.
func TestNewCalleeTrigger(t *testing.T) {
	tr := NewCalleeTrigger("c1", "t1")
	b, err := tr.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"kind":"callee","ref":"c1","task":"t1"}`; got != want {
		t.Errorf("trigger = %s, want %s", got, want)
	}
	if tr.CalleeTask() != "t1" || NewCalleeTrigger("c1", "").CalleeTask() != "" || (&Trigger{Kind: "cron"}).CalleeTask() != "" {
		t.Error("CalleeTask")
	}
	item := NewItemEntry(openresponses.UserText("[task t1 completed] ok"))
	item.Source = tr
	if WordsOf(item) != WordsComposed {
		t.Errorf("WordsOf = %v, want WordsComposed", WordsOf(item))
	}
}

// TestCalleeTriggerRewrite: a rewrite keeps the kind callee as written,
// and its ref with the call IDs, while another kind's ref is text.
func TestCalleeTriggerRewrite(t *testing.T) {
	for _, tt := range []struct {
		kind, wantKind, wantRef string
	}{{TriggerCallee, TriggerCallee, "call-secret"}, {"callee-ish", "callee-ish", "call-[X]"}} {
		e := &ItemEntry{Item: openresponses.UserText("result"), Source: &Trigger{Kind: tt.kind, Ref: "call-secret"}}
		e.ID = "x"
		out, err := RewriteStrings(e, func(s string) string { return strings.ReplaceAll(s, "secret", "[X]") })
		if err != nil {
			t.Fatal(err)
		}
		if src := out.(*ItemEntry).Source; src.Kind != tt.wantKind || src.Ref != tt.wantRef {
			t.Errorf("kind %s: rewritten to %s %s, want %s %s", tt.kind, src.Kind, src.Ref, tt.wantKind, tt.wantRef)
		}
	}
}
