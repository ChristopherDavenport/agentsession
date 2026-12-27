package main

import (
	"bytes"
	"context"
	"path/filepath"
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

	toChild := "  " + shortID(first) + " parents via k1 -> child " + shortID(answer)
	const requests = "  1 request(s): 0 verified, 1 without hash, 0 failed\n"
	tests := []struct {
		name   string
		args   []string
		code   int
		stdout string
	}{
		{"the leaf", []string{root, "parent"}, 0, "parent " + shortID(second) + "\n" +
			"  " + shortID(second) + " subsession via k2 at https://x task t -> - -  STOP done in another system, which published no session\n" +
			toChild + requests},
		{"a claim", []string{root, "parent", "-claims", "acme:claim"}, 0, "parent " + shortID(second) + "\n" +
			"  " + shortID(claim) + " claim via k2 at https://x task t -> - -  STOP claimed, not verified\n" +
			toChild + requests},
		{"an entry", []string{root, "parent", shortID(first)}, 0, "parent " + shortID(first) + "\n" + toChild + requests},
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
