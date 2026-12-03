package language

import (
	"slices"
	"sync"
	"testing"
)

func raceProfile() Profile {
	return NewProfileSpec(ProfileSpec{
		Certainty: Certainty{MinimumWords: 4, MinimumHits: 2, MinimumShare: 0.25, Margin: 2, ScriptShare: 0.5},
		Languages: []Spec{
			{Tag: "en", Name: "english", Script: "Latin", Words: []string{"the", "and", "of", "is"}},
			{Tag: "de", Name: "german", Script: "Latin", Words: []string{"der", "und", "ist", "das"}},
		},
	})
}

type raceDetectionCase struct {
	name    string
	texts   []string
	tag     string
	words   int
	certain bool
}

var raceDetectionCases = []raceDetectionCase{
	{"english", []string{"the and of is the and of is"}, "en", 8, true},
	{"german", []string{"der und ist das der und ist das"}, "de", 8, true},
	{"empty", nil, "en", 0, false},
	{"symbols", []string{"!!! ??? ★★ 123 ——"}, "en", 0, false},
	{"mixed script", []string{"the und αβγ"}, "en", 3, false},
}

// checkRaceDetection runs one detection, its typified evidence and a tag lookup; it never calls
// t.Fatal, so it is safe from the test's goroutines.
func checkRaceDetection(t *testing.T, profile Profile) {
	t.Helper()
	for _, tc := range raceDetectionCases {
		detection := profile.Detect(tc.texts)
		if detection.Tag != tc.tag || detection.Words != tc.words {
			t.Errorf("%s: detection = %+v; want tag %q words %d", tc.name, detection, tc.tag, tc.words)
			continue
		}
		if detection.Certain != tc.certain {
			t.Errorf("%s: certainty %v; want %v (%+v)", tc.name, detection.Certain, tc.certain, detection)
			continue
		}
		if tc.certain && (detection.Hits != tc.words || detection.RunnerUpHits != 0) {
			t.Errorf("%s: certain detection = %+v", tc.name, detection)
		}
		evidence := detection.TypedEvidence()
		if evidence.Words != int64(detection.Words) || evidence.Hits != int64(detection.Hits) {
			t.Errorf("%s: evidence = %+v", tc.name, evidence)
		}
	}
	for name, want := range map[string]string{"ngerman": "de", "english": "", "klingon": ""} {
		if got := SpanTag(name, "en"); got != want {
			t.Errorf("SpanTag(%q, en) = %q; want %q", name, got, want)
		}
	}
	result := ReadRecords([]Record{
		{Code: "document_language", Source: SourceBabel, Language: "ngerman"},
		{Code: "text_language", Language: "french"},
		{Code: "text_language", Language: "klingon"},
		{Code: "text_language", Language: "klingon"},
	})
	if result.Main.Tag != "de" || result.Main.Source != SourceBabel || result.Undeclared {
		t.Errorf("records main = %+v", result.Main)
	}
	if !slices.Equal(result.Unknown, []string{"klingon"}) {
		t.Errorf("records unknown = %v", result.Unknown)
	}
}

func TestConcurrentDetection(t *testing.T) {
	profile := raceProfile()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 50 {
				checkRaceDetection(t, profile)
			}
		})
	}
	wg.Wait()
}

func TestDetectionBoundaryInputs(t *testing.T) {
	profile := raceProfile()
	empty := profile.Detect(nil)
	if empty.Words != 0 || empty.Hits != 0 || empty.Certain {
		t.Errorf("empty detection = %+v", empty)
	}
	symbols := profile.Detect([]string{"", " \t\n", "★☆✓ 123"})
	if symbols.Words != 0 || symbols.Certain {
		t.Errorf("symbol-only detection = %+v", symbols)
	}
	mixed := profile.Detect([]string{"the und αβγ"})
	if mixed.Words != 3 || mixed.ScriptWords != 2 || mixed.Certain {
		t.Errorf("mixed-script detection = %+v", mixed)
	}
	certain := profile.Detect([]string{"the and of is the and of is"})
	if !certain.Certain || certain.Tag != "en" || certain.ScriptWords != 8 {
		t.Errorf("English detection = %+v", certain)
	}
	if tag := SpanTag("", "en"); tag != "" {
		t.Errorf("SpanTag(empty) = %q", tag)
	}
	if result := ReadRecords(nil); !result.Undeclared || result.Main.Tag != "en" || result.Main.Source != SourceDefault {
		t.Errorf("no records = %+v", result)
	}
}
