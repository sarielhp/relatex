package browser

import (
	"fmt"
	"slices"

	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/reportclone"
	"github.com/sarielhp/relatex/internal/split"
)

// Book holds the check pages used for DOM verification and the published files measured by axe-core.
type Book struct {
	Pages []split.CheckPage
	Files []split.File
}

// CheckBook gates each page before opening the browser, verifies the joined inventory,
// and measures accessibility separately on each published file.
func CheckBook(resourceRoot, htmlRoot string, document map[string]any, book Book) (_ Verification, _ Measurement, err error) {
	safe := false
	defer judged(&err, &safe)
	if gateErr := gateBook(book); gateErr != nil {
		return Verification{}, Measurement{}, gateErr
	}
	source := readPaper(resourceRoot, document)
	inventories := make([]pageInventory, 0, len(book.Pages))
	var session Session
	for _, page := range book.Pages {
		read, used, pageErr := withSizedPage(htmlRoot, int64(len(page.HTML)), func(browser *connection) pageInventory {
			browser.servePage(page.Name, page.HTML)
			browser.goTo(pageURL(page.Name))
			checker := &checker{browser: browser, resourceRoot: resourceRoot, allFonts: true}
			checker.verifySafety()
			marks, _ := checker.evaluateJSON(marksScript).(ojson.Object)
			return pageInventory{name: page.Name, inventory: checker.inventory(), marks: marks}
		})
		if pageErr != nil {
			return Verification{}, Measurement{}, fmt.Errorf("%s: %w", page.Name, pageErr)
		}
		used.Attempts = max(used.Attempts, session.Attempts)
		session = used
		inventories = append(inventories, read)
	}
	safe = len(book.Pages) > 0
	verifyImageFiles(source, htmlRoot)
	inventory, err := mergeInventories(inventories)
	if err != nil {
		fail("Browser check pages do not join into the page: %v", err)
	}
	result := verifyInventory(htmlRoot, inventory, source)
	result.pages = int64(len(book.Pages))
	result.session = session
	return result, measureFiles(resourceRoot, htmlRoot, book.Files), nil
}

// gateBook measures every page the check would load before any is loaded.
func gateBook(book Book) error {
	for _, page := range book.Pages {
		if err := gatePage(page.Name, page.HTML); err != nil {
			return err
		}
	}
	for _, file := range book.Files {
		if err := gatePage(file.Name, file.HTML); err != nil {
			return err
		}
	}
	return nil
}

// measureFiles is axe-core's measurement of a split book's published files, each on a fresh page of
// its own, joined (mergeAxe). One page that cannot be measured leaves the whole unmeasured.
func measureFiles(resourceRoot, htmlRoot string, files []split.File) Measurement {
	measured := make([]namedAxe, 0, len(files))
	for _, file := range files {
		result, _, err := withSizedPage(htmlRoot, int64(len(file.HTML)), func(browser *connection) Measurement {
			browser.servePage(file.Name, file.HTML)
			browser.goTo(pageURL(file.Name))
			return (&checker{browser: browser, resourceRoot: resourceRoot}).measureAccessibility()
		})
		if err != nil {
			result = unmeasured(err.Error())
		}
		if result.Reason != nil {
			return unmeasured(prefix(file.Name+": "+*result.Reason, 500))
		}
		measured = append(measured, namedAxe{file.Name, result})
	}
	return mergeAxe(measured)
}

type namedAxe struct {
	name   string
	result Measurement
}
type axeRule struct {
	fields       map[string]any
	count        int64
	files, nodes []any
}

func (r *axeRule) add(file string, violation map[string]any) {
	count, _ := numberOf(violation["count"])
	r.count += int64(count)
	r.files = append(r.files, file)
	for _, node := range asListVal(violation["nodes"]) {
		if len(r.nodes) == axeNodes {
			break
		}
		r.nodes = append(r.nodes, mergeMaps(asMap(node), map[string]any{"file": file}))
	}
}
func mergeAxe(files []namedAxe) Measurement {
	if len(files) == 0 {
		return unmeasured("the split has no files")
	}
	result := Measurement{Tags: slices.Clone(files[0].result.Tags), Pages: int64(len(files)), Themes: map[string][]any{}}
	for _, theme := range themes {
		result.Themes[theme.name] = mergeRules(files, theme.name)
	}
	return result
}
func mergeRules(files []namedAxe, theme string) []any {
	var order []*axeRule
	rules := map[string]*axeRule{}
	for _, file := range files {
		for _, value := range file.result.Themes[theme] {
			v := asMap(value)
			id := toS(v["id"])
			rule := rules[id]
			if rule == nil {
				rule = &axeRule{fields: v, nodes: []any{}}
				rules[id] = rule
				order = append(order, rule)
			}
			rule.add(file.name, v)
		}
	}
	joined := make([]any, len(order))
	for i, rule := range order {
		joined[i] = reportclone.Clone(mergeMaps(rule.fields, map[string]any{"count": rule.count, "nodes": rule.nodes, "files": rule.files}), nil)
	}
	return joined
}
