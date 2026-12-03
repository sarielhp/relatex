package stylemodel

import "github.com/sarielhp/relatex/internal/stagefail"

// StyleToMap converts a typed Style into its document.json map form.
func StyleToMap(s Style) map[string]any {
	return map[string]any{
		"source":    s.Source,
		"font_id":   s.FontID,
		"font_name": s.FontName,
		"size_sp":   s.SizeSP,
		"encoding":  s.Encoding,
		"family":    s.Family,
		"series":    s.Series,
		"shape":     s.Shape,
		"generic":   s.Generic,
	}
}

func hasAllFields(m map[string]any) bool {
	if len(m) != len(Fields) {
		return false
	}
	for _, name := range Fields {
		if _, ok := m[name]; !ok {
			return false
		}
	}
	return true
}

func styleSizeSP(style map[string]any) int64 {
	raw, ok := style["size_sp"]
	if !ok {
		stagefail.LookupFail("size_sp")
	}
	size, ok := raw.(int64)
	if !ok {
		stagefail.Fail("expected an integer, got %T", raw)
	}
	return size
}

// DecodeStyle decodes a validated style map[string]any into a typed Style.
func DecodeStyle(m map[string]any) (Style, bool) {
	if !hasAllFields(m) {
		return Style{}, false
	}
	source, ok1 := m["source"].(string)
	fontID, ok2 := m["font_id"].(int64)
	sizeSP, ok3 := m["size_sp"].(int64)
	fontName, ok4 := m["font_name"].(string)
	encoding, ok5 := m["encoding"].(string)
	family, ok6 := m["family"].(string)
	series, ok7 := m["series"].(string)
	shape, ok8 := m["shape"].(string)
	generic, ok9 := m["generic"].(string)
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7 && ok8 && ok9) {
		return Style{}, false
	}
	return Style{
		Source: source, FontID: fontID, FontName: fontName, SizeSP: sizeSP,
		Encoding: encoding, Family: family, Series: series, Shape: shape, Generic: generic,
	}, true
}

// Validate is TextStyle.validate!.
func Validate(value any) map[string]any {
	styleMap, ok := value.(map[string]any)
	if !ok || !hasAllFields(styleMap) {
		stagefail.Fail("Invalid observed text font")
	}
	decoded, ok := DecodeStyle(styleMap)
	if !ok {
		stagefail.Fail("Invalid observed text font")
	}
	if err := ValidateStyle(decoded); err != nil {
		stagefail.Fail("%s", err.Error())
	}
	return styleMap
}

// Properties is TextStyle.properties.
func Properties(style map[string]any) map[string]any {
	Validate(style)
	decoded, _ := DecodeStyle(style)
	props, err := PropertiesOf(decoded)
	if err != nil {
		stagefail.Fail("%s", err.Error())
	}
	return map[string]any{
		"fontWeight":      props.FontWeight,
		"fontStyle":       props.FontStyle,
		"fontVariantCaps": props.FontVariantCaps,
		"fontSize":        props.FontSize,
		"fontFamily":      props.FontFamily,
	}
}

// BaseSize is the document body text size in scaled points.
func BaseSize(document map[string]any) int64 {
	var spans []StyledText
	nodes, _ := document["nodes"].(map[string]any)
	for _, node := range nodes {
		nodeMap, ok := node.(map[string]any)
		if !ok {
			stagefail.Fail("expected an object, got %T", node)
		}
		content, _ := nodeMap["content"].([]any)
		for _, value := range content {
			span, isObj := value.(map[string]any)
			if !isObj {
				stagefail.Fail("expected an object, got %T", value)
			}
			style, hasStyle := span["style"].(map[string]any)
			if !hasStyle {
				continue
			}
			text, _ := span["text"].(string)
			spans = append(spans, StyledText{SizeSP: styleSizeSP(style), Text: text})
		}
	}
	return BaseSizeOf(spans)
}

// Size is the font-size declaration of a style.
func Size(style map[string]any, base int64) string {
	return SizeOf(Style{SizeSP: styleSizeSP(style)}, base)
}

// CSS is TextStyle.css with the font size expressed by Size.
func CSS(style map[string]any, base int64) string {
	Validate(style)
	decoded, _ := DecodeStyle(style)
	out, err := CSSOf(decoded, base)
	if err != nil {
		stagefail.Fail("%s", err.Error())
	}
	return out
}
