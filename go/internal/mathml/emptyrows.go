package mathml

import "strings"

// emptyRowParents are the elements whose children are a sequence of rows, so an empty mrow
// among their children carries nothing: TeX's {} empty group (amsmath's leading {}{} on an
// equation, books/0003's {\mathrm{N}}_{\le r}{}{\left(\mathrm{p}\right)}) collects as one.
// Positional children (scripts, fractions, roots, accents, multiscripts) are not sequence
// children: an empty mrow there is an argument whose removal would change the element's arity.
var emptyRowParents = map[string]bool{
	"math": true, "mrow": true, "mstyle": true, "mpadded": true, "mphantom": true,
	"msqrt": true, "mtd": true,
}

// sourceSpan is a byte range of source.
type sourceSpan struct {
	start, end int
}

// rowScanFrame is one open element while DropEmptyRows scans source.
type rowScanFrame struct {
	name       string
	start      int
	attrFree   bool
	hasContent bool
	drops      []sourceSpan
}

// scanTag is one XML tag found in source.
type scanTag struct {
	start, end          int
	name                string
	closing, selfClosed bool
	attrFree            bool
}

// DropEmptyRows removes empty mrow elements that carry no attributes and stand among a
// sequence of rows. A mrow with an id, intent, class or any other attribute stays: links,
// browser checks and speech projection read it. Positional empty mrow arguments stay too.
// Source that is not well-formed is returned unchanged.
func DropEmptyRows(source string) string {
	if !strings.Contains(source, "mrow") {
		return source
	}
	drops, ok := emptyRowDrops(source)
	if !ok || len(drops) == 0 {
		return source
	}
	var out strings.Builder
	out.Grow(len(source))
	last := 0
	for _, drop := range drops {
		out.WriteString(source[last:drop.start])
		last = drop.end
	}
	out.WriteString(source[last:])
	return out.String()
}

// emptyRowDrops scans source and returns the byte spans of the empty rows to remove, in
// source order; ok is false when a tag or the element nesting is malformed.
func emptyRowDrops(source string) ([]sourceSpan, bool) {
	stack := []rowScanFrame{{}}
	pos := 0
	for pos < len(source) {
		open := strings.IndexByte(source[pos:], '<')
		if open < 0 {
			stack[len(stack)-1].hasContent = true
			break
		}
		open += pos
		if open > pos {
			stack[len(stack)-1].hasContent = true
		}
		tag, ok := readScanTag(source, open)
		if !ok {
			return nil, false
		}
		if !applyScanTag(&stack, tag) {
			return nil, false
		}
		pos = tag.end
	}
	if len(stack) != 1 {
		return nil, false
	}
	return stack[0].drops, true
}

// applyScanTag updates the open-element stack for one tag; it reports whether the tag is
// well-formed against the stack.
func applyScanTag(stack *[]rowScanFrame, tag scanTag) bool {
	frames := *stack
	if tag.closing {
		if len(frames) < 2 || frames[len(frames)-1].name != tag.name {
			return false
		}
		frame := frames[len(frames)-1]
		frames = frames[:len(frames)-1]
		parent := &frames[len(frames)-1]
		if isEmptyRow(frame.name, frame.attrFree, frame.hasContent) && emptyRowParents[parent.name] {
			parent.drops = append(parent.drops, sourceSpan{frame.start, tag.end})
		} else {
			parent.hasContent = true
			parent.drops = append(parent.drops, frame.drops...)
		}
		*stack = frames
		return true
	}
	if tag.selfClosed {
		parent := &frames[len(frames)-1]
		if isEmptyRow(tag.name, tag.attrFree, false) && emptyRowParents[parent.name] {
			parent.drops = append(parent.drops, sourceSpan{tag.start, tag.end})
		} else {
			parent.hasContent = true
		}
		*stack = frames
		return true
	}
	*stack = append(*stack, rowScanFrame{name: tag.name, start: tag.start, attrFree: tag.attrFree})
	return true
}

// isEmptyRow reports whether an element is an attribute-free mrow that holds nothing.
func isEmptyRow(name string, attrFree, hasContent bool) bool {
	return name == "mrow" && attrFree && !hasContent
}

// readScanTag reads the tag beginning at source[start] (a '<'). It rejects declarations,
// comments and unterminated tags.
func readScanTag(source string, start int) (scanTag, bool) {
	if start+1 >= len(source) {
		return scanTag{}, false
	}
	tag := scanTag{start: start}
	at := start + 1
	if source[at] == '/' {
		tag.closing = true
		at++
	}
	nameStart := at
	for at < len(source) && isTagNameByte(source[at]) {
		at++
	}
	if at == nameStart {
		return scanTag{}, false
	}
	tag.name = source[nameStart:at]
	end, ok := tagClose(source, at)
	if !ok {
		return scanTag{}, false
	}
	tag.end = end
	if tag.closing {
		tag.attrFree = strings.TrimSpace(source[at:end-1]) == ""
		return tag, true
	}
	interior := strings.TrimSpace(source[at : end-1])
	tag.selfClosed = strings.HasSuffix(interior, "/")
	tag.attrFree = interior == "" || interior == "/"
	return tag, true
}

// tagClose finds the '>' closing a tag that begins its interior at from, skipping quoted
// attribute values, and returns the byte after it.
func tagClose(source string, from int) (int, bool) {
	var quote byte
	for at := from; at < len(source); at++ {
		switch character := source[at]; {
		case quote != 0:
			if character == quote {
				quote = 0
			}
		case character == '"' || character == '\'':
			quote = character
		case character == '>':
			return at + 1, true
		case character == '<':
			return 0, false
		}
	}
	return 0, false
}

// isTagNameByte reports whether b can stand in an XML element name (MathML names only use
// ASCII letters and digits in practice).
func isTagNameByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '-' || b == '_'
}
