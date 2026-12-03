package papersource

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

// Flow provenance (plan step F5): each node made from a reading block or structure node names, in
// its provenance, the TeX-time ids that bind it to what TeX printed, so the checks need no reading
// of their own:
//   - "flow": the flow items the block holds, as runs [owner, first slot, last slot] of the ids the
//     glyph map stamps on every shipped glyph;
//   - "entity": the print-tree entity of the block's or structure node's context (the tree entity
//     whose info.context it is), by which a float's, caption's, or framed container's glyphs are bound;
//   - "formula": a math node's formula, the glyph map's formula column.
//
// The checks bind a node to its glyphs by these ids, and judge text, pages and order from the glyph
// map and the ordinary PDF (decisions 196, 200); the product's own pages are not part of it.

// addFlowProvenance writes the ids into the provenance of every node whose inspection key is a
// reading block or structure node (flow, entity) or a math occurrence (formula). A run-in title's slots are its block's.
func (s *Source) addFlowProvenance(document *paperdoc.Document, rv ReadingView, tree []printtree.Entity) {
	computed := computeFlowProvenance(document, rv, tree, s.retention, s.flowBlocks)
	applyFlowProvenance(document, computed)
}

func computeFlowProvenance(document *paperdoc.Document, rv ReadingView, tree []printtree.Entity,
	occurrences []MathOccurrence, flowBlocks map[reading.SlotKey]string) map[string]NodeFlowProvenance {
	runs := flowRuns(flowBlocks)
	entities := blockEntities(rv, contextEntities(tree))
	formulas := occurrenceFormulas(occurrences)
	result := map[string]NodeFlowProvenance{}
	for _, id := range slices.Sorted(maps.Keys(document.Nodes)) {
		node := document.Nodes[id]
		if node == nil {
			continue
		}
		key := nodeInspectionKey(node)
		var prov NodeFlowProvenance
		if flow, ok := runs[key]; ok {
			prov.Flow, prov.HasFlow = flow, true
		}
		if entity, ok := entities[key]; ok {
			prov.Entity, prov.HasEntity = entity, true
		}
		if formula, ok := formulas[key]; ok && node.Type == "math" {
			prov.Formula, prov.HasFormula = formula, true
		}
		if prov.HasFlow || prov.HasEntity || prov.HasFormula {
			result[id] = prov
		}
	}
	return result
}

// contextEntities are the print-tree entities by the context they open; a context two entities
// name (a list and its item label box) is the first one's.
func contextEntities(tree []printtree.Entity) map[int64]int64 {
	result := map[int64]int64{}
	for _, entity := range tree {
		context := entity.Context()
		if _, seen := result[context]; context > 0 && !seen {
			result[context] = entity.ID
		}
	}
	return result
}

// blockEntities are the tree entities of the reading's blocks and structure nodes (main and note) by inspection key.
func blockEntities(rv ReadingView, contexts map[int64]int64) map[string]int64 {
	result := map[string]int64{}
	addBlocks := func(blocks []ReadingBlockView) {
		for _, block := range blocks {
			if entity, found := contexts[block.Entity]; block.Entity > 0 && found {
				result[block.ID] = entity
			}
		}
	}
	addStructure := func(scope string, nodeIDs []int64) {
		for _, context := range nodeIDs {
			if entity, found := contexts[context]; found {
				result[scope+"/structure:"+strconv.FormatInt(context, 10)] = entity
			}
		}
	}
	addBlocks(rv.Blocks)
	addStructure("main", rv.Structure)
	for _, note := range rv.Notes {
		addBlocks(note.Blocks)
		addStructure(strconv.FormatInt(note.ID, 10), note.Structure)
	}
	return result
}

// occurrenceFormulas are the formulas of the math retention's occurrences by occurrence id.
func occurrenceFormulas(occurrences []MathOccurrence) map[string]int64 {
	result := map[string]int64{}
	for _, occurrence := range occurrences {
		if occurrence.Formula > 0 {
			result[occurrence.ID] = occurrence.Formula
		}
	}
	return result
}

// flowRuns are the slot runs of each block: the (owner, slot) pairs of its flow items, pages
// merged, sorted and joined where the slots are consecutive.
func flowRuns(slots map[reading.SlotKey]string) map[string][][3]int64 {
	pairs := map[string]map[[2]int64]bool{}
	for key, block := range slots {
		block = strings.TrimSuffix(block, reading.TitleSuffix)
		if pairs[block] == nil {
			pairs[block] = map[[2]int64]bool{}
		}
		pairs[block][[2]int64{key.Owner, key.Slot}] = true
	}
	result := make(map[string][][3]int64, len(pairs))
	for block, set := range pairs {
		sorted := slices.SortedFunc(maps.Keys(set), func(a, b [2]int64) int {
			return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1]))
		})
		var runs [][3]int64
		for _, pair := range sorted {
			if n := len(runs); n > 0 && runs[n-1][0] == pair[0] && runs[n-1][2] == pair[1]-1 {
				runs[n-1][2] = pair[1]
				continue
			}
			runs = append(runs, [3]int64{pair[0], pair[1], pair[1]})
		}
		result[block] = runs
	}
	return result
}
