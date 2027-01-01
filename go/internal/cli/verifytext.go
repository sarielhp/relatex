package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/overload"
	"github.com/sarielhp/relatex/internal/pageverify"
	"github.com/sarielhp/relatex/internal/pageverify/pagetext"
)

// stext is mutool's structured text of the PDF, or why there is none.
type stext struct {
	text []byte
	err  error
}

// readStext runs while the browser draws the page, so it returns its failure.
func readStext(pdf string) stext {
	// The text a PDF gives a screen reader in place of its signs (the TeX of a formula) is not printed.
	arguments := command.MutoolDrawCommand(command.Resolve("mutool"), "-i", "-F", "stext", "-O", "ignore-actualtext", "-o", "-", pdf)
	process := overload.Command(arguments[0], arguments[1:]...)
	process.Env = command.Environment(nil)
	// A shading mutool cannot read makes it report failure after writing every page.
	text, err := process.Output()
	if len(text) > 0 {
		err = nil
	}
	return stext{text, err}
}

// textFindings compares the words of the page with the printed ones. It changes nothing when it cannot: the
// failure stops the verification, and is never a page without faults.
func textFindings(sources verifySources, numbers map[string]int, shown pagetext.Page, printed stext, trace string) (found []pageverify.Finding, leftOut map[string]int) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if _, ok := anyFailureMessage(recovered); ok {
				panic(recovered)
			}
			failRuntime("relatex verify: internal error: %s", fmt.Sprint(recovered))
		}
	}()
	inPrint, places, leftOut, err := printedSide(sources, numbers, shown, printed, trace)
	if err != nil {
		failRuntime("relatex verify: the words were not verified: %s", err)
	}
	unlike := places.Unlike()
	for page := range unlike {
		leftOut[fmt.Sprintf("differences on page %d, where TeX's records are of another layout than the PDF", page)] = 0
	}
	for _, one := range pagetext.Compare(inPrint, shown) {
		if unlike[one.Page] {
			leftOut[fmt.Sprintf("differences on page %d, where TeX's records are of another layout than the PDF", one.Page)]++
			continue
		}
		finding := pageverify.TextFinding(one.Kind, one.Text, one.Page)
		finding.WordCount = one.Words
		finding.InPrint, finding.OnWeb = (*pageverify.Spot)(one.Printed), (*pageverify.Spot)(one.Shown)
		found = append(found, finding)
	}
	return found, leftOut
}

// printedSide reads what is compared with the words, pictures and links of the page.
func printedSide(sources verifySources, numbers map[string]int, shown pagetext.Page, printed stext, trace string) (pagetext.Print, *pagetext.Places, map[string]int, error) {
	printed.text = pagetext.WithClippedText(printed.text, trace)
	words, places, err := printedWords(sources, numbers, shown, printed)
	if err != nil {
		return pagetext.Print{}, nil, nil, err
	}
	found := pagetext.Print{Words: words, Drawings: places.Drawings(), Slanted: pagetext.SlantedLines(trace, places.Graphics()), Lines: places.Lines()}
	leftOut := places.LeftOut()
	leftOut["words of page heads and feet, looked for on the first page only"] = len(words) - len(pagetext.Body(words))
	qpdf, err := readObjects(sources.pdf)
	if err != nil {
		return pagetext.Print{}, nil, nil, err
	}
	if missing := everyPage(sources.pdf, qpdf, printed.text, trace); missing != nil {
		return pagetext.Print{}, nil, nil, missing
	}
	found.Links, err = pagetext.ReadLinks(qpdf, trace, pagetext.Body(words))
	return found, places, leftOut, err
}

// everyPage fails when mutool wrote fewer pages than the PDF has: it may report failure after writing every
// page, and one that died in the middle must not read as pages with nothing printed.
func everyPage(pdf string, qpdf, stext []byte, trace string) error {
	var document struct {
		Pages []struct{} `json:"pages"`
	}
	if err := json.Unmarshal(qpdf, &document); err != nil {
		return fmt.Errorf("read qpdf's account of %s: %w", pdf, err)
	}
	words, drawings := bytes.Count(stext, []byte("<page id=")), strings.Count(trace, "<page number=")
	if words != len(document.Pages) || drawings != len(document.Pages) {
		return fmt.Errorf("mutool read %d pages of words and %d of drawings from the %d pages of %s", words, drawings, len(document.Pages), pdf)
	}
	return nil
}

// readObjects is qpdf's account of the PDF.
func readObjects(pdf string) ([]byte, error) {
	process := overload.Command(command.Resolve("qpdf"), "--json=2", "--json-stream-data=none", pdf)
	process.Env = command.Environment(nil)
	found, err := process.Output()
	// qpdf exits 3 after warnings, with its whole account written.
	if err != nil && process.ProcessState.ExitCode() != 3 {
		return nil, fmt.Errorf("qpdf could not read %s: %w", pdf, err)
	}
	return found, nil
}

// pageBreaks is what the page breaks of long tables print again; nothing for a build without the tree of its boxes.
func pageBreaks(sources verifySources) (pagetext.PageBreaks, error) {
	tree, err := os.Open(strings.TrimSuffix(sources.records, ".glyphs.jsonl") + ".tree.jsonl")
	if errors.Is(err, fs.ErrNotExist) {
		return pagetext.PageBreaks{}, nil
	}
	if err != nil {
		return pagetext.PageBreaks{}, err
	}
	defer func() { _ = tree.Close() }()
	records, err := os.Open(sources.records)
	if err != nil {
		return pagetext.PageBreaks{}, err
	}
	defer func() { _ = records.Close() }()
	return pagetext.ReadPageBreaks(tree, records)
}
func printedWords(sources verifySources, numbers map[string]int, shown pagetext.Page, printed stext) ([]pagetext.PrintedWord, *pagetext.Places, error) {
	if printed.err != nil {
		return nil, nil, fmt.Errorf("mutool could not read %s: %w", sources.pdf, printed.err)
	}
	passes, err := os.Open(strings.TrimSuffix(sources.records, ".glyphs.jsonl"))
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = passes.Close() }()
	furniture, err := pagetext.ReadFurniture(passes)
	if err != nil {
		return nil, nil, err
	}
	breaks, err := pageBreaks(sources)
	if err != nil {
		return nil, nil, err
	}
	records, err := os.Open(sources.records)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = records.Close() }()
	formulas := map[int]bool{}
	for _, id := range shown.Formulas {
		if number, ok := numbers[id]; ok {
			formulas[number] = true
		}
	}
	places, err := pagetext.ReadPlaces(records, furniture, breaks.Glyphs, formulas)
	if err != nil {
		return nil, nil, err
	}
	words, err := pagetext.ReadWords(bytes.NewReader(printed.text), places)
	return words, places, err
}
