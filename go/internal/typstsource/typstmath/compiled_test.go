package typstmath

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// compiledMath compiles each Typst math text as its own inline formula with the installed
// Typst and returns what pdftotext reads back from it, whitespace removed, one per text.
func compiledMath(t *testing.T, texts ...string) []string {
	t.Helper()
	typst, errTypst := exec.LookPath("typst")
	pdftotext, errText := exec.LookPath("pdftotext")
	if errTypst != nil || errText != nil {
		t.Skip("typst or pdftotext is not installed")
	}
	dir := t.TempDir()
	extracted := make([]string, len(texts))
	for index, text := range texts {
		source := filepath.Join(dir, "main.typ")
		page := "#set page(width: auto, height: auto, margin: 20pt)\n$" + text + "$\n"
		if err := os.WriteFile(source, []byte(page), 0o600); err != nil {
			t.Fatal(err)
		}
		if output, err := exec.Command(typst, "compile", "--ignore-system-fonts", source).CombinedOutput(); err != nil {
			t.Fatalf("typst compile %q: %v\n%s", text, err, output)
		}
		output, err := exec.Command(pdftotext, filepath.Join(dir, "main.pdf"), "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		extracted[index] = strings.Join(strings.Fields(string(output)), "")
	}
	return extracted
}

// convertAndCompile converts each MathML and checks both the Typst text and what the compiled
// formula prints (pdftotext, whitespace removed).
func convertAndCompile(t *testing.T, cases [][3]string) {
	t.Helper()
	texts := make([]string, len(cases))
	for index, entry := range cases {
		texts[index] = (&MathWriter{}).Convert(entry[0])
		if texts[index] != entry[1] {
			t.Errorf("convert %s = %q, want %q", entry[0], texts[index], entry[1])
		}
	}
	for index, printed := range compiledMath(t, texts...) {
		// The Typst math check compares the characters as a tally; pdftotext puts a raised
		// script on a line of its own, out of reading order.
		if sortedRunes(printed) != sortedRunes(cases[index][2]) {
			t.Errorf("%q prints %q, want %q", texts[index], printed, cases[index][2])
		}
	}
}

func sortedRunes(text string) string {
	runes := []rune(text)
	slices.Sort(runes)
	return string(runes)
}

// A wide recorded space in an inline display style breaks when the line is too narrow and
// stays on one line when it fits (books/0007 p. 422): the break is a line opportunity, not
// a forced break or a scale.
func TestWideDisplaySpaceWrapsOnlyWhenNarrow(t *testing.T) {
	typst, errTypst := exec.LookPath("typst")
	pdftotext, errText := exec.LookPath("pdftotext")
	if errTypst != nil || errText != nil {
		t.Skip("typst or pdftotext is not installed")
	}
	text := (&MathWriter{}).Convert(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mstyle displaystyle="true"><mi>a</mi><mspace width="60pt"/><mi>b</mi></mstyle></math>`)
	yMin := func(width, rules string) map[string]float64 {
		t.Helper()
		dir := t.TempDir()
		source := filepath.Join(dir, "main.typ")
		page := rules + "#set page(width: " + width + ", height: 100pt, margin: 10pt)\nBefore $" + text + "$ After\n"
		if err := os.WriteFile(source, []byte(page), 0o600); err != nil {
			t.Fatal(err)
		}
		if output, err := exec.Command(typst, "compile", "--ignore-system-fonts", source).CombinedOutput(); err != nil {
			t.Fatalf("typst compile %q: %v\n%s", page, err, output)
		}
		output, err := exec.Command(pdftotext, "-bbox", filepath.Join(dir, "main.pdf"), "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]float64{}
		for _, line := range strings.Split(string(output), "\n") {
			for _, glyph := range []string{"𝑎", "𝑏"} {
				if !strings.Contains(line, "<word") || !strings.Contains(line, ">"+glyph+"</word>") {
					continue
				}
				match := regexp.MustCompile(`yMin="([0-9.]+)"`).FindStringSubmatch(line)
				if match == nil {
					continue
				}
				value, err := strconv.ParseFloat(match[1], 64)
				if err != nil {
					t.Fatal(err)
				}
				found[glyph] = value
			}
		}
		return found
	}
	markerRule := `#show math.equation: it => if it.block { it } else { [#text("⁅"); #it; #text("⁆")] }` + "\n"
	for _, rules := range []string{"", markerRule} {
		narrow := yMin("60pt", rules)
		if narrow["𝑏"] <= narrow["𝑎"]+1 {
			t.Errorf("narrow inline display did not wrap (rules %q): tops = %v", rules, narrow)
		}
		wide := yMin("200pt", rules)
		if diff := wide["𝑏"] - wide["𝑎"]; diff < -1 || diff > 1 {
			t.Errorf("wide inline display wrapped (rules %q): tops = %v", rules, wide)
		}
	}
}

// compiledPNG renders one Typst math text with the installed Typst and returns the PNG bytes.
func compiledPNG(t *testing.T, text string) []byte {
	t.Helper()
	typst, errLook := exec.LookPath("typst")
	if errLook != nil {
		t.Skip("typst is not installed")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "main.typ")
	page := "#set page(width: 30pt, height: 30pt, margin: 4pt)\n$" + text + "$\n"
	if errWrite := os.WriteFile(source, []byte(page), 0o600); errWrite != nil {
		t.Fatal(errWrite)
	}
	png := filepath.Join(dir, "main.png")
	if output, errRun := exec.Command(typst, "compile", "--ignore-system-fonts", source, png).CombinedOutput(); errRun != nil {
		t.Fatalf("typst compile %q: %v\n%s", text, errRun, output)
	}
	data, err := os.ReadFile(png)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
