// Package structure is the Go port of Relatex::StructureEvidence: a bounded ownership tree
// over retained blocks, not a complete document model.
package structure

import (
	"errors"
	"fmt"
	"slices"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/omap"
	"github.com/sarielhp/relatex/internal/records"
)

// asideLimit is the longest run of blocks owned elsewhere that still counts as an aside.
const asideLimit = 8

// ContextRecord is one typed context record from the collector stream.
type ContextRecord struct {
	Entity      int64
	Parent      int64
	Role        string
	BoxEntity   int64
	HasBox      bool
	ValidEntity bool
	ValidParent bool
	EntityError error
}

// DiagnosticRecord is a float/caption/equation diagnostic from the collector stream.
type DiagnosticRecord struct {
	Code      string
	Entity    int64
	HasEntity bool
	Float     int64
}

// BlockInput is one retained block placed into the ownership tree.
type BlockInput struct {
	ID     string
	Entity int64
	Type   string
}

// StreamInput holds the typed stream records needed to build a structure report.
type StreamInput struct {
	Protocol     string
	ListsEnabled bool
	Contexts     []ContextRecord
	Diagnostics  []DiagnosticRecord
	Frames       []records.Frame
	Parts        []records.BlockPart
}

// ContentItem is one child of a structure node: either a block ID or a child structure ID.
type ContentItem struct {
	Block     string
	Structure int64
	IsBlock   bool
}

// Node is one node of the ownership tree.
type Node struct {
	ID           int64
	Role         string
	Content      []ContentItem
	Continues    int64
	HasContinues bool
}

// Result is the typed structure report.
type Result struct {
	Status            string
	Nodes             []Node
	DiscardedEntities []int64
	Displaced         []string
}

type evidence struct {
	in        StreamInput
	blocks    []BlockInput
	contexts  *omap.Map[int64, ContextRecord]
	nodes     *omap.Map[int64, *Node]
	depth     map[int64]int64
	floats    map[int64]bool
	members   map[int64]bool
	tree      areas.Floats
	displaced []string
	closed    map[int64]bool
	open      []int64
}

// UnavailableResult is the typed report of a stream without the structure protocol.
func UnavailableResult() Result {
	return Result{Status: "unavailable", Nodes: []Node{}, DiscardedEntities: []int64{}}
}

// ContextBoxesTyped maps each context entity with a box_entity to its box entity.
func ContextBoxesTyped(contexts []ContextRecord) map[int64]int64 {
	boxes := map[int64]int64{}
	for _, ctx := range contexts {
		if ctx.HasBox {
			boxes[ctx.Entity] = ctx.BoxEntity
		}
	}
	return boxes
}

// BuildReport builds the typed ownership tree over retained blocks.
func BuildReport(in StreamInput, tree areas.Floats, blocks []BlockInput) (Result, error) {
	tree = areas.OrNone(tree)
	if in.Protocol != "0.6" {
		return UnavailableResult(), nil
	}
	e := &evidence{
		in: in, tree: tree, blocks: blocks,
		contexts: omap.New[int64, ContextRecord](),
		nodes:    omap.New[int64, *Node](),
		depth:    map[int64]int64{0: 0},
		closed:   map[int64]bool{},
	}
	e.contexts.Set(0, ContextRecord{Entity: 0, Parent: 0, Role: "document", ValidEntity: true, ValidParent: true})
	if err := e.inventory(); err != nil {
		return Result{}, err
	}
	e.ensureNode(0)
	if err := e.placeBlocks(); err != nil {
		return Result{}, err
	}
	e.linkContinuations()
	if err := e.verifyOrder(); err != nil {
		return Result{}, err
	}
	discarded := []int64{}
	for _, id := range e.contexts.Keys() {
		ctx, _ := e.contexts.Get(id)
		if ctx.Role != "paragraph" && !e.nodes.Has(id) {
			discarded = append(discarded, id)
		}
	}
	nodes := make([]Node, 0, e.nodes.Len())
	e.nodes.Each(func(_ int64, node *Node) { nodes = append(nodes, *node) })
	return Result{Status: "verified", Nodes: nodes, DiscardedEntities: discarded, Displaced: e.displaced}, nil
}

func (e *evidence) verifyOrder() error {
	ids := make([]string, len(e.blocks))
	seen := map[string]bool{}
	for index, block := range e.blocks {
		if seen[block.ID] {
			return failError("Duplicate or interleaved structural blocks")
		}
		seen[block.ID] = true
		ids[index] = block.ID
	}
	if !slices.Equal(e.flatten(0), ids) {
		return failError("Duplicate or interleaved structural blocks")
	}
	return nil
}

func (e *evidence) context(entity int64) (ContextRecord, error) {
	ctx, ok := e.contexts.Get(entity)
	if !ok {
		return ContextRecord{}, fmt.Errorf("key not found: %d", entity)
	}
	return ctx, nil
}

func (e *evidence) parent(entity int64) int64 {
	ctx, _ := e.contexts.Get(entity)
	return ctx.Parent
}

// placeBlocks places each block into its owner's node in reading order, or into the open
// container when floating or displaced.
func (e *evidence) placeBlocks() error {
	e.displaced = nil
	container := int64(0)
	targets := make([]int64, len(e.blocks))
	floating := make([]bool, len(e.blocks))
	for index, block := range e.blocks {
		target, err := e.target(block)
		if err != nil {
			return err
		}
		targets[index] = target
		floating[index] = e.inFloat(block.Entity)
	}
	for index, block := range e.blocks {
		entity := targets[index]
		var node *Node
		switch {
		case floating[index]:
			container = e.pastCode(container, following(targets, floating, index+1))
			if member := e.floatMember(entity); member != 0 {
				node = e.ensureMemberNode(entity, member, container)
			}
			entity = container
		case e.isAside(block.Type, entity, container, following(targets, floating, index+1)):
			e.displaced = append(e.displaced, block.ID)
			entity = container
		default:
			e.closeOutside(entity)
			container = entity
		}
		if node == nil {
			node = e.ensureNode(entity)
		}
		node.Content = append(node.Content, ContentItem{Block: block.ID, IsBlock: true})
	}
	return nil
}

// pastCode is where a float after the blocks of the container stands: outside a listing that does not go on after it,
// for a listing holds its lines alone.
func (e *evidence) pastCode(container int64, next []int64) int64 {
	ctx, _ := e.contexts.Get(container)
	if ctx.Role != "code" || slices.Contains(next, container) {
		return container
	}
	e.closeOutside(ctx.Parent)
	return ctx.Parent
}

func (e *evidence) floatMember(entity int64) int64 {
	member := int64(0)
	for ; entity != 0; entity = e.parent(entity) {
		if e.memberEntities()[entity] {
			member = entity
		}
	}
	return member
}

func (e *evidence) ensureMemberNode(entity, member, container int64) *Node {
	if node, ok := e.nodes.Get(entity); ok {
		return node
	}
	parent := e.ensureNode(container)
	if entity != member {
		parent = e.ensureMemberNode(e.parent(entity), member, container)
	}
	ctx, _ := e.contexts.Get(entity)
	node := &Node{ID: entity, Role: ctx.Role, Content: []ContentItem{}}
	e.nodes.Set(entity, node)
	parent.Content = append(parent.Content, ContentItem{Structure: entity})
	return node
}

func (e *evidence) memberEntities() map[int64]bool {
	if e.members != nil {
		return e.members
	}
	e.members = map[int64]bool{}
	for _, ctx := range e.in.Contexts {
		if !ctx.ValidEntity {
			continue
		}
		if _, member := e.tree.MemberFloat(ctx.Entity); member {
			e.members[ctx.Entity] = true
		}
	}
	return e.members
}

func following(targets []int64, floating []bool, start int) []int64 {
	result := []int64{}
	for index := start; index < len(targets) && len(result) < asideLimit; index++ {
		if !floating[index] {
			result = append(result, targets[index])
		}
	}
	return result
}

func (e *evidence) target(block BlockInput) (int64, error) {
	ctx, ok := e.contexts.Get(block.Entity)
	if !ok {
		return 0, failError("Unknown block context")
	}
	if ctx.Role == "unordered_list" || ctx.Role == "ordered_list" || ctx.Role == "description_list" || ctx.Role == "paragraph" {
		return ctx.Parent, nil
	}
	return block.Entity, nil
}

func (e *evidence) isAside(blockType string, entity, container int64, next []int64) bool {
	if blockType != "section" {
		return e.isDisplaced(entity, container, next)
	}
	if e.isClosed(entity) {
		return true
	}
	first := e.frameFirst(entity)
	return first != 0 && e.within(container, first) && e.isDisplaced(entity, first, next)
}

func (e *evidence) frameFirst(entity int64) int64 {
	for _, frame := range e.in.Frames {
		if frame.Type != "page" || frame.Entity != entity || frame.Page < 2 {
			continue
		}
		for _, other := range e.in.Frames {
			if other.Type == "page" && other.Frame == frame.Frame && other.Page == 1 {
				return other.Entity
			}
		}
	}
	return 0
}

func (e *evidence) isDisplaced(entity, container int64, next []int64) bool {
	if entity == container {
		return false
	}
	if e.isClosed(entity) {
		return true
	}
	if e.within(entity, container) {
		return false
	}
	for _, owner := range next {
		if owner == container || e.within(owner, container) {
			return true
		}
	}
	return false
}

func (e *evidence) closeOutside(entity int64) {
	path := e.path(entity)
	if e.open == nil {
		e.open = []int64{0}
	}
	for _, node := range e.open {
		if !slices.Contains(path, node) {
			e.closed[node] = true
		}
	}
	e.open = path
}

func (e *evidence) path(entity int64) []int64 {
	chain := []int64{entity}
	for chain[len(chain)-1] != 0 {
		chain = append(chain, e.parent(chain[len(chain)-1]))
	}
	return chain
}

func (e *evidence) within(entity, ancestor int64) bool {
	return slices.Contains(e.path(entity), ancestor)
}

func (e *evidence) isClosed(entity int64) bool {
	return slices.ContainsFunc(e.path(entity), func(node int64) bool { return e.closed[node] })
}

func (e *evidence) inventory() error {
	for _, ctx := range e.in.Contexts {
		if ctx.ValidEntity && e.contexts.Has(ctx.Entity) {
			return failError("Duplicate structural entity")
		}
		parent, ok := e.contexts.Get(ctx.Parent)
		if !ctx.ValidParent || !ok || parent.Role == "paragraph" {
			return failError("Invalid structural parent")
		}
		if err := e.validateListContext(ctx.Role, parent.Role); err != nil {
			return err
		}
		if !ctx.ValidEntity {
			return errors.New("expected an integer")
		}
		e.depth[ctx.Entity] = e.depth[ctx.Parent] + 1
		if e.depth[ctx.Entity] > 64 {
			return failError("Structural depth limit")
		}
		e.contexts.Set(ctx.Entity, ctx)
	}
	return nil
}

func (e *evidence) floatEntities() map[int64]bool {
	if e.floats != nil {
		return e.floats
	}
	e.floats = map[int64]bool{}
	for entity := range e.memberEntities() {
		e.floats[entity] = true
	}
	for _, diag := range e.in.Diagnostics {
		if !diag.HasEntity {
			continue
		}
		display, _ := e.tree.DisplayFloat(diag.Entity)
		switch diag.Code {
		case "float_context":
			e.floats[diag.Entity] = true
		case "caption_context":
			e.floats[diag.Entity] = e.floats[diag.Entity] || diag.Float > 0
		case "equation_context":
			e.floats[diag.Entity] = e.floats[diag.Entity] || display > 0
		}
	}
	return e.floats
}

func (e *evidence) inFloat(entity int64) bool {
	for entity != 0 {
		if e.floatEntities()[entity] {
			return true
		}
		entity = e.parent(entity)
	}
	return false
}

func (e *evidence) ensureNode(entity int64) *Node {
	if node, ok := e.nodes.Get(entity); ok {
		return node
	}
	ctx, _ := e.context(entity)
	var parent *Node
	if entity != 0 {
		parent = e.ensureNode(ctx.Parent)
	}
	node := &Node{ID: entity, Role: ctx.Role, Content: []ContentItem{}}
	e.nodes.Set(entity, node)
	if parent != nil {
		parent.Content = append(parent.Content, ContentItem{Structure: entity})
	}
	return node
}

func (e *evidence) validateListContext(role, parentRole string) error {
	if role != "unordered_list" && role != "ordered_list" && role != "description_list" && role != "list_item" {
		return nil
	}
	if !e.in.ListsEnabled {
		return failError("List context without external list protocol")
	}
	if role != "list_item" {
		return nil
	}
	if parentRole == "unordered_list" || parentRole == "ordered_list" || parentRole == "description_list" {
		return nil
	}
	return failError("List item without list parent")
}

func (e *evidence) linkContinuations() {
	for _, part := range e.in.Parts {
		if part.Type != "continued" {
			continue
		}
		node, ok := e.nodes.Get(part.Entity)
		if !ok {
			continue
		}
		if first, found := e.nodes.Get(part.Of); found && first.Role == node.Role {
			node.Continues = part.Of
			node.HasContinues = true
		}
	}
}

func (e *evidence) flatten(entity int64) []string {
	node, _ := e.nodes.Get(entity)
	result := []string{}
	for _, item := range node.Content {
		if item.IsBlock {
			result = append(result, item.Block)
			continue
		}
		result = append(result, e.flatten(item.Structure)...)
	}
	return result
}

type failError string

func (e failError) Error() string { return string(e) }
