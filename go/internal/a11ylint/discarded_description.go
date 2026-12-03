package a11ylint

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/figures"
)

// An unused argument may be intended for another edition. Offer its prose as a
// description only at a call whose wrapper includes a single, identifiable graphic.
func discardedDescriptionItems(file *File, defined map[string]macro, sidecar *figdesc.Sidecar) []Item {
	var items []Item
	excluded := unexecutedRanges(file.Text, defined)
	for _, name := range innerCommands(file.Text, defined, "") {
		def := defined[name]
		unused := unusedParameters(def)
		if len(unused) == 0 {
			continue
		}
		body := strings.TrimSpace(def.body)
		match := graphic.FindStringIndex(body)
		if match == nil || match[0] != 0 {
			continue
		}
		opts, after, _ := argument(body, match[1], '[', ']')
		target, end, ok := argument(body, after, '{', '}')
		if !ok || end != len(body) || !parameter.MatchString(target) {
			continue
		}
		for _, use := range calls(file.Text, name, def) {
			if inside(excluded, use.start) {
				continue
			}
			image := substitute(target, use.arguments)
			options := substitute(opts, use.arguments)
			if strings.TrimSpace(image) == "" || strings.Contains(image, "#") || describedGraphic(options, figures.SourceName(cleanName(image)), sidecar) {
				continue
			}
			if _, inDefinition := templateName(file.Text, use.start); !inDefinition {
				items = append(items, use.descriptionHints(file, unused, name, image)...)
			}
		}
	}
	return items
}

// Literal environments end at their own closing marker. Other environment names
// in a listing are part of the example.
var literalEnvironment = regexp.MustCompile(`\\(begin|end)\s*\{(verbatim\*?|Verbatim\*?|lstlisting\*?|minted\*?|comment|filecontents\*?)\}`)

func unexecutedRanges(text string, defined map[string]macro) [][2]int {
	code := append(inlineCode(text, literalCommand), discardedArguments(text, defined)...)
	open, start := "", 0
	for _, edge := range literalEnvironment.FindAllStringSubmatchIndex(text, -1) {
		kind, name := text[edge[2]:edge[3]], text[edge[4]:edge[5]]
		switch {
		case open == "" && kind == "begin" && !inside(code, edge[0]):
			open, start = name, edge[0]
		case open == name && kind == "end":
			code = append(code, [2]int{start, edge[1]})
			open = ""
		}
	}
	if open != "" {
		code = append(code, [2]int{start, len(text)})
	}
	return code
}

var descriptionWord = regexp.MustCompile(`^[\pL\pM]+(?:[-'’][\pL\pM]+)*$`)
var dimension = regexp.MustCompile(`(?i)^[+-]?(?:\d+(?:[.,]\d*)?|[.,]\d+)\s*(?:true\s*)?(?:pt|pc|in|bp|cm|mm|dd|cc|sp|em|ex|mu)$`)
var optionAssignment = regexp.MustCompile(`(?:^|,)\s*[A-Za-z][A-Za-z0-9_-]*\s*=`)

const graphicFlag = `(?:clip|keepaspectratio|draft|final|hiresbb|interpolate|quiet|demo|artifact)`

var graphicFlags = regexp.MustCompile(`^` + graphicFlag + `(?:\s*,\s*` + graphicFlag + `)*$`)

func descriptionArgument(arg string) bool {
	arg = strings.TrimSpace(arg)
	if parameter.MatchString(arg) || dimension.MatchString(arg) || optionAssignment.MatchString(arg) || graphicFlags.MatchString(arg) {
		return false
	}
	if describes(arg) || macroDescribes(arg) {
		return true
	}
	words := 0
	for field := range strings.FieldsSeq(arg) {
		word := strings.Trim(field, "{}(),.;:!?\"")
		if descriptionWord.MatchString(word) {
			words++
		}
	}
	return words >= 2
}

func (use call) descriptionHints(file *File, unused map[int]bool, name, image string) []Item {
	var items []Item
	for i, arg := range use.arguments {
		number := i + 1
		if !unused[number] || (i == 0 && use.defaulted) || !descriptionArgument(arg) {
			continue
		}
		items = append(items, Item{Kind: "hint", Advisory: true, File: file.Path, Line: file.Line(use.start), Offset: use.start, Target: image,
			Message: fmt.Sprintf(`\%s discards argument #%d, which contains text that may describe %s`, name, number, image),
			Fix:     fmt.Sprintf(`if this is the figure description, pass alt={#%d} in the \includegraphics options in the definition of \%s`, number, name)})
	}
	return items
}
