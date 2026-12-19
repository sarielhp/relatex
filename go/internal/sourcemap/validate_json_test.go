package sourcemap

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

const fixtureText = "hyphen\nÅx\n"

func validationFixture(t *testing.T, legacy bool) map[string]any {
	t.Helper()
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(fixtureText)))
	boxes := [][4]any{{1.0, 2.0, 3.0, 4.0}}
	chain := []Fragment{
		{ID: "a", Page: 1, Text: "hy-", Boxes: boxes},
		{ID: "b", Page: 2, Text: "phen", Boxes: boxes},
	}
	placed := func(text string, first, last int64) SourceOrigin {
		return SourceOrigin{Origin: Origin{File: "a.tex", Line: 1, Precision: text, Characters: []int64{first, last}},
			SourceSHA256: digest, ByteOffsets: []int64{first, last}}
	}
	precision, version := "exact", Schema
	if legacy {
		precision, version = "inferred_span", "source-map-1.2"
	}
	group, err := Record(chain, []SourceOrigin{placed(precision, 0, 6)})
	if err != nil {
		t.Fatal(err)
	}
	words := []any{}
	for index, frag := range chain {
		word := fragmentJSON(frag.ID, frag.Page, encodeBoxes(frag.Boxes), encodeBaseline(frag.Baseline))
		word["text"], word["normalized_text"], word["source_precision"] = frag.Text, frag.Text, "exact"
		first, last := int64(0), int64(2)
		if index == 0 {
			word["continues"] = "b"
		} else {
			first, last = 2, 6
		}
		word["origins"] = []any{placed("exact", first, last).Map()}
		words = append(words, word)
	}
	m := map[string]any{"schema_version": version, "coordinates": coordinates,
		"pdf_sha256": digest, "synctex_sha256": digest, "glyph_map_sha256": digest,
		"source_files": map[string]any{"a.tex": digest},
		"sources":      map[string]any{"a.tex": map[string]any{"sha256": digest, "text": fixtureText}},
		"words":        words, "logical_words": []any{group.Map()},
	}
	m["index"], err = Index(m)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func fixtureRow(m map[string]any, key string, index int) map[string]any {
	return m[key].([]any)[index].(map[string]any)
}

func TestValidateAndSelectBothSchemas(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		m := validationFixture(t, legacy)
		validate := Validate
		if legacy {
			validate = ValidateGroups
		}
		if err := validate(m); err != nil {
			t.Fatal(err)
		}
		membership, err := Membership(m)
		if err != nil {
			t.Fatal(err)
		}
		selection, err := Selection(m)
		if err != nil {
			t.Fatal(err)
		}
		group := fixtureRow(m, "logical_words", 0)
		if len(selection) != 1 || selection[0]["id"] != group["id"] ||
			membership["a"]["id"] != group["id"] || membership["b"]["id"] != group["id"] {
			t.Fatalf("logical selection and membership differ: %v, %v", selection, membership)
		}
		if got := canonical(t, m["index"]); got != fmt.Sprintf(`{"a.tex":{"1":[%q]}}`, group["id"]) {
			t.Fatalf("unexpected index %s", got)
		}
	}
}

func TestSourceMapValidationRefusals(t *testing.T) {
	for _, test := range []struct {
		name, message string
		edit          func(map[string]any, map[string]any, map[string]any)
	}{
		{"schema before coordinates", `Invalid source map 2: key not found: "schema_version"`, func(m, _, _ map[string]any) {
			delete(m, "schema_version")
			m["coordinates"] = false
		}},
		{"bad digest before paths", "Invalid evidence digest", func(m, _, _ map[string]any) {
			m["pdf_sha256"] = ""
			m["source_files"] = map[string]any{"../escape": ""}
		}},
		{"path before digest", "Source map path escapes snapshot", func(m, _, _ map[string]any) {
			m["source_files"] = map[string]any{"../escape": ""}
		}},
		{"catalog shapes before text hashes", `Invalid source map 2: key not found: "sha256"`, func(m, _, _ map[string]any) {
			sources := m["sources"].(map[string]any)
			sources["a.tex"].(map[string]any)["text"] = "changed"
			sources["z.tex"] = map[string]any{}
		}},
		{"word rows before IDs", "expected an object, got bool", func(m, w, _ map[string]any) {
			delete(w, "id")
			m["words"].([]any)[1] = false
		}},
		{"box before baseline and precision", "Invalid geometry vector", func(_, w, _ map[string]any) {
			w["boxes"] = []any{[]any{}}
			delete(w, "baseline")
			w["source_precision"] = "unknown"
		}},
		{"finite geometry before normalization", "Nonfinite geometry coordinate", func(_, w, _ map[string]any) {
			w["baseline"] = []any{math.Inf(1), 0.0}
			delete(w, "normalized_text")
		}},
		{"found line before matching origin precision", `Invalid source map 2: key not found: "line"`, func(_, _, origin map[string]any) {
			delete(origin, "line")
			origin["precision"] = "wrong"
		}},
		{"matching precision before file", "Invalid source map origin", func(_, _, origin map[string]any) {
			origin["precision"] = "wrong"
			delete(origin, "file")
		}},
		{"line precision checks key presence", "Line precision claims characters", func(_, w, origin map[string]any) {
			w["source_precision"], origin["precision"], origin["characters"] = "line", "line", nil
		}},
		{"missing source before span fields", `Invalid source map 2: key not found: "a.tex"`, func(m, _, origin map[string]any) {
			m["sources"] = map[string]any{}
			delete(origin, "characters")
		}},
		{"character before its next bound", "expected an integer, got string", func(_, _, origin map[string]any) {
			origin["characters"] = []any{"bad"}
		}},
		{"missing second character", "Invalid source map 2: index 1 outside of array bounds: -1...1", func(_, _, origin map[string]any) {
			origin["characters"] = []any{int64(0)}
		}},
		{"line out of bounds", "Invalid source map 2: index outside of array bounds", func(_, _, origin map[string]any) {
			origin["line"] = int64(100)
		}},
		{"byte offsets before honesty", "Source span byte offsets differ", func(_, w, origin map[string]any) {
			origin["byte_offsets"] = nil
			w["text"], w["normalized_text"] = "other", "other"
		}},
		{"honesty claims the original precision", "Source span does not support exact precision: a", func(_, w, _ map[string]any) {
			w["text"], w["normalized_text"] = "other", "other"
		}},
		{"missing letter ID replaces failed honesty message", `Invalid source map 2: key not found: "id"`, func(_, w, origin map[string]any) {
			w["letters"] = []any{map[string]any{"text": "z", "boxes": []any{}, "origins": []any{origin}}}
		}},
		{"logical lookup before origins", `Invalid source map 2: key not found: "missing"`, func(m, _, _ map[string]any) {
			group := fixtureRow(m, "logical_words", 0)
			group["word_ids"] = []any{"a", "missing"}
			delete(group, "origins")
		}},
		{"logical origins checked even on broken link", `Invalid source map 2: key not found: "origins"`, func(m, w, _ map[string]any) {
			delete(w, "continues")
			w["text"], w["normalized_text"] = "hy", "hy"
			delete(fixtureRow(m, "logical_words", 0), "origins")
		}},
		{"index checked after logical record", "Invalid hyphenated source word", func(m, _, _ map[string]any) {
			fixtureRow(m, "logical_words", 0)["text"] = "changed"
			delete(m, "index")
		}},
		{"recorded index differs", "Source map lookup index differs", func(m, _, _ map[string]any) {
			m["index"] = map[string]any{}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := validationFixture(t, false)
			w := fixtureRow(m, "words", 0)
			test.edit(m, w, fixtureRow(w, "origins", 0))
			assertFailure(t, Validate(m), test.message, false)
		})
	}
}

func TestSourceMapFatalErrorsKeepTheirClassification(t *testing.T) {
	for _, test := range []struct {
		name, message string
		edit          func(map[string]any)
	}{
		{"unhashable first word ID", "hash of unhashable type: []interface {}", func(m map[string]any) {
			fixtureRow(m, "words", 0)["id"] = []any{}
		}},
		{"unhashable later word ID", "runtime error: hash of unhashable type []interface {}", func(m map[string]any) {
			fixtureRow(m, "words", 1)["id"] = []any{}
		}},
		{"unhashable logical word ID", "runtime error: hash of unhashable type []interface {}", func(m map[string]any) {
			fixtureRow(m, "logical_words", 0)["word_ids"] = []any{"a", []any{}}
		}},
		{"negative start column", "runtime error: slice bounds out of range [7:6]", func(m map[string]any) {
			origin := fixtureRow(fixtureRow(m, "words", 0), "origins", 0)
			origin["line"] = int64(2)
			origin["characters"] = []any{int64(-1), int64(2)}
		}},
		{"negative end column", "runtime error: slice bounds out of range [7:6]", func(m map[string]any) {
			origin := fixtureRow(fixtureRow(m, "words", 0), "origins", 0)
			origin["end_line"] = int64(2)
			origin["characters"] = []any{int64(0), int64(-1)}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := validationFixture(t, false)
			test.edit(m)
			err := Validate(m)
			var failure stagefail.Failure
			if err == nil || err.Error() != test.message || errors.As(err, &failure) {
				t.Fatalf("got %T (%v), want fatal error %q", err, err, test.message)
			}
		})
	}
}

func TestLegacyGroupPreservesGeometryTypesAndSpanUnits(t *testing.T) {
	m := validationFixture(t, true)
	spanUnits := "Unicode scalar offsets, zero-based half-open"
	origin := SourceOrigin{Origin: Origin{File: "a.tex", Line: 1, Precision: "inferred_span", Characters: []int64{0, 6}},
		SourceSHA256: m["pdf_sha256"].(string), ByteOffsets: []int64{0, 6}, SpanUnits: &spanUnits}
	chain := []Fragment{
		{ID: "a", Page: 1, Text: "hy-", Boxes: [][4]any{{int64(1), canonjson.Float(2), int64(3), canonjson.Float(4)}},
			Baseline: [2]any{int64(1), canonjson.Float(0)}},
		{ID: "b", Page: 2, Text: "phen"},
	}
	group, err := Record(chain, []SourceOrigin{origin})
	if err != nil {
		t.Fatal(err)
	}
	wire := group.Map()
	first := fixtureRow(wire, "fragments", 0)
	for _, row := range []map[string]any{wire, first} {
		if got := canonical(t, row["boxes"]); got != `[[1,2.0,3,4.0]]` {
			t.Errorf("incorrect box number types: %s", got)
		}
		if got := canonical(t, row["baseline"]); got != `[1,0.0]` {
			t.Errorf("incorrect baseline number types: %s", got)
		}
	}
	if got := fixtureRow(wire, "origins", 0)["span_units"]; got != spanUnits {
		t.Errorf("got span units %q, want %q", got, spanUnits)
	}
	empty := ""
	origin.SpanUnits = &empty
	if got := origin.Map()["span_units"]; got != empty {
		t.Errorf("present empty span units encoded as %#v", got)
	}
	for index := range chain {
		word, fragment := fixtureRow(m, "words", index), fixtureRow(wire, "fragments", index)
		word["boxes"], word["baseline"] = fragment["boxes"], fragment["baseline"]
	}
	m["logical_words"] = []any{wire}
	if err := ValidateGroups(m); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyGroupAndIndexRefusals(t *testing.T) {
	for _, test := range []struct {
		name, message string
		edit          func(map[string]any, map[string]any)
		lookup        bool
	}{
		{"native IDs before logical array", "Duplicate native source word identity", func(m, _ map[string]any) {
			fixtureRow(m, "words", 1)["id"] = "a"
			delete(m, "logical_words")
		}, false},
		{"bad membership before origins", "Invalid source continuation membership", func(_, g map[string]any) {
			g["word_ids"] = []any{"a", []any{}}
			delete(g, "origins")
		}, false},
		{"missing fragment before break", "Dangling source continuation fragment", func(m, g map[string]any) {
			g["word_ids"] = []any{"a", "z"}
			delete(fixtureRow(m, "words", 0), "text")
		}, false},
		{"adjacency before break", "Source continuation fragments are not adjacent", func(_, g map[string]any) {
			g["word_ids"] = []any{"b", "a"}
		}, false},
		{"break before record", "Source continuation has no retained break", func(m, g map[string]any) {
			fixtureRow(m, "words", 1)["page"] = int64(1)
			delete(g, "origins")
		}, false},
		{"fragment geometry before origins shape", `key not found: "baseline"`, func(m, g map[string]any) {
			delete(fixtureRow(m, "words", 0), "baseline")
			g["origins"] = false
		}, true},
		{"wire record before literal claim", "Source continuation changed native fragments or text", func(_, g map[string]any) {
			g["id"] = "changed"
			fixtureRow(g, "origins", 0)["precision"] = "line"
		}, false},
		{"literal claim", "Source continuation needs literal source evidence", func(_, g map[string]any) {
			g["source_precision"] = "line"
			fixtureRow(g, "origins", 0)["precision"] = "line"
		}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := validationFixture(t, true)
			test.edit(m, fixtureRow(m, "logical_words", 0))
			assertFailure(t, ValidateGroups(m), test.message, test.lookup)
		})
	}
	m := validationFixture(t, true)
	group := fixtureRow(m, "logical_words", 0)
	group["word_ids"] = []any{}
	_, err := Index(m)
	assertFailure(t, err, "index 0 outside of array bounds: 0...0", true)
	group["word_ids"] = []any{"a", "b"}
	fixtureRow(group, "origins", 0)["end_line"] = nil
	_, err = Index(m)
	assertFailure(t, err, "expected an integer, got <nil>", false)
	_, err = Membership(map[string]any{"words": []any{map[string]any{}}})
	assertFailure(t, err, `key not found: "id"`, true)
}

func TestLinkedChainEnforcesMaxFragments(t *testing.T) {
	words := make([]wireWord, maxFragments+1)
	ids := make([]any, maxFragments+1)
	positions := make(map[any]int, maxFragments+1)
	for i := range words {
		id := "w" + string(rune('a'+(i%26))) + string(rune('0'+(i/26)))
		ids[i] = id
		positions[id] = i
		words[i] = wireWord{id: wireField{value: id, present: true}}
	}
	for i := 0; i < maxFragments; i++ {
		words[i].continues = wireField{value: ids[i+1], present: true}
	}
	reader := &jsonReader{}
	if _, ok := reader.linkedChain(ids, words, positions); ok {
		t.Fatalf("linkedChain accepted %d fragments (max %d)", len(ids), maxFragments)
	}
	if _, ok := reader.linkedChain(ids[:maxFragments], words[:maxFragments], positions); !ok {
		t.Fatalf("linkedChain rejected %d fragments (max %d)", maxFragments, maxFragments)
	}
}
