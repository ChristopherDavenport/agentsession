package export

import (
	"strings"
	"testing"

	"github.com/ChristopherDavenport/agentsession"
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
