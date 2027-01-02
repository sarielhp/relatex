// Package typstfloats writes the Typst writer's lists and floats (decision 204).
package typstfloats

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/numbering"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type itemLabelForm struct {
	open, close string
	kind        numbering.NumeralKind
	value       numbering.Value
	// text is the component as printed ("i", "ii", "3"): "i" alone reads as roman 1
	// or the ninth letter, which the run's other labels settle.
	text string
}

type renderedItem struct {
	body       string
	label      *itemLabelForm
	labelText  string
	mathMarker string
	// mathLabel: the item opens with a math label of its own ($(i=1)$ …), or with one the
	// document names that no list prints (recordedLabel), or it has none: the label
	// stays in the body, only the list's bullet goes.
	mathLabel bool
}

// List writes an ordered, unordered or description list.
func List(ctx *core.Ctx, env core.Env, node *paperdoc.Node) string {
	ordered := node.Type == "ordered_list"
	items := []renderedItem{}
	ctx.Scope.NestedList(func() []string {
		for _, item := range ctx.ChildNodes(node) {
			outer := 0
			if parts := ctx.ChildNodes(item); node.Type == "unordered_list" && len(items) == 0 && len(parts) > 0 {
				outer = outerBulletSkip(ctx, node, parts[0])
			}
			body, label, labelText, mathMarker, mathLabel := listItem(ctx, env, item, ordered, node.Type == "unordered_list", outer)
			items = append(items, renderedItem{body, label, labelText, mathMarker, mathLabel})
		}
		return nil
	})
	if node.Type == "description_list" {
		// A description item prints its own (bold) term and no bullet.
		return "#list(marker: none, " + itemBodies(items) + ")"
	}
	if !ordered {
		return bulletList(items)
	}
	// The kind comes from the run, not the first label alone: "i" alone reads as the
	// ninth letter, where "(i), (ii), (iii)" is roman (papers/0198).
	if pattern, start, ok := explicitEnum(items); ok {
		return "#enum(numbering: " + pattern + ", start: " + start + ", " + itemBodies(items) + ")"
	}
	if slices.ContainsFunc(items, func(item renderedItem) bool { return item.mathLabel }) {
		return orderedMarkedList(items)
	}
	first := itemLabelForm{close: ".", kind: numbering.Arabic}
	startValue := int64(1)
	if len(items) > 0 && items[0].label != nil {
		first = *items[0].label
		if first.value.Valid {
			startValue = first.value.Number.Int64()
		}
	}
	if orderedSeriesMatches(items, first, startValue) {
		pattern := strtext.TypstString(first.open + numbering.Patterns[first.kind] + first.close)
		return "#enum(numbering: " + pattern + ", start: " + strconv.FormatInt(startValue, 10) + ", " + itemBodies(items) + ")"
	}
	// Explicit labels that skip or mix forms (1, 3 or a. then (b.)) cannot be one
	// #enum start rule: print each item's recorded label as its marker instead.
	return orderedMarkedList(items)
}

func itemBodies(items []renderedItem) string {
	bodies := make([]string, len(items))
	for index, item := range items {
		bodies[index] = "[" + item.body + "]"
	}
	return strings.Join(bodies, ", ")
}

// bulletList: an unordered list. An item with an explicit label of its own (\item[(i)])
// prints that label, not the list's marker: a run of them in one form is an enum
// numbering so, kept as text where they are not (papers/0089). An item whose marker the
// model prints as a formula ($•$ …) keeps that marker as a formula: as the list's marker
// where every item's is one, in its body where they are mixed — never the list's text
// bullet beside it.
func bulletList(items []renderedItem) string {
	if pattern, start, ok := explicitEnum(items); ok {
		return "#enum(numbering: " + pattern + ", start: " + start + ", " + itemBodies(items) + ")"
	}
	// Some items carry a label of their own (a printed "(i)" or a math "$(i=1)$"): they
	// print it instead of a bullet, and a plain item in the same list keeps its bullet.
	if slices.ContainsFunc(items, func(item renderedItem) bool { return item.labelText != "" || item.mathLabel }) {
		bodies := make([]string, len(items))
		for index, item := range items {
			switch {
			case item.labelText != "":
				bodies[index] = "[" + markup.JoinPresent(" ", strtext.Escape(item.labelText), item.body) + "]"
			case item.mathLabel:
				bodies[index] = "[" + item.body + "]"
			case item.mathMarker != "":
				bodies[index] = "[" + markup.JoinPresent(" ", item.mathMarker, item.body) + "]"
			default:
				bodies[index] = "[" + markup.JoinPresent(" ", "•", item.body) + "]"
			}
		}
		return "#list(marker: none, " + strings.Join(bodies, ", ") + ")"
	}
	if slices.ContainsFunc(items, func(item renderedItem) bool { return item.mathMarker != "" }) {
		return mathBulletList(items)
	}
	return "#list(" + itemBodies(items) + ")"
}

func mathBulletList(items []renderedItem) string {
	first := items[0].mathMarker
	if first != "" && !slices.ContainsFunc(items, func(item renderedItem) bool { return item.mathMarker != first }) {
		return "#list(marker: " + first + ", " + itemBodies(items) + ")"
	}
	bodies := make([]string, len(items))
	for index, item := range items {
		bodies[index] = "[" + item.body + "]"
		if item.body != "" && item.mathMarker != "" {
			bodies[index] = "[" + item.mathMarker + " " + item.body + "]"
		} else if item.body != "" {
			bodies[index] = "[• " + item.body + "]"
		}
	}
	return "#list(marker: none, " + strings.Join(bodies, ", ") + ")"
}

// explicitEnum: the numbering pattern and start for items whose explicit labels are one
// consecutive run in one form ("(i)", "(ii)", …), false for any other set. The kind is
// read from the run: "(i), (ii)" is roman where "(i), (j)" is the alphabet, though "i"
// alone parses as either.
func explicitEnum(items []renderedItem) (string, string, bool) {
	if len(items) == 0 {
		return "", "", false
	}
	first := items[0].label
	if first == nil {
		return "", "", false
	}
	texts := make([]string, len(items))
	for index, item := range items {
		label := item.label
		if label == nil || label.open != first.open || label.close != first.close || label.text == "" {
			return "", "", false
		}
		texts[index] = label.text
	}
	consecutive := func(values []int64) bool {
		for index, number := range values {
			if number != values[0]+int64(index) {
				return false
			}
		}
		return true
	}
	isUpper := texts[0] == strings.ToUpper(texts[0])
	romanKind := numbering.LowerRoman
	alphaKind := numbering.LowerAlpha
	if isUpper {
		romanKind, alphaKind = numbering.Roman, numbering.Upper
	}
	candidates := []struct {
		kind   numbering.NumeralKind
		values func(string) (int64, bool)
	}{
		{numbering.Arabic, arabicEnumValue},
		{romanKind, func(text string) (int64, bool) { return romanEnumValue(text, isUpper) }},
		{alphaKind, func(text string) (int64, bool) { return alphaEnumValue(text, isUpper) }},
	}
	for _, candidate := range candidates {
		values, ok := enumValues(texts, candidate.values)
		if ok && consecutive(values) {
			return strtext.TypstString(first.open + numbering.Patterns[candidate.kind] + first.close), strconv.FormatInt(values[0], 10), true
		}
	}
	return "", "", false
}

func enumValues(texts []string, value func(string) (int64, bool)) ([]int64, bool) {
	values := make([]int64, len(texts))
	for index, text := range texts {
		number, ok := value(text)
		if !ok {
			return nil, false
		}
		values[index] = number
	}
	return values, true
}

func arabicEnumValue(text string) (int64, bool) {
	found, ok := numbering.ParseComponent(text)
	if !ok || found.Kind != numbering.Arabic {
		return 0, false
	}
	return found.Value.Number.Int64(), true
}

func romanEnumValue(text string, isUpper bool) (int64, bool) {
	rest := strings.ToUpper(text)
	if isUpper != (text == rest) || !numbering.RomanPattern.MatchString(rest) {
		return 0, false
	}
	if found := numbering.RomanValue(rest); found.Valid {
		return found.Number.Int64(), true
	}
	return 0, false
}

func alphaEnumValue(text string, isUpper bool) (int64, bool) {
	if len(text) != 1 {
		return 0, false
	}
	char := text[0]
	switch {
	case char >= 'A' && char <= 'Z':
		return int64(char - 'A' + 1), isUpper
	case char >= 'a' && char <= 'z':
		return int64(char - 'a' + 1), !isUpper
	}
	return 0, false
}

// explicitListLabel: a label form an unordered item can carry of its own: parenthesised,
// closed by ")" or by "." after a number. A bare letter or roman word ("A test …", "I
// think …") opening an item is its text, not a label.
func explicitListLabel(form *itemLabelForm) bool {
	if form.open == "(" && form.close == ")" {
		return true
	}
	if form.close == ")" {
		return true
	}
	return form.close == "." && (form.kind == numbering.Arabic || form.kind == numbering.Roman || form.kind == numbering.LowerRoman)
}

// listItem: the item's content without its printed label, and that label's form. An
// unordered item may carry an explicit label of its own (explicitListLabel) or print the
// list's marker as a formula span: either is the item's label, not its text. A math
// label ($(i=1)$ …) stays in the body: it is the item's label, so no bullet prints.
func listItem(ctx *core.Ctx, env core.Env, item *paperdoc.Node, ordered, explicit bool, outer int) (string, *itemLabelForm, string, string, bool) {
	parts := ctx.ChildNodes(item)
	if len(parts) == 0 || parts[0].Type != "paragraph" {
		return ctx.Renderer().RenderNodes(ctx, item.Children, env), nil, "", "", false
	}
	first, rest := parts[0], parts[1:]
	text := markup.Marked(first)
	// A theorem's head opening this item is not part of the item's own text.
	base := ctx.Theorems.HeadSkip(first.ID) + outer
	if base > 0 {
		text = string([]rune(text)[base:])
	}
	displayFollows := len(rest) > 0 && rest[0].Type == "display_math"
	match, label, labelText, mathLabelItem, recorded := recordedLabel(item, first, paperdoc.NamesItemLabels(ctx.Doc.Nodes), ordered, explicit)
	if base > 0 {
		mathLabelItem, recorded = false, false
	}
	if !recorded {
		match, label, labelText = itemLabelMatch(text, ordered, explicit, displayFollows)
	}
	skip := base
	mathMarker := ""
	if description := !ordered && !explicit; description { // its term stands in the text, also "*" and "–"
		match, recorded, mathLabelItem = nil, true, false
	}
	if match != nil && (label != nil || !ordered) {
		skip += strtext.RuneOffset(text, match[1])
	} else if !ordered && !recorded {
		if bulletSkip, marker, ok := mathBulletSkip(ctx, first, base, item.ItemLabel != nil); ok {
			skip, mathMarker, mathLabelItem = bulletSkip, marker, false
		} else if explicit && labelText == "" && mathLabel(ctx, first, base, displayFollows) {
			mathLabelItem = true
		}
	}
	// The item's text opens its content block in #list/#enum (and after a printed bullet in
	// a markerless list): protect it before any anchors, which would put it mid-line.
	lead := markup.JoinPresent(" ", ctx.Labels.Anchors(item.ID), ctx.Labels.Anchors(first.ID), strtext.ProtectStart(strtext.Strip(ctx.Renderer().Inline(ctx, first.Content, first.ID, skip, env))))
	outputs := []string{lead}
	for _, child := range rest {
		outputs = append(outputs, ctx.Render(child.ID, env))
	}
	return markup.JoinPresent("\n\n", outputs...), label, labelText, mathMarker, mathLabelItem
}

// itemLabelMatch: an item text's label match: an ordered item's numbered label, or an
// unordered item's explicit label of its own (labelText the label as printed).
func itemLabelMatch(text string, ordered, explicit, displayFollows bool) ([]int, *itemLabelForm, string) {
	pattern := markup.Bullet
	if ordered {
		pattern = markup.ItemLabel
	}
	match := pattern.FindStringSubmatchIndex(text)
	if match == nil && !ordered && explicit && displayFollows {
		// An item opening with a display prints its marker as a paragraph of its own
		// (papers2/0441: "•" then the display): no following space or text in that
		// paragraph for the bullet pattern to take, so the marker would print again
		// beside the list's own. The paragraph alone is still the item's marker.
		// Only an unordered item whose next block is that display takes this branch:
		// a lone "-" paragraph with no display after it is the item's text.
		match = bulletAlone.FindStringIndex(text)
	}
	var label *itemLabelForm
	if ordered && match != nil {
		label = labelForm(text, match)
	}
	labelText := ""
	if !ordered && match == nil && explicit {
		if found := markup.ItemLabel.FindStringSubmatchIndex(text); found != nil {
			if form := labelForm(text, found); form != nil && explicitListLabel(form) {
				match, label = found, form
				labelText = strtext.Strip(text[found[0]:found[1]])
			}
		}
		// A parenthesised alphanumeric label that is not a numeral component: "(C1)",
		// "(CP1)", or one followed by a colon ("(i):"). ItemLabel can take a prefix of
		// it ("(C1)" as roman C and digit 1) without parsing as a component, so this
		// fallback runs whenever no form matched.
		if match == nil {
			match, labelText = explicitParenMatch(text)
		}
	}
	return match, label, labelText
}

// mathLabel: the item opens with a math label of its own: a parenthesised short formula
// ($(i=1)$ …) or parentheses in text around one (($(i=3)$ …), read in the characters the
// item prints, with body text after it. A body opening with a longer parenthesised
// formula ("$(x+y)$ is …") is its text, not a label. A label-only paragraph before a
// display (papers2/0232's "(d)" shape, with the label set as math) is that label too.
func mathLabel(ctx *core.Ctx, first *paperdoc.Node, base int, displayFollows bool) bool {
	significant := []*paperdoc.Span{}
	for _, span := range markup.DropText(first.Content, base) {
		// Behind a theorem's head the room before the label is made of wide spaces (papers/0229).
		if span.Type == "text" && strings.TrimSpace(strtext.PtrText(span.Text)) == "" {
			continue
		}
		significant = append(significant, span)
	}
	if len(significant) == 0 {
		return false
	}
	// A label set as a formula of its own ($\mathrm{(a)}$ …) is the item's first span:
	// the whole span prints the parenthesised label, and the body follows it (or the
	// display does, when the label stands alone in its paragraph).
	if significant[0].Type == "math" && (len(significant) > 1 || displayFollows) {
		if inner, ok := parenLabelInner(strtext.Strip(ctx.MathText(significant[0]))); ok && isMathLabelInner(inner) {
			return true
		}
	}
	shown := significant[:min(3, len(significant))]
	if !slices.ContainsFunc(shown, func(span *paperdoc.Span) bool { return span.Type == "math" }) {
		return false
	}
	combined := ctx.TextWithMath(shown)
	match := mathLabelPattern.FindStringSubmatch(combined)
	if match == nil {
		return false
	}
	if strtext.Strip(combined[len(match[0]):]) == "" && len(significant) <= len(shown) {
		return false
	}
	return isMathLabelInner(match[1])
}

var mathLabelPattern = regexp.MustCompile(`\A\(([^()]*)\)[ \t]`)

// bulletAlone: an unordered item's first paragraph holding the list's marker and
// nothing else: the marker of an item that opens with a display (papers2/0441).
// The class is isBulletText's set, ∗ included.
var bulletAlone = regexp.MustCompile(`\A[ \t\n\v\f\r]*[•·∙◦▪–\-*∗][ \t\n\v\f\r]*\z`)

// isMathLabelInner: a label's inside as printed: one letter or digit, a roman or arabic
// numeral, or a short equation ("i=1").
func isMathLabelInner(inner string) bool {
	inner = strings.ReplaceAll(inner, " ", "")
	if inner == "" || len([]rune(inner)) > 12 {
		return false
	}
	if left, right, found := strings.Cut(inner, "="); found {
		side := func(value string) bool {
			if value == "" {
				return false
			}
			for _, char := range value {
				if char != '_' && !strtext.IsDigit(char) && !(char >= 'a' && char <= 'z') && !(char >= 'A' && char <= 'Z') && !strtext.LetterOrNumber(char) {
					return false
				}
			}
			return true
		}
		return side(left) && side(right)
	}
	if len([]rune(inner)) == 1 {
		return true
	}
	found, ok := numbering.ParseComponent(inner)
	return ok && found.Value.Valid
}

func labelForm(text string, match []int) *itemLabelForm {
	found, ok := numbering.ParseComponent(text[match[4]:match[5]])
	if !ok || !found.Value.Valid {
		return nil
	}
	form := &itemLabelForm{open: text[match[2]:match[3]], kind: found.Kind, value: found.Value, text: text[match[4]:match[5]]}
	if match[6] >= 0 {
		form.close = text[match[6]:match[7]]
	}
	return form
}
