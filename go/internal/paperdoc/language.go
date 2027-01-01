package paperdoc

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sarielhp/relatex/internal/langtag"
	"github.com/sarielhp/relatex/internal/language"
)

type languageProfileJSON struct {
	Certainty struct {
		MinimumWords int     `json:"minimum_words"`
		MinimumHits  int     `json:"minimum_hits"`
		MinimumShare float64 `json:"minimum_share"`
		Margin       int     `json:"margin"`
		ScriptShare  float64 `json:"script_share"`
	} `json:"certainty"`
	Languages []struct {
		Tag    string   `json:"tag"`
		Name   string   `json:"name"`
		Script string   `json:"script"`
		Words  []string `json:"words"`
	} `json:"languages"`
}

var languageProfiles sync.Map

func loadLanguageProfile(root string) language.Profile {
	path := filepath.Join(root, "profiles", language.ProfileFile)
	if cached, ok := languageProfiles.Load(path); ok {
		profile, isProfile := cached.(language.Profile)
		if !isProfile {
			fail("expected a cached language profile, got %T", cached)
		}
		return profile
	}
	file, err := os.Open(path)
	if err != nil {
		fail("%v", err)
	}
	defer func() { _ = file.Close() }()
	var parsed languageProfileJSON
	if err = json.NewDecoder(file).Decode(&parsed); err != nil {
		fail("%v", err)
	}
	spec := language.ProfileSpec{
		Certainty: language.Certainty{
			MinimumWords: parsed.Certainty.MinimumWords,
			MinimumHits:  parsed.Certainty.MinimumHits,
			MinimumShare: parsed.Certainty.MinimumShare,
			Margin:       parsed.Certainty.Margin,
			ScriptShare:  parsed.Certainty.ScriptShare,
		},
		Languages: make([]language.Spec, len(parsed.Languages)),
	}
	for i, entry := range parsed.Languages {
		spec.Languages[i] = language.Spec{
			Tag:    entry.Tag,
			Name:   entry.Name,
			Script: entry.Script,
			Words:  entry.Words,
		}
	}
	profile := language.NewProfileSpec(spec)
	languageProfiles.Store(path, profile)
	return profile
}

// language is document.json's language (decision 080): the main language the source declares.
// When it declares none, the language the text reads as, if the detection is certain (decision
// 111, language.source "detected" with its evidence); else the default with a warning. Names the
// table cannot map are reported; their spans carry no tag.
func (b *builder) resolveLanguage(records []language.Record) language.Language {
	b.declareReversedBrackets()
	evidence := language.ReadRecords(records)
	if len(evidence.Unknown) > 0 {
		b.diagnostics.Add("language.unknown", fmt.Sprintf("language %s has no known BCP 47 tag; its text is not marked with a language",
			strings.Join(evidence.Unknown, ", ")), int64(len(evidence.Unknown)))
	}
	if !evidence.Undeclared {
		return evidence.Main
	}
	detection := loadLanguageProfile(b.root).Detect(nodeTexts(b.nodes))
	if detection.Certain {
		b.diagnostics.Add("language.detected", fmt.Sprintf("the source declares no language; the text reads as %s "+
			"(%d of its %d words are frequent %s words, %d of another language), so the export is marked %s: declare it",
			detection.Name, detection.Hits, detection.Words, detection.Name, detection.RunnerUpHits, detection.Tag), nil)
		return language.DetectedLanguage(detection)
	}
	b.diagnostics.Add("language.undeclared", "the source declares no language with a known tag (babel, polyglossia or a class option), "+
		"and the text is not certainly in one; the export is marked as English ("+langtag.Default+")", nil)
	return evidence.Main
}

func nodeTexts(nodes map[string]*Node) []string {
	texts := []string{}
	for _, node := range nodes {
		texts = appendSpanTexts(node.Content, texts)
	}
	return texts
}

func appendSpanTexts(content []*Span, texts []string) []string {
	for _, span := range content {
		switch span.Type {
		case "text":
			if span.Text != nil {
				texts = append(texts, *span.Text)
			}
		case "table_grid":
			if span.Grid != nil {
				for _, cell := range span.Grid.Cells {
					texts = appendSpanTexts(cell.Content, texts)
				}
			}
		}
	}
	return texts
}

// validateSpanLanguage: a text or reference span may carry the BCP 47 tag of the language it is
// set in, when that differs from the document's.
func validateSpanLanguage(span *Span) {
	if _, bad := span.Extra["lang"]; bad {
		fail("Invalid span language")
	}
	if span.Lang == nil {
		return
	}
	if (span.Type != "text" && span.Type != "reference") || !langtag.Valid(*span.Lang) {
		fail("Invalid span language")
	}
}
