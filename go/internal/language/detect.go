package language

import (
	"strings"
	"unicode"
)

// Detection (decision 111). When the source declares no language, relatex reads the language
// from the document's own text: the frequent function words of each language in
// profiles/language-detection.json, counted over the letter words of the text the conversion
// read (formulas are not text). It is used only when certain; otherwise the export keeps the
// English default and the language stays an author item.

// SourceDetected is the language source when the language was detected from the text, certainly (decision 111).
const SourceDetected = "detected"

// ProfileFile is the detection profile under profiles/.
const ProfileFile = "language-detection.json"

// Certainty are the thresholds a detection must meet, all of them, to be used.
type Certainty struct {
	// MinimumWords: letter words in the text.
	MinimumWords int
	// MinimumHits: frequent words of the winner.
	MinimumHits int
	// MinimumShare: the winner's frequent words as a share of all words.
	MinimumShare float64
	// Margin: the winner has at least this many times the runner-up's frequent words.
	Margin int
	// ScriptShare: the share of the words written in the winner's script.
	ScriptShare float64
}

// Spec is one language entry in profiles/language-detection.json.
type Spec struct {
	Tag    string
	Name   string
	Script string
	Words  []string
}

// ProfileSpec is the typed input for constructing a detection Profile.
type ProfileSpec struct {
	Certainty Certainty
	Languages []Spec
}

// DetectionEvidence is the typed evidence record stored on a detected Language.
type DetectionEvidence struct {
	Words        int64
	Hits         int64
	RunnerUp     string
	RunnerUpHits int64
	ScriptWords  int64
}

// Profile is the detection profile: the thresholds and the languages' frequent words.
type Profile struct {
	Certainty Certainty
	languages []spoken
	index     map[string]int
}

type spoken struct {
	tag, name, script string
}

// NewProfileSpec builds a Profile from a typed ProfileSpec.
func NewProfileSpec(spec ProfileSpec) Profile {
	profile := Profile{Certainty: spec.Certainty, index: map[string]int{}}
	for number, entry := range spec.Languages {
		profile.languages = append(profile.languages, spoken{tag: entry.Tag, name: entry.Name, script: entry.Script})
		for _, word := range entry.Words {
			profile.index[word] = number
		}
	}
	return profile
}

// Detection is what the text says: the winning language, its count, the runner-up's and the
// words in the winner's script.
type Detection struct {
	Tag, Name, RunnerUp       string
	Words, Hits, RunnerUpHits int
	ScriptWords               int
	Certain                   bool
}

// TypedEvidence returns the detection's typed evidence record.
func (d Detection) TypedEvidence() DetectionEvidence {
	return DetectionEvidence{
		Words:        int64(d.Words),
		Hits:         int64(d.Hits),
		RunnerUp:     d.RunnerUp,
		RunnerUpHits: int64(d.RunnerUpHits),
		ScriptWords:  int64(d.ScriptWords),
	}
}

// DetectedLanguage returns a typed Language for a certain detection.
func DetectedLanguage(d Detection) Language {
	ev := d.TypedEvidence()
	return Language{Tag: d.Tag, Source: SourceDetected, Evidence: &ev}
}

// Detect counts the frequent words of each language in texts and tells whether the winner is
// certain by the profile's thresholds.
func (p Profile) Detect(texts []string) Detection {
	if len(p.languages) == 0 {
		return Detection{}
	}
	hits := make([]int, len(p.languages))
	scripts := map[string]int{}
	words := 0
	for _, text := range texts {
		for _, word := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) }) {
			words++
			if script := wordScript(word); script != "" {
				scripts[script]++
			}
			if number, ok := p.index[strings.ToLower(word)]; ok {
				hits[number]++
			}
		}
	}
	best, second := 0, -1
	for number := 1; number < len(hits); number++ {
		switch {
		case hits[number] > hits[best]:
			best, second = number, best
		case second < 0 || hits[number] > hits[second]:
			second = number
		}
	}
	winner := p.languages[best]
	detection := Detection{Tag: winner.tag, Name: winner.name, Words: words, Hits: hits[best], ScriptWords: scripts[winner.script]}
	if second >= 0 {
		detection.RunnerUp, detection.RunnerUpHits = p.languages[second].tag, hits[second]
	}
	detection.Certain = p.certain(detection)
	return detection
}

// certain: every threshold holds.
func (p Profile) certain(d Detection) bool {
	c := p.Certainty
	return d.Words >= c.MinimumWords && d.Hits >= c.MinimumHits &&
		float64(d.Hits) >= c.MinimumShare*float64(d.Words) &&
		d.Hits >= c.Margin*max(d.RunnerUpHits, 1) &&
		float64(d.ScriptWords) >= c.ScriptShare*float64(d.Words)
}

// wordScript is the script all the word's letters are written in, "" when they mix scripts or
// use one the profile does not name.
func wordScript(word string) string {
	script := ""
	for _, letter := range word {
		name := letterScript(letter)
		if name == "" || script != "" && name != script {
			return ""
		}
		script = name
	}
	return script
}

func letterScript(letter rune) string {
	switch {
	case unicode.Is(unicode.Latin, letter):
		return "Latin"
	case unicode.Is(unicode.Cyrillic, letter):
		return "Cyrillic"
	case unicode.Is(unicode.Greek, letter):
		return "Greek"
	}
	return ""
}
