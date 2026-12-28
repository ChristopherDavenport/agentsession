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

func (w *traceWorld) sent(s *Session, name string, by *Trigger) string {
	w.t.Helper()
	e := NewItemEntry(openresponses.UserText(name))
	e.Source = by
	return w.add(s, name, e)
}

// event adds an event item, as agenttool RFC 0002 has it, whose words are
// of the callee of a link, "" for none known.
func (w *traceWorld) event(s *Session, name, link string, parents ...EntryRef) string {
	w.t.Helper()
	item, err := openresponses.UnmarshalItem(fmt.Appendf(nil, `{"type":"agenttool:event","id":%q,"name":"acme.said","data":{}}`, name))
	if err != nil {
		w.t.Fatal(err)
	}
	e := NewItemEntry(item)
	e.Source, e.FromLink, e.Parents = &Trigger{Kind: "source-event", Ref: name}, w.ids[link], parents
	return w.add(s, name, e)
}

// caller is a trigger of another agent's message that names its call.
func caller(session, call string) *Trigger {
	t := &Trigger{Kind: "acme"}
	_ = t.SetMember("session", session)
	_ = t.SetMember("call", call)
	return t
}

var traceReasons = []error{ErrChildElsewhere, ErrNoSession, ErrNoPoint, ErrNoEntry, ErrNotTaken, ErrNoCallee, ErrNoCaller, ErrClaimed}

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
		elsewhere = " STOP delegated session held in another system"
		noSession = " STOP no such session"
		noPoint   = " STOP no point named in the session"
		noEntry   = " STOP no such entry"
		notTaken  = " STOP no output on the path is this callee's"
		noCallee  = " STOP work that went on after its call, with no callee recorded"
		noCaller  = " STOP nothing names the call the message came from"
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
		}, []string{"1 out subsession /" + elsewhere}},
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
			answer := w.add(c, "answer", NewItemEntry(openresponses.AssistantText("answer")))
			w.add(s, "spawn", NewSpawnLink("c", "sp"))
			w.call(s, "k")
			w.add(s, "link", NewCalleeSubsessionLink("k", remote))
			w.output(s, "interim", "k")
			w.late(s, "late", "k", EntryRef{Session: "c", Entry: answer})
		}, []string{"1 late parents c/answer", "1 interim subsession /" + elsewhere}},
		{"an agent of the host's: the spawn link alone", func(w *traceWorld, s *Session) {
			w.say(w.session(Header{ID: "c", ParentSession: "s", SpawnedBy: "sp"}), "task")
			w.add(s, "spawn", NewSpawnLink("c", "sp"))
		}, []string{"1 spawn subsession c/" + noPoint}},
		{"a claim the writer kept", func(w *traceWorld, s *Session) {
			w.say(w.session(Header{ID: "ours"}), "our words")
			w.call(s, "k")
			w.add(s, "link", NewCalleeSubsessionLink("k", remote))
			// As agentturn's recorder writes the record it refuses.
			w.add(s, "claim", &CustomEntry{NS: "acme:claim", CallID: "k", Data: json.RawMessage(`{"url":"https://x","task":"t","origins":[{"session":"ours","entry":"e"},{"session":"far","entry":"f"},{"session":1}]}`)})
			w.add(s, "bare", &CustomEntry{NS: "acme:claim", CallID: "k", Data: json.RawMessage(`{"url":"https://x"}`)})
			w.add(s, "other", &CustomEntry{NS: "acme:other", CallID: "k"})
			w.output(s, "out", "k")
		}, []string{"1 bare claim /" + claimed, "1 claim claim ours/e" + claimed, "1 claim claim far/f" + claimed, "1 claim claim /" + claimed}},
		{"an agent's events, by from_link", func(w *traceWorld, s *Session) {
			answer := w.say(w.session(Header{ID: "c", ParentSession: "s", SpawnedBy: "sp"}), "answer")
			w.add(s, "spawn", NewSpawnLink("c", "sp"))
			w.call(s, "k")
			w.add(s, "link", NewCalleeSubsessionLink("k", remote))
			w.event(s, "said", "link")
			w.event(s, "known", "link", EntryRef{Session: "c", Entry: answer})
			w.event(s, "changed", "")
		}, []string{"1 known parents c/answer", "1 said subsession /" + elsewhere}},
		{"events of a session held here, of a call's and of the host's", func(w *traceWorld, s *Session) {
			for _, c := range []string{"c", "d"} {
				w.say(w.session(Header{ID: c, ParentSession: "s"}), "answer of "+c)
			}
			w.call(s, "k")
			w.add(s, "link", NewSubsessionLink("c", "k"))
			w.add(s, "spawn", NewSpawnLink("d", "sp"))
			w.event(s, "of the call's", "link")
			w.event(s, "of the host's", "spawn")
		}, []string{"1 of the host's subsession d/" + noPoint, "1 of the call's subsession c/" + noPoint}},
		{"events beside a claim, and the output", func(w *traceWorld, s *Session) {
			w.call(s, "k")
			w.add(s, "link", NewCalleeSubsessionLink("k", remote))
			w.add(s, "claim", &CustomEntry{NS: "acme:claim", CallID: "k", Data: json.RawMessage(`{"origins":[{"session":"ours","entry":"e"}]}`)})
			w.event(s, "said", "link")
			w.output(s, "out", "k")
		}, []string{"1 said subsession /" + elsewhere, "1 claim claim ours/e" + claimed}},
		{"an agent of the host's own, served at a url", func(w *traceWorld, s *Session) {
			c := w.session(Header{ID: "c", ParentSession: "s", SpawnedBy: "sp"})
			w.sent(c, "task", caller("s", "k"))
			answer := w.say(c, "answer")
			w.add(s, "spawn", NewSpawnLink("c", "sp"))
			w.call(s, "k")
			w.add(s, "link", NewCalleeSubsessionLink("k", remote))
			started := openresponses.NewFunctionCallOutput("k", "working")
			MarkInterim(started, "t")
			w.add(s, "working", NewItemEntry(started))
			w.event(s, "said", "link")
			w.late(s, "late", "k", EntryRef{Session: "c", Entry: answer})
			w.call(s, "x")
			cancel := NewItemEntry(openresponses.NewFunctionCallOutput("x", "asked to stop"))
			cancel.FromLink = w.ids["link"]
			w.add(s, "cancel", cancel)
			// The same url, by a call that no session here was sent.
			w.call(s, "k2")
			w.add(s, "link2", NewCalleeSubsessionLink("k2", remote))
			w.output(s, "out2", "k2")
		}, []string{"1 out2 subsession /" + elsewhere, "1 cancel subsession c/", "1 late parents c/answer", "1 said subsession c/" + noPoint, "1 working subsession c/"}},
		{"an agent of the host's own that has said nothing yet", func(w *traceWorld, s *Session) {
			w.sent(w.session(Header{ID: "c", ParentSession: "s", SpawnedBy: "sp"}), "task", caller("s", "k"))
			w.add(s, "spawn", NewSpawnLink("c", "sp"))
			w.call(s, "k")
			w.add(s, "link", NewCalleeSubsessionLink("k", remote))
			started := openresponses.NewFunctionCallOutput("k", "working")
			MarkInterim(started, "t")
			w.add(s, "working", NewItemEntry(started))
		}, []string{"1 working subsession c/"}},
		{"a session held here whose work goes on", func(w *traceWorld, s *Session) {
			w.say(w.session(Header{ID: "c"}), "task")
			w.call(s, "k")
			w.add(s, "link", NewSubsessionLink("c", "k"))
			started := openresponses.NewFunctionCallOutput("k", "working")
			MarkInterim(started, "")
			w.add(s, "working", NewItemEntry(started))
		}, []string{"1 working subsession c/"}},
		{"a call that reads the work of another", func(w *traceWorld, s *Session) {
			w.call(s, "k")
			w.add(s, "link", NewCalleeSubsessionLink("k", remote))
			w.output(s, "out", "k")
			w.call(s, "r")
			read := NewItemEntry(openresponses.NewFunctionCallOutput("r", "read"))
			read.FromLink = w.ids["link"]
			w.add(s, "read", read)
		}, []string{"1 read subsession /" + elsewhere, "1 out subsession /" + elsewhere}},
		{"an event of an agent with no link", func(w *traceWorld, s *Session) {
			w.add(s, "claim", &CustomEntry{NS: "acme:claim", Data: json.RawMessage(`{"url":"https://x","task":"t"}`)})
			w.event(s, "said", "")
		}, []string{"1 claim claim /" + claimed}},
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
		}, []string{"1 told callee /" + noCallee}},
		{"a from_link that names a cancel notice", func(w *traceWorld, s *Session) {
			w.call(s, "k")
			link := NewPeerLink("k", remote)
			w.add(s, "link", link)
			e := NewItemEntry(openresponses.UserText("told"))
			e.FromLink = w.add(s, "notice", NewCancelSentLink(link))
			w.add(s, "told", e)
		}, []string{"1 told callee /" + noCallee, "1 link peer /" + notTaken}},
		{"a background command, or a callee no one linked", func(w *traceWorld, s *Session) {
			w.call(s, "k")
			out := openresponses.NewFunctionCallOutput("k", "started")
			MarkInterim(out, "")
			w.add(s, "interim", NewItemEntry(out))
			w.call(s, "k2")
			w.output(s, "plain", "k2")
			w.late(s, "late", "k")
		}, []string{"1 late callee /" + noCallee}},
		{"work whose result is not in yet", func(w *traceWorld, s *Session) {
			w.call(s, "k")
			out := openresponses.NewFunctionCallOutput("k", "started")
			MarkInterim(out, "")
			w.add(s, "interim", NewItemEntry(out))
		}, []string{"1 interim callee /" + noCallee}},
		{"a callee trigger with no link", func(w *traceWorld, s *Session) {
			w.call(s, "k")
			w.output(s, "ack", "k")
			e := NewItemEntry(openresponses.UserText("told"))
			e.Source = NewCalleeTrigger("k", "")
			w.add(s, "told", e)
		}, []string{"1 told callee /" + noCallee}},
		{"late work with a point and no link", func(w *traceWorld, s *Session) {
			answer := w.say(w.session(Header{ID: "c"}), "answer")
			w.call(s, "k")
			out := openresponses.NewFunctionCallOutput("k", "started")
			MarkInterim(out, "")
			w.add(s, "interim", NewItemEntry(out))
			w.late(s, "late", "k", EntryRef{Session: "c", Entry: answer})
		}, []string{"1 late parents c/answer"}},
		{"a url link and a point in a session no spawn link names", func(w *traceWorld, s *Session) {
			w.say(w.session(Header{ID: "ours"}), "our words")
			w.call(s, "k")
			w.add(s, "link", NewCalleeSubsessionLink("k", remote))
			w.output(s, "out", "k", EntryRef{Session: "ours", Entry: w.ids["our words"]})
		}, []string{"1 out parents ours/our words", "1 out subsession /" + elsewhere}},
		{"a callee trigger from before late outputs", func(w *traceWorld, s *Session) {
			w.call(s, "k")
			w.output(s, "ack", "k")
			w.add(s, "link", NewCalleeSubsessionLink("k", remote))
			e := NewItemEntry(openresponses.UserText("told"))
			e.Source = NewCalleeTrigger("k", "")
			w.add(s, "told", e)
		}, []string{"1 told subsession /" + elsewhere}},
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
		}, []string{"1 fold compaction s/kept seen", "1 out subsession /" + elsewhere}},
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
		}, []string{"1 header parent_session p/link"}},
		{"a child's later messages", func(w *traceWorld, _ *Session) {
			p := w.session(Header{ID: "p"})
			w.say(p, "ask")
			w.add(p, "spawn", NewSpawnLink("s", "sp"))
			s := w.session(Header{ID: "s", ParentSession: "p", SpawnedBy: "sp"})
			w.sent(s, "first", &Trigger{Kind: "acme"})
			w.sent(s, "second", &Trigger{Kind: "acme"})
			// None of these says an agent sent it.
			w.sent(s, "typed", &Trigger{Kind: TriggerHuman})
			w.sent(s, "reminder", &Trigger{Kind: "schedule"})
			w.sent(s, "unmarked", nil)
		}, []string{"1 second message /" + noCaller, "1 header parent_session p/spawn"}},
		{"a child whose messages name their calls", func(w *traceWorld, _ *Session) {
			p := w.session(Header{ID: "p"})
			w.add(p, "spawn", NewSpawnLink("s", "sp"))
			w.call(p, "k1")
			w.call(p, "k2")
			w.call(p, "k3")
			s := w.session(Header{ID: "s", ParentSession: "p", SpawnedBy: "sp"})
			w.sent(s, "first", caller("p", "k1"))
			w.sent(s, "second", caller("p", "k2"))
			w.sent(s, "lost", caller("p", "none"))
			w.sent(s, "far", caller("gone", "k"))
		}, []string{"1 far message gone/" + noSession, "1 lost message p/" + noPoint, "1 second message p/k2"}},
		{"a served session: every message is a caller's", func(w *traceWorld, s *Session) {
			w.sent(s, "first", &Trigger{Kind: "acme"})
		}, []string{"1 first message /" + noCaller}},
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
			steps, err := Trace(s, s.Leaf(), func(id string) (*Session, error) { return w.held[id], nil }, TraceWords{Claims: []string{"acme:claim"}, Callers: []string{"acme"}})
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
		steps, err := Trace(f, at.entry, func(id string) (*Session, error) { return w.held[id], nil }, TraceWords{})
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

// TestTraceErrors: an entry the session does not hold is an error, and a
// resolver's own error is the reason its trail stops.
func TestTraceErrors(t *testing.T) {
	w := &traceWorld{t: t, held: map[string]*Session{}, names: map[string]string{}, ids: map[string]string{}}
	s := w.session(Header{ID: "s"})
	if _, err := Trace(s, "ghost", nil, TraceWords{}); !errors.Is(err, ErrNoEntry) {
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
		steps, err := Trace(s, s.Leaf(), tt.resolve, TraceWords{})
		if err != nil || len(steps) != 2 || !errors.Is(steps[1].Err, tt.want) {
			t.Errorf("steps = %+v, %v; want the second to stop with %v", steps, err, tt.want)
		}
	}
}
