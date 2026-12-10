package agentsession

import (
	"fmt"
	"testing"

	"github.com/ChristopherDavenport/openresponses"
)

// TestSubsessionAttemptID: the first attempt's session is the call's,
// and each later attempt's is derived over the call and its number
// (RFC 0001, Header), so no two attempts and no other call share one.
func TestSubsessionAttemptID(t *testing.T) {
	const parent, call = "01900000-0000-7000-8000-000000000001", "call_1"
	if got := SubsessionAttemptID(parent, call, 0); got != SubsessionID(parent, call) {
		t.Errorf("attempt 0 = %s, want the call's own %s", got, SubsessionID(parent, call))
	}
	if got := SubsessionAttemptID(parent, call, -1); got != SubsessionID(parent, call) {
		t.Errorf("attempt -1 = %s, want the call's own", got)
	}
	// The name the format gives: "<parent>/<call_id>/<n>".
	if got, want := SubsessionAttemptID(parent, call, 2), uuidv5(parent+"/"+call+"/2"); got != want {
		t.Errorf("attempt 2 = %s, want %s", got, want)
	}
	seen := map[string]string{}
	for _, c := range []string{"call_1", "call_1/1", "call_2"} {
		for n := 0; n < 3; n++ {
			id := SubsessionAttemptID(parent, c, n)
			name := fmt.Sprintf("%s attempt %d", c, n)
			// "call_1" attempt 1 and "call_1/1" attempt 0 are one
			// name; a call_id holds no '/' in any provider's form.
			if other, ok := seen[id]; ok && !(c == "call_1/1" && n == 0) {
				t.Errorf("%s and %s share %s", name, other, id)
			}
			seen[id] = name
		}
	}
}

// forkedCost builds a parent that made one model call, then a response
// that made a task call, and children of that call that are forks at
// the entry before that response, each with usage of its own. It
// returns the parent, the resolver and the children by ID.
func forkedCost(t *testing.T) (*Session, func(string) (*Session, error), map[string]*Session) {
	t.Helper()
	add := func(s *Session, e Entry) string {
		t.Helper()
		id, err := s.Append(e)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	usage := func(n int) *openresponses.Usage { return &openresponses.Usage{InputTokens: n, TotalTokens: n} }
	parent := New(Header{ID: "parent"})
	add(parent, &ConfigEntry{Model: "m"})
	add(parent, NewItemEntry(openresponses.UserText("hello")))
	add(parent, &ItemEntry{Item: openresponses.AssistantText("hi"), ResponseID: "p1"})
	add(parent, &ResponseEntry{ResponseID: "p1", Usage: usage(100)})
	base := add(parent, NewItemEntry(openresponses.UserText("go")))
	call := add(parent, &ItemEntry{Item: &openresponses.FunctionCall{CallID: "call_1", Name: "fork", Arguments: `{}`}, ResponseID: "p2"})
	add(parent, &ResponseEntry{ResponseID: "p2", Usage: usage(200)})

	sessions := map[string]*Session{}
	// Two attempts of the one call, each a fork at the one base.
	var last *Session
	for n, own := range []int{1000, 2000} {
		id := SubsessionAttemptID("parent", "call_1", n)
		child, err := Fork(parent, base, Header{ID: id, ParentSession: "parent", Base: base, SpawnedBy: "call_1"})
		if err != nil {
			t.Fatal(err)
		}
		add(child, NewItemEntry(openresponses.UserText("the brief")))
		add(child, &ItemEntry{Item: openresponses.AssistantText("done"), ResponseID: fmt.Sprintf("c%d", n)})
		add(child, &ResponseEntry{ResponseID: fmt.Sprintf("c%d", n), Usage: usage(own)})
		sessions[id] = child
		add(parent, NewSubsessionLink(id, "call_1"))
		last = child
	}
	// The second attempt forked itself: a fork of a fork, whose prefix
	// is the parent's and what the attempt wrote before the base.
	gbase := last.Leaf()
	grand, err := Fork(last, gbase, Header{ID: "grand", ParentSession: last.ID(), Base: gbase, SpawnedBy: "call_g"})
	if err != nil {
		t.Fatal(err)
	}
	add(grand, NewItemEntry(openresponses.UserText("further")))
	add(grand, &ResponseEntry{ResponseID: "g1", Usage: usage(30000)})
	sessions["grand"] = grand
	gcall := add(last, &ItemEntry{Item: &openresponses.FunctionCall{CallID: "call_g", Name: "fork", Arguments: `{}`}, ResponseID: "c9"})
	add(last, &ResponseEntry{ResponseID: "c9", Usage: usage(4000)})
	add(last, NewSubsessionLink("grand", "call_g"))
	add(last, NewDispatch("call_g", gcall))
	gout := NewItemEntry(openresponses.NewFunctionCallOutput("call_g", "further done"))
	gout.Parents = []EntryRef{{Session: "grand", Entry: grand.Leaf()}}
	add(last, gout)

	add(parent, NewDispatch("call_1", call))
	out := NewItemEntry(openresponses.NewFunctionCallOutput("call_1", "done"))
	out.Parents = []EntryRef{{Session: last.ID(), Entry: last.Leaf()}}
	add(parent, out)
	return parent, func(id string) (*Session, error) { return sessions[id], nil }, sessions
}

// TestDelegatedCountsAnEntryOnce: a child with a base opens with a
// prefix of its parent's entries, and since 0.24 a reader counts each
// entry once across the path and the sessions it delegated to (RFC
// 0001, link, Cost across sessions): the prefix's model calls are the
// path's, not each child's again, two attempts of one call are each
// counted for what they wrote, and a fork of a fork leaves out its
// parent's entries as its parent leaves out the path's.
func TestDelegatedCountsAnEntryOnce(t *testing.T) {
	parent, resolve, sessions := forkedCost(t)
	if err := parent.VerifyLinks(resolve); err != nil {
		t.Errorf("VerifyLinks: two links of one call_id, each naming an attempt: %v", err)
	}
	path := parent.Path(parent.Leaf())
	tokens := func(calls []ModelCall) (n int) {
		for _, c := range calls {
			n += c.Usage.InputTokens
		}
		return n
	}
	if got := tokens(ModelCalls(path)); got != 300 {
		t.Fatalf("the path's own calls hold %d tokens, want 300", got)
	}
	children, unread := DelegatedWork(path, resolve)
	if len(unread) != 0 || len(children) != 2 {
		t.Fatalf("children %+v, unread %+v", children, unread)
	}
	first, second := children[0], children[1]
	if first.Session != SubsessionAttemptID("parent", "call_1", 0) || second.Session != SubsessionAttemptID("parent", "call_1", 1) {
		t.Fatalf("children are %s and %s, want the two attempts in order", first.Session, second.Session)
	}
	// The first attempt, which no output names, is counted at its
	// resume leaf; the second at the leaf the output names.
	if len(first.Leaves) != 1 || first.Leaves[0].Named || len(second.Leaves) != 1 || !second.Leaves[0].Named {
		t.Errorf("leaves %+v and %+v", first.Leaves, second.Leaves)
	}
	if got := tokens(first.Calls); got != 1000 {
		t.Errorf("the first attempt is counted for %d tokens, want its own 1000 and none of the prefix's 100", got)
	}
	// The second attempt's own calls, 2000 and 4000, to the leaf the
	// output names, and none of the prefix's.
	if got := tokens(second.Calls); got != 6000 {
		t.Errorf("the second attempt is counted for %d tokens, want its own 6000", got)
	}
	// Its fork leaves out what the attempt and the parent wrote.
	if len(second.Children) != 1 || second.Children[0].Session != "grand" {
		t.Fatalf("the second attempt's children: %+v", second.Children)
	}
	if got := tokens(second.Children[0].Calls); got != 30000 {
		t.Errorf("the fork of the fork is counted for %d tokens, want its own 30000", got)
	}
	// Every entry once: 300 on the path, 1000, 6000 and 30000.
	total := tokens(ModelCalls(path)) + tokens(first.Calls) + tokens(second.Calls) + tokens(second.Children[0].Calls)
	if total != 37300 {
		t.Errorf("the path and its delegated work hold %d tokens, want 37300", total)
	}

	// Read from the second attempt's own path, the prefix is the
	// path's and its fork is still counted for its own alone.
	att := sessions[second.Session]
	own, unread := DelegatedWork(att.Path(att.Leaf()), resolve)
	if len(unread) != 0 || len(own) != 1 || own[0].Session != "grand" {
		t.Fatalf("the attempt's children %+v, unread %+v", own, unread)
	}
	if got := tokens(ModelCalls(att.Path(att.Leaf()))) + tokens(own[0].Calls); got != 36100 {
		t.Errorf("the attempt and its delegated work hold %d tokens, want 36100", got)
	}
}

// TestDelegatedCountsANestedForkOnce: a fork of a fork reached from
// the root is counted after its parent, and leaves out the root's
// entries and its parent's, each of which was counted where it was
// written.
func TestDelegatedCountsANestedForkOnce(t *testing.T) {
	add := func(s *Session, e Entry) string {
		t.Helper()
		id, err := s.Append(e)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	usage := func(n int) *openresponses.Usage { return &openresponses.Usage{InputTokens: n, TotalTokens: n} }
	root := New(Header{ID: "root"})
	add(root, &ConfigEntry{Model: "m"})
	add(root, &ResponseEntry{ResponseID: "r1", Usage: usage(1)})
	base := root.Leaf()

	child, err := Fork(root, base, Header{ID: "child", ParentSession: "root", Base: base, SpawnedBy: "call_c"})
	if err != nil {
		t.Fatal(err)
	}
	add(child, &ResponseEntry{ResponseID: "c1", Usage: usage(10)})
	cbase := child.Leaf()
	grand, err := Fork(child, cbase, Header{ID: "grand", ParentSession: "child", Base: cbase, SpawnedBy: "call_g"})
	if err != nil {
		t.Fatal(err)
	}
	add(grand, &ResponseEntry{ResponseID: "g1", Usage: usage(100)})
	add(child, NewSubsessionLink("grand", "call_g"))
	add(child, &ResponseEntry{ResponseID: "c2", Usage: usage(20)})
	add(root, NewSubsessionLink("child", "call_c"))

	sessions := map[string]*Session{"child": child, "grand": grand}
	children, unread := DelegatedWork(root.Path(root.Leaf()), func(id string) (*Session, error) { return sessions[id], nil })
	if len(unread) != 0 || len(children) != 1 || len(children[0].Children) != 1 {
		t.Fatalf("children %+v, unread %+v", children, unread)
	}
	sum := func(calls []ModelCall) (n int) {
		for _, c := range calls {
			n += c.Usage.InputTokens
		}
		return n
	}
	if got := sum(children[0].Calls); got != 30 {
		t.Errorf("the child is counted for %d tokens, want its own 30", got)
	}
	if got := sum(children[0].Children[0].Calls); got != 100 {
		t.Errorf("the fork of the fork is counted for %d tokens, want its own 100", got)
	}
}
