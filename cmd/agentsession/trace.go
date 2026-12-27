package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/ChristopherDavenport/agentsession"
	"github.com/ChristopherDavenport/agentsession/cas"
)

func trace(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("trace", "<file> | <cas-root> <id> [entry] [-claims ns]... [-callers kind]... [-events type]... [-requests]", stderr)
	var claims, callers, events stringList
	fs.Var(&claims, "claims", "namespace of the custom entries that hold points a callee claimed; repeatable")
	fs.Var(&callers, "callers", "trigger kind that says another agent or session sent an input, such as a2a; repeatable")
	fs.Var(&events, "events", "type of the events that give another agent's words, such as a2a.message; repeatable")
	requests := fs.Bool("requests", false, "rebuild the request of every response on the way and check it against its hash, which takes long on a long session")
	positional, err := parse(fs, args)
	if err != nil {
		return err
	}
	// The entry follows what names the session.
	n, entry := 1, ""
	if len(positional) > 0 && cas.IsStore(positional[0]) {
		n = 2
	}
	if len(positional) == n+1 {
		positional, entry = positional[:n], positional[n]
	}
	src, err := sessionSource(fs, positional, stderr)
	if err != nil {
		return err
	}
	if err := requireSession(fs, src, "trace"); err != nil {
		return err
	}
	s, err := readSource(src)
	if err != nil {
		return err
	}
	if entry == "" {
		entry = s.Leaf()
	} else if entry, err = resolveEntry(s, entry); err != nil {
		return err
	}
	find := siblingResolver(src.path)
	if src.id != "" {
		find = casResolver(src.path)
	}
	held := map[string]*agentsession.Session{s.ID(): s}
	resolve := func(id string) (*agentsession.Session, error) {
		if held[id] == nil {
			found, err := find(id)
			if found == nil || err != nil {
				return nil, err
			}
			held[id] = found
		}
		return held[id], nil
	}
	steps, err := agentsession.Trace(s, entry, resolve, agentsession.TraceWords{Claims: claims, Callers: callers, Events: events})
	if err != nil {
		return err
	}
	checked := map[string]bool{}
	for _, st := range steps {
		printStep(stdout, st)
		if *requests && st.Err == nil && !st.Seen {
			printRequests(stdout, held[st.Session], st, checked)
		}
	}
	return nil
}

// printStep prints one step of a trace on a line indented by its depth.
// What a callee chose, its task and context, a call's ID and a claim, is
// always quoted, and the rest where it holds anything but plain text: a
// record holds what others wrote, and a line must not be theirs to write.
func printStep(w io.Writer, st agentsession.TraceStep) {
	session, point := plain(st.Session), plain(shortID(st.Point))
	if st.Edge == agentsession.TraceClaim {
		session, point = quote(st.Session), quote(st.Point)
	}
	var parts []string
	if st.Depth > 0 {
		from := "header"
		if st.Entry != "" {
			from = plain(shortID(st.Entry))
		}
		parts = append(parts, from, st.Edge)
	}
	if st.CallID != "" {
		parts = append(parts, "via "+quote(st.CallID))
	}
	if l := st.Link; l != nil && l.URL != "" {
		parts = append(parts, "at "+quote(l.URL))
		if l.Task != "" {
			parts = append(parts, "task "+quote(l.Task))
		}
		if l.Context != "" {
			parts = append(parts, "context "+quote(l.Context))
		}
	}
	// A step with neither names nothing to point to.
	if st.Depth > 0 && (st.Session != "" || st.Point != "") {
		parts = append(parts, "->")
	}
	if st.Session != "" || st.Point != "" {
		parts = append(parts, session, point)
	}
	if st.Seen {
		parts = append(parts, "(walked elsewhere)")
	}
	if st.Err != nil {
		parts = append(parts, " STOP", escape(strings.TrimPrefix(st.Err.Error(), "agentsession: ")))
	}
	fmt.Fprintf(w, "%s%s\n", strings.Repeat("  ", st.Depth), strings.Join(parts, " "))
}

// printRequests prints, under a step, whether the request of each
// response on the path to its point, of the one that made the item there
// and of each compaction's summary is the one its hash was taken of, each once.
func printRequests(w io.Writer, s *agentsession.Session, st agentsession.TraceStep, checked map[string]bool) {
	path := s.Path(st.Point)
	// The response that made an item is written after it.
	if it, ok := path[len(path)-1].(*agentsession.ItemEntry); ok && it.ResponseID != "" {
		for _, e := range s.Entries() {
			if r, ok := e.(*agentsession.ResponseEntry); ok && r.ResponseID == it.ResponseID && slices.Contains(s.Path(r.ID), path[len(path)-1]) {
				path = append(path, r)
				break
			}
		}
	}
	verified, unhashed := 0, 0
	var failed []string
	for _, e := range path {
		id := e.Base().ID
		if !makesRequest(e) || checked[id] {
			continue
		}
		checked[id] = true
		switch err := s.Verify(id); {
		case err == nil:
			verified++
		case errors.Is(err, agentsession.ErrNoHash):
			unhashed++
		default:
			failed = append(failed, shortID(id)+"  "+escape(strings.TrimPrefix(err.Error(), "agentsession: ")))
		}
	}
	if verified+unhashed+len(failed) == 0 {
		return
	}
	indent := strings.Repeat("  ", st.Depth)
	fmt.Fprintf(w, "%s| requests: %d verified, %d without hash, %d failed\n", indent, verified, unhashed, len(failed))
	for _, f := range failed {
		fmt.Fprintf(w, "%s|   %s\n", indent, f)
	}
}

// quote quotes a string another system chose, with what is not printable
// escaped, and bounds its length.
func quote(s string) string { return strconv.Quote(shorten(s, textWidth)) }

// plain is s as it is, quoted when it holds a space or anything quote
// changes, and "-" when it is empty.
func plain(s string) string {
	if s == "" {
		return "-"
	}
	if q := quote(s); q != `"`+s+`"` || strings.Contains(s, " ") {
		return q
	}
	return s
}

// escape is a message with what is not printable escaped.
func escape(s string) string {
	q := strconv.Quote(s)
	return strings.ReplaceAll(q[1:len(q)-1], `\"`, `"`)
}
