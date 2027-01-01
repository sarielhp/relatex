package pipeline

import (
	"path/filepath"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/bundle"
	"github.com/sarielhp/relatex/internal/sourcemap"
	"github.com/sarielhp/relatex/internal/synctexout"
)

// publishSynctex hands the SyncTeX output the engine's PDF, the layout and source map the core
// produced (decoded here, where they enter the output), and the paper's sources through the core's
// artifact resolver.
func (c *conversion) publishSynctex(root string) {
	prefixes := c.prefixMap()
	files := synctexSourceFiles(c.builtSourceFiles())
	layout, sourceMap := c.synctexInputs()
	original := c.inputDirectory()
	if c.fromBundle {
		original = c.bundleSourceDir
	}
	synctexout.Publish(synctexout.Options{PDF: c.pdf, SourceDirectory: filepath.Join(c.probe, "external/working"),
		SourceFiles: files, Layout: layout, SourceMap: sourceMap,
		Sources: func(root string, files map[string]string) synctexout.Sources {
			return synctexSources{artifacts.New(root, files, prefixes)}
		},
		Directory: root, Mode: c.options.Synctex, OriginalDirectory: original, Place: c.product})
}

// synctexSources is the artifact resolver as the SyncTeX output reads the sources.
type synctexSources struct{ *artifacts.Resolver }

func (synctexSources) Relative(name string) string { return artifacts.Relative(name) }

func (synctexSources) AuthorBuildProduct(name, job string) bool {
	return artifacts.IsAuthorBuildProduct(name, job)
}

// synctexInputs are the layout and source map the word SyncTeX file is written from (the native file
// reads neither: nil for both): the layout's pages only when the source map has none of its own (then
// it takes the layout's), else the layout's PDF digest, which it checks against the map's.
func (c *conversion) synctexInputs() (*bundle.PageGeometry, *sourcemap.Map) {
	if c.options.Synctex != "word" {
		return nil, nil
	}
	if c.sourceMap == nil {
		return bundle.DecodePageGeometry(c.layout, true), nil
	}
	sourceMap, err := sourcemap.Decode(c.sourceMap)
	if err != nil {
		panic(err)
	}
	return bundle.DecodePageGeometry(c.layout, !sourceMap.HasPages), sourceMap
}

func validateSourceMap(sourceMap map[string]any) {
	if err := sourcemap.Validate(sourceMap); err != nil {
		panic(err)
	}
}

// synctexSourceFiles are the archive manifest's rows as the SyncTeX output reads them: every row says
// whether it is a directory (a value other than null and false is one); a file has its path and digest.
func synctexSourceFiles(rows []any) []synctexout.SourceFile {
	files := make([]synctexout.SourceFile, len(rows))
	for index, value := range rows {
		row := asMap(value)
		directory := fetch(row, "directory")
		files[index].Directory = directory != nil && directory != false
		if !files[index].Directory {
			files[index].Path, files[index].SHA256 = fetchString(row, "path"), fetchString(row, "sha256")
		}
	}
	return files
}
