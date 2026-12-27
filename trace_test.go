package agentsession

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/ChristopherDavenport/openresponses"
)

// traceWorld is a set of small sessions whose entries a test names.
type traceWorld struct {
	t     *testing.T
	held  map[string]*Session
	names map[string]string // entry id -> its name
	ids   map[string]string // name -> entry id
}

func (w *traceWorld) session(h Header) *Session {
	s := New(h)
	w.held[h.ID] = s
	return s
}

func (w *traceWorld) add(s *Session, name string, e Entry) string {
	w.t.Helper()
	id, err := s.Append(e)
	if err != nil {
		w.t.Fatalf("%s: %v", name, err)
	}
	w.names[id], w.ids[name] = name, id
	return id
}

func (w *traceWorld) say(s *Session, name string) string {
	w.t.Helper()
	return w.add(s, name, NewItemEntry(openresponses.UserText(name)))
}

func (w *traceWorld) call(s *Session, call string) string {
	w.t.Helper()
	return w.add(s, call, NewItemEntry(&openresponses.FunctionCall{CallID: call, Name: "agent", Arguments: "{}"}))
}

func (w *traceWorld) output(s *Session, name, call string, parents ...EntryRef) string {
	w.t.Helper()
	e := NewItemEntry(openresponses.NewFunctionCallOutput(call, name))
	e.Parents = parents
	return w.add(s, name, e)
}

func (w *traceWorld) late(s *Session, name, call string, parents ...EntryRef) string {
	w.t.Helper()
	out := openresponses.NewFunctionCallOutput(call, name)
	MarkLate(out, LateCompleted, "")
	e := NewItemEntry(out)
	e.Source, e.Parents = NewCalleeTrigger(call, ""), parents
	return w.add(s, name, e)
}

var traceReasons = []error{ErrNothingPublished, ErrChildElsewhere, ErrNoSession, ErrNoPoint, ErrNoEntry, ErrNotTaken, ErrClaimed}

// render gives a step as "<depth> <entry> <edge> <session>/<point>", with
// "seen" or the reason it stops.
func (w *traceWorld) render(st TraceStep) string {
	name := func(id string) string {
		if n, ok := w.names[id]; ok {
			return n
		}
		return id
	}
	line := fmt.Sprintf("%d %s %s %s/%s", st.Depth, name(st.Entry), st.Edge, st.Session, name(st.Point))
	if st.Entry == "" {
		line = fmt.Sprintf("%d header %s %s/%s", st.Depth, st.Edge, st.Session, name(st.Point))
	}
	if st.Seen {
		line += " seen"
	}
	if st.Err != nil {
		for _, r := range traceReasons {
			if errors.Is(st.Err, r) {
				return line + " STOP " + strings.TrimPrefix(r.Error(), "agentsession: ")
			}
		}
		return line + " STOP " + st.Err.Error()
	}
	return line
}

// TestTrace: one small world for each edge and each reason a trail
// stops. Every world is traced from the leaf of the session "s".
func TestTrace(t *testing.T) {
	const (
		nothing   = " STOP done in another system, which published no session"
		elsewhere = " STOP delegated session held in another system"
		noSession = " STOP no such session"
		noPoint   = " STOP no point named in the session"
		noEntry   = " STOP no such entry"
		notTaken  = " STOP no output on the path is this callee's"
		claimed   = " STOP claimed, not verified"
	)
	remote := Callee{URL: "https://x", Task: "t", Context: "c"}
	tests := []struct {
		name  string
		build func(w *traceWorld, s *Session)
		want  []string
	}{
		{"nothing fed it", func(w *traceWorld, s *Session) { w.say(s, "a") }, nil},
		{"a subsession, by the output's parents", func(w *traceWorld, s *Session) {
			c := w.session(Header{ID: "c"})
			answer := w.say(c, "answer")
			w.say(c, "later")
			w.call(s, "k")
			w.add(s, "link", NewSubsessionLink("c", "k"))
			w.output(s, "out", "k", EntryRef{Session: "c", Entry: answer})
		}, []string{"1 out parents c/answer"}},
		{"a subsession with no point", func(w *traceWorld, s *Session) {
			w.say(w.session(Header{ID: "c"}), "answer")
			w.call(s, "k")
			w.add(s, "link", NewSubsessionLink("c", "k"))
			w.output(s, "out", "k")
		}, []string{"1 out subsession c/" + noPoint}},
		{"a session not held", func(w *traceWorld, s *Session) {
			w.call(s, "k")
			w.add(s, "link", NewSubsessionLink("gone", "k"))
			w.output(s, "out", "k")
		}, []string{"1 out subsession gone/" + noSession}},
		{"an entry not held", func(w *traceWorld, s *Session) {
			w.say(w.session(Header{ID: "c"}), "answer")
			w.call(s, "k")
			w.add(s, "link", NewSubsessionLink("c", "k"))
			w.output(s, "out", "k", EntryRef{Session: "c", Entry: "ghost"})
		}, []string{"1 out parents c/ghost" + noEntry}},
		{"another system that published nothing", func(w *traceWorld, s *Session) {
			w.call(s, "k")
			w.add(s, "link", NewCalleeSubsessionLink("k", remote))
			w.output(s, "out", "k")
		}, []string{"1 out subsession /" + nothing}},
		{"another system that names a session held here", func(w *traceWorld, s *Session) {
			w.say(w.session(Header{ID: "ours"}), "our words")
			c := remote
			c.Session = "ours"
			w.call(s, "k")
			w.add(s, "link", NewCalleeSubsessionLink("k", c))
			w.output(s, "out", "k")
		}, []string{"1 out subsession ours/" + elsewhere}},
		{"an agent of the host's: a spawn link, and a link a call", func(w *traceWorld, s *Session) {
			c := w.session(Header{ID: "c", ParentSession: "s", SpawnedBy: "sp"})
			w.say(c, "task")
			answer := w.say(c, "answer")
			w.add(s, "spawn", NewSpawnLink("c", "sp"))
			w.call(s, "k")
			w.add(s, "link", NewCalleeSubsessionLink("k", remote))
			w.output(s, "interim", "k")
			w.late(s, "late", "k", EntryRef{Session: "c", Entry: answer})
		}, []string{"1 late parents c/answer", "1 interim subsession /" + nothing}},
		{"an agent of the host's: the spawn link alone", func(w *traceWorld, s *Session) {
			w.say(w.session(Header{ID: "c", ParentSession: "s", SpawnedBy: "sp"}), "task")
			w.add(s, "spawn", NewSpawnLink("c", "sp"))
		}, []string{"1 spawn subsession c/" + noPoint}},
		{"a claim the writer kept", func(w *traceWorld, s *Session) {
			w.say(w.session(Header{ID: "ours"}), "our words")
			w.call(s, "k")
			w.add(s, "link", NewCalleeSubsessionLink("k", remote))
			w.add(s, "claim", &CustomEntry{NS: "acme:claim", CallID: "k", Data: json.RawMessage(`{"session":"ours","entry":"e"}`)})
			w.add(s, "other", &CustomEntry{NS: "acme:other", CallID: "k"})
			w.output(s, "out", "k")
		}, []string{"1 claim claim ours/e" + claimed}},
		{"a call still open", func(w *traceWorld, s *Session) {
			w.say(w.session(Header{ID: "c"}), "answer")
			w.call(s, "k")
			w.add(s, "link", NewSubsessionLink("c", "k"))
		}, []string{"1 link subsession c/" + notTaken}},
		{"a callee given up", func(w *traceWorld, s *Session) {
			w.call(s, "k")
			link := NewCalleeSubsessionLink("k", remote)
			w.add(s, "link", link)
			w.add(s, "notice", NewCancelSentLink(link))
			w.output(s, "out", "k")
		}, []string{"1 link subsession /" + notTaken}},
		{"a peer, by from_link", func(w *traceWorld, s *Session) {
			w.say(w.session(Header{ID: "c"}), "report")
			w.call(s, "k")
			link := w.add(s, "link", NewPeerLink("k", Callee{Session: "c"}))
			w.output(s, "ack", "k")
			e := NewItemEntry(openresponses.UserText("told"))
			e.FromLink, e.Parents = link, []EntryRef{{Session: "c", Entry: w.ids["report"]}}
			w.add(s, "told", e)
		}, []string{"1 told parents c/report", "1 ack peer c/" + noPoint}},
		{"a from_link that names no link", func(w *traceWorld, s *Session) {
			e := NewItemEntry(openresponses.UserText("told"))
			e.FromLink = "ghost"
			w.add(s, "told", e)
		}, []string{"1 told from_link s/ghost" + noEntry}},
		{"a callee trigger from before late outputs", func(w *traceWorld, s *Session) {
			w.call(s, "k")
			w.output(s, "ack", "k")
			w.add(s, "link", NewCalleeSubsessionLink("k", remote))
			e := NewItemEntry(openresponses.UserText("told"))
			e.Source = NewCalleeTrigger("k", "")
			w.add(s, "told", e)
		}, []string{"1 told subsession /" + nothing}},
		{"a judge, at its outcome", func(w *traceWorld, s *Session) {
			a := w.say(s, "a")
			j, err := Fork(s, a, Header{ID: "j"})
			if err != nil {
				w.t.Fatal(err)
			}
			w.held["j"] = j
			w.add(j, "verdict", NewOutcomeEntry("eval", a))
			w.say(j, "more")
			w.add(s, "judged", NewJudgedByLink("j", a))
		}, []string{"1 judged judged_by j/verdict", "2 header base s/a seen"}},
		{"a judge with no target", func(w *traceWorld, s *Session) {
			w.say(w.session(Header{ID: "j"}), "verdict")
			w.add(s, "judged", NewJudgedByLink("j", ""))
		}, []string{"1 judged judged_by j/" + noPoint}},
		{"a branch of this session", func(w *traceWorld, s *Session) {
			w.say(s, "a")
			w.call(s, "k")
			w.add(s, "link", NewSubsessionLink("gone", "k"))
			b := w.output(s, "b", "k")
			if err := s.Branch(w.ids["a"]); err != nil {
				w.t.Fatal(err)
			}
			e := NewItemEntry(openresponses.UserText("join"))
			e.Parents = []EntryRef{{Entry: b}}
			w.add(s, "join", e)
		}, []string{"1 join parents s/b", "2 b subsession gone/" + noSession}},
		{"a branch summary", func(w *traceWorld, s *Session) {
			a := w.say(s, "a")
			w.say(s, "left")
			if err := s.Branch(a); err != nil {
				w.t.Fatal(err)
			}
			w.add(s, "sum", &BranchSummaryEntry{From: w.ids["left"], Summary: openresponses.UserText("sum")})
		}, []string{"1 sum branch_summary s/left"}},
		{"what a compaction folded", func(w *traceWorld, s *Session) {
			w.call(s, "k")
			w.add(s, "link", NewCalleeSubsessionLink("k", remote))
			w.output(s, "out", "k")
			w.say(s, "kept")
			c, err := s.Compact(w.ids["kept"], openresponses.UserText("sum"))
			if err != nil {
				w.t.Fatal(err)
			}
			w.add(s, "fold", c)
		}, []string{"1 out subsession /" + nothing}},
		{"a copied conversation", func(w *traceWorld, s *Session) {
			o := w.session(Header{ID: "o"})
			for _, n := range []string{"one", "two", "three"} {
				id := w.say(o, n)
				e := NewItemEntry(openresponses.UserText(n))
				e.CopiedFrom = &CopiedFrom{Session: "o", Entry: id}
				w.add(s, n+"'", e)
			}
			for i, from := range []CopiedFrom{{Session: "o"}, {Session: "o"}, {Session: "gone", Entry: "x"}, {Session: "gone", Entry: "y"}} {
				e := NewItemEntry(openresponses.UserText("made"))
				e.CopiedFrom = &from
				w.add(s, fmt.Sprint("made", i), e)
			}
		}, []string{"1 made3 copied_from gone/y" + noSession, "1 made1 copied_from o/" + noPoint, "1 three' copied_from o/three"}},
		{"a child, traced by itself", func(w *traceWorld, s *Session) {
			p := w.session(Header{ID: "p"})
			w.say(p, "ask")
			w.call(p, "k")
			w.add(p, "link", NewSubsessionLink("s", "k"))
			w.say(p, "after")
			w.held["s"] = w.session(Header{ID: "s", ParentSession: "p", SpawnedBy: "k"})
			w.say(w.held["s"], "task")
		}, []string{"1 header parent_session p/link", "2 link subsession s/" + notTaken}},
		{"depth of two, a shared child and a cycle", func(w *traceWorld, s *Session) {
			w.say(s, "start")
			d := w.session(Header{ID: "d"})
			back := NewItemEntry(openresponses.UserText("back"))
			back.Parents = []EntryRef{{Session: "s", Entry: w.ids["start"]}}
			w.add(d, "back", back)
			c := w.session(Header{ID: "c"})
			w.call(c, "kd")
			w.add(c, "clink", NewSubsessionLink("d", "kd"))
			w.output(c, "cout", "kd", EntryRef{Session: "d", Entry: w.ids["back"]})
			for _, k := range []string{"k1", "k2"} {
				w.call(s, k)
				w.add(s, "link"+k, NewSubsessionLink("c", k))
				w.output(s, "out"+k, k, EntryRef{Session: "c", Entry: w.ids["cout"]})
			}
		}, []string{"1 outk2 parents c/cout", "2 cout parents d/back", "3 back parents s/start seen", "1 outk1 parents c/cout seen"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &traceWorld{t: t, held: map[string]*Session{}, names: map[string]string{}, ids: map[string]string{}}
			tt.build(w, w.session(Header{ID: "s"}))
			s := w.held["s"]
			steps, err := Trace(s, s.Leaf(), func(id string) (*Session, error) { return w.held[id], nil }, "acme:claim")
			if err != nil {
				t.Fatal(err)
			}
			if steps[0].Session != "s" || steps[0].Point != s.Leaf() || steps[0].Err != nil {
				t.Errorf("first step = %+v", steps[0])
			}
			var got []string
			for _, st := range steps[1:] {
				got = append(got, w.render(st))
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("trace\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(tt.want, "\n     "))
			}
		})
	}
}

// TestTraceFork: a fork's step to its origin is the header's base; what
// fed the prefix is read from the fork, which holds it, and a branch a
// prefix summary was made from is read from the origin, which alone does.
func TestTraceFork(t *testing.T) {
	w := &traceWorld{t: t, held: map[string]*Session{}, names: map[string]string{}, ids: map[string]string{}}
	o := w.session(Header{ID: "o"})
	a := w.say(o, "a")
	w.say(o, "left")
	if err := o.Branch(a); err != nil {
		t.Fatal(err)
	}
	base := w.add(o, "sum", &BranchSummaryEntry{From: w.ids["left"], Summary: openresponses.UserText("sum")})
	f, err := Fork(o, base, Header{ID: "f"})
	if err != nil {
		t.Fatal(err)
	}
	own := w.say(f, "own")
	for _, at := range []struct{ entry, base string }{{own, "sum"}, {a, "a"}} {
		steps, err := Trace(f, at.entry, func(id string) (*Session, error) { return w.held[id], nil })
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, st := range steps[1:] {
			got = append(got, w.render(st))
		}
		want := []string{"1 header base o/" + at.base + " seen"}
		if at.entry == own {
			want = append([]string{"1 sum branch_summary o/left"}, want...)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("trace of %s = %q, want %q", w.names[at.entry], got, want)
		}
	}
}

// TestTraceResponses: each request on the way is checked against its
// hash once, the one that made an output item among them, though its
// response is written after the item.
func TestTraceResponses(t *testing.T) {
	w := &traceWorld{t: t, held: map[string]*Session{}, names: map[string]string{}, ids: map[string]string{}}
	s := w.session(Header{ID: "s"})
	respond := func(name string, hash func(r *ResponseEntry)) string {
		out := NewItemEntry(openresponses.AssistantText(name))
		out.ResponseID = name
		id := w.add(s, name+" text", out)
		r := &ResponseEntry{ResponseID: name}
		hash(r)
		w.add(s, name, r)
		return id
	}
	w.say(s, "ask")
	respond("good", func(r *ResponseEntry) {
		h, err := s.RequestHashFor("", r)
		if err != nil {
			t.Fatal(err)
		}
		r.RequestHash = h
	})
	respond("bare", func(*ResponseEntry) {})
	item := respond("bad", func(r *ResponseEntry) { r.RequestHash = HashPrefix + strings.Repeat("0", 64) })
	respond("after", func(*ResponseEntry) {})

	steps, err := Trace(s, item, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		name string
		err  error
	}{{"good", nil}, {"bare", ErrNoHash}, {"bad", ErrHashMismatch}}
	got := steps[0].Responses
	if len(steps) != 1 || len(got) != len(want) {
		t.Fatalf("steps = %+v, want one with %d responses", steps, len(want))
	}
	for i, r := range got {
		if w.names[r.Entry] != want[i].name || !errors.Is(r.Err, want[i].err) {
			t.Errorf("response %d = %s, %v; want %s, %v", i, w.names[r.Entry], r.Err, want[i].name, want[i].err)
		}
	}
}

// TestTraceErrors: an entry the session does not hold is an error, and a
// resolver's own error is the reason its trail stops.
func TestTraceErrors(t *testing.T) {
	w := &traceWorld{t: t, held: map[string]*Session{}, names: map[string]string{}, ids: map[string]string{}}
	s := w.session(Header{ID: "s"})
	if _, err := Trace(s, "ghost", nil); !errors.Is(err, ErrNoEntry) {
		t.Errorf("Trace of a missing entry = %v, want ErrNoEntry", err)
	}
	e := NewItemEntry(openresponses.UserText("a"))
	e.Parents = []EntryRef{{Session: "c", Entry: "x"}}
	w.add(s, "a", e)
	broken := errors.New("disk")
	for _, tt := range []struct {
		resolve func(string) (*Session, error)
		want    error
	}{
		{nil, ErrNoSession},
		{func(string) (*Session, error) { return nil, broken }, broken},
	} {
		steps, err := Trace(s, s.Leaf(), tt.resolve)
		if err != nil || len(steps) != 2 || !errors.Is(steps[1].Err, tt.want) {
			t.Errorf("steps = %+v, %v; want the second to stop with %v", steps, err, tt.want)
		}
	}
}
