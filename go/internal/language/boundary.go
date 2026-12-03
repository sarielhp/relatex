package language

import (
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Evidence is what the records say about languages.
type Evidence struct {
	// Main is document.json's language: tag, source and, when declared, the TeX name.
	Main map[string]any
	// Undeclared: nothing in the source names a language; Main is the default.
	Undeclared bool
	// Unknown lists the names (main or span) the table cannot map, in order of first use.
	Unknown []string
}

// Record encodes the document language and any detection evidence.
func (lang Language) Record() map[string]any {
	m := map[string]any{"tag": lang.Tag, "source": lang.Source}
	if lang.Name != "" {
		m["name"] = lang.Name
	}
	if lang.Evidence != nil {
		m["evidence"] = detectionEvidenceMap(lang.Evidence)
	}
	return m
}

// ToMap returns the language's document.json record.
func ToMap(lang Language) map[string]any { return lang.Record() }

func detectionEvidenceMap(ev *DetectionEvidence) map[string]any {
	return map[string]any{
		"words":          ev.Words,
		"hits":           ev.Hits,
		"runner_up":      ev.RunnerUp,
		"runner_up_hits": ev.RunnerUpHits,
		"script_words":   ev.ScriptWords,
	}
}

// Read reads the document_language and text_language records among rows (stream records or
// an inspection's diagnostics).
func Read(rows []map[string]any) Evidence {
	res := ReadRecords(DecodeRecords(rows))
	return Evidence{
		Main:       ToMap(res.Main),
		Undeclared: res.Undeclared,
		Unknown:    res.Unknown,
	}
}

// DecodeRecords selects language declarations from collector rows.
func DecodeRecords(rows []map[string]any) []Record {
	records := make([]Record, 0, len(rows))
	for _, row := range rows {
		var code string
		switch {
		case row["kind"] == "language" && row["type"] == "document":
			code = "document_language"
		case row["kind"] == "slot_fact" && row["type"] == "text_language":
			code = "text_language"
		default:
			continue
		}
		records = append(records, Record{
			Code:             code,
			Source:           optText(row["source"]),
			Language:         optText(row["language"]),
			MetadataLanguage: optText(row["metadata_language"]),
			ClassOptions:     optText(row["class_options"]),
		})
	}
	return records
}

// NewProfile reads the profile's data (profiles/language-detection.json).
func NewProfile(data map[string]any) Profile {
	certainty := needObj(data, "certainty")
	spec := ProfileSpec{
		Certainty: Certainty{
			MinimumWords: int(rubynum.Float(needVal(certainty, "minimum_words"))),
			MinimumHits:  int(rubynum.Float(needVal(certainty, "minimum_hits"))),
			MinimumShare: rubynum.Float(needVal(certainty, "minimum_share")),
			Margin:       int(rubynum.Float(needVal(certainty, "margin"))),
			ScriptShare:  rubynum.Float(needVal(certainty, "script_share")),
		},
	}
	for _, value := range needArr(data, "languages") {
		spec.Languages = append(spec.Languages, decodeLangSpec(value))
	}
	return NewProfileSpec(spec)
}

func decodeLangSpec(value any) Spec {
	entry, ok := value.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", value)
	}
	rawWords := needArr(entry, "words")
	words := make([]string, len(rawWords))
	for i, w := range rawWords {
		s, isStr := w.(string)
		if !isStr {
			stagefail.Fail("expected a string, got %T", w)
		}
		words[i] = s
	}
	return Spec{
		Tag:    needStr(entry, "tag"),
		Name:   needStr(entry, "name"),
		Script: needStr(entry, "script"),
		Words:  words,
	}
}

func needVal(m map[string]any, key string) any {
	v, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return v
}

func needObj(m map[string]any, key string) map[string]any {
	v := needVal(m, key)
	obj, ok := v.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", v)
	}
	return obj
}

func needArr(m map[string]any, key string) []any {
	v := needVal(m, key)
	arr, ok := v.([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", v)
	}
	return arr
}

func needStr(m map[string]any, key string) string {
	v := needVal(m, key)
	s, ok := v.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", v)
	}
	return s
}

// Evidence is the detection as document.json's language.evidence.
func (d Detection) Evidence() map[string]any {
	ev := d.TypedEvidence()
	return map[string]any{
		"words":          ev.Words,
		"hits":           ev.Hits,
		"runner_up":      ev.RunnerUp,
		"runner_up_hits": ev.RunnerUpHits,
		"script_words":   ev.ScriptWords,
	}
}

// Detected is document.json's language for a certain detection: the tag, its source and the
// evidence.
func Detected(detection Detection) map[string]any {
	return ToMap(DetectedLanguage(detection))
}

// Texts are the text spans' texts of a document's nodes, table cells included, in no
// particular order (the counts do not depend on it).
func Texts(nodes map[string]any) []string {
	texts := []string{}
	for _, value := range nodes {
		node, ok := value.(map[string]any)
		if !ok {
			stagefail.Fail("expected an object, got %T", value)
		}
		content, _ := node["content"].([]any)
		texts = spanTexts(content, texts)
	}
	return texts
}

func spanTexts(content []any, texts []string) []string {
	for _, value := range content {
		span, _ := value.(map[string]any)
		switch span["type"] {
		case "text":
			if text, ok := span["text"].(string); ok {
				texts = append(texts, text)
			}
		case "table_grid":
			grid, _ := span["grid"].(map[string]any)
			cells, _ := grid["cells"].([]any)
			for _, cell := range cells {
				cellMap, ok := cell.(map[string]any)
				if !ok {
					stagefail.Fail("expected an object, got %T", cell)
				}
				cellContent, _ := cellMap["content"].([]any)
				texts = spanTexts(cellContent, texts)
			}
		}
	}
	return texts
}

func optText(value any) string {
	s, _ := value.(string)
	return s
}
