// Package printtree is the PROTOTYPE print tree (branch arch/proto-tree; plans/architecture-plan-merged-2026-11-24.md
// step C): the collector's typed entity records (kind "entity", tex/relatex-tree.lua) and the glyph map's
// box_entity, scope_entity and copy columns (tex/relatex-glyph-map.lua), assembled into two parent chains.
//
// A box entity (float, caption, table, row, cell, minipage, note, display, formula, picture, listing) is
// group-scoped: Parent is the box entity in force when it opened. A scope entity (section, list, item, theorem,
// proof, longtable part) is sequential: ScopeParent is the scope in force when it opened. Every entity has both.
package printtree

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"slices"
)

// Class says how an entity's attribute is scoped.
type Class string

// The two classes.
const (
	ClassBox   Class = "box"
	ClassScope Class = "scope"
)

// Entity is one container the collector opened.
type Entity struct {
	ID          int64          `json:"id"`
	Type        string         `json:"type"`
	Class       Class          `json:"class"`
	Parent      int64          `json:"parent"`
	ScopeParent int64          `json:"scope_parent"`
	Info        map[string]any `json:"info,omitempty"`
	Seq         int64          `json:"seq"`
}

// Leaf is one shipped glyph with its tree columns.
type Leaf struct {
	Page        int
	Index       int // index in its page's columns
	Text        string
	Owner, Slot int64
	Formula     int64
	Picture     int64
	BoxEntity   int64
	ScopeEntity int64
	Copy        int64
}

// Glyphs reads a pass's glyph map when a reader asks for it (nil: the pass has none).
type Glyphs func() ([]Leaf, error)

// GlyphArtifactError is a refusal of the inventoried artifact itself, before decoding glyphs.
type GlyphArtifactError struct{ Err error }

func (e GlyphArtifactError) Error() string { return e.Err.Error() }
func (e GlyphArtifactError) Unwrap() error { return e.Err }

// Tree is the assembled print tree.
type Tree struct {
	Entities  map[int64]*Entity
	Children  map[int64][]int64 // box parent -> box-parented entities (0 is the root)
	ScopeKids map[int64][]int64 // scope parent -> scope entities (0 is the root)
	Leaves    []Leaf
	byBox     map[int64][]int
	byScope   map[int64][]int
	Unstamped int // glyphs without a serial (copy unknown), from the pages' counts
}

type streamRecord struct {
	Kind string `json:"kind"`
}

// ReadEntities reads entity records from JSON lines (a pass's tree file, pass-N.jsonl.tree.jsonl); other kinds
// are skipped.
func ReadEntities(r io.Reader) ([]Entity, error) {
	var entities []Entity
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 1<<20), 1<<21)
	for scanner.Scan() {
		line := scanner.Bytes()
		var head streamRecord
		if err := json.Unmarshal(line, &head); err != nil {
			return nil, fmt.Errorf("stream record: %w", err)
		}
		if head.Kind != "entity" {
			continue
		}
		var entity Entity
		if err := json.Unmarshal(line, &entity); err != nil {
			return nil, fmt.Errorf("entity record: %w", err)
		}
		entities = append(entities, entity)
	}
	return entities, scanner.Err()
}

type pageRecord struct {
	Page      int        `json:"page"`
	Unstamped int        `json:"unstamped"`
	Glyphs    pageGlyphs `json:"glyphs"`
}

type pageGlyphs struct {
	Text        []string `json:"text"`
	Owner       []int64  `json:"owner"`
	Slot        []int64  `json:"slot"`
	Formula     []int64  `json:"formula"`
	Picture     []int64  `json:"picture"`
	BoxEntity   []int64  `json:"box_entity"`
	ScopeEntity []int64  `json:"scope_entity"`
	Copy        []int64  `json:"copy"`
}

func at(values []int64, index int) int64 {
	if index < len(values) {
		return values[index]
	}
	return 0
}

// ReadGlyphMap reads a glyph map (one JSON line per page). A map without the tree columns reads as all zero.
func ReadGlyphMap(r io.Reader) (leaves []Leaf, unstamped int, err error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 1<<24), 1<<28)
	for scanner.Scan() {
		var page pageRecord
		if err := json.Unmarshal(scanner.Bytes(), &page); err != nil {
			return nil, 0, fmt.Errorf("glyph map page: %w", err)
		}
		unstamped += page.Unstamped
		g := page.Glyphs
		for i, text := range g.Text {
			leaves = append(leaves, Leaf{Page: page.Page, Index: i, Text: text, Owner: at(g.Owner, i), Slot: at(g.Slot, i),
				Formula: at(g.Formula, i), Picture: at(g.Picture, i), BoxEntity: at(g.BoxEntity, i),
				ScopeEntity: at(g.ScopeEntity, i), Copy: at(g.Copy, i)})
		}
	}
	return leaves, unstamped, scanner.Err()
}

// Build assembles the tree. An entity whose parent is unknown hangs from the root.
func Build(entities []Entity, leaves []Leaf, unstamped int) *Tree {
	t := &Tree{Entities: map[int64]*Entity{}, Children: map[int64][]int64{}, ScopeKids: map[int64][]int64{},
		Leaves: leaves, byBox: map[int64][]int{}, byScope: map[int64][]int{}, Unstamped: unstamped}
	for i := range entities {
		t.Entities[entities[i].ID] = &entities[i]
	}
	ids := make([]int64, 0, len(t.Entities))
	for id := range t.Entities {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		e := t.Entities[id]
		parent := e.Parent
		if _, ok := t.Entities[parent]; !ok {
			parent = 0
		}
		t.Children[parent] = append(t.Children[parent], id)
		if e.Class == ClassScope {
			scope := e.ScopeParent
			if _, ok := t.Entities[scope]; !ok {
				scope = 0
			}
			t.ScopeKids[scope] = append(t.ScopeKids[scope], id)
		}
	}
	for i, leaf := range leaves {
		t.byBox[leaf.BoxEntity] = append(t.byBox[leaf.BoxEntity], i)
		t.byScope[leaf.ScopeEntity] = append(t.byScope[leaf.ScopeEntity], i)
	}
	return t
}

// BoxOf is the innermost box entity of leaf i (nil outside every box).
func (t *Tree) BoxOf(i int) *Entity { return t.Entities[t.Leaves[i].BoxEntity] }

// ScopeOf is the innermost scope entity of leaf i (nil outside every scope).
func (t *Tree) ScopeOf(i int) *Entity { return t.Entities[t.Leaves[i].ScopeEntity] }

// DirectLeaves are the leaves whose innermost entity (box or scope, by the entity's class) is id.
func (t *Tree) DirectLeaves(id int64) []int {
	e := t.Entities[id]
	if e != nil && e.Class == ClassScope {
		var direct []int
		for _, i := range t.byScope[id] {
			if t.Leaves[i].BoxEntity == 0 {
				direct = append(direct, i)
			}
		}
		return direct
	}
	return t.byBox[id]
}

// LeavesOf is the leaves of an entity: the box subtree's for a box, every leaf whose scope chain reaches it for a scope.
func (t *Tree) LeavesOf(id int64) []int {
	e := t.Entities[id]
	if e == nil {
		return nil
	}
	var result []int
	if e.Class == ClassScope {
		for i := range t.Leaves {
			if t.inScope(t.Leaves[i].ScopeEntity, id) {
				result = append(result, i)
			}
		}
		return result
	}
	for i := range t.Leaves {
		if t.inBox(t.Leaves[i].BoxEntity, id) {
			result = append(result, i)
		}
	}
	return result
}

func (t *Tree) inBox(entity, ancestor int64) bool {
	for _, e := range t.Chain(entity) {
		if e.ID == ancestor {
			return true
		}
	}
	return false
}

func (t *Tree) inScope(entity, ancestor int64) bool {
	for _, e := range t.ScopeChain(entity) {
		if e.ID == ancestor {
			return true
		}
	}
	return false
}

// Chain is the box-parent chain from id up (id first). It stops at a cycle.
func (t *Tree) Chain(id int64) []*Entity {
	return t.walk(id, func(e *Entity) int64 { return e.Parent })
}

// ScopeChain is the scope-parent chain from id up (id first).
func (t *Tree) ScopeChain(id int64) []*Entity {
	return t.walk(id, func(e *Entity) int64 { return e.ScopeParent })
}

func (t *Tree) walk(id int64, up func(*Entity) int64) []*Entity {
	var chain []*Entity
	seen := map[int64]bool{}
	for id != 0 && !seen[id] {
		seen[id] = true
		e := t.Entities[id]
		if e == nil {
			break
		}
		chain = append(chain, e)
		id = up(e)
	}
	return chain
}

// Coverage counts the leaves without a box entity, without a scope entity, and without either.
func (t *Tree) Coverage() (noBox, noScope, neither int) {
	for _, leaf := range t.Leaves {
		if leaf.BoxEntity == 0 {
			noBox++
		}
		if leaf.ScopeEntity == 0 {
			noScope++
		}
		if leaf.BoxEntity == 0 && leaf.ScopeEntity == 0 {
			neither++
		}
	}
	return noBox, noScope, neither
}

// Context is the collector context id an entity carries in its info (0: none).
func (e *Entity) Context() int64 { return e.InfoInt("context") }

// InfoInt is an integer field of the entity's info (0: none, or not a whole number).
func (e *Entity) InfoInt(key string) int64 {
	switch value := e.Info[key].(type) {
	case float64:
		if value == float64(int64(value)) {
			return int64(value)
		}
	case int64:
		return value
	case int:
		return int64(value)
	}
	return 0
}
