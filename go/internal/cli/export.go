package cli

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sarielhp/clihelp"

	"github.com/sarielhp/relatex/internal/bundle"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/collectbundle"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/exportwriter"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/glyphowner"
	"github.com/sarielhp/relatex/internal/ojson"
)

// exportSpec is ProductCLI#export (the export and reconstruct commands): one format of a bundle
// into a new export directory under --output.
func exportSpec(resourceRoot, name string) commandSpec {
	format, description := "html", "Write one format of a saved document bundle into a new directory under --output"
	if name == "reconstruct" {
		format, description = "pdf", "Rebuild the PDF of a saved document bundle into a new directory under --output"
	}
	var request exportRequest
	formatFlag := textChoice("--format <format>", "The format to write (default "+format+")", exportwriter.Formats, &request.format)
	if name == "export" {
		formatFlag = valueFlag("--format <formats>", "Format(s) to write, comma-separated for CollectorBundle/.rlx (default "+format+")", func(text string) error {
			parsed, err := parseExportFormats(text)
			if err != nil {
				return err
			}
			request.formats = parsed
			request.format = parsed[0]
			return nil
		})
	}
	options := []clihelp.Option{
		clihelp.Required(textFlag("-o, --output <dir>", "The directory the export directory is made in", &request.output)),
		formatFlag,
		textChoice("--allow-fallback <mode>", "image: show a formula that cannot be expressed as a picture instead of failing",
			[]string{"image"}, &request.allowFallback),
		switchFlag("--compile-typst", "Compile the Typst export with typst; the export fails if that fails",
			func() { request.compileTypst = true }),
	}
	if name == "export" {
		options = append(options,
			switchFlag("--no-layout", "Skip the page graphics when exporting from a CollectorBundle directory or .rlx archive",
				func() { request.noLayout = true }),
			switchFlag("--no-sync", "Skip the word-to-source map when exporting from a CollectorBundle directory or .rlx archive",
				func() { request.noSync = true }),
			switchFlag("--no-cache", "Disable stage cache when exporting from a CollectorBundle directory or .rlx archive",
				func() { request.noCache = true }),
		)
		skip := switchFlag("--typst-bytes", "Skip bundle integrity and validation checks (tools/typst_bytes only)",
			func() { request.skipChecks = true })
		skip.Hidden = true
		options = append(options, skip)
	}
	request.format = format
	usage := Name + " " + name + " DOCUMENT.json[.gz] --output DIR [--format FORMAT]"
	if name == "export" {
		usage = Name + " " + name + " BUNDLE_OR_RLX_OR_DOCUMENT --output DIR [--format FORMAT[,FORMAT...]]"
	}
	return commandSpec{name: name, description: description,
		usage: usage, options: options, args: clihelp.ExactArgs(1),
		run:   func(rest []string) ojson.Object { return export(resourceRoot, rest[0], request) },
		human: func(result ojson.Object) string { return exportHuman(request.format, result) }}
}

func parseExportFormats(text string) ([]string, error) {
	items := nonEmpty(strings.Split(text, ",")...)
	if len(items) == 0 {
		return nil, fmt.Errorf("expected at least one format from [%s]", strings.Join(exportwriter.Formats, ", "))
	}
	for _, item := range items {
		if !slices.Contains(exportwriter.Formats, item) {
			return nil, fmt.Errorf("%q is not one of [%s]", item, strings.Join(exportwriter.Formats, ", "))
		}
	}
	return items, nil
}

// isCollectorBundleInput reports whether path should be opened via collectbundle.OpenAny
// (a directory, a .rlx/.tar.gz/.tgz archive, or a gzip file that is not a .json/.json.gz bundle).
func isCollectorBundleInput(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	if info.IsDir() {
		return true
	}
	if !info.Mode().IsRegular() {
		return false
	}
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".json") || strings.HasSuffix(lower, ".json.gz") {
		return false
	}
	return collectbundle.IsArchivePath(path) || collectbundle.IsArchiveFile(path)
}

// exportRequest is what an export command line asked for.
type exportRequest struct {
	format, output, allowFallback string
	formats                       []string
	compileTypst                  bool
	skipChecks                    bool
	noLayout                      bool
	noSync                        bool
	noCache                       bool
}

// export writes formats from the bundle at path (a CollectorBundle directory, a single-file
// .rlx archive, or a DOCUMENT.json[.gz] file) into an export directory under the output.
func export(resourceRoot, path string, request exportRequest) ojson.Object {
	if isCollectorBundleInput(path) {
		return exportCollectorBundle(resourceRoot, path, request)
	}
	if len(request.formats) > 1 {
		failRuntime("multiple formats require a CollectorBundle directory or .rlx archive")
	}
	format, output, allowFallback, compileTypst := request.format, request.output, request.allowFallback, request.compileTypst
	var payload map[string]any
	if request.skipChecks {
		payload = readUncheckedBundle(resourceRoot, path)
	} else {
		payload = readBundle(resourceRoot, path)
		bundle.Validate(resourceRoot, payload)
	}
	workspace := workspaceRoot(output)
	destination := filepath.Join(workspace, "export-"+time.Now().UTC().Format("20060102-150405")+"-"+randomHex(4))
	attempt := makeTemporary(workspace, ".relatex-export-")
	warn(os.Stderr, "Export attempt: "+attempt)
	root := filepath.Join(attempt, "bundle")
	writer := &exportwriter.Writer{Root: resourceRoot, Part: func(key string) any { return payload[key] }, AllowFallback: allowFallback,
		CompileTypst: compileTypst, GlyphOwners: bundleGlyphOwners(path)}
	previous := command.Workspace
	command.Workspace = attempt
	result := writer.Write(format, root)
	command.Workspace = previous
	if err := ojson.WriteFile(filepath.Join(root, "manifest.json"), fileHashes(root)); err != nil {
		panic(systemCall(err))
	}
	if _, err := os.Lstat(destination); err == nil {
		failRuntime("Export output appeared before publication")
	}
	if err := os.Rename(root, destination); err != nil {
		panic(systemCall(err))
	}
	return append(result, ojson.Pair{"directory", destination})
}

// readBundle is DocumentBundle.read with Ruby's failure for a missing file.
func readBundle(root, path string) map[string]any {
	if _, err := os.Stat(path); err != nil {
		panic(systemFailureAt(err, "rb_file_s_size"))
	}
	return bundle.Read(root, path)
}

// readUncheckedBundle skips bundle hashes and validation for the oracle; other inputs fall back.
func readUncheckedBundle(root, path string) map[string]any {
	data, err := os.ReadFile(path)
	if err != nil || strings.HasSuffix(path, ".gz") {
		return readBundle(root, path)
	}
	value, err := canonjson.Decode(bytes.NewReader(data))
	if err != nil {
		return readBundle(root, path)
	}
	envelope, ok := value.(map[string]any)
	payload, _ := envelope["payload"].(map[string]any)
	if !ok || envelope["schema_version"] != bundle.Version || payload == nil {
		return readBundle(root, path)
	}
	for _, field := range bundle.Fields {
		if _, ok := payload[field]; !ok {
			return readBundle(root, path)
		}
	}
	attachLayoutDirectory(payload, path)
	return payload
}

// attachLayoutDirectory gives a layout in parts the bundle's directory, as bundle.Read does, so page setup finds them.
func attachLayoutDirectory(payload map[string]any, path string) {
	layout, ok := payload["layout"].(map[string]any)
	if !ok {
		return
	}
	_, parts := layout["parts"]
	_, directory := layout["directory"]
	if !parts || directory {
		return
	}
	if absolute, err := filepath.Abs(filepath.Dir(path)); err == nil {
		layout["directory"] = absolute
	}
}

// fileHashes is every file under root (Dir.glob('**/*'): no dot files) and its SHA-256, in
// the glob's order: depth first, each directory's entries sorted.
func fileHashes(root string) ojson.Object {
	paths := []string{}
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path != root && strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if info, statErr := os.Stat(path); statErr == nil && info.Mode().IsRegular() {
			paths = append(paths, path)
		}
		return nil
	})
	hashes := ojson.Object{}
	for _, path := range paths {
		hashes = append(hashes, ojson.Pair{fspath.Name(root, path), command.FileDigest(path)})
	}
	return hashes
}

// randomHex is SecureRandom.hex(count).
func randomHex(count int) string {
	bytes := make([]byte, count)
	if _, err := rand.Read(bytes); err != nil {
		failRuntime("%v", err)
	}
	return hex.EncodeToString(bytes)
}

// makeTemporary is Dir.mktmpdir(prefix, parent): prefix, the date, the process and a random
// base-36 suffix.
func makeTemporary(parent, prefix string) string {
	suffix, err := rand.Int(rand.Reader, big.NewInt(1<<32))
	if err != nil {
		failRuntime("%v", err)
	}
	path := filepath.Join(parent, fmt.Sprintf("%s%s-%d-%s", prefix, time.Now().Format("20060102"), os.Getpid(), suffix.Text(36)))
	if err := os.Mkdir(path, 0o700); err != nil {
		panic(systemFailureAt(err, "rb_dir_s_mkdir"))
	}
	return path
}

// validateSpec is ProductCLI#validate: the bundle and its cross-layer bindings.
func validateSpec(root string) commandSpec {
	return commandSpec{name: "validate", description: "Check a saved document bundle against its schema and report what it holds",
		usage: Name + " validate DOCUMENT.json[.gz]", args: clihelp.ExactArgs(1),
		run: func(rest []string) ojson.Object { return validate(root, rest) }, human: validateHuman}
}

func validate(root string, rest []string) ojson.Object {
	report := bundle.Validate(root, readBundle(root, rest[0]))
	return exportwriter.Ordered(report, "status", "scope", "qualified", "nodes", "images", "fonts")
}

// bundleGlyphOwners is the directory holding the glyph owners (glyphowner.File) of the conversion a
// bundle came from: beside it (document.json.gz in an export), or one up when the bundle is the json
// format's own directory in that export (json/document.json); "" when neither holds them.
func bundleGlyphOwners(path string) string {
	directory := filepath.Dir(path)
	candidates := []string{directory}
	if base := filepath.Base(directory); base == "json" || base == "json-gz" {
		candidates = append(candidates, filepath.Dir(directory))
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(filepath.Join(candidate, glyphowner.File)); err == nil && info.Mode().IsRegular() {
			return candidate
		}
	}
	return ""
}
