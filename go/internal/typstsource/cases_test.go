package typstsource

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/typstsource/numbering"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/typstmath"
)

// TestCases compares the helpers, the test fixtures' projects and random MathML with
// Ruby's (RELATEX_TYPST_CASES: the directory typst_cases.rb and typst_math_cases.rb wrote).
func TestCases(t *testing.T) {
	directory := os.Getenv("RELATEX_TYPST_CASES")
	if directory == "" {
		t.Skip("RELATEX_TYPST_CASES is not set")
	}
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("helpers", func(t *testing.T) { compareHelpers(t, filepath.Join(directory, "helpers.json")) })
	t.Run("math", func(t *testing.T) { compareMath(t, filepath.Join(directory, "math.json")) })
	fixtures, _ := filepath.Glob(filepath.Join(directory, "fixtures", "*"))
	for _, fixture := range fixtures {
		t.Run(filepath.Base(fixture), func(t *testing.T) { compareFixture(t, root, fixture) })
	}
}

func helperResult(name, input string) (result any) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = map[string]any{"error": fmt.Sprint(recovered)}
		}
	}()
	switch name {
	case "string":
		return strtext.TypstString(input)
	case "escape":
		return strtext.Escape(input)
	case "escape_nobrackets":
		return strtext.EscapeBrackets(input, false)
	case "protect_start":
		return strtext.ProtectStart(input)
	case "label_name":
		return strtext.LabelName(input)
	case "comparable_number":
		return strtext.ComparableNumber(input)
	case "parse":
		components, ok := numbering.ParseNumber(input)
		if !ok {
			return nil
		}
		parts := []any{}
		for _, part := range components {
			parts = append(parts, []any{componentValue(part.Value), string(part.Kind)})
		}
		return parts
	case "component":
		part, ok := numbering.ParseComponent(input)
		if !ok {
			return nil
		}
		return []any{componentValue(part.Value), string(part.Kind)}
	}
	return nil
}

func componentValue(number numbering.Value) any {
	if !number.Valid {
		return nil
	}
	return number.Number.Int64()
}

func compareHelpers(t *testing.T, path string) {
	t.Helper()
	cases := decodeFile(t, path).(map[string]any)
	failures := 0
	for name, value := range cases {
		for _, item := range value.([]any) {
			pair := item.([]any)
			var got any
			switch name {
			case "round":
				got = roundText(pair[0].(int64))
			case "length":
				got = typstmath.Length(pair[0].(string))
			default:
				got = helperResult(name, pair[0].(string))
			}
			if _, isError := pair[1].(map[string]any); isError {
				if _, failed := got.(map[string]any); failed {
					continue
				}
			}
			if !sameJSON(pair[1], got) {
				failures++
				if failures < 30 {
					t.Errorf("%s(%q): ruby %v, go %v", name, pair[0], pair[1], got)
				}
			}
		}
	}
	t.Logf("%d helper differences", failures)
}

func roundText(sp int64) string {
	bytes, _ := canonjson.Marshal(strtext.RubyRound(geometry.SPToBP(float64(sp))))
	return string(bytes)
}

func sameJSON(left, right any) bool {
	a, errA := canonjson.Marshal(left)
	b, errB := canonjson.Marshal(right)
	return errA == nil && errB == nil && bytes.Equal(a, b) || canonjson.Equal(left, right)
}

func mathResult(run func() any) (result any) {
	defer func() {
		if recovered := recover(); recovered != nil {
			failure, ok := recovered.(stagefail.Failure)
			if !ok {
				panic(recovered)
			}
			result = map[string]any{"failure": failure.Message}
		}
	}()
	return run()
}

func compareMath(t *testing.T, path string) {
	t.Helper()
	cases := decodeFile(t, path).([]any)
	failures := 0
	for _, item := range cases {
		entry := item.([]any)
		converted := mathResult(func() any { return (&typstmath.MathWriter{}).Convert(entry[0].(string)) })
		rows := mathResult(func() any {
			found, ok := (&typstmath.MathWriter{}).Rows(entry[2].(string))
			if !ok {
				return nil
			}
			result := []any{}
			for _, row := range found {
				cells := []any{}
				for _, cell := range row {
					cells = append(cells, cell)
				}
				result = append(result, cells)
			}
			return result
		})
		if !sameJSON(entry[1], converted) || !sameJSON(entry[3], rows) {
			failures++
			if failures < 20 {
				t.Errorf("%s:\n ruby %v | %v\n go   %v | %v", entry[0], entry[1], entry[3], converted, rows)
			}
		}
	}
	t.Logf("%d of %d math cases differ", failures, len(cases))
}

func compareFixture(t *testing.T, root, reference string) {
	t.Helper()
	name := filepath.Base(reference)
	document := decodeFile(t, filepath.Join(root, "test", "fixtures", "typst", name+".json")).(map[string]any)
	out := t.TempDir()
	result := mathResult(func() any {
		report, losses := Write(document, out, root)
		return map[string]any{"writer": report, "losses": losses}
	})
	expected := decodeFile(t, filepath.Join(reference, "result.json"))
	if !sameJSON(expected, result) {
		t.Errorf("result differs: ruby %v, go %v", expected, result)
	}
	compareFiles(t, reference, out)
}

// TestMutations compares mutated documents (RELATEX_TYPST_MUTATIONS: typst_mutations.rb's
// output) with Ruby's projects and results.
func TestMutations(t *testing.T) {
	directory := os.Getenv("RELATEX_TYPST_MUTATIONS")
	if directory == "" {
		t.Skip("RELATEX_TYPST_MUTATIONS is not set")
	}
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	cases, _ := filepath.Glob(filepath.Join(directory, "*"))
	for _, reference := range cases {
		t.Run(filepath.Base(reference), func(t *testing.T) {
			document := decodeFile(t, filepath.Join(reference, "document.json")).(map[string]any)
			out := t.TempDir()
			result := mathResult(func() any {
				report, losses := Write(document, out, root)
				return map[string]any{"writer": report, "losses": losses}
			})
			expected := decodeFile(t, filepath.Join(reference, "result.json"))
			if !sameJSON(expected, result) {
				t.Errorf("result differs: ruby %v, go %v", expected, result)
			}
			if _, failed := expected.(map[string]any)["failure"]; !failed {
				compareMutated(t, reference, out)
			}
		})
	}
}

func compareMutated(t *testing.T, reference, out string) {
	t.Helper()
	entries, _ := os.ReadDir(reference)
	for _, entry := range entries {
		if entry.Name() == "document.json" || entry.Name() == "result.json" {
			continue
		}
		want, _ := os.ReadFile(filepath.Join(reference, entry.Name()))
		got, err := os.ReadFile(filepath.Join(out, entry.Name()))
		if err != nil || !bytes.Equal(want, got) {
			at := 0
			for at < len(want) && at < len(got) && want[at] == got[at] {
				at++
			}
			t.Errorf("%s differs at %d:\n ruby %q\n go   %q", entry.Name(), at, excerpt(want, at), excerpt(got, at))
		}
	}
}
