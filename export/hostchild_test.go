package export

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ChristopherDavenport/agentsession"
	"github.com/ChristopherDavenport/agentsession/atif"
	"github.com/ChristopherDavenport/openresponses"
)

// TestHostChildCost: a host-started child is counted for its work after
// the answer a parents names, and the notes say it was counted at a
// resume leaf only when nothing names an entry of it.
func TestHostChildCost(t *testing.T) {
	usage := &openresponses.Usage{InputTokens: 1, TotalTokens: 1}
	for _, named := range []bool{true, false} {
		child := agentsession.New(agentsession.Header{ID: "c"})
		parent := agentsession.New(agentsession.Header{ID: "p"})
		add := func(s *agentsession.Session, e agentsession.Entry) string {
			t.Helper()
			id, err := s.Append(e)
			if err != nil {
				t.Fatal(err)
			}
			return id
		}
		answer := add(child, &agentsession.ResponseEntry{ResponseID: "r1", Model: "m", Usage: usage})
		add(child, &agentsession.ResponseEntry{ResponseID: "r2", Model: "m", Usage: usage})
		add(parent, &agentsession.ResponseEntry{ResponseID: "p1", Model: "m", Usage: usage})
		add(parent, agentsession.NewSpawnLink("c", "sp"))
		note := agentsession.NewItemEntry(openresponses.UserText("answer"))
		if named {
			note.Parents = []agentsession.EntryRef{{Session: "c", Entry: answer}}
		}
		add(parent, note)
		for tr, err := range Trajectories(parent) {
			if err != nil {
				t.Fatal(err)
			}
			doc, err := ToATIF(tr, Options{
				Cost:        func(string, openresponses.Usage) (float64, bool) { return 1, true },
				Subsessions: func(string) (*agentsession.Session, error) { return child, nil },
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := *doc.FinalMetrics.TotalCostUSD; got != 3 {
				t.Errorf("named %v: cost %v, want 3, its own call and the child's two", named, got)
			}
			if noted := strings.Contains(doc.Notes, "the leaf a resume takes"); noted == named {
				t.Errorf("named %v: notes %q", named, doc.Notes)
			}
		}
	}
}

// TestHostChildEmbedded: a host-started child is embedded at the path that
// holds the most of the entries its cost counts, each one named and the
// resume leaf, and the reference and the notes name the rest.
func TestHostChildEmbedded(t *testing.T) {
	add := func(s *agentsession.Session, e agentsession.Entry) string {
		t.Helper()
		id, err := s.Append(e)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	child := agentsession.New(agentsession.Header{ID: "c"})
	say := func(text string) string { return add(child, agentsession.NewItemEntry(openresponses.UserText(text))) }
	task := say("task")
	a1, a2 := say("a1"), say("a2")
	if err := child.Branch(task); err != nil {
		t.Fatal(err)
	}
	b1 := say("b1")
	end := say("end")
	tests := []struct {
		name    string
		named   []string
		unread  bool
		leaf    string
		isNamed any
		left    []string
		steps   int // of the embedded trajectory, 0 for none
	}{
		{"nothing named", nil, false, end, false, nil, 3},
		{"the work after the last answer", []string{task, b1}, false, end, false, nil, 3},
		{"the resume leaf named", []string{b1, end}, false, end, true, nil, 3},
		{"another branch with as many", []string{a1}, false, end, false, []string{a1}, 3},
		{"another branch with more", []string{a1, a2}, false, a2, true, []string{end}, 3},
		{"an entry the child does not hold", []string{"ghost"}, false, end, false, []string{"ghost"}, 3},
		{"a child not held", []string{a1, a2}, true, a2, true, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parent := agentsession.New(agentsession.Header{ID: "p"})
			add(parent, agentsession.NewSpawnLink("c", "sp"))
			for _, id := range append(tt.named, "") {
				note := agentsession.NewItemEntry(openresponses.UserText("note"))
				if id != "" {
					note.Parents = []agentsession.EntryRef{{Session: "c", Entry: id}}
				}
				add(parent, note)
			}
			tr, err := At(parent, parent.Leaf())
			if err != nil {
				t.Fatal(err)
			}
			doc, err := ToATIF(tr, Options{Subsessions: func(string) (*agentsession.Session, error) {
				if tt.unread {
					return nil, nil
				}
				return child, nil
			}})
			if err != nil {
				t.Fatal(err)
			}
			if err := doc.Validate(); err != nil {
				t.Fatal(err)
			}
			as := doc.Steps[0].Extra[ExtraAgentSession].(map[string]any)
			ref := as["subsessions"].([]any)[0].(map[string]any)["subagent_trajectory_ref"].(atif.SubagentTrajectoryRef)
			left, _ := ref.Extra["child_leaves_left_out"].([]string)
			if ref.Extra["child_leaf"] != tt.leaf || ref.Extra["child_leaf_named"] != tt.isNamed || !reflect.DeepEqual(left, tt.left) {
				t.Errorf("reference %v, want leaf %s, named %v, left out %v", ref.Extra, tt.leaf, tt.isNamed, tt.left)
			}
			steps := 0
			for _, sub := range doc.SubagentTrajectories {
				steps += len(sub.Steps)
			}
			if steps != tt.steps {
				t.Errorf("%d steps embedded, want %d", steps, tt.steps)
			}
			if noted := strings.Contains(doc.Notes, "child_leaves_left_out"); noted != (tt.left != nil) {
				t.Errorf("notes %q", doc.Notes)
			}
		})
	}
}

// TestSpawnLinkElsewhere: a spawn link with a url names a child in another
// system, so its session is not looked up: a session of ours with that ID
// is neither embedded nor referred to, and the link's record is kept.
func TestSpawnLinkElsewhere(t *testing.T) {
	parent := agentsession.New(agentsession.Header{ID: "p"})
	link := agentsession.NewSpawnLink("ours", "sp")
	link.URL = "https://x"
	for _, e := range []agentsession.Entry{link, agentsession.NewItemEntry(openresponses.UserText("note"))} {
		if _, err := parent.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	tr, err := At(parent, parent.Leaf())
	if err != nil {
		t.Fatal(err)
	}
	doc, err := ToATIF(tr, Options{Subsessions: func(id string) (*agentsession.Session, error) {
		t.Errorf("asked for %s", id)
		return nil, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	as := doc.Steps[0].Extra[ExtraAgentSession].(map[string]any)
	rec := as["subsessions"].([]any)[0].(map[string]any)
	if _, ok := rec["subagent_trajectory_ref"]; ok || rec["url"] != "https://x" || rec["session"] != "ours" || len(doc.SubagentTrajectories) != 0 {
		t.Errorf("record %v, %d embedded", rec, len(doc.SubagentTrajectories))
	}
}
