package cli

import (
	"bytes"
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/pipeline"
)

// verifySources are the files of a finished conversion that are compared.
type verifySources struct {
	// product is the product directory, page the directory whose index.html is the page.
	product, page, pdf, records, document string
}

// findSources finds the kept product of a target: a product directory itself, a paper converted before, or an
// output directory a conversion wrote.
func findSources(target string, settings ojson.Object) verifySources {
	return sourcesOf(findProduct(target, settings), "")
}

func findProduct(target string, settings ojson.Object) string {
	path := expandPath(target)
	if isProduct(path) {
		return realpath(path)
	}
	if _, err := os.Stat(path); err != nil {
		failRuntime("relatex verify: %s does not exist", target)
	}
	paper := realpath(texFileInput(path, &convertOptions{}))
	if product := lastProduct(paper, settings); isProduct(product) {
		return product
	}
	if product := productWrittenTo(realpath(path)); product != "" {
		return product
	}
	failRuntime("relatex verify: no kept product of %s: convert it first (%s --html, or %s convert --verify)", target, Name, Name)
	return ""
}

func isProduct(directory string) bool { return regular(filepath.Join(directory, "document.json.gz")) }

// projectsRoot is where the projects of the cache are.
func projectsRoot() string {
	if root := os.Getenv("RELATEX_PROJECTS_DIR"); root != "" {
		return root
	}
	return filepath.Join(command.CacheRoot(), "p")
}

// productWrittenTo is the product of the last conversion that wrote to the output directory, "" when none did.
func productWrittenTo(output string) string {
	records, _ := filepath.Glob(filepath.Join(projectsRoot(), "*", "outputs", "*", "owned.json"))
	for _, record := range newestFirst(records) {
		if recordText(record, "root") != output {
			continue
		}
		if product := filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(record))), "product"); isProduct(product) {
			return product
		}
	}
	return ""
}

func requireText(value any, key string) string {
	object, _ := value.(ojson.Object)
	text, _ := object.Get(key).(string)
	return text
}

// recordText is a field of a run's record; "" for one that is gone or half written, for other conversions run and clean up meanwhile.
func recordText(path, key string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	value, err := ojson.Decode(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	return requireText(value, key)
}

func newestFirst(paths []string) []string {
	modified := map[string]time.Time{}
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil {
			modified[path] = info.ModTime()
		}
	}
	slices.SortStableFunc(paths, func(a, b string) int { return modified[b].Compare(modified[a]) })
	return paths
}

// sourcesOf are the files of a product; attempt is the attempt that made it, when known.
func sourcesOf(product, attempt string) verifySources {
	found := verifySources{product: product, document: filepath.Join(product, "document.json.gz")}
	for _, name := range []string{filepath.Join("html", "index.html"), "index.html"} {
		if regular(filepath.Join(product, name)) {
			found.page = filepath.Dir(filepath.Join(product, name))
			break
		}
	}
	if found.page == "" {
		failRuntime("relatex verify: the product %s has no web page: convert with --html", product)
	}
	pdfs, _ := filepath.Glob(filepath.Join(product, "*.pdf"))
	for _, pdf := range pdfs {
		if !strings.HasSuffix(pdf, "-tagged.pdf") && !strings.HasSuffix(pdf, "-ua.pdf") {
			found.pdf = pdf
			break
		}
	}
	if found.pdf == "" {
		failRuntime("relatex verify: the product %s has no PDF", product)
	}
	found.records = glyphRecords(product, attempt)
	if found.records == "" {
		failRuntime("relatex verify: the glyph records of the build of %s are gone: convert the paper again", product)
	}
	return found
}

// glyphRecords are those of the last pass of the build that printed the product's PDF: kept beside a stored
// product, or in the attempt of the project cache that wrote it; "" when there are none.
func glyphRecords(product, attempt string) string {
	if beside := lastPass(filepath.Join(product, "..", "probe", "external", "output")); beside != "" {
		return beside
	}
	attempts := []string{attempt}
	if attempt == "" {
		attempts = attemptsOf(product)
	}
	for _, own := range attempts {
		directories, _ := filepath.Glob(filepath.Join(own, "layers", "02-engine", "source-probe-*", "external", "output"))
		for _, directory := range directories {
			if compressed, _ := filepath.Glob(filepath.Join(directory, "pass-*.jsonl.glyphs.jsonl.*")); len(compressed) > 0 {
				pipeline.ExpandAtRest(own)
			}
			if found := lastPass(directory); found != "" {
				return found
			}
		}
	}
	return ""
}

func lastPass(directory string) string {
	passes, _ := filepath.Glob(filepath.Join(directory, "pass-*.jsonl.glyphs.jsonl"))
	if len(passes) == 0 {
		return ""
	}
	number := func(path string) int {
		text, _, _ := strings.Cut(strings.TrimPrefix(filepath.Base(path), "pass-"), ".")
		value, _ := strconv.Atoi(text)
		return value
	}
	return slices.MaxFunc(passes, func(a, b string) int { return cmp.Compare(number(a), number(b)) })
}

// attemptsOf are the attempts that wrote the product, the newest first: those of its project, else of any.
func attemptsOf(product string) []string {
	found := writers(product, filepath.Join(filepath.Dir(product), "w", "c-*", "run.json"))
	if len(found) == 0 {
		found = writers(product, filepath.Join(projectsRoot(), "*", "w", "c-*", "run.json"))
	}
	return found
}

func writers(product, pattern string) []string {
	runs, _ := filepath.Glob(pattern)
	var found []string
	for _, run := range newestFirst(runs) {
		if recordText(run, "product") == product {
			found = append(found, filepath.Dir(run))
		}
	}
	return found
}
