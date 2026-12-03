package reading

import "fmt"

// unobservedCellStyles: a table set in a direct TeX font is read from the paragraph that holds
// it, whose items name no font (paper 139's affiliations in \font\dos=cmti10). The cell's own
// flow owners carry the font: a cell whose owners print one direct font has that font's style.
func unobservedCellStyles(candidates []*FlowCandidate, owners map[any]*StyleValue) map[string]*StyleValue {
	result := map[string]*StyleValue{}
	conflicting := map[string]bool{}
	for _, row := range candidates {
		style, ok := owners[row.Owner]
		if !ok {
			continue
		}
		for _, item := range row.Items {
			name, inCell := cellKey(item)
			if !inCell {
				continue
			}
			if known, seen := result[name]; seen && !sameStyle(known, style) {
				conflicting[name] = true
			}
			result[name] = style
		}
	}
	for name := range conflicting {
		delete(result, name)
	}
	return result
}

func cellKey(item *FlowItem) (string, bool) {
	if item.Table == nil || item.TableCell == nil {
		return "", false
	}
	return fmt.Sprint(item.Table, "/", item.TableCell), true
}

// fallbackStyle is the direct TeX font style of an item: the font the item names, else its
// owner's, else its table cell's.
func (e *Evidence) fallbackStyle(owner *FlowCandidate, item *FlowItem) *StyleValue {
	if item.HasFont {
		if style, found := e.fontStyles[item.Font]; found {
			return style
		}
	}
	if style, ok := e.ownerStyles[owner.Owner]; ok {
		return style
	}
	if name, inCell := cellKey(item); inCell {
		return e.cellStyles[name]
	}
	return nil
}
