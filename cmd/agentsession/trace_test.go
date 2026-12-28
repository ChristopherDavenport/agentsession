package main

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ChristopherDavenport/agentsession"
	"github.com/ChristopherDavenport/agentsession/cas"
	"github.com/ChristopherDavenport/openresponses"
)

// TestTrace: trace prints one line an edge, indented by depth, from the
// leaf or the entry named, through the store that holds the sessions.
func TestTrace(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	root := filepath.Join(tmp, "cas")
	st, err := cas.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	add := func(session string, e agentsession.Entry) string {
		t.Helper()
		id, err := st.Append(ctx, session, e)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	for _, id := range []string{"parent", "child"} {
		if _, err := st.Create(ctx, agentsession.Header{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	answer := add("child", &agentsession.ResponseEntry{ResponseID: "r"})
	call := func(id string) {
		add("parent", agentsession.NewItemEntry(&openresponses.FunctionCall{CallID: id, Name: "agent", Arguments: "{}"}))
	}
	call("k1")
	add("parent", agentsession.NewSubsessionLink("child", "k1"))
	out := agentsession.NewItemEntry(openresponses.NewFunctionCallOutput("k1", "done"))
	out.Parents = []agentsession.EntryRef{{Session: "child", Entry: answer}}
	first := add("parent", out)
	call("k2")
	add("parent", agentsession.NewCalleeSubsessionLink("k2", agentsession.Callee{URL: "https://x", Task: "t"}))
	claim := add("parent", &agentsession.CustomEntry{NS: "acme:claim", CallID: "k2"})
	second := add("parent", agentsession.NewItemEntry(openresponses.NewFunctionCallOutput("k2", "done")))
	projected, err := st.ProjectDir(ctx, filepath.Join(tmp, "projected"), "parent")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	toChild := "  " + shortID(first) + " parents via \"k1\" -> child " + shortID(answer)
	const requests = "  | requests: 0 verified, 1 without hash, 0 failed\n"
	const elsewhere = "  STOP delegated session held in another system\n"
	tests := []struct {
		name   string
		args   []string
		code   int
		stdout string
	}{
		{"the leaf", []string{root, "parent"}, 0, "parent " + shortID(second) + "\n" +
			"  " + shortID(second) + " subsession via \"k2\" at \"https://x\" task \"t\"" + elsewhere +
			toChild + "\n"},
		{"a claim", []string{root, "parent", "-claims", "acme:claim"}, 0, "parent " + shortID(second) + "\n" +
			"  " + shortID(claim) + " claim via \"k2\" at \"https://x\" task \"t\"  STOP claimed, not verified\n" +
			toChild + "\n"},
		{"an entry", []string{root, "parent", shortID(first)}, 0, "parent " + shortID(first) + "\n" + toChild + "\n"},
		{"its requests", []string{root, "parent", shortID(first), "-requests"}, 0, "parent " + shortID(first) + "\n" + toChild + "\n" + requests},
		{"a file alone", []string{projected, shortID(first)}, 0, "parent " + shortID(first) + "\n" + toChild + "  STOP no such session: child\n"},
		{"no such entry", []string{root, "parent", "zz"}, 1, ""},
		{"no session", []string{root}, 2, ""},
		{"no arguments", nil, 2, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(append([]string{"trace"}, tt.args...), &stdout, &stderr); code != tt.code {
				t.Fatalf("exit %d, want %d: %s", code, tt.code, stderr.String())
			}
			if got := stdout.String(); got != tt.stdout {
				t.Errorf("stdout\n%swant\n%s", got, tt.stdout)
			}
		})
	}
}

// TestTraceQuotes: nothing another system chose writes a line of its own
// or reaches the terminal as a control sequence, and a claim is cut.
func TestTraceQuotes(t *testing.T) {
	const evil = "x\n  forged -> ours\x1b[2J"
	long := strings.Repeat("a", 500)
	link := &agentsession.LinkEntry{URL: "https://" + evil, Task: evil, Context: evil, CallID: evil}
	for name, st := range map[string]agentsession.TraceStep{
		"a link's url, task, context and call": {Depth: 1, Edge: "peer", Link: link, CallID: evil, Err: agentsession.ErrChildElsewhere},
		"a claim":                              {Depth: 1, Edge: agentsession.TraceClaim, Session: evil, Point: evil, Err: agentsession.ErrClaimed},
		"a claim like a hash":                  {Depth: 1, Edge: agentsession.TraceClaim, Session: long, Point: agentsession.HashPrefix + evil + long, Err: agentsession.ErrClaimed},
		"a session and an entry":               {Depth: 1, Edge: "parents", Entry: evil, Session: evil, Point: agentsession.HashPrefix + evil + long},
		"a reason":                             {Depth: 1, Edge: "parents", Err: fmt.Errorf("%w: %s", agentsession.ErrNoSession, evil)},
	} {
		var out bytes.Buffer
		printStep(&out, st)
		line := out.String()
		if strings.Count(line, "\n") != 1 || !strings.HasSuffix(line, "\n") || strings.ContainsRune(line, 0x1b) {
			t.Errorf("%s prints %q", name, line)
		}
		if len(line) > 500 {
			t.Errorf("%s prints %d bytes", name, len(line))
		}
	}
	// The text itself is kept, escaped, for each of a link's members.
	var out bytes.Buffer
	printStep(&out, agentsession.TraceStep{Depth: 1, Edge: "peer", Link: link, CallID: evil})
	if n := strings.Count(out.String(), `x\n  forged -> ours\x1b[2J`); n != 4 {
		t.Errorf("the line holds the text %d times, want 4: %s", n, out.String())
	}
}

// TestTraceRequests: each request on the way is checked once, the one
// that made an output item among them, though its response is written
// after the item, and one that does not match says so.
func TestTraceRequests(t *testing.T) {
	s := agentsession.New(agentsession.Header{ID: "s"})
	add := func(e agentsession.Entry) string {
		t.Helper()
		id, err := s.Append(e)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	add(agentsession.NewItemEntry(openresponses.UserText("ask")))
	respond := func(name string, hash func(*agentsession.ResponseEntry)) (item, response string) {
		out := agentsession.NewItemEntry(openresponses.AssistantText(name))
		out.ResponseID = name
		item = add(out)
		r := &agentsession.ResponseEntry{ResponseID: name}
		hash(r)
		return item, add(r)
	}
	respond("good", func(r *agentsession.ResponseEntry) {
		h, err := s.RequestHashFor("", r)
		if err != nil {
			t.Fatal(err)
		}
		r.RequestHash = h
	})
	respond("bare", func(*agentsession.ResponseEntry) {})
	item, bad := respond("bad", func(r *agentsession.ResponseEntry) {
		r.RequestHash = agentsession.HashPrefix + strings.Repeat("0", 64)
	})
	respond("after", func(*agentsession.ResponseEntry) {})

	checked := map[string]bool{}
	var out bytes.Buffer
	st := agentsession.TraceStep{Session: "s", Point: item}
	printRequests(&out, s, st, checked)
	want := "| requests: 1 verified, 1 without hash, 1 failed\n|   " + shortID(bad) + "  request hash mismatch: "
	if !strings.HasPrefix(out.String(), want) {
		t.Errorf("requests:\n%swant\n%s", out.String(), want)
	}
	out.Reset()
	if printRequests(&out, s, st, checked); out.Len() != 0 {
		t.Errorf("a second time: %s", out.String())
	}
}
