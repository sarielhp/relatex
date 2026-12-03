// Package language reads the document's language and its spans in other languages from the
// collector's records and maps TeX language names to BCP 47 tags (decision 080, plan A1).
//
// The collector records names as babel and polyglossia spell them (\languagename): the
// document_language record once, after \begin{document}, and one text_language record per
// collected glyph set in a language other than the document's.
//
// It is in the model layer (decision 102): paperdoc projects the language with it; the tags are
// langtag's.
package language

import (
	"strings"

	"github.com/sarielhp/relatex/internal/langtag"
)

// Undetermined is the tag of a document whose declared main language has no known tag (decision
// 080, the author's choice): a screen reader then uses the reader's own default instead of
// reading the text with English rules.
const Undetermined = "und"

// Sources of the document's language in document.json.
const (
	SourceBabel       = "babel"
	SourcePolyglossia = "polyglossia"
	SourceClassOption = "class_option"
	// SourceMetadata: \DocumentMetadata{lang=…} (the LaTeX tagging project, decision 096).
	SourceMetadata = "metadata"
	SourceDefault  = "default"
)

// Language is document.json's language object: tag, source, optional TeX name and detection evidence.
type Language struct {
	Tag      string
	Source   string
	Name     string
	Evidence *DetectionEvidence
}

// Record is one document_language or text_language collector record.
type Record struct {
	Code             string
	Source           string
	Language         string
	MetadataLanguage string
	ClassOptions     string
}

// ReadResult is the typed result of reading language records.
type ReadResult struct {
	Main       Language
	Undeclared bool
	Unknown    []string
}

// ReadRecords reads typed document_language and text_language records.
func ReadRecords(rows []Record) ReadResult {
	result := ReadResult{
		Main:       Language{Tag: langtag.Default, Source: SourceDefault},
		Undeclared: true,
	}
	seen := map[string]bool{}
	unknown := func(name string) {
		if !seen[name] {
			seen[name] = true
			result.Unknown = append(result.Unknown, name)
		}
	}
	for _, row := range rows {
		switch row.Code {
		case "document_language":
			result.declare(row, unknown)
		case "text_language":
			if row.Language != "" {
				if _, ok := langtag.Tag(row.Language); !ok {
					unknown(row.Language)
				}
			}
		}
	}
	return result
}

func (r *ReadResult) declare(row Record, unknown func(string)) {
	source, name := row.Source, row.Language
	if (source == SourceBabel || source == SourcePolyglossia) && !strings.EqualFold(name, "nil") {
		if tag, ok := langtag.Tag(name); ok {
			r.Main, r.Undeclared = Language{Tag: tag, Source: source, Name: name}, false
			return
		}
		if name != "" {
			unknown(name)
			r.Main, r.Undeclared = Language{Tag: Undetermined, Source: source, Name: name}, false
		}
		return
	}
	// Without a language package, \DocumentMetadata{lang=…} names it as a tag (or a name).
	if declared := strings.TrimSpace(row.MetadataLanguage); declared != "" {
		tag, ok := langtag.Tag(declared)
		if !ok && langtag.Valid(declared) {
			tag, ok = declared, true
		}
		if ok {
			r.Main, r.Undeclared = Language{Tag: tag, Source: SourceMetadata, Name: declared}, false
			return
		}
		unknown(declared)
	}
	// Without a language package a class option may still name the language (babel's rule: the
	// last language option is the main one).
	for option := range strings.SplitSeq(row.ClassOptions, ",") {
		option = strings.TrimSpace(option)
		if tag, ok := langtag.Named(option); ok {
			r.Main, r.Undeclared = Language{Tag: tag, Source: SourceClassOption, Name: option}, false
		}
	}
}

// SpanTag is the tag a span set in the named language carries: "" when the name is unknown or
// maps to the document's own tag.
func SpanTag(name, mainTag string) string {
	tag, ok := langtag.Tag(name)
	if !ok || tag == mainTag {
		return ""
	}
	return tag
}
