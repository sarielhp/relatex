package pipeline

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/sarielhp/relatex/internal/bundle"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/epub"
	"github.com/sarielhp/relatex/internal/exportwriter"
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

func (c *conversion) exportStage() {
	c.pipeline.stage("export", ojson.Object{}, c.configuration(), false, func(root string) any {
		c.exportRoot = root
		c.applyAltText()
		c.figureNameDiagnostics()
		payload := c.payload()
		bundle.Validate(c.options.Root, payload)
		// The bundle is marshalled and compressed beside the formats, which only read the payload;
		// its layout goes into part files cut at the chapters (decision 087).
		written := make(chan any, 1)
		go func() {
			defer func() { written <- recover() }()
			bundle.WriteBook(c.options.Root, filepath.Join(root, "document.json.gz"), payload, c.chapterPages)
		}()
		writer := &exportwriter.Writer{Part: func(key string) any { return payload[key] }, AllowFallback: c.options.AllowFallback,
			CompileTypst: c.options.CompileTypst, Root: c.options.Root, EPUB: c.epubOptions(), Pages: c.pageList, Chapters: c.chapterPages,
			Bibliography: c.typstBibliography(), Accessible: c.options.Accessible}
		results := c.exportFormats(writer, payload, root)
		command.Trace("export: formats written")
		c.bibliographyDiagnostic(results)
		if failure := <-written; failure != nil {
			panic(failure)
		}
		c.publishGlyphOwners(root)
		command.Trace("export: bundle and glyph owners")
		if c.layout != nil && c.options.LayoutViewer {
			bundle.WriteLayoutHTML(bundle.WholeLayout(c.layout), c.sourceMap, root, c.options.Root)
		}
		// The PDF keeps the name TeX gave it, that of the main file: paper.tex gives paper.pdf.
		copyFile(c.pdf, filepath.Join(root, filepath.Base(c.pdf)), 0o644)
		if c.options.Synctex != "none" {
			c.publishSynctex(root)
		}
		c.publishProducts(root)
		command.Trace("export: products published")
		if c.options.VerifyBrowser {
			c.verifyBrowser(root, results)
		}
		command.Trace("export: browser verified")
		c.splitBook(root)
		command.Trace("export: book split")
		results = c.exportPackage(writer, payload, root, results)
		command.Trace("export: packaged")
		results = c.exportTagged(writer, payload, root, results)
		command.Trace("export: tagged")
		c.writeAccessibilityPage(root, results)
		c.exports = results
		return results
	})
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

// exportFormats writes the selected formats, each distinct one once, side by side: each has its own
// directory and its own stage cache entry, and reads the payload only. The results keep the order of
// the formats, and the first failing format in that order is the one raised.
func (c *conversion) exportFormats(writer *exportwriter.Writer, payload map[string]any, root string) ojson.Object {
	formats := []string{}
	for _, format := range c.options.Formats {
		// The EPUB package is written after the browser verification (exportPackage), the tagged
		// PDF last (exportTagged).
		if !slices.Contains(formats, format) && format != "epub" && format != "pdf-ua" {
			formats = append(formats, format)
		}
	}
	written := make([]ojson.Object, len(formats))
	failures := make([]any, len(formats))
	var group sync.WaitGroup
	for index, format := range formats {
		group.Go(func() {
			defer func() { failures[index] = recover() }()
			written[index] = c.exportFormat(writer, payload, format, root)
		})
	}
	group.Wait()
	for _, failure := range failures {
		if failure != nil {
			panic(failure)
		}
	}
	results := ojson.Object{}
	for index, format := range formats {
		results = append(results, ojson.Pair{format, written[index]})
	}
	return results
}

// exportFormat is GeneralConversion#export_format: one format written, or restored from the
// stage cache when its inputs, configuration and writer are those of a cached entry.
func (c *conversion) exportFormat(writer *exportwriter.Writer, payload map[string]any, format, root string) ojson.Object {
	destination := filepath.Join(root, strings.ReplaceAll(format, ".", "-"))
	if c.cache == nil {
		return writer.Write(format, destination)
	}
	inputs := ojson.Object{{"document", digest(c.document)}}
	switch format {
	case "json", "json.gz":
		inputs = ojson.Object{}
		for _, key := range []string{"document", "layout", "source_map", "losses", "capabilities"} {
			inputs = append(inputs, ojson.Pair{key, c.partDigest(key, payload[key])})
		}
	case "pdf":
		inputs = ojson.Object{{"layout", c.layoutDigest()}}
	}
	configuration := ojson.Object{{"allow_fallback", nilString(c.options.AllowFallback)}, {"compile_typst", c.options.CompileTypst}}
	if format == "typst-source" {
		if bibliography := c.bibliographyInputs(); bibliography != nil {
			inputs = append(inputs, ojson.Pair{"bibliography", bibliography})
		}
	}
	if strings.HasPrefix(format, "typst") && c.options.CompileTypst {
		configuration = append(configuration, ojson.Pair{"compiler", c.helper("typst")})
	}
	if format == "epub" {
		configuration = append(configuration, ojson.Pair{"epub", ojson.Object{{"name", writer.EPUB.Name},
			{"source", writer.EPUB.Source}, {"modified", writer.EPUB.Modified}, {"claim", writer.EPUB.Claim}, {"split", writer.EPUB.Split},
			{"pages", digest(epub.PageMarksValue(writer.EPUB.Pages))}, {"print_source", writer.EPUB.PrintSource}}})
	}
	if (format == "html" || format == "epub") && writer.Accessible {
		// The skip link and the status notice (decision 196, item 12): listed only when asked for, so a
		// standard conversion keeps its stage keys.
		configuration = append(configuration, ojson.Pair{"accessible", true})
	}
	if format == "html" && len(writer.Pages) > 0 {
		// the page-break markers (plan accessibility A8)
		configuration = append(configuration, ojson.Pair{"pages", digest(epub.PageMarksValue(writer.Pages))})
	}
	if format == "pdf-ua" {
		inputs = append(inputs, c.taggedInputs()...)
		configuration = append(configuration, taggedStageConfiguration(c.taggedConfiguration(), c.webClaim)...)
	}
	identity := projection(c.options.Root, format)
	key := stageKey("export."+format, inputs, configuration, identity)
	prior := ""
	if c.resume != "" {
		prior = filepath.Join(c.resume, "layers/06-export", strings.ReplaceAll(format, ".", "-"))
	}
	force := slices.Contains(c.forced, "export") || slices.Contains(c.forced, "export."+format)
	restored := c.cache.stage(key, destination, "export."+format, force, prior, func(directory string) any {
		generated := writer.Write(format, directory)
		if !equalValues(ojson.Plain(projection(c.options.Root, format)), ojson.Plain(identity)) {
			fail("Exporter implementation changed during execution")
		}
		return generated
	})
	writeOrdered(filepath.Join(destination, "stage.json"), ojson.Object{{"layer", "export." + format}, {"identity", key},
		{"status", "complete"}, {"result", restored.result}, {"cache_metadata", restored.metadata}, {"cache", restored.cache},
		{"implementation", identity}})
	report := asObject(restored.result).Set("cache", restored.cache).Set("implementation", identity)
	writeOrdered(filepath.Join(root, strings.ReplaceAll(format, ".", "-")+"-reuse.json"), report)
	return report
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
