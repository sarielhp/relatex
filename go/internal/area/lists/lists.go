// Package lists is the lists area: where TeX set each list, read from the print tree (decision 200,
// plan step E2 "lists") and plugged into the kernel's passes through the area registry (areas.Lists, wired in
// go/internal/pipeline/areas.go).
//
// The collector opens a list scope entity for every list context it records (info.context, info.role); its box parent
// is the box in force when it opened: a list set in a TikZ node or a picture environment has the picture on its box
// chain. Items and labels are read by the lists check (lib/relatex/lists_observed_tree.rb); the product asks only where
// a list was drawn.
package lists

import "github.com/sarielhp/relatex/internal/printtree"

// maxChain bounds a chain walk (the collector's own limit on nested contexts is 64).
const maxChain = 256

// Entity types the lists area reads.
const (
	typeList    = "list"
	typePicture = "picture"
)

// Lists is the list membership of one pass.
type Lists struct {
	entities map[int64]*printtree.Entity
	lists    map[int64]*printtree.Entity // list context -> the first list entity opened with it
}

// New reads the lists of a pass's print-tree entities. contextBoxes (each context record's box entity) is the
// registry's common input and is not needed: a list's box parent is its entity's own.
func New(entities []printtree.Entity, _ map[int64]int64) *Lists {
	l := &Lists{entities: map[int64]*printtree.Entity{}, lists: map[int64]*printtree.Entity{}}
	for i := range entities {
		l.entities[entities[i].ID] = &entities[i]
	}
	for i := range entities { // the tree file lists entities in the order TeX opened them
		e := &entities[i]
		if _, seen := l.lists[e.Context()]; e.Type == typeList && e.Context() != 0 && !seen {
			l.lists[e.Context()] = e
		}
	}
	return l
}

// Treed reports whether the build wrote a print tree (a build without the tree file has no entities).
func (l *Lists) Treed() bool { return len(l.entities) > 0 }

// DrawnIn is the picture a list was set inside: the nearest picture entity on the list entity's box chain (its
// info.picture, the collector's picture number); false when the tree holds no such list or no picture holds it.
func (l *Lists) DrawnIn(context int64) (int64, bool) {
	list, ok := l.lists[context]
	if !ok {
		return 0, false
	}
	id := list.Parent
	for steps := 0; id != 0 && steps < maxChain; steps++ {
		e := l.entities[id]
		if e == nil {
			return 0, false
		}
		if e.Type == typePicture {
			picture := infoInt(e.Info, "picture")
			return picture, picture > 0
		}
		id = e.Parent
	}
	return 0, false
}

func infoInt(info map[string]any, key string) int64 {
	switch value := info[key].(type) {
	case float64:
		return int64(value)
	case int64:
		return value
	case int:
		return int64(value)
	}
	return 0
}
