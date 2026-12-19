package paintmodel

import "maps"

func readPaintEncodings(value any) (map[string]map[string]string, error) {
	raw, ok := value.(map[string]any)
	if !ok {
		return nil, refusal("Invalid PDF font encoding inventory")
	}
	typed := make(map[string]map[string]string, len(raw))
	for name, item := range raw {
		mapping, isMap := item.(map[string]any)
		if name == "" || FontName(name) != name || !isMap || len(mapping) == 0 {
			return nil, refusal("Invalid PDF font encoding face")
		}
		slots := make(map[string]string, len(mapping))
		for slot, val := range mapping {
			text, isString := val.(string)
			if !isString {
				return nil, refusal("Invalid PDF font slot encoding")
			}
			slots[slot] = text
		}
		typed[name] = slots
	}
	if err := validateStringMaps(typed); err != nil {
		return nil, err
	}
	return typed, nil
}

func readRichFontNames(record map[string]any, grids []gridSpan, encodings map[string]map[string]string) (map[string]string, error) {
	var read recordReader
	glyphs := gridFontGlyphs(&read, grids)
	value := read.field(record, "font_bindings")
	if read.err != nil {
		return nil, read.err
	}
	recordValue(&read, value)
	if read.err != nil {
		return nil, read.err
	}
	fonts, err := ReadFonts(value, glyphs)
	if err != nil {
		return nil, err
	}
	if fonts.PDFSHA256 != record["pdf_sha256"] || !maps.EqualFunc(fonts.Encodings, encodings, maps.Equal[map[string]string, map[string]string]) {
		return nil, refusal("Rich paint font/PDF binding differs")
	}
	return fonts.Names, nil
}

func gridFontGlyphs(read *recordReader, grids []gridSpan) []NativeGlyphInput {
	var glyphs []NativeGlyphInput
	for _, span := range grids {
		grid := span.record(read)
		fragments, _ := recordValue(read, grid)["native_fragments"].([]any)
		for _, raw := range fragments {
			list := readList(read, recordValue(read, raw), "glyphs")
			for _, item := range list {
				glyph := recordValue(read, item)
				font, present := glyph["font"]
				input := nativeFontInput(glyph, font)
				input.missingFont = !present
				glyphs = append(glyphs, input)
			}
		}
	}
	return glyphs
}
