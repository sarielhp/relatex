package drawings

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// xyDiagram reads an xy-pic matrix: its entries are the objects.
func xyDiagram(record *Record) (*diagram, error) {
	if len(record.Others) > 0 {
		return nil, errors.New("words stand beside the objects and the arrows")
	}
	found := &diagram{}
	entries, empty, err := xyObjects(record)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		found.objects = append(found.objects, object{words: entry.Words, at: entry.At})
	}
	for _, arrow := range record.Arrows {
		drawn, seen, err := xyStyle(&arrow)
		if err != nil {
			return nil, err
		}
		if !seen {
			if len(arrow.Labels) > 0 {
				return nil, errors.New("words stand where no arrow is drawn")
			}
			continue
		}
		if arrow.Signs > ends(&arrow) {
			return nil, errors.New("a sign stands on an arrow")
		}
		if len(arrow.Ends) != 2 {
			return nil, errLooseEnd
		}
		from, to := entryAt(entries, arrow.Ends[0]), entryAt(entries, arrow.Ends[1])
		if from < 0 || to < 0 || nearer(empty, arrow.Ends[0], entries[from].At) || nearer(empty, arrow.Ends[1], entries[to].At) {
			return nil, errLooseEnd
		}
		joined := join{from: from, to: to, style: drawn}
		for _, label := range arrow.Labels {
			joined.labels = append(joined.labels, label.Words)
		}
		found.joins = append(found.joins, joined)
	}
	return found, nil
}

// xyObjects are the entries with words, and the empty ones.
func xyObjects(record *Record) (entries, empty []Entry, err error) {
	for _, entry := range record.Entries {
		switch {
		case entry.Sign:
			return nil, nil, errors.New("an object is a sign without words")
		case blank(entry.Words):
			empty = append(empty, entry)
		default:
			entries = append(entries, entry)
		}
	}
	return entries, empty, nil
}

// entryAt is the entry an arrow ends at, -1 when it is none: the entry whose middle is nearest, as far as an arrow may slide.
func entryAt(entries []Entry, at Point) int {
	best, near := -1, slide
	for index, entry := range entries {
		if far := distance(entry.At, at); far < near {
			best, near = index, far
		}
	}
	return best
}

// ends is how many signs an arrow has of its own: its tail and its head.
func ends(arrow *Arrow) int {
	count := 0
	for _, part := range []string{arrow.Tail, arrow.Head} {
		if xyPart(part) != "" {
			count++
		}
	}
	return count
}

// nearer tells that an arrow ends at an empty place rather than at an object.
func nearer(empty []Entry, end, object Point) bool {
	return slices.ContainsFunc(empty, func(entry Entry) bool { return distance(entry.At, end) < distance(object, end) })
}

// xyStyle reads the parts of an arrow, \ar@{tail stem head}; seen is false for an arrow that draws nothing.
func xyStyle(arrow *Arrow) (drawn style, seen bool, err error) {
	if variant := strings.TrimLeft(arrow.Stem, "^_"); strings.HasPrefix(variant, "3") {
		return drawn, false, errors.New("a triple arrow")
	}
	tail, stem, head := xyPart(arrow.Tail), xyPart(arrow.Stem), xyPart(arrow.Head)
	drawn.double = strings.HasPrefix(strings.TrimLeft(arrow.Stem, "^_"), "2") || stem == "=" || stem == ":"
	switch stem {
	case "-", "=":
	case "--", "==":
		drawn.line = "dashed"
	case ".", ":":
		drawn.line = "dotted"
	case "~", "~~":
		drawn.line = "wavy"
	case "":
		if tail == "" && head == "" {
			return drawn, false, nil
		}
		return drawn, false, errors.New("an arrow has a head and no line")
	default:
		return drawn, false, fmt.Errorf("the line %q of an arrow is not known", stem)
	}
	switch tail {
	case "":
	case "(", ")":
		drawn.hooked = true
	case "|":
		drawn.barred = true
	case ">":
		drawn.tailed = true
	case "<":
		drawn.back = 1
	case "<<":
		drawn.back = 2
	default:
		return drawn, false, fmt.Errorf("the tail %q of an arrow is not known", tail)
	}
	switch head {
	case "":
	case ">":
		drawn.heads = 1
	case ">>":
		drawn.heads = 2
	default:
		return drawn, false, fmt.Errorf("the head %q of an arrow is not known", head)
	}
	return drawn, true, nil
}

// xyPart is a part without its variant (^, _, 2, 3) and its braces: "^{(}" is "(".
func xyPart(part string) string {
	part = strings.TrimLeft(part, "^_123")
	part = strings.TrimSuffix(strings.TrimPrefix(part, "{"), "}")
	return strings.ReplaceAll(part, " ", "")
}
