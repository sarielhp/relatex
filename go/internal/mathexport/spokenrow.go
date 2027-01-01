package mathexport

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// What makes a row of elements no plain sequence of words: letters that spell a word, texts that touch, boxes
// set over each other. Such a row has no words (SpokenName), because they would claim an order or a parting
// that is not printed.

// maxSpelledLetters is the number of single letters in a row that are read as a word, not as a product.
const maxSpelledLetters = 4

var (
	oneLetter   = regexp.MustCompile(`^[A-Za-z]$`)
	letterWord  = regexp.MustCompile(`^[A-Za-z]{2,}$`)
	wordEnd     = regexp.MustCompile(`[\p{L}\p{N}]$`)
	wordStart   = regexp.MustCompile(`^[\p{L}\p{N}]`)
	ordinalMark = regexp.MustCompile(`^(?:st|nd|rd|th)\b`)
	thousands   = regexp.MustCompile(`^\d{3}(?:\.\d+)?$`)
	pulledBack  = regexp.MustCompile(`margin-inline-start:-([\d.]+)(pt|em)`) // a negative space on the page
	firstDigits = regexp.MustCompile(`^\d{1,3}$`)
)

// checkRow fails for a row that is not read part after part; it joins the digits of 1{,}000 in parts.
func (s *speaker) checkRow(elements []*Node, parts []speech) {
	s.joinThousands(elements, parts)
	letters, said := 0, 0
	displaced := false
	var before *Node
	for index, element := range elements {
		if parts[index].text == "" && !drawn(element) {
			if wordSpace(element) {
				letters, before = 0, nil
			}
			continue // an invisible operator, a kern or a joined digit
		}
		said++
		displaced = displaced || element.Name == "mpadded" && (length(element, "width") == 0 || length(element, "lspace") != 0)
		if oneLetter.MatchString(strings.Map(plainLetter, tokenText(element))) && len(element.Elements()) == 0 {
			letters++
		} else {
			letters = 0
		}
		if letters == maxSpelledLetters || touches(before, edgeToken(element, true)) {
			s.fail()
		}
		before = edgeToken(element, false)
	}
	if displaced && said > 1 {
		s.fail()
	}
}

// touches reports whether two tokens beside each other may be one printed word: the words would part it.
func touches(before, after *Node) bool {
	if before == nil || after == nil {
		return false
	}
	left, right := strings.Map(plainLetter, tokenText(before)), strings.Map(plainLetter, tokenText(after))
	switch {
	case letterWord.MatchString(left) && oneLetter.MatchString(right) && after.Get("mathvariant") == "normal":
		return true
	case after.Name != "mtext":
		return false
	case before.Name == "mtext":
		return wordEnd.MatchString(left) && wordStart.MatchString(right)
	}
	return before.Name == "mn" && ordinalMark.MatchString(right)
}

// edgeToken is the first or last token a row element shows, the base of a structure when it is first; nil when a
// structure ends the element.
func edgeToken(node *Node, first bool) *Node {
	for len(node.Elements()) > 0 {
		elements := node.Elements()
		wrapper := slices.Contains(altWrapper, node.Name)
		switch {
		case first && !wrapper:
			node = elements[0]
			continue
		case !wrapper:
			return nil
		case !first:
			elements = slices.Clone(elements)
			slices.Reverse(elements)
		}
		index := slices.IndexFunc(elements, func(element *Node) bool { return strings.TrimSpace(tokenText(element)) != "" })
		if index < 0 {
			return nil
		}
		node = elements[index]
	}
	return node
}

// joinThousands makes one number of the digits of 1{,}000, whose comma TeX sets as a digit. Any other such
// comma, a decimal one or one before a raised group, has no words.
func (s *speaker) joinThousands(elements []*Node, parts []speech) {
	digits := func(index int, shape *regexp.Regexp) bool {
		return index >= 0 && index < len(elements) && elements[index].Name == "mn" && shape.MatchString(tokenText(elements[index]))
	}
	start := -1
	for index, element := range elements {
		if element.Name != "mn" || strings.TrimSpace(tokenText(element)) != "," {
			continue
		}
		if start < 0 || parts[index-1].text != "" {
			start = index - 1
		}
		if !digits(start, firstDigits) || !digits(index+1, thousands) {
			s.fail()
			continue
		}
		parts[start].text += "," + parts[index+1].text
		parts[index], parts[index+1] = speech{}, speech{}
	}
}

// length is a length attribute in points or ems, 0 when it is absent, except that a box without a width has
// its content's.
func length(node *Node, name string) float64 {
	text := node.Get(name)
	if text == "" && name == "width" {
		return 1
	}
	value, err := strconv.ParseFloat(strings.TrimRight(text, "ptem"), 64)
	if err != nil || value > -0.01 && value < 0.01 {
		return 0
	}
	return value
}

// wordSpace reports whether an element is space that parts words, a thin space at least, and no kern.
func wordSpace(node *Node) bool {
	return node.Name == "mspace" && length(node, "width") >= thinSpace(node)
}

// thinSpace is the least space that is no kern, in the unit of the element's width.
func thinSpace(node *Node) float64 {
	if strings.HasSuffix(node.Get("width"), "pt") {
		return 1
	}
	return 0.1
}

// moves reports whether an element may set what it holds or what follows over something else: a negative
// space, or a raised box unless the formula is one token alone.
func moves(node *Node, alone bool) bool {
	switch node.Name {
	case "mspace":
		if back := pulledBack.FindStringSubmatch(node.Get("style")); back != nil {
			size, err := strconv.ParseFloat(back[1], 64)
			return err != nil || size >= map[string]float64{"pt": 1, "em": 0.1}[back[2]]
		}
		return length(node, "width") <= -thinSpace(node)
	case "mpadded":
		return !alone && length(node, "voffset") != 0
	}
	return false
}

// drawn reports whether a box holds a drawn mark, which the document keeps as sized or painted space (the line
// of \cancel, the frame of \boxed).
func drawn(node *Node) bool {
	if node.Name != "mpadded" {
		return false
	}
	return slices.ContainsFunc(node.Descendants(), func(part *Node) bool {
		return part.Name == "mspace" && node.Get("width") != "" && length(part, "width") > 0 && length(part, "height") > 0
	})
}

// noLine reports whether a fraction's line is not drawn.
func noLine(node *Node) bool {
	return node.Get("linethickness") != "" && length(node, "linethickness") == 0
}
