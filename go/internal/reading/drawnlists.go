package reading

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// declareDrawnLists declares each list TeX set inside a picture (an enumerate in a TikZ node, papers4/1538): the
// collector reads the picture as one graphic and ships none of its glyphs as text, so the list's items have no
// block and the list no node (structure's discarded_entities). Decision 196: a loss names its exact printed text.
// The picture is the one the print tree has on the list's box chain (areas.Lists.DrawnIn); its text is each item's
// candidates' text in order (or, when an item holds a formula, its flow items with each formula's MathML tokens in TeX
// order), white space collapsed, the items joined by a space. The lists check accepts the missing list only when this
// declaration equals the one it builds from TeX's records (lib/relatex/lists_observed_drawn.rb). Without a print tree
// no list is placed in a picture: the lists are declared once (list_membership_untreed), and a drawn list stays
// undeclared.
func (e *Evidence) declareDrawnLists() {
	discarded := map[string]bool{}
	if e.structure != nil {
		for _, entity := range e.structure.DiscardedEntities {
			discarded[toS(entity)] = true
		}
	}
	if e.listTree == nil {
		e.listTree = areas.NoLists{}
	}
	lists := 0
	for _, record := range e.input.Contexts {
		if record.Role != "ordered_list" && record.Role != "unordered_list" && record.Role != "description_list" {
			continue
		}
		lists++
		if !discarded[toS(record.Entity)] {
			continue
		}
		if declared, ok := e.drawnList(record); ok {
			e.diagnostics = append(e.diagnostics, declared)
		}
	}
	if lists > 0 && !e.listTree.Treed() {
		e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "list_membership_untreed", Lists: int64(lists), HasLists: true})
	}
}

// drawnList is the declaration of one list context the print tree sets inside a picture, or false.
func (e *Evidence) drawnList(list ContextRecord) (*Diagnostic, bool) {
	picture, drawn := e.listTree.DrawnIn(asInt(list.Entity))
	if !drawn {
		return nil, false
	}
	order := []string{}
	items := map[string]bool{}
	texts := map[string][]string{}
	flows := map[string][]*FlowCandidate{}
	listKey := toS(list.Entity)
	for _, record := range e.input.Contexts {
		if record.Role == "list_item" && toS(record.Parent) == listKey {
			key := toS(record.Entity)
			order = append(order, key)
			items[key] = true
		}
	}
	if len(order) == 0 {
		return nil, false
	}
	for _, record := range e.input.Candidates {
		key := toS(record.Entity)
		if items[key] {
			texts[key] = append(texts[key], record.Text)
		}
	}
	for _, record := range e.input.FlowCandidates {
		key := toS(record.Entity)
		if !items[key] {
			continue
		}
		if !drawnFlowAllowed(record) {
			return nil, false
		}
		flows[key] = append(flows[key], record)
	}
	mathML := e.drawnMathTexts()
	printed := make([]string, len(order))
	for index, entity := range order {
		text, ok := drawnItemText(texts[entity], flows[entity], mathML)
		if !ok {
			return nil, false
		}
		printed[index] = text
	}
	return &Diagnostic{
		Code: "list_in_drawing", List: list.Entity, Role: list.Role,
		Items: int64(len(order)), Picture: strconv.FormatInt(picture, 10), Text: strings.Join(printed, " "),
	}, true
}

func drawnFlowAllowed(flow *FlowCandidate) bool {
	for _, item := range flow.Items {
		if item.Type != "text" && item.Type != "graphic" && item.Type != "math" {
			return false
		}
	}
	return true
}

func (e *Evidence) drawnMathTexts() map[string]string {
	out := map[string]string{}
	for _, record := range e.input.Maths {
		if record.MathML == "" {
			continue
		}
		if text, ok := mathMLTexOrder(record.MathML); ok {
			out[toS(record.Formula)] = text
		}
	}
	return out
}

func drawnItemText(candidates []string, flows []*FlowCandidate, mathTexts map[string]string) (string, bool) {
	hasMath := false
	for _, flow := range flows {
		for _, item := range flow.Items {
			if item.Type == "math" {
				if _, ok := mathTexts[toS(item.Formula)]; !ok {
					return "", false
				}
				hasMath = true
			}
		}
	}
	if !hasMath {
		return strings.Join(strings.Fields(strings.Join(candidates, "")), " "), true
	}
	selected := selectDrawnFlows(flows)
	parts := make([]string, 0, len(selected))
	for _, flow := range selected {
		var b strings.Builder
		for _, item := range flow.Items {
			b.WriteString(item.Space)
			switch item.Type {
			case "text":
				b.WriteString(item.Text)
			case "math":
				b.WriteString(mathTexts[toS(item.Formula)])
			}
		}
		parts = append(parts, b.String())
	}
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " "), true
}

func selectDrawnFlows(flows []*FlowCandidate) []*FlowCandidate {
	hasParagraph := slices.ContainsFunc(flows, func(flow *FlowCandidate) bool { return flow.Group == "paragraph" })
	out := make([]*FlowCandidate, 0, len(flows))
	for _, flow := range flows {
		if hasParagraph && (flow.ItemLabel || flow.Group == "paragraph") || !hasParagraph && flow.Group != "math" {
			out = append(out, flow)
		}
	}
	if len(out) == 0 {
		return flows
	}
	return out
}

// mathMLTexOrder extracts a formula's tokens in TeX's printed order (matching Ruby's FloatsObservedText.tex_order).
func mathMLTexOrder(raw string) (string, bool) {
	root, err := xmltree.Parse(raw)
	if err != nil {
		return "", false
	}
	return xmlTexOrder(root), true
}

func xmlTexOrder(node *xmltree.Node) string {
	switch node.Name {
	case "mi", "mn", "mo", "mtext", "ms":
		return node.Content()
	}
	children := node.Elements()
	parts := make([]string, len(children))
	for i, child := range children {
		parts[i] = xmlTexOrder(child)
	}
	switch node.Name {
	case "msubsup":
		if len(parts) >= 3 {
			return parts[0] + parts[2] + parts[1]
		}
	case "mover":
		if len(parts) >= 2 {
			if parts[1] == "‾" {
				return parts[0]
			}
			return parts[1] + parts[0]
		}
	case "munder":
		if len(parts) == 2 && (parts[1] == "_" || parts[1] == "\u0332") {
			return parts[0]
		}
	case "munderover":
		if len(parts) >= 3 {
			return parts[2] + parts[0] + parts[1]
		}
	case "msqrt":
		return "√" + strings.Join(parts, "")
	case "mroot":
		if len(parts) >= 2 {
			return parts[1] + "√" + parts[0]
		}
	}
	return strings.Join(parts, "")
}
