package pipeline

import (
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/sarielhp/relatex/internal/bundle"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/epub"
	"github.com/sarielhp/relatex/internal/exportwriter"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/typstsource"
)

// stageState holds export-writer fields whose concrete types belong to periphery packages;
// embedding it in conversion keeps the kernel engine files free of writer imports.
type stageState struct {
	// pageList is where each page of the PDF begins in the reading order, for the EPUB page list.
	pageList []epub.PageMark
	// bibliography is the typst-source writer's bibliography inputs, read once (decision 172).
	bibliography *typstsource.Bibliography
	// fromBundle marks conversions running ExportFromBundle against a sealed CollectorBundle.
	fromBundle bool
	// bundleSourceDir is the original author source directory recorded in the bundle manifest,
	// used only for SyncTeX editor jump paths when exporting from a directory-collected bundle.
	bundleSourceDir string
}

func validFormats(formats []string) bool {
	valid := len(formats) > 0
	for _, format := range formats {
		valid = valid && slices.Contains(exportwriter.Formats, format)
	}
	return valid
}

func (c *conversion) exportStage() {
	c.pipeline.stage("export", ojson.Object{}, c.configuration(), false, func(root string) any {
		c.exportRoot = root
		c.applyAltText()
		c.applyMathMeanings()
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
			Bibliography: c.typstBibliography(), Accessible: c.options.Accessible, GlyphOwners: c.glyphOwnersDirectory()}
		results := c.exportFormats(writer, payload, root)
		command.Trace("export: formats written")
		c.bibliographyDiagnostic(results)
		c.layoutDiagnostics(results)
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

func (c *conversion) exportFormatInputs(payload map[string]any, format string, writer *exportwriter.Writer) ojson.Object {
	inputs := ojson.Object{{"document", digest(c.document)}}
	switch format {
	case "json", "json.gz":
		inputs = ojson.Object{}
		for _, key := range []string{"document", "layout", "source_map", "losses", "capabilities"} {
			inputs = append(inputs, ojson.Pair{key, c.partDigest(key, payload[key])})
		}
	case "pdf":
		inputs = ojson.Object{{"layout", c.layoutDigest()}}
	case "typst-source":
		if bibliography := c.bibliographyInputs(); bibliography != nil {
			inputs = append(inputs, ojson.Pair{"bibliography", bibliography})
		}
		if owners := glyphOwnersDigest(writer.GlyphOwners); owners != nil {
			inputs = append(inputs, ojson.Pair{"glyph_owners", owners})
		}
	case "pdf-ua":
		inputs = append(inputs, c.taggedInputs()...)
	}
	return inputs
}

func (c *conversion) exportFormatConfig(format string, writer *exportwriter.Writer) ojson.Object {
	configuration := ojson.Object{{"allow_fallback", nilString(c.options.AllowFallback)}, {"compile_typst", c.options.CompileTypst}}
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
		configuration = append(configuration, taggedStageConfiguration(c.taggedConfiguration(), c.webClaim)...)
	}
	return configuration
}

// exportFormat is GeneralConversion#export_format: one format written, or restored from the
// stage cache when its inputs, configuration and writer are those of a cached entry.
func (c *conversion) exportFormat(writer *exportwriter.Writer, payload map[string]any, format, root string) ojson.Object {
	destination := filepath.Join(root, strings.ReplaceAll(format, ".", "-"))
	if c.cache == nil {
		return writer.Write(format, destination)
	}
	inputs := c.exportFormatInputs(payload, format, writer)
	configuration := c.exportFormatConfig(format, writer)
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
