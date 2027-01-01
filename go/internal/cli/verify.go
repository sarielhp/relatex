package cli

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sarielhp/clihelp"

	"github.com/sarielhp/relatex/internal/browser"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/overload"
	"github.com/sarielhp/relatex/internal/pageverify"
	"github.com/sarielhp/relatex/internal/pageverify/pagetext"
)

// findingsStatus is the exit status of a verification that found the page otherwise than the PDF.
const findingsStatus = 4

// verification is what one comparison of a finished page with its PDF found.
type verification struct {
	Product string `json:"product"`
	// Engine is the browser that drew the page.
	Engine   string               `json:"engine"`
	Formulas int                  `json:"formulas"`
	Signs    int                  `json:"signs"`
	Findings []pageverify.Finding `json:"findings"`
	// NotCompared are the formulas of the page nothing is known of.
	NotCompared []pageverify.Skipped `json:"not_compared"`
	// Unplaced are printed signs of formulas that nothing on the page was compared with.
	Unplaced []pageverify.Unplaced `json:"unplaced"`
	// LeftOut counts the printed signs and words that the comparison of words leaves out, by why.
	LeftOut map[string]int `json:"left_out"`
	// Seconds is how long each part took; the two sides are read at once.
	Seconds map[string]float64 `json:"seconds"`

	// page is the directory of the page.
	page string
}

// reportForm is how a verification is told.
type reportForm int

const (
	asText reportForm = iota
	asAllText
	asJSON
	asCompact
)

// issuedFinding is a finding with the number of its issue.
type issuedFinding struct {
	pageverify.Finding
	Issue int `json:"issue"`
}

// compactMost is how many bytes the report for a language model may have, harmful issues apart.
const compactMost = 6000

func (v verification) text(form reportForm) string {
	switch form {
	case asJSON:
		return v.json()
	case asCompact:
		return pageverify.Compact(pageverify.CompactReport{Product: v.Product, Findings: v.Findings, Skipped: v.NotCompared,
			Notes: v.notes(), Formulas: v.Formulas, IDs: elementIDs(v.page), Most: compactMost})
	default:
		return pageverify.Summary(v.Findings, v.NotCompared, v.Formulas, form == asAllText) + v.notes()
	}
}

// json is all of the verification: the issues, and every finding with the number of its issue.
func (v verification) json() string {
	issues, numbers := pageverify.Issues(v.Findings)
	findings := make([]issuedFinding, len(v.Findings))
	for index, one := range v.Findings {
		findings[index] = issuedFinding{one, numbers[index]}
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	// The fields of the outer struct come before the embedded ones of the same name.
	err := encoder.Encode(struct {
		verification
		Issues   []pageverify.Issue `json:"issues"`
		Findings []issuedFinding    `json:"findings"`
	}{v, issues, findings})
	if err != nil {
		failRuntime("%s", err)
	}
	return out.String()
}

var elementID = regexp.MustCompile(`\sid=["']([^"']+)["']`)

// elementIDs are the ids of the elements of a page; none when it cannot be read: ids are then given whole.
func elementIDs(page string) []string {
	html, err := os.ReadFile(filepath.Join(page, "index.html"))
	if err != nil {
		return nil
	}
	var ids []string
	for _, match := range elementID.FindAllSubmatch(html, -1) {
		ids = append(ids, string(match[1]))
	}
	return ids
}

// notes are the lines about what was not compared, beside the formulas.
func (v verification) notes() string { return unplacedLine(v.Unplaced) + leftOutLine(v.LeftOut) }

// unplacedLine counts the printed signs that could not be placed, with their pages; "" when there are none.
func unplacedLine(unplaced []pageverify.Unplaced) string {
	if len(unplaced) == 0 {
		return ""
	}
	var pages []string
	for _, one := range unplaced {
		if page := strconv.Itoa(one.Page); !slices.Contains(pages, page) {
			pages = append(pages, page)
		}
	}
	return fmt.Sprintf("Printed signs that could not be placed: %d formulas, on pages %s.\n", len(unplaced), strings.Join(pages, ", "))
}

// leftOutLine says what of the print was not compared as words; "" when nothing was.
func leftOutLine(leftOut map[string]int) string {
	var parts []string
	for _, why := range slices.Sorted(maps.Keys(leftOut)) {
		if leftOut[why] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", leftOut[why], why))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "Not compared as words: " + strings.Join(parts, "; ") + ".\n"
}

// verifySpec is relatex verify: the page of a finished conversion compared with its PDF.
func verifySpec() commandSpec {
	form := asText
	// one takes a form; a second one is refused.
	choose := func(wanted reportForm) func() {
		return func() {
			if form != asText && form != wanted {
				fail("--all, --json and --llm exclude each other")
			}
			form = wanted
		}
	}
	pictures := ""
	options := []clihelp.Option{
		textFlag("--pictures <dir>", "Write pictures of one or two places of each issue, print over web page, and their list issues.md", &pictures),
		switchFlag("--all", "Show every finding, not a few examples of each issue", choose(asAllText)),
		switchFlag("--json", "Print all issues and findings as JSON", choose(asJSON)),
		switchFlag("--llm", "Print the issues in few words for a language model: one line each, with ids and TeX", choose(asCompact)),
	}
	return commandSpec{name: "verify", description: "Compare the web page of a finished conversion with its PDF",
		long: "Compares the page, as a browser draws it, with what the ordinary PDF prints: the words (lost, added, hidden, out of order), " +
			"pictures, links and every formula (signs lost or added, raised or lowered, lines, accents, equation numbers). What is the same " +
			"difference in many places is one issue, told once with its count; issues that change what the page says come first. " +
			"It reads a finished conversion (a product directory, " +
			"or a paper or output directory converted before; default '.'), converts nothing and changes nothing of it. " +
			"It needs a browser. Exit status 0 without findings, 4 with findings.",
		usage: Name + " verify [PRODUCT_DIRECTORY_OR_PAPER] [--all | --json | --llm] [--pictures DIR]", options: options, args: clihelp.MaximumNArgs(1),
		run: func(rest []string) ojson.Object {
			target := "."
			if len(rest) == 1 {
				target = rest[0]
			}
			settings, _ := loadConfig(target)
			configureBrowser(settings)
			sources := findSources(target, settings)
			found := verifyPage(sources)
			if pictures != "" {
				writePictures(expandPath(pictures), sources, found.Findings)
			}
			status := 0
			if len(found.Findings) > 0 {
				status = findingsStatus
			}
			panic(&exitRequest{stdout: found.text(form), status: status})
		}}
}

// verifyPage reads the two sides of a finished conversion, at once, and compares them.
func verifyPage(sources verifySources) verification {
	requireBrowser()
	times := map[string]float64{}
	started := time.Now()
	document, err := readDocument(sources.document)
	if err != nil {
		failRuntime("relatex verify: %s", err)
	}
	inPrint := make(chan printSide, 1)
	go func() { inPrint <- guardedPrintSide(func() printSide { return readPrintSide(sources) }) }()
	words := make(chan stext, 1)
	go func() { words <- readStext(sources.pdf) }()
	drawn, onPage, shown, engine := readPageSide(sources.page, document.Numbers)
	times["page"] = seconds(started)
	side := <-inPrint
	if side.err != nil {
		failRuntime("relatex verify: %s", side.err)
	}
	times["print"] = side.seconds
	if len(drawn) == 0 && len(document.Numbers) > 0 && len(side.printed) > 0 {
		failRuntime("relatex verify: %s shows no formula of the document, so it was not verified", sources.page)
	}
	compared := time.Now()
	own := pageverify.Compare(side.printed, drawn, document.Numbers, onPage)
	found, skipped := own.Findings, own.Skipped
	times["comparison"] = seconds(compared)
	for index := range found {
		found[index].TeX = document.TeX[found[index].ID]
	}
	textual, leftOut := textFindings(sources, document.Numbers, shown, <-words, side.trace)
	found = append(found, textual...)
	times["text"] = seconds(compared) - times["comparison"]
	signs := 0
	for _, formula := range drawn {
		signs += len(formula.Signs)
	}
	return verification{Product: sources.product, Engine: engine, Formulas: len(drawn), Signs: signs, Findings: found, NotCompared: skipped,
		Unplaced: own.Unplaced, LeftOut: leftOut, Seconds: times, page: sources.page}
}

func seconds(since time.Time) float64 { return float64(time.Since(since).Milliseconds()) / 1000 }

// requireBrowser stops with how to get a browser when there is none: a page cannot be verified without one,
// and silence would read as a page without faults.
func requireBrowser() {
	if path, _ := findBrowser(""); path != "" {
		return
	}
	failRuntime("relatex verify: no browser found, so the page was not verified. Install Chromium or Google Chrome, "+
		"set RELATEX_CHROMIUM to its program, or name a browser endpoint in the configuration (%s doctor shows what is found)", Name)
}

// readPageSide gives the formulas and the words of the page as drawn, and the name of the engine that drew them.
func readPageSide(page string, numbers map[string]int) ([]pageverify.DrawnFormula, map[string]bool, pagetext.Page, string) {
	kpse := command.TeXLiveProgram("kpsewhich")
	font := strings.TrimSpace(command.Capture(kpse, "latinmodern-math.otf"))
	wordScript, err := pagetext.Expression(numbers)
	if err != nil {
		failRuntime("relatex verify: %s", err)
	}
	presentScript, err := pageverify.PresentExpression(numbers)
	if err != nil {
		failRuntime("relatex verify: %s", err)
	}
	texts, session, err := browser.Inspect(page, font, browser.Step{Prepare: func(tab browser.Tab) error { return pageverify.PaintAccents(tab) }, Expression: pageverify.Expression()},
		browser.Step{Expression: presentScript}, browser.Step{Width: pagetext.Width, Expression: wordScript})
	if err != nil {
		failRuntime("relatex verify: the page was not verified: %s", err)
	}
	drawn, err := pageverify.ReadDrawn(texts[0])
	if err != nil {
		failRuntime("relatex verify: %s", err)
	}
	shown, err := pagetext.ReadDrawn(texts[2])
	if err != nil {
		failRuntime("relatex verify: %s", err)
	}
	onPage, err := pageverify.ReadPresent(texts[1])
	if err != nil {
		failRuntime("relatex verify: %s", err)
	}
	return drawn, onPage, shown, session.Version
}

// guardedPrintSide makes a panic while the print is read its error: it runs in a goroutine, where the recovery
// of the caller would not see it and a good conversion would crash.
func guardedPrintSide(read func() printSide) (side printSide) {
	defer func() {
		if recovered := recover(); recovered != nil {
			side = printSide{err: fmt.Errorf("internal error: %v", recovered)}
		}
	}()
	return read()
}

// printSide is what the files of the conversion say was printed.
type printSide struct {
	printed map[int]*pageverify.PrintedFormula
	trace   string
	seconds float64
	err     error
}

func readPrintSide(sources verifySources) printSide {
	started := time.Now()
	side := printSide{}
	rules, trace, err := readRules(sources.pdf)
	side.trace = trace
	if err != nil {
		side.err = err
		return side
	}
	records, err := os.Open(sources.records)
	if err != nil {
		side.err = err
		return side
	}
	defer func() { _ = records.Close() }()
	breaks, err := pageBreaks(sources)
	if err != nil {
		side.err = err
		return side
	}
	side.printed, side.err = pageverify.ReadPrint(records, rules, breaks.Formulas)
	if side.err != nil {
		return side
	}
	pageverify.LeaveOutWhite(side.printed, trace)
	side.seconds = seconds(started)
	return side
}

func readDocument(path string) (pageverify.Sources, error) {
	file, err := os.Open(path)
	if err != nil {
		return pageverify.Sources{}, err
	}
	defer func() { _ = file.Close() }()
	plain, err := gzip.NewReader(file)
	if err != nil {
		return pageverify.Sources{}, fmt.Errorf("read %s: %w", path, err)
	}
	return pageverify.ReadSources(plain)
}

// readRules reads the thin rules of the PDF from mutool's trace.
// It gives the trace too, which the comparison of the words reads for slanted lines and links.
func readRules(pdf string) ([]pageverify.PageRule, string, error) {
	arguments := command.MutoolDrawCommand(command.Resolve("mutool"), "-F", "trace", "-o", "-", pdf)
	process := overload.Command(arguments[0], arguments[1:]...)
	process.Env = command.Environment(nil)
	trace, err := process.StdoutPipe()
	if err != nil {
		return nil, "", fmt.Errorf("start mutool: %w", err)
	}
	if err := process.Start(); err != nil {
		return nil, "", fmt.Errorf("start mutool: %w", err)
	}
	written, readErr := io.ReadAll(trace)
	whole := pageverify.NumberPages(written)
	rules, rulesErr := pageverify.ReadRules(bytes.NewReader(whole))
	readErr = errors.Join(readErr, rulesErr)
	// mutool exits 1 after content it could not read, with every page drawn: the trace then has its pages.
	if waitErr := process.Wait(); readErr != nil {
		return nil, "", fmt.Errorf("mutool could not read %s: %w", pdf, errors.Join(readErr, waitErr))
	}
	return rules, string(whole), nil
}

// verifiedText is what a conversion with --verify prints after its report, and the status it then ends with
// when the conversion itself succeeded.
type verifiedText struct {
	text   string
	status int
}

// verificationStopped words what stopped a comparison; anything that is no such failure goes on.
func verificationStopped(recovered any) *verifiedText {
	message, ok := anyFailureMessage(recovered)
	if system, isSystem := recovered.(systemFailure); isSystem {
		message, ok = system.message, true
	}
	if !ok {
		panic(recovered)
	}
	return &verifiedText{strings.TrimRight(message, "\n") + "\n", 1}
}

// verifyConversion compares the page of the conversion just made. It changes nothing of the conversion: what
// stops the comparison is said, never taken for a page without faults.
func verifyConversion(result ojson.Object) (found *verifiedText) {
	defer func() {
		if recovered := recover(); recovered != nil {
			found = verificationStopped(recovered)
		}
	}()
	product, _ := result.Get("product").(string)
	if product == "" {
		failRuntime("relatex verify: this conversion kept no product to verify")
	}
	attempt, _ := result.Get("directory").(string)
	compared := verifyPage(sourcesOf(product, attempt))
	found = &verifiedText{text: compared.text(asText)}
	if len(compared.Findings) > 0 {
		found.status = findingsStatus
	}
	return found
}
