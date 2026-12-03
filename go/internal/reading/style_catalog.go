package reading

import (
	"github.com/sarielhp/relatex/internal/stylemodel"
	"github.com/sarielhp/relatex/internal/textstyle"
)

type styleCatalog struct {
	styles map[int64]stylemodel.Style
	values map[int64]*StyleValue
}

func newStyleCatalog(styles map[int64]stylemodel.Style) *styleCatalog {
	catalog := &styleCatalog{styles: styles, values: make(map[int64]*StyleValue, len(styles))}
	for id, style := range styles {
		catalog.values[id] = resolvedStyle(style)
	}
	return catalog
}

func resolvedStyle(style stylemodel.Style) *StyleValue {
	return &StyleValue{key: toS(stylemodel.StyleToMap(style)), style: style}
}

func wrapStyle(raw map[string]any) *StyleValue {
	if raw == nil {
		return nil
	}
	if style, ok := stylemodel.DecodeStyle(raw); ok {
		return resolvedStyle(style)
	}
	return &StyleValue{key: toS(raw), raw: raw}
}

func (s *StyleValue) record() map[string]any {
	if s.raw != nil {
		return s.raw
	}
	return stylemodel.StyleToMap(s.style)
}

func (c *styleCatalog) itemStyle(item *FlowItem) (*StyleValue, error) {
	if !truthy(item.Style) {
		return nil, nil
	}
	font, ok := item.Style.(int64)
	style := c.values[font]
	if !ok || style == nil {
		return nil, failure("Undeclared text font")
	}
	return style, nil
}

func (e *Evidence) inferStyles(records []map[string]any, catalog *styleCatalog) error {
	events, err := textstyle.DecodeOwnerEvents(records)
	if err != nil {
		return err
	}
	owners := textstyle.ResolveUnobservedOwners(events, catalog.styles)
	e.ownerStyles = make(map[any]*StyleValue, len(owners))
	for owner, style := range owners {
		e.ownerStyles[owner] = resolvedStyle(style)
	}
	e.fontStyles = map[int64]*StyleValue{}
	for _, event := range events {
		font := event.Unobserved
		if font == nil || !font.HasFontSpec {
			continue
		}
		if style, ok := textstyle.InferUnobservedStyle(font.Font, font.FontName, font.SizeSP, catalog.styles); ok {
			e.fontStyles[font.Font] = resolvedStyle(style)
		}
	}
	return nil
}
