package pipeline

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/bundle"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/ojson"
)

// payload is GeneralConversion#payload: the document, the layout and source map (nil when
// left out), no losses, and the capabilities.
func (c *conversion) payload() map[string]any {
	return map[string]any{"document": c.document, "layout": nilMap(c.layout), "source_map": nilMap(c.sourceMap), "losses": []any{},
		"capabilities": ojson.Plain(c.options.Capabilities)}
}

// layoutDigest names the layout for the stage cache: the layout stored as part files is its reference
// (the page files' digests), not the directory they are read from.
func (c *conversion) layoutDigest() string {
	if c.layout == nil {
		return digest(nil)
	}
	return digest(bundle.WithoutDirectory(c.layout))
}

// partDigest is the digest of a payload part, the layout by its reference.
func (c *conversion) partDigest(key string, value any) string {
	if key == "layout" && c.layout != nil {
		return c.layoutDigest()
	}
	return digest(value)
}

func nilMap(m map[string]any) any {
	if m == nil {
		return nil
	}
	return m
}

// productsStage is the export of a products-only run: the PDF, its SyncTeX file, and the copies
// beside the main file.
func (c *conversion) productsStage() {
	c.pipeline.stage("export", ojson.Object{}, c.configuration(), false, func(root string) any {
		c.exportRoot = root
		copyFile(c.pdf, filepath.Join(root, filepath.Base(c.pdf)), 0o644)
		if c.options.Synctex != "none" {
			c.publishSynctex(root)
		}
		if c.options.Products != nil {
			c.options.Products(Built{PDF: c.productFile(root, ".pdf"), Synctex: c.productFile(root, ".synctex.gz"), Sources: c.sourceDigests()})
		}
		c.publishProducts(root)
		return ojson.Object{{"products", "pdf"}}
	})
}

// productFile is the product of the engine's PDF with this extension in root, "" when absent.
func (c *conversion) productFile(root, extension string) string {
	path := filepath.Join(root, strings.TrimSuffix(filepath.Base(c.pdf), ".pdf")+extension)
	if !isFile(path) {
		return ""
	}
	return path
}

// sourceDigests are the input's files with their SHA-256, by path relative to the input.
func (c *conversion) sourceDigests() map[string]string {
	digests := map[string]string{}
	for _, value := range fetchList(c.archive.Manifest, "files") {
		file := asMap(value)
		if file["directory"] != true {
			digests[asString(fetch(file, "path"))] = asString(file["sha256"])
		}
	}
	return digests
}

// publishProducts copies the PDF, its SyncTeX file and the bibliography the engine wrote to the
// directory of the main file, as latexmk leaves them, when the input was a directory. --no-publish
// keeps them in the output directory alone.
func (c *conversion) publishProducts(root string) {
	if c.options.Publish != nil && !*c.options.Publish {
		return
	}
	directory := c.inputDirectory()
	main, _ := c.archive.Manifest["main"].(string)
	if directory == "" || main == "" {
		return
	}
	target := filepath.Join(directory, filepath.Dir(filepath.FromSlash(main)))
	job := strings.TrimSuffix(filepath.Base(c.pdf), ".pdf")
	path := c.stampPath(directory, main)
	mkdirAll(filepath.Dir(path))
	lock := lockFile(path+".lock", true)
	defer func() { _ = lock.Close() }()
	owned := c.publishedDigests(directory, main)
	if owned == nil {
		owned = map[string]any{}
	}
	before := owned[job+".pdf"]
	published := []string{}
	sums := map[string]any{}
	for _, product := range []string{filepath.Join(root, job+".pdf"), filepath.Join(root, job+".synctex.gz"),
		filepath.Join(filepath.Dir(c.pdf), job+".bbl")} {
		if !isFile(product) {
			continue
		}
		name := filepath.Base(product)
		destination := filepath.Join(target, name)
		sums[name] = owned.publish(product, destination, path+".products")
		published = append(published, destination)
	}
	owned.retireSynctex(filepath.Join(target, job), before, sums, path+".products")
	if c.options.Published != nil {
		c.options.Published(published)
	}
	if c.options.ProductsOnly {
		c.recordProducts(sums)
	}
}

// inputDirectory is the absolute directory the author's sources were read from, or "" for an archive.
func (c *conversion) inputDirectory() string {
	resolved, err := fspath.Real(c.input)
	if err != nil {
		return ""
	}
	if info, statErr := os.Stat(resolved); statErr != nil || !info.IsDir() {
		return ""
	}
	absolute, err := filepath.Abs(resolved)
	if err != nil {
		return ""
	}
	return absolute
}

// asObject is a result as an ordered object (a copy): written by a writer, or read back.
func asObject(value any) ojson.Object {
	switch typed := value.(type) {
	case ojson.Object:
		return append(ojson.Object{}, typed...)
	case map[string]any:
		return sortedObject(typed)
	}
	fail("Invalid export result")
	return nil
}

// configuration is @options.transform_keys(&:to_s): the options in DEFAULTS' order.
func (c *conversion) configuration() ojson.Object {
	o := c.options
	configuration := ojson.Object{{"formats", stringList(o.Formats)}, {"jobs", o.Jobs}, {"layout", o.Layout}, {"synchronize", o.Synchronize},
		{"source_fonts", o.SourceFonts}, {"allow_fallback", nilString(o.AllowFallback)}, {"compile_typst", o.CompileTypst},
		{"verify_browser", o.VerifyBrowser}, {"synctex", o.Synctex}, {"snapshot_exclusions", stringList(o.SnapshotExclusions)},
		{"cache", o.Cache}, {"resume", nilString(o.Resume)}, {"force", stringList(o.Force)}, {"verification_profile", nil},
		{"authored_proof", nil}, {"frozen_pdf", nil}, {"author_math", c.authorMath}, {"main_ignore", optionalList(o.MainIgnore)}}
	if o.Accessible {
		// Listed only when asked for, so a paper keeps its configuration.
		configuration = append(configuration, ojson.Pair{"accessible", true})
	}
	if o.WebReport != "" {
		// Listed only when given, so other conversions keep their stage cache keys.
		configuration = append(configuration, ojson.Pair{"web_report", o.WebReport})
	}
	if o.Split != "" && o.Split != "chapters" {
		// Listed only when it differs from the default, so a paper keeps its configuration.
		configuration = append(configuration, ojson.Pair{"split", o.Split})
	}
	// The caller's TEXINPUTS the build searched (decision 103), the home directory written "~": listed only
	// when there is one, so a hermetic run keeps its configuration.
	if host := c.host(); host != nil && host.Given != "" {
		configuration = append(configuration, ojson.Pair{"tex_search_path", host.Given})
	}
	return configuration
}

func optionalList(values []string) any {
	if values == nil {
		return nil
	}
	return stringList(values)
}
