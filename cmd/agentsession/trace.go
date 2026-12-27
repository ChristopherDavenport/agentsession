package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/ChristopherDavenport/agentsession"
	"github.com/ChristopherDavenport/agentsession/cas"
)

func trace(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("trace", "<file> | <cas-root> <id> [entry] [-claims ns]...", stderr)
	var claims stringList
	fs.Var(&claims, "claims", "namespace of the custom entries that hold a point a callee claimed; repeatable")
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
	resolve := siblingResolver(src.path)
	if src.id != "" {
		resolve = casResolver(src.path)
	}
	steps, err := agentsession.Trace(s, entry, resolve, claims...)
	if err != nil {
		return err
	}
	for _, st := range steps {
		printStep(stdout, st)
	}
	return nil
}

// printStep prints one step of a trace on a line indented by its depth,
// and under it each response whose request does not match its hash.
func printStep(w io.Writer, st agentsession.TraceStep) {
	indent := strings.Repeat("  ", st.Depth)
	var parts []string
	if st.Depth > 0 {
		from := "header"
		if st.Entry != "" {
			from = shortID(st.Entry)
		}
		parts = append(parts, from, st.Edge)
	}
	if st.CallID != "" {
		parts = append(parts, "via "+st.CallID)
	}
	if l := st.Link; l != nil && l.URL != "" {
		parts = append(parts, "at "+l.URL)
		if l.Task != "" {
			parts = append(parts, "task "+l.Task)
		}
		if l.Context != "" {
			parts = append(parts, "context "+l.Context)
		}
	}
	if st.Depth > 0 {
		parts = append(parts, "->")
	}
	parts = append(parts, orDash(st.Session), orDash(shortID(st.Point)))
	line := strings.Join(parts, " ")
	if st.Seen {
		line += " (walked elsewhere)"
	}
	if st.Err != nil {
		line += "  STOP " + strings.TrimPrefix(st.Err.Error(), "agentsession: ")
	}
	checked, unhashed := 0, 0
	var failed []string
	for _, r := range st.Responses {
		switch {
		case r.Err == nil:
			checked++
		case errors.Is(r.Err, agentsession.ErrNoHash):
			unhashed++
		case errors.Is(r.Err, agentsession.ErrHashMismatch):
			failed = append(failed, shortID(r.Entry)+"  request MISMATCH")
		default:
			failed = append(failed, fmt.Sprintf("%s  request ERROR %v", shortID(r.Entry), r.Err))
		}
	}
	if n := len(st.Responses); n > 0 {
		line += fmt.Sprintf("  %d request(s): %d verified, %d without hash, %d failed", n, checked, unhashed, len(failed))
	}
	fmt.Fprintf(w, "%s%s\n", indent, line)
	for _, f := range failed {
		fmt.Fprintf(w, "%s  %s\n", indent, f)
	}
}
