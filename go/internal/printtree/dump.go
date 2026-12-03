package printtree

import (
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
)

const sampleRunes = 48

// write is best-effort: Dump prints an outline for a person to read, and a failing writer
// (a closed pipe) only ends the report.
func write(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

// Dump writes the tree as an indented outline: the scope entities as the outline, under each the box entities
// that opened in it outside every box, and under each box its box children. Each line: the entity, its info,
// its direct glyphs (n), the copies among them (copies>0) and a sample of their text (first copy only).
func (t *Tree) Dump(w io.Writer) {
	noBox, noScope, neither := t.Coverage()
	write(w, "glyphs %d, entities %d; without box %d, without scope %d, without either %d, unstamped (no serial) %d\n",
		len(t.Leaves), len(t.Entities), noBox, noScope, neither, t.Unstamped)
	t.line(w, 0, "(root)", t.rootLeaves())
	t.dumpScope(w, 0, 1)
}

func (t *Tree) rootLeaves() []int {
	var leaves []int
	for i, leaf := range t.Leaves {
		if leaf.BoxEntity == 0 && leaf.ScopeEntity == 0 {
			leaves = append(leaves, i)
		}
	}
	return leaves
}

// boxRootsIn are the box entities without a box parent that opened in scope (0: outside every scope).
func (t *Tree) boxRootsIn(scope int64) []int64 {
	var roots []int64
	for _, id := range t.Children[0] {
		e := t.Entities[id]
		if e.Class == ClassBox && e.ScopeParent == scope {
			roots = append(roots, id)
		}
	}
	return roots
}

func (t *Tree) dumpScope(w io.Writer, scope int64, depth int) {
	items := append([]int64{}, t.ScopeKids[scope]...)
	items = append(items, t.boxRootsIn(scope)...)
	slices.Sort(items)
	for _, id := range items {
		e := t.Entities[id]
		if e.Class == ClassScope {
			t.line(w, depth, t.label(e), t.DirectLeaves(id))
			t.dumpScope(w, id, depth+1)
			continue
		}
		t.dumpBox(w, id, depth)
	}
}

func (t *Tree) dumpBox(w io.Writer, id int64, depth int) {
	e := t.Entities[id]
	t.line(w, depth, t.label(e)+t.otherScopes(e), t.DirectLeaves(id))
	for _, child := range t.Children[id] {
		c := t.Entities[child]
		if c.Class == ClassBox {
			t.dumpBox(w, child, depth+1)
		} else {
			// A scope opened inside a box (a list in a minipage) prints in the scope outline; name it here.
			write(w, "%s-> %s (in the scope outline)\n", strings.Repeat("  ", depth+1), t.label(c))
		}
	}
}

func (t *Tree) label(e *Entity) string {
	var parts []string
	keys := make([]string, 0, len(e.Info))
	for key := range e.Info {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s=%v", key, e.Info[key]))
	}
	text := fmt.Sprintf("#%d %s", e.ID, e.Type)
	if e.Class == ClassBox && e.ScopeParent != 0 {
		text += fmt.Sprintf(" [scope #%d]", e.ScopeParent)
	}
	if e.Class == ClassScope && e.Parent != 0 {
		text += fmt.Sprintf(" [in box #%d]", e.Parent)
	}
	if len(parts) > 0 {
		text += " {" + strings.Join(parts, " ") + "}"
	}
	return text
}

func (t *Tree) line(w io.Writer, depth int, label string, leaves []int) {
	copies := 0
	var sample strings.Builder
	pages := map[int]bool{}
	for _, i := range leaves {
		leaf := t.Leaves[i]
		pages[leaf.Page] = true
		if leaf.Copy > 0 {
			copies++
			continue
		}
		if sample.Len() < sampleRunes*4 {
			sample.WriteString(leaf.Text)
		}
	}
	text := []rune(sample.String())
	if len(text) > sampleRunes {
		text = append(text[:sampleRunes], '…')
	}
	suffix := fmt.Sprintf(" n=%d", len(leaves))
	if copies > 0 {
		suffix += fmt.Sprintf(" copies>0=%d", copies)
	}
	if len(pages) > 1 {
		suffix += fmt.Sprintf(" pages=%d", len(pages))
	}
	if len(text) > 0 {
		suffix += fmt.Sprintf(" %q", string(text))
	}
	write(w, "%s%s%s\n", strings.Repeat("  ", depth), label, suffix)
}

// otherScopes names the scopes of a box's direct leaves that differ from the scope the box opened in (a
// longtable's \noalign row in its head part, a float set in a later section).
func (t *Tree) otherScopes(e *Entity) string {
	counts := map[int64]int{}
	for _, i := range t.DirectLeaves(e.ID) {
		if scope := t.Leaves[i].ScopeEntity; scope != e.ScopeParent {
			counts[scope]++
		}
	}
	if len(counts) == 0 {
		return ""
	}
	keys := make([]int64, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("#%d:%d", key, counts[key]))
	}
	return " leaves-in-scope{" + strings.Join(parts, " ") + "}"
}
