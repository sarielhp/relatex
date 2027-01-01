package typstsource

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// breakablePages compiles body under the display show rules (tagClearance) on a small page and
// returns its page count; the test fails when Typst does not compile it.
func breakablePages(t *testing.T, typst, pdfinfo, body string) int {
	t.Helper()
	directory := t.TempDir()
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="20"><rect width="100" height="20"/></svg>`
	if err := os.WriteFile(filepath.Join(directory, "img.svg"), []byte(svg), 0o644); err != nil {
		t.Fatal(err)
	}
	source := "#show <ltd-aligned>: set math.equation(numbering: none)\n" + tagClearance +
		"\n#set page(width: 8cm, height: 6cm, margin: 0.5cm)\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(directory, "main.typ"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(directory, "main.pdf")
	if output, err := exec.Command(typst, "compile", "--ignore-system-fonts", filepath.Join(directory, "main.typ"), pdf).CombinedOutput(); err != nil {
		t.Fatalf("typst compile: %v\n%s\nsource:\n%s", err, output, body)
	}
	info, err := exec.Command(pdfinfo, pdf).Output()
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`Pages:\s+(\d+)`).FindSubmatch(info)
	if match == nil {
		t.Fatalf("pdfinfo gave no page count: %s", info)
	}
	pages, _ := strconv.Atoi(string(match[1]))
	return pages
}

// A merged display keepMerged sets breakable compiles and breaks across pages whatever its width:
// one its numbers fit beside exactly (ltd-aligned-tags pads it to the container, case
// 20261216-tall-display), one too wide for the column (its text set smaller, not boxed), and one
// whose width does not scale with its text (images: the scale box, which once divided by zero).
func TestBreakableMergedDisplaysCompile(t *testing.T) {
	typst, errTypst := exec.LookPath("typst")
	pdfinfo, errInfo := exec.LookPath("pdfinfo")
	if errTypst != nil || errInfo != nil {
		t.Skip("typst or pdfinfo is not installed")
	}
	rows := func(cell string, count int) (plain, tagged string, tags []string) {
		var p, g []string
		for index := 1; index <= count; index++ {
			tag := `"(` + strconv.Itoa(index) + `)"`
			p = append(p, "a_"+strconv.Itoa(index)+" &= "+cell)
			g = append(g, "#h(lead) a_"+strconv.Itoa(index)+" &= "+cell+" & #h(pad) "+tag)
			tags = append(tags, tag)
		}
		return strings.Join(p, " \\\n"), strings.Join(g, " \\\n"), tags
	}
	breakable := func(element string) string {
		return "#[#show math.equation: set block(breakable: true)\n" + element + "]"
	}
	merged := func(cell string, count int) string {
		plain, tagged, tags := rows(cell, count)
		return breakable("#ltd-aligned-tags((" + strings.Join(tags, ", ") + ",), math.equation(block: true, numbering: none, $ " +
			plain + " $), (lead, pad) => [$ " + tagged + " $ <ltd-aligned>])")
	}
	cases := []struct {
		name, body string
		breaks     bool
	}{
		{"tags fitting exactly", merged("mat(delim: #none, x; y; z; u)", 8), true},
		{"wider than the column", merged("x + y + z + u + v + w + x + y + z + u + v + w + x + y + z", 40), true},
		{"untagged wider than the column", breakable("$ " + strings.Repeat("x + y + z + u + v + w + x + y + z + u + v + w + x \\\n", 40) + "x $ <ltd-aligned>"), true},
		{"images wider than the column", breakable(`$ #box(image("img.svg", width: 9cm)) \ #box(image("img.svg", width: 4cm)) $ <ltd-aligned>`), false},
	}
	for _, test := range cases {
		pages := breakablePages(t, typst, pdfinfo, test.body)
		if test.breaks && pages < 2 {
			t.Errorf("%s: %d page(s), want the display broken across pages", test.name, pages)
		}
	}
}

// The lines of a numbered gather stand in the middle of the line one by one: the helper reads them off the plain formula.
func TestGatheredLinesHaveAMiddleEach(t *testing.T) {
	typst, err := exec.LookPath("typst")
	if err != nil {
		t.Skip("typst is not installed")
	}
	source := tagClearance + `
#set page(width: 10cm, height: 6cm, margin: 0cm)
#ltd-aligned-tags(("(1)",), math.equation(block: true, numbering: none, $ a \
  b + c + d + e + f + g + h $), gathered: true, (lead, pad) => [#metadata(lead.map(it => it / 1pt)) <leads>])
`
	file := filepath.Join(t.TempDir(), "main.typ")
	if err = os.WriteFile(file, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(typst, "query", file, "<leads>", "--field", "value", "--one").Output()
	if err != nil {
		t.Fatalf("typst query: %v\n%s", err, output)
	}
	leads := regexp.MustCompile(`[\d.]+`).FindAllString(string(output), -1)
	if len(leads) != 2 {
		t.Fatalf("leads = %s, want one for each of the two lines", output)
	}
	first, _ := strconv.ParseFloat(leads[0], 64)
	second, _ := strconv.ParseFloat(leads[1], 64)
	if first <= second+20 || second < 50 {
		t.Errorf("leads = %v and %v, want the short line farther in than the long one", first, second)
	}
}
