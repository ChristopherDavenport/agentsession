package agentsession

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/ChristopherDavenport/openresponses"
)

// ModelCall is an entry recording model calls the path paid for: a
// response, as many as its attempts; a compaction or a branch summary,
// one; or a custom entry whose data carries a usage in the payload's
// shape, as many as the attempts beside it, one when absent (RFC 0001,
// Projections/ATIF, total_steps).
type ModelCall struct {
	Entry Entry
	// Model is the model the calls are priced at: the one the entry
	// names, or the model in force on the path when it names none.
	Model string
	// Usage is what the entry records, nil when it records none.
	Usage *openresponses.Usage
	// Calls is how many model calls the entry records, at least one.
	Calls int
}

// ModelCalls returns the model calls a root-first path records, in path
// order, each priced at the model that served it: the one it names, or
// the one the config entries, or a compaction's checkpoint, have in
// force before it.
func ModelCalls(path []Entry) []ModelCall {
	var out []ModelCall
	model := ""
	for _, e := range path {
		switch v := e.(type) {
		case *ConfigEntry:
			if v.Replace {
				model = ""
			}
			if v.Model != "" {
				model = v.Model
			}
			continue
		case *CompactionEntry:
			model = v.Config.Model
		}
		if c, ok := modelCallOf(e, model); ok {
			out = append(out, c)
		}
	}
	return out
}

// modelCallOf returns the model calls e records, priced at inForce when
// it names no model of its own, and whether it records any.
func modelCallOf(e Entry, inForce string) (ModelCall, bool) {
	c := ModelCall{Entry: e, Model: inForce, Calls: 1}
	switch v := e.(type) {
	case *ResponseEntry:
		c.Usage, c.Calls = v.Usage, v.Calls()
		if v.Model != "" {
			c.Model = v.Model
		}
	case *CompactionEntry:
		c.Usage, c.Model = v.Usage, v.Config.Model
	case *BranchSummaryEntry:
		c.Usage = v.Usage
	case *CustomEntry:
		var paid struct {
			Usage *openresponses.Usage `json:"usage"`
			Model string               `json:"model"`
		}
		if json.Unmarshal(v.Data, &paid) != nil || paid.Usage == nil {
			return ModelCall{}, false
		}
		c.Usage, c.Calls = paid.Usage, v.Calls()
		if paid.Model != "" {
			c.Model = paid.Model
		}
	default:
		return ModelCall{}, false
	}
	return c, true
}

// Delegated is a session whose work a path delegated, by a subsession
// link on the path (RFC 0001, link, Cost across sessions, since 0.17).
type Delegated struct {
	// Link is the first subsession link naming the session.
	Link *LinkEntry
	// Session is the child's ID.
	Session string
	// Leaves are the entries of the child whose paths are counted, one
	// for each link naming it that names another: the one the entry
	// carrying the call's output names in its parents, or, when none
	// does, the leaf a reader resuming the child takes, and then Named is
	// false, which a reader reporting cost says. For a child the host
	// started, which no output answers and which may answer many times,
	// they are every entry of the child a parents after the link on the
	// path names, in path order, and then the leaf a reader resuming it
	// takes, with Named false unless a parents names it too (RFC 0001,
	// link, since 0.27): that leaf is a guess only when it is alone.
	Leaves []DelegatedLeaf
	// Calls are the model calls on the union of the child's paths to its
	// Leaves, each entry once, each priced at the model that served it in
	// the child. Since 0.24 they leave out every entry counted before
	// the child: one on the path the work was delegated from, or in a
	// session before this one in the order [DelegatedWork] returns them,
	// a child before its own children. So a child with a base, a fork,
	// holds its own calls and none of the prefix's, which are its
	// parent's.
	Calls []ModelCall
	// Children are the child's own delegated sessions, counted by the
	// same rule.
	Children []Delegated
}

// DelegatedLeaf is an entry of a delegated session whose path a reader
// counts, and whether a parents member named it.
type DelegatedLeaf struct {
	Entry string
	Named bool
}

// Unread is a child a reader reporting cost could not read, and left
// out rather than guess.
type Unread struct {
	Link    *LinkEntry
	Session string
	Err     error
}

// ErrChildNotFound is the error of an [Unread] child the resolver did
// not find, or that holds no entry by the leaf the parent named.
var ErrChildNotFound = errors.New("agentsession: delegated session not found")

// ErrChildElsewhere is the error of an [Unread] callee in another system:
// its session is what that system says it is, and no session held here,
// whatever its ID.
var ErrChildElsewhere = errors.New("agentsession: delegated session held in another system")

// DelegatedWork returns the sessions a root-first path delegated work
// to, as a reader that reports what the path cost, including that work,
// counts them (RFC 0001, link, since 0.17): each session a subsession
// link on the path names, cancel notices excepted, counted once however
// many links name it, over the union of its paths to the leaf each link
// counts, each entry once: the leaf the call's output names in parents,
// or else the child's resume leaf. A child the host started (a link
// carrying a spawn_id, or, from before 0.19, neither member) is counted
// to every entry of it that an entry after the link on the path names in
// parents, and to its resume leaf, so that no less is reported than was
// spent: what it does later is counted for an older path that holds the
// link, and for a fork whose prefix does. Its own children are counted by the same rule. Since 0.24 an entry is counted once in all: a child's
// calls leave out an entry the path holds, or a session returned before
// it, so the prefix a child with a base opens with is counted where it
// was written, on the path, and not again in each child forked from it. A child resolve cannot read, or that holds no entry by the leaf
// named, is reported in unread and left out ([ErrChildNotFound]). A
// subsession link carrying a url names a callee in another system: its
// session is never resolved, and it is reported in unread as one held
// elsewhere ([ErrChildElsewhere]). Peer callees,
// judges and forks are no delegated work and are not counted.
// resolve returns nil and no error for a session it does not hold.
func DelegatedWork(path []Entry, resolve func(id string) (*Session, error)) (children []Delegated, unread []Unread) {
	type node struct {
		d       Delegated
		session *Session
		parent  string // the session that named it first; "" for path's
		scanned int    // how many of its leaves its links were read on
	}
	nodes := map[string]*node{}
	var order []string
	failed := map[string]bool{}
	// missing are the leaves reported held by no entry, and the callees
	// reported held elsewhere, by url, so a child read again over the
	// union of its paths reports one once.
	missing := map[[2]string]bool{}
	// scan registers the subsession links on paths, the paths of the
	// session from: each child it names, and the leaf each link counts.
	scan := func(paths [][]Entry, from string) {
		outputs := map[string]*ItemEntry{}
		for _, p := range paths {
			for _, c := range Calls(p) {
				if c.Output != nil {
					outputs[c.ID()] = c.Output
				}
			}
		}
		read := map[string]bool{}
		for _, p := range paths {
			for i, e := range p {
				l, ok := e.(*LinkEntry)
				if !ok || l.Rel != RelSubsession || l.Cancel != "" || l.Session == "" || read[l.ID] || failed[l.Session] {
					continue
				}
				// A call's output is found on any of the paths; what a
				// host-started child's entries are named by differs with
				// each path its link is on.
				read[l.ID] = l.CallID != ""
				if l.URL != "" {
					// A callee in another system: the session is that
					// system's word, and never one looked up here.
					if key := [2]string{l.URL, l.Session}; !missing[key] {
						missing[key] = true
						unread = append(unread, Unread{Link: l, Session: l.Session, Err: fmt.Errorf("%w: %s at %s", ErrChildElsewhere, l.Session, l.URL)})
					}
					continue
				}
				n := nodes[l.Session]
				if n == nil {
					child, err := resolve(l.Session)
					if child == nil || err != nil {
						if err == nil {
							err = fmt.Errorf("%w: %s", ErrChildNotFound, l.Session)
						}
						failed[l.Session] = true
						unread = append(unread, Unread{Link: l, Session: l.Session, Err: err})
						continue
					}
					n = &node{d: Delegated{Link: l, Session: l.Session}, session: child, parent: from}
					nodes[l.Session] = n
					order = append(order, l.Session)
				}
				// The entries of the child named: the first by the call's
				// output, or, for a child the host started, which no
				// output answers, every one by an entry after the link.
				var leaves []DelegatedLeaf
				named := func(refs []EntryRef) {
					for _, r := range refs {
						if r.Session == l.Session {
							leaves = append(leaves, DelegatedLeaf{Entry: r.Entry, Named: true})
						}
					}
				}
				if l.CallID != "" {
					if out := outputs[l.CallID]; out != nil {
						named(out.Parents)
						leaves = leaves[:min(len(leaves), 1)]
					}
				} else {
					for _, later := range p[i+1:] {
						named(later.Base().Parents)
					}
				}
				if resume := n.session.Leaf(); len(leaves) == 0 || l.CallID == "" && resume != "" {
					leaves = append(leaves, DelegatedLeaf{Entry: resume})
				}
				for _, leaf := range leaves {
					at := slices.IndexFunc(n.d.Leaves, func(x DelegatedLeaf) bool { return x.Entry == leaf.Entry })
					switch {
					case at >= 0:
						n.d.Leaves[at].Named = n.d.Leaves[at].Named || leaf.Named
					case n.session.Path(leaf.Entry) == nil:
						if key := [2]string{l.Session, leaf.Entry}; !missing[key] {
							missing[key] = true
							unread = append(unread, Unread{Link: l, Session: l.Session, Err: fmt.Errorf("%w: %s holds no entry %s", ErrChildNotFound, l.Session, leaf.Entry)})
						}
					default:
						n.d.Leaves = append(n.d.Leaves, leaf)
					}
				}
			}
		}
	}
	paths := func(n *node) [][]Entry {
		out := make([][]Entry, 0, len(n.d.Leaves))
		for _, leaf := range n.d.Leaves {
			out = append(out, n.session.Path(leaf.Entry))
		}
		return out
	}
	scan([][]Entry{path}, "")
	// A child gains a leaf when another link names it at another one, so
	// its links are read again over the union until no child gains one.
	for changed := true; changed; {
		changed = false
		for i := 0; i < len(order); i++ {
			n := nodes[order[i]]
			if n.scanned == len(n.d.Leaves) {
				continue
			}
			n.scanned = len(n.d.Leaves)
			scan(paths(n), order[i])
			changed = true
		}
	}
	// An entry is counted once in all: on the path, or else in the
	// first session, in the order returned, that holds it (RFC 0001,
	// link, Cost across sessions, since 0.24). An entry's ID is its
	// hash, so a fork's prefix entries are its origin's by ID.
	counted := map[string]bool{}
	for _, c := range ModelCalls(path) {
		counted[c.Entry.Base().ID] = true
	}
	var build func(parent string) []Delegated
	build = func(parent string) []Delegated {
		var out []Delegated
		for _, id := range order {
			n := nodes[id]
			if n.parent != parent || len(n.d.Leaves) == 0 {
				continue
			}
			d := n.d
			for _, p := range paths(n) {
				for _, c := range ModelCalls(p) {
					if eid := c.Entry.Base().ID; !counted[eid] {
						counted[eid] = true
						d.Calls = append(d.Calls, c)
					}
				}
			}
			d.Children = build(id)
			out = append(out, d)
		}
		return out
	}
	return build(""), unread
}
