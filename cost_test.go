package agentsession

import (
	"errors"
	"reflect"
	"testing"

	"github.com/ChristopherDavenport/openresponses"
)

// TestDelegatedHostGrandchild: a grandchild's entries are read from every
// path of the child that is counted, not from the first its link is on.
func TestDelegatedHostGrandchild(t *testing.T) {
	add := func(s *Session, e Entry) string {
		t.Helper()
		id, err := s.Append(e)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	response := func(id string) *ResponseEntry { return &ResponseEntry{ResponseID: id, Model: "m"} }
	grand := New(Header{ID: "g"})
	root := add(grand, NewItemEntry(openresponses.UserText("task")))
	aside := add(grand, response("aside"))
	if err := grand.Branch(root); err != nil {
		t.Fatal(err)
	}
	add(grand, response("main"))
	child := New(Header{ID: "c"})
	first := add(child, NewSpawnLink("g", "sg"))
	note := NewItemEntry(openresponses.UserText("told"))
	note.Parents = []EntryRef{{Session: "g", Entry: aside}}
	add(child, note)
	told := NewItemEntry(openresponses.UserText("answer"))
	told.Parents = []EntryRef{{Session: "c", Entry: first}}
	held := map[string]*Session{"c": child, "g": grand}
	work, unread := DelegatedWork([]Entry{NewSpawnLink("c", "sc"), told}, func(id string) (*Session, error) { return held[id], nil })
	if len(unread) != 0 || len(work) != 1 || len(work[0].Children) != 1 || len(work[0].Children[0].Calls) != 2 {
		t.Errorf("work %+v, unread %+v, want the grandchild counted on both branches", work, unread)
	}
}

// TestDelegatedHostChild: a child the host started is counted over every
// entry of it a parents after its link names and its resume leaf, each
// entry once; a call's own child to the leaf its output names alone (RFC
// 0001, link, Cost across sessions, since 0.27).
func TestDelegatedHostChild(t *testing.T) {
	add := func(s *Session, e Entry) string {
		t.Helper()
		id, err := s.Append(e)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	// turn appends an answer and the response that made it, which costs n,
	// and returns the answer's entry.
	turn := func(s *Session, id string, n int) string {
		out := NewItemEntry(openresponses.AssistantText(id))
		out.ResponseID = id
		answer := add(s, out)
		add(s, &ResponseEntry{ResponseID: id, Model: "m", Usage: &openresponses.Usage{InputTokens: n, TotalTokens: n}})
		return answer
	}
	spawn := NewSpawnLink("c", "sp")
	tests := []struct {
		name  string
		link  *LinkEntry
		child func(c *Session) (named []string) // the entries the parent names, one an answer
		want  int
		// leaves is Named for each leaf counted.
		leaves []bool
		unread int
	}{
		{"nothing named", spawn, func(c *Session) []string {
			turn(c, "r1", 1)
			turn(c, "r2", 10)
			return nil
		}, 11, []bool{false}, 0},
		{"many answers, and the response after the last", spawn, func(c *Session) []string {
			return []string{turn(c, "r1", 1), turn(c, "r2", 10), turn(c, "r3", 100)}
		}, 111, []bool{true, true, true, false}, 0},
		{"one answer, whose response is the leaf", spawn, func(c *Session) []string {
			return []string{turn(c, "r1", 1)}
		}, 1, []bool{true, false}, 0},
		{"the leaf itself named", spawn, func(c *Session) []string {
			turn(c, "r1", 1)
			return []string{c.Leaf()}
		}, 1, []bool{true}, 0},
		{"work after the last answer", spawn, func(c *Session) []string {
			a := turn(c, "r1", 1)
			turn(c, "r2", 10)
			return []string{a}
		}, 11, []bool{true, false}, 0},
		{"an answer on another branch", spawn, func(c *Session) []string {
			root := c.Leaf()
			turn(c, "r1", 1)
			a := turn(c, "r2", 10)
			if err := c.Branch(root); err != nil {
				t.Fatal(err)
			}
			turn(c, "r3", 100)
			return []string{a}
		}, 101, []bool{true, false}, 0},
		{"an entry the child does not hold", spawn, func(c *Session) []string {
			turn(c, "r1", 1)
			return []string{"ghost"}
		}, 1, []bool{false}, 1},
		{"a link from before spawn_id", &LinkEntry{Rel: RelSubsession, Session: "c"}, func(c *Session) []string {
			return []string{turn(c, "r1", 1), turn(c, "r2", 10)}
		}, 11, []bool{true, true, false}, 0},
		{"a call's own child", NewSubsessionLink("c", "k"), func(c *Session) []string {
			turn(c, "r1", 1)
			a := c.Leaf()
			turn(c, "r2", 10)
			return []string{a}
		}, 1, []bool{true}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			child := New(Header{ID: "c"})
			add(child, NewItemEntry(openresponses.UserText("task")))
			names := tt.child(child)
			// The path as a reader holds it: an append refuses the link
			// with neither member, which an earlier file may hold.
			var path []Entry
			if tt.link.CallID != "" {
				path = append(path, NewItemEntry(&openresponses.FunctionCall{CallID: tt.link.CallID, Name: "agent", Arguments: "{}"}))
			}
			path = append(path, tt.link)
			for _, name := range names {
				note := NewItemEntry(openresponses.UserText("answer " + name))
				if tt.link.CallID != "" {
					note = NewItemEntry(openresponses.NewFunctionCallOutput(tt.link.CallID, "answer"))
				}
				note.Parents = []EntryRef{{Session: "c", Entry: name}}
				path = append(path, note)
			}
			work, unread := DelegatedWork(path, func(string) (*Session, error) { return child, nil })
			if len(work) != 1 || len(unread) != tt.unread {
				t.Fatalf("work %+v, unread %+v", work, unread)
			}
			for _, u := range unread {
				if !errors.Is(u.Err, ErrChildNotFound) {
					t.Errorf("unread %v, want ErrChildNotFound", u.Err)
				}
			}
			total := 0
			for _, c := range work[0].Calls {
				total += c.Usage.InputTokens
			}
			var named []bool
			for _, l := range work[0].Leaves {
				named = append(named, l.Named)
			}
			if total != tt.want || !reflect.DeepEqual(named, tt.leaves) {
				t.Errorf("counted %d at %v, want %d at %v", total, named, tt.want, tt.leaves)
			}
		})
	}
}

// TestDelegatedClaimsASessionOfOurs: a link with a url names a callee in
// another system, so a session beside it is never looked up here, though
// one of ours has the ID; a link of the host's own to the same session
// still counts it (RFC 0001, link, Cost across sessions).
func TestDelegatedClaimsASessionOfOurs(t *testing.T) {
	ours := New(Header{ID: "ours"})
	if _, err := ours.Append(&ResponseEntry{ResponseID: "r", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	asked := 0
	resolve := func(string) (*Session, error) { asked++; return ours, nil }
	call := NewCalleeSubsessionLink("k", Callee{URL: "https://x", Task: "t", Session: "ours"})
	spawn := NewSpawnLink("ours", "sp")
	spawn.URL = "https://x"
	for name, link := range map[string]*LinkEntry{"a call's": call, "a spawn link": spawn} {
		asked = 0
		work, unread := DelegatedWork([]Entry{link, link}, resolve)
		if len(work) != 0 || asked != 0 || len(unread) != 1 || unread[0].Session != "ours" || !errors.Is(unread[0].Err, ErrChildElsewhere) {
			t.Errorf("%s: work %+v, unread %+v, asked %d times; want ErrChildElsewhere once and nothing asked", name, work, unread, asked)
		}
	}
	own := NewSpawnLink("ours", "sp")
	call.ID, own.ID = "call", "own"
	work, unread := DelegatedWork([]Entry{call, own}, resolve)
	if len(work) != 1 || len(work[0].Calls) != 1 || len(unread) != 1 {
		t.Errorf("beside the host's own link: work %+v, unread %+v", work, unread)
	}
}
