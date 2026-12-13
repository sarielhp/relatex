package tables

import "slices"

// listRoles are the structure roles a list in a cell is read from.
var listRoles = []string{"ordered_list", "unordered_list", "description_list"}

// cellListScope is what a table's cell lists are read from: each reading span's paragraph entity
// (the block it was read in), the structure contexts by entity, and the contexts every span of
// the table lies in (the lists and items around the table itself, which no cell holds).
type cellListScope struct {
	entities map[*Span]int64
	contexts map[int64]ContextNode
	outside  map[int64]bool
}

// newCellListScope is the scope of a table whose reading spans are selected, read from the blocks
// before the grid replaces them.
func (e *rich) newCellListScope(selected []*Span) *cellListScope {
	scope := &cellListScope{entities: map[*Span]int64{}, contexts: map[int64]ContextNode{}}
	for _, ctx := range e.contexts {
		scope.contexts[ctx.Entity] = ctx
	}
	for _, block := range e.blocks {
		if !block.HasEntity {
			continue
		}
		for _, sp := range block.Content {
			scope.entities[sp] = block.Entity
		}
	}
	scope.outside = scope.commonContexts(selected)
	return scope
}

// chain is the structure contexts a span was read in, innermost first (nil when its block is not
// known).
func (s *cellListScope) chain(sp *Span) []int64 {
	entity, ok := s.entities[sp]
	if !ok {
		return nil
	}
	result := []int64{}
	for len(result) < 64 {
		context, known := s.contexts[entity]
		if !known {
			break
		}
		result = append(result, entity)
		if !context.HasParent || context.Parent == entity {
			break
		}
		entity = context.Parent
	}
	return result
}

// commonContexts are the contexts every span of the table with a known block lies in.
func (s *cellListScope) commonContexts(spans []*Span) map[int64]bool {
	var common map[int64]bool
	for _, sp := range spans {
		chain := s.chain(sp)
		if chain == nil {
			continue
		}
		if common == nil {
			common = map[int64]bool{}
			for _, entity := range chain {
				common[entity] = true
			}
			continue
		}
		for entity := range common {
			if !slices.Contains(chain, entity) {
				delete(common, entity)
			}
		}
	}
	return common
}

// cellLists is the lists TeX set in a cell (an itemize in a p column, papers2/0309, papers4/0977),
// read from the structure contexts of the cell's content spans: each list once, in the order it
// opens, its kind, the list item it is nested in (none for a list the cell holds directly) and its
// items, each the span range [start, end) of the cell's content it was read in. The content stays
// the cell's inline spans; the lists name the ranges. Nil when the cell holds no list.
func (s *cellListScope) cellLists(content []*Span) []*CellList {
	if s == nil {
		return nil
	}
	lists := map[int64]*CellList{}
	order := []int64{}
	for index, sp := range content {
		chain := s.chain(sp)
		for position, entity := range chain {
			if s.outside[entity] || s.contexts[entity].Role != "list_item" || position+1 >= len(chain) {
				continue
			}
			list := chain[position+1]
			if !slices.Contains(listRoles, s.contexts[list].Role) {
				continue
			}
			if _, seen := lists[list]; !seen {
				order = append(order, list)
				entry := &CellList{Type: s.contexts[list].Role, Entity: list}
				if parent := s.enclosingItem(chain[position+2:]); parent != 0 {
					entry.Item, entry.HasItem = parent, true
				}
				lists[list] = entry
			}
			lists[list].Items = extendItem(lists[list].Items, entity, int64(index))
		}
	}
	if len(order) == 0 {
		return nil
	}
	result := make([]*CellList, len(order))
	for index, list := range order {
		result[index] = lists[list]
	}
	return result
}

// enclosingItem is the nearest list item of the cell in the chain, 0 when none.
func (s *cellListScope) enclosingItem(chain []int64) int64 {
	for _, entity := range chain {
		if s.outside[entity] {
			return 0
		}
		if s.contexts[entity].Role == "list_item" {
			return entity
		}
	}
	return 0
}

// extendItem widens the item's span range to the span at index, adding the item when it is new.
func extendItem(items []*CellListItem, entity, index int64) []*CellListItem {
	for _, item := range items {
		if item.Entity == entity {
			item.End = index + 1
			return items
		}
	}
	return append(items, &CellListItem{Entity: entity, Start: index, End: index + 1})
}
