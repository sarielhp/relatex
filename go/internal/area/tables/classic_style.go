package tables

import (
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stylemodel"
	"github.com/sarielhp/relatex/internal/textstyle"
)

type classicStylesAdapter struct {
	catalog  map[int64]stylemodel.Style
	fallback map[any]stylemodel.Style
}

func newClassicStylesAdapter(records []map[string]any) *classicStylesAdapter {
	catalog, err := textstyle.DecodeCatalog(records)
	if err != nil {
		panic(err)
	}
	events, err := textstyle.DecodeOwnerEvents(records)
	if err != nil {
		panic(err)
	}
	fallback := textstyle.ResolveUnobservedOwners(events, catalog)
	for _, style := range fallback {
		catalog[style.FontID] = style
	}
	return &classicStylesAdapter{catalog: catalog, fallback: fallback}
}

func (a *classicStylesAdapter) OwnerFallbackFontID(owner any) (any, bool) {
	style, ok := a.fallback[owner]
	if !ok {
		return nil, false
	}
	return style.FontID, true
}

func (a *classicStylesAdapter) TextRuns(items []FlowItem, trim bool) []*Span {
	runs, err := textstyle.MergeTextRuns(mapArray(items, styleFlowItem), a.catalog, trim)
	if err != nil {
		fail("%s", err.Error())
	}
	return mapArray(runs, func(run textstyle.TextRun) *Span {
		span := &Span{Type: "text", Text: run.Text, HasText: true, style: run.Style}
		if run.Style != nil {
			span.HasStyle, span.StyleSizeSP = true, float64(run.Style.SizeSP)
		}
		return span
	})
}

func styleFlowItem(item FlowItem) textstyle.FlowItem {
	flow := textstyle.FlowItem{
		Space: textField(item.Space, item.HasSpace, item.spaceInput, "space"),
		Text:  textField(item.Text, item.HasText, item.textInput, "text"),
	}
	if item.HasStyle && truthy(item.Style) {
		id, ok := item.Style.(int64)
		if !ok {
			fail("Undeclared cell text font")
		}
		flow.StyleID, flow.HasStyle = id, true
	}
	return flow
}

type flowField struct {
	value   any
	present bool
}

func (item *FlowItem) setTextFields(text any, hasText bool, space any, hasSpace bool) {
	item.textInput.value, item.textInput.present = text, hasText
	item.spaceInput.value, item.spaceInput.present = space, hasSpace
	item.Text, item.HasText = text.(string)
	item.Space, item.HasSpace = space.(string)
}

func textField(value string, valid bool, input flowField, name string) string {
	if valid {
		return value
	}
	if !input.present {
		stagefail.LookupFail(name)
	}
	return asString(input.value)
}
