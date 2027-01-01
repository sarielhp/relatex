package browser

import (
	"errors"
	"fmt"
	"slices"

	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/reportclone"
)

// pageInventory is what the browser read on one check page of a split book: the inventory the
// whole page would give, and the marks the merge needs (marksScript).
type pageInventory struct {
	name      string
	inventory ojson.Object
	marks     ojson.Object
}

// marksScript reads what joins a split book's check pages into the whole page's inventory: for each
// structure the inventory lists, the id it continues (a continued copy has none of its own), and the
// address of every link (the inventory counts the ones the page cannot resolve, brokenLinks), whose
// target another check page may hold; those of the first page's notices are in neither (browser_inventory.js).
const marksScript = `({
  continued: [...document.querySelectorAll('main [data-structure]')].map(e => e.getAttribute('data-split-continued')),
  links: [...document.querySelectorAll('a')].filter(e => !e.matches('.print-notices a[href^="http"]'))
    .flatMap(e => e.hasAttribute('data-web-run') ? [...e.children].filter(c => c.dataset.webPiece).map(() => e) : [e]).map(e => e.getAttribute('href')),
  shells: [...document.querySelectorAll('main [data-structure]')].map(e => [...e.children].filter(c => c.hasAttribute('data-split-continued')).length),
  fonts: [...document.querySelectorAll('main [data-text-style]:not([data-join-cont])')].some(e => getComputedStyle(e).fontFamily.startsWith('ltd-'))
})`

// mergeInventories is the whole page's inventory from its check pages (split.CheckPages): the frame
// first, then the parts of main in order. The frame (all but main's content) is in every page, so
// each page adds what it holds beyond the frame: a list gets the page's entries less the frame's
// (which must be among them), a count the page's count less the frame's; a flag holds where it holds
// on every page; any other value is the same on every page. A structure continued from an earlier
// page (the document element, a part) adds its children to the structure it continues. A link
// resolves when any page holds its target, so brokenLinks counts the links no page resolves.
// Resources are the files any page loaded. A page that differs otherwise is an error.
func mergeInventories(pages []pageInventory) (ojson.Object, error) {
	if len(pages) < 2 {
		return nil, errors.New("a split book's check needs its frame and at least one part")
	}
	frame := pages[0].inventory
	merged := slices.Clone(frame)
	for position, pair := range frame {
		key := pair.Key()
		column := make([]any, len(pages))
		for index, page := range pages {
			if !page.inventory.Has(key) || len(page.inventory) != len(frame) {
				return nil, fmt.Errorf("%s: the inventory's fields differ from the frame's", page.name)
			}
			column[index] = page.inventory.Get(key)
		}
		var value any
		var err error
		switch key {
		case "structures":
			value, err = mergeStructures(pages)
		case "platform_fonts":
			value, err = joinedFonts(pages, column)
		case "resources":
			value, err = unionLists(column)
		case "brokenLinks":
			continue // counted once ids and page breaks are merged (below)
		default:
			value, err = mergeValues(column)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		merged[position][1] = value
	}
	broken, err := brokenLinks(pages, merged)
	if err != nil {
		return nil, err
	}
	if merged.Has("brokenLinks") {
		merged = merged.Set("brokenLinks", broken)
	}
	return reportclone.Clone(merged, nil), nil
}

// mergeValues joins one value over the pages, the frame's first.
func mergeValues(column []any) (any, error) {
	switch frame := column[0].(type) {
	case ojson.Object:
		return mergeObjects(frame, column)
	case []any:
		return mergeLists(frame, column)
	case int64:
		total := frame
		for _, value := range column[1:] {
			count, ok := value.(int64)
			if !ok || count < frame {
				return nil, fmt.Errorf("a page counts %v where the frame counts %d", value, frame)
			}
			total += count - frame
		}
		return total, nil
	case bool:
		all := frame
		for _, value := range column[1:] {
			flag, ok := value.(bool)
			if !ok {
				return nil, fmt.Errorf("a page reads %v where the frame reads a flag", value)
			}
			all = all && flag
		}
		return all, nil
	default:
		for _, value := range column[1:] {
			if string(ojson.Marshal(value)) != string(ojson.Marshal(frame)) {
				return nil, fmt.Errorf("a page reads %s where the frame reads %s", prefix(generate(value), 200), prefix(generate(frame), 200))
			}
		}
		return frame, nil
	}
}

func mergeObjects(frame ojson.Object, column []any) (any, error) {
	merged := ojson.Object{}
	for _, pair := range frame {
		values := make([]any, len(column))
		for index, value := range column {
			object, ok := value.(ojson.Object)
			if !ok || !object.Has(pair.Key()) || len(object) != len(frame) {
				return nil, errors.New("a page's object differs from the frame's in its fields")
			}
			values[index] = object.Get(pair.Key())
		}
		value, err := mergeValues(values)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", pair.Key(), err)
		}
		merged = append(merged, ojson.Pair{pair.Key(), value})
	}
	return merged, nil
}

// mergeLists is the frame's entries, then each page's entries less the frame's, in order.
func mergeLists(frame []any, column []any) (any, error) {
	merged := append([]any{}, frame...)
	for _, value := range column[1:] {
		list, ok := value.([]any)
		if !ok {
			return nil, fmt.Errorf("a page reads %v where the frame reads a list", value)
		}
		rest, err := withoutFrame(list, frame)
		if err != nil {
			return nil, err
		}
		merged = append(merged, rest...)
	}
	return merged, nil
}

// withoutFrame is list less one entry equal to each of frame's: the frame's entries must all be
// among the page's.
func withoutFrame(list, frame []any) ([]any, error) {
	wanted := map[string]int{}
	for _, entry := range frame {
		wanted[string(ojson.Marshal(entry))]++
	}
	rest := make([]any, 0, len(list))
	for _, entry := range list {
		key := string(ojson.Marshal(entry))
		if wanted[key] > 0 {
			wanted[key]--
			continue
		}
		rest = append(rest, entry)
	}
	for key, missing := range wanted {
		if missing > 0 {
			return nil, fmt.Errorf("a page lacks the frame's entry %s", prefix(key, 200))
		}
	}
	return rest, nil
}

// unionLists is every entry any page lists, once, in the order first seen.
func unionLists(column []any) (any, error) {
	seen := map[string]bool{}
	union := []any{}
	for _, value := range column {
		list, ok := value.([]any)
		if !ok {
			return nil, fmt.Errorf("a page reads %v where a list was expected", value)
		}
		for _, entry := range list {
			if key := string(ojson.Marshal(entry)); !seen[key] {
				seen[key] = true
				union = append(union, entry)
			}
		}
	}
	return union, nil
}

// mergeStructures joins the pages' structures in order: a continued copy (marked by the id it
// continues) adds its children to the structure of that id listed before it, of the same type.
func mergeStructures(pages []pageInventory) (any, error) {
	merged := []any{}
	at := map[string]int{}
	for _, page := range pages {
		structures, _ := page.inventory.Get("structures").([]any)
		continued, _ := page.marks.Get("continued").([]any)
		shells, _ := page.marks.Get("shells").([]any)
		if len(continued) != len(structures) || len(shells) != len(structures) {
			return nil, fmt.Errorf("%s: %d structures but %d continuation marks", page.name, len(structures), len(continued))
		}
		for index, value := range structures {
			entry, ok := value.(ojson.Object)
			if !ok {
				return nil, fmt.Errorf("%s: a structure is not an object", page.name)
			}
			entry = withoutShells(entry, shells[index])
			id, marked := continued[index].(string)
			if !marked {
				at[toS(entry.Get("id"))] = len(merged)
				merged = append(merged, entry)
				continue
			}
			position, known := at[id]
			if !known || toS(entry.Get("id")) != "" {
				return nil, fmt.Errorf("%s: a continued structure names #%s, which no earlier page opened", page.name, id)
			}
			opened, isObject := merged[position].(ojson.Object)
			if !isObject {
				return nil, fmt.Errorf("%s: the continued #%s is not an object", page.name, id)
			}
			if string(ojson.Marshal(opened.Get("type"))) != string(ojson.Marshal(entry.Get("type"))) {
				return nil, fmt.Errorf("%s: the continued #%s is of another type", page.name, id)
			}
			children := append(append([]any{}, asList(opened.Get("children"))...), asList(entry.Get("children"))...)
			merged[position] = opened.Set("children", children)
		}
	}
	return merged, nil
}

func asList(value any) []any {
	list, _ := value.([]any)
	return list
}
