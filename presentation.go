package agentsession

import (
	"errors"
	"fmt"
	"github.com/ChristopherDavenport/openresponses"
)

// ErrBadPresentation is returned by an append of a presentation entry
// that names no entry, names one twice, or names an entry that is not
// an item entry before it on its path, and by [Session.VerifyRecords]
// for a path that holds one (RFC 0001, presentation, since 0.26).
var ErrBadPresentation = errors.New("agentsession: presentation names no item entry before it, or names one twice")

// ErrPresentationFold is returned by context building for a path where
// the presentation in force names entries on both sides of the fold: the
// last of them, where its items would be sent, is not among the entries
// the last compaction kept, while another named entry is. The format
// says where a presentation's items are sent, at the last entry it
// names, and where the compaction keeps entries from first_kept; it
// does not say what a request holds when the two disagree, so a reader
// reports the case and builds nothing.
var ErrPresentationFold = errors.New("agentsession: a presentation names entries on both sides of the compaction")

// presentationForce returns, for each item entry on a path that a
// presentation in force names, the presentation. A presentation is in
// force from its place until the next one that names any entry it
// names, which replaces it whole: the entries it named that the later
// one does not are sent as they are again. A withdrawal is such a
// later presentation with no items, naming entries and putting none in
// force.
func presentationForce(path []Entry) map[string]*PresentationEntry {
	force := map[string]*PresentationEntry{}
	for _, e := range path {
		p, ok := e.(*PresentationEntry)
		if !ok {
			continue
		}
		for _, id := range p.Of {
			if old := force[id]; old != nil {
				for _, oid := range old.Of {
					if force[oid] == old {
						delete(force, oid)
					}
				}
			}
		}
		if p.Withdraws() {
			continue
		}
		for _, id := range p.Of {
			force[id] = p
		}
	}
	return force
}

// PresentationsInForce returns the presentations in force at the end of
// a root-first path, in path order, each once: those no later
// presentation on the path replaced, and no withdrawal (RFC 0001,
// presentation, since 0.26). They are found along the whole path,
// whatever a compaction kept.
func PresentationsInForce(path []Entry) []*PresentationEntry {
	force := presentationForce(path)
	var out []*PresentationEntry
	for _, e := range path {
		if p, ok := e.(*PresentationEntry); ok {
			for _, id := range p.Of {
				if force[id] == p {
					out = append(out, p)
					break
				}
			}
		}
	}
	return out
}

// PresentationFor returns the presentation in force at the end of a
// root-first path that names the item entry with the ID, or nil when
// the entry is sent as it is.
func PresentationFor(path []Entry, id string) *PresentationEntry {
	return presentationForce(path)[id]
}

// PresentationsInForce returns the presentations in force on the path
// to leaf; see [PresentationsInForce].
func (s *Session) PresentationsInForce(leaf string) ([]*PresentationEntry, error) {
	path := s.Path(leaf)
	if path == nil {
		return nil, fmt.Errorf("agentsession: %w: %s", ErrNoEntry, leaf)
	}
	return PresentationsInForce(path), nil
}

// PresentationFor returns the presentation in force on the path to leaf
// that names the item entry with the ID, or nil; see [PresentationFor].
func (s *Session) PresentationFor(leaf, id string) (*PresentationEntry, error) {
	path := s.Path(leaf)
	if path == nil {
		return nil, fmt.Errorf("agentsession: %w: %s", ErrNoEntry, leaf)
	}
	return PresentationFor(path, id), nil
}

// checkPresentationOf reports a presentation entry, written under
// path's last entry, whose of names an entry that is not an item entry
// of path, or breaks the form: none named, or one twice.
func checkPresentationOf(p *PresentationEntry, path []Entry) error {
	if err := checkPresentationForm(p); err != nil {
		return err
	}
	items := make(map[string]bool, len(path))
	for _, e := range path {
		if _, ok := e.(*ItemEntry); ok {
			items[e.Base().ID] = true
		}
	}
	for _, id := range p.Of {
		if !items[id] {
			return fmt.Errorf("%w: %s names %s, which is no item entry before it", ErrBadPresentation, p.ID, id)
		}
	}
	return nil
}

// verifyPresentations checks every presentation on a path against the
// entries before it.
func verifyPresentations(path []Entry) error {
	for i, e := range path {
		if p, ok := e.(*PresentationEntry); ok {
			if err := checkPresentationOf(p, path[:i]); err != nil {
				return err
			}
		}
	}
	return nil
}

// present applies the presentations in force, found along the whole
// path, to the items the context algorithm selected: an item entry a
// presentation names contributes nothing at its own place, and the
// presentation's items are contributed at the place of the last entry
// it names, which is the last in path order. A presentation none of
// whose entries was selected, because the compaction folded them,
// contributes nothing; one whose last entry was not selected while
// another was is [ErrPresentationFold]. What the entries it replaced
// held is kept in c.named, for the omit setting.
func (c *Context) present(path []Entry) error {
	force := presentationForce(path)
	if len(force) == 0 {
		return nil
	}
	at := make(map[string]int, len(path))
	for i, e := range path {
		at[e.Base().ID] = i
	}
	selected := map[string]*ItemEntry{}
	for _, e := range c.ItemEntries {
		if ie, ok := e.(*ItemEntry); ok {
			selected[ie.ID] = ie
		}
	}
	last := map[*PresentationEntry]string{}
	named := map[*PresentationEntry][]*ItemEntry{}
	for _, e := range path {
		p, ok := e.(*PresentationEntry)
		if !ok {
			continue
		}
		if _, done := last[p]; done {
			continue
		}
		pos, lastID := -1, ""
		var sel []*ItemEntry
		for _, id := range p.Of {
			if force[id] != p {
				continue
			}
			if i, ok := at[id]; ok && i > pos {
				pos, lastID = i, id
			}
			if ie, ok := selected[id]; ok {
				sel = append(sel, ie)
			}
		}
		if lastID == "" {
			continue
		}
		if len(sel) > 0 && selected[lastID] == nil {
			return fmt.Errorf("%w: %s sends its items at %s, which the compaction folded", ErrPresentationFold, p.ID, lastID)
		}
		last[p] = lastID
		named[p] = sel
	}
	items := make(openresponses.Items, 0, len(c.Items))
	entries := make([]Entry, 0, len(c.ItemEntries))
	for i, e := range c.ItemEntries {
		ie, ok := e.(*ItemEntry)
		if !ok || force[ie.ID] == nil {
			items = append(items, c.Items[i])
			entries = append(entries, e)
			continue
		}
		p := force[ie.ID]
		if last[p] != ie.ID {
			continue
		}
		for _, it := range p.Items {
			items = append(items, it)
			entries = append(entries, p)
		}
	}
	c.Items, c.ItemEntries = items, entries
	c.named = named
	return nil
}
