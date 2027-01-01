// Package texsandbox is the Go port of the TeX toolchain pieces the reconcile stage runs:
// Relatex::Doctor (the engine's identity and package inventory), TeXSandbox (rootless local
// compilation in bubblewrap), ToolVersions and FontCache (the luaotfload font-name database
// copied into each run's TEXMFCACHE).
package texsandbox

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/lockfile"
	"github.com/sarielhp/relatex/internal/overload"
)

func fail(format string, args ...any) { panic(Failure{fmt.Errorf(format, args...)}) }
func check(err error) {
	if err != nil {
		fail("%v", err)
	}
}
func strip(text string) string { return strings.Trim(text, " \t\n\v\f\r\x00") }

func exitZero(value any) bool {
	switch v := value.(type) {
	case int64:
		return v == 0
	case float64:
		return v == 0
	case canonjson.Float:
		return v == 0
	}
	return false
}

// packages is Doctor::PACKAGES.
var packages = []string{"lualatex.fmt", "latex.ltx", "article.cls", "amsmath.sty", "amsthm.sty", "unicode-math.sty",
	"latex-lab-testphase-math.sty", "latex-lab-math.ltx", "luamml.sty", "luamml-tex.lua",
	"ltluatex.lua", "tagpdf.sty", "lualibs-util-jsn.lua", "latex-lab-amsmath.ltx", "luamml-amsmath.lua",
	"latex-lab-testphase-block.sty", "tagpdf.lua", "tagpdf-mc-code-lua.sty", "luamml-structelemwriter.lua",
	"latex-lab-testphase-sec.sty"}

var provides = regexp.MustCompile(`Provides|fileversion`)

// Doctor is Relatex::Doctor: the engine and the identity of the TeX files a run depends on.
type Doctor struct {
	Engine string
	Report map[string]any
}

var (
	doctors     = map[string]*Doctor{}
	doctorsLock sync.Mutex
)

// Current is Doctor.current(engine): one identity per engine per process.
func Current(engine string) *Doctor {
	doctorsLock.Lock()
	defer doctorsLock.Unlock()
	key := engine + "\x00" + command.Executable(engine)
	if doctor, ok := doctors[key]; ok {
		return doctor
	}
	doctor := newDoctor(engine)
	doctors[key] = doctor
	return doctor
}

func newDoctor(engine string) *Doctor {
	path := command.Executable(engine)
	if path == "" {
		fail("Missing engine: %s", engine)
	}
	kpse := command.Sibling(path, "kpsewhich")
	if !command.IsExecutable(kpse) {
		fail("Missing matching kpsewhich: %s", kpse)
	}
	tools := map[string]any{}
	for _, name := range []string{"pdftotext", "pdftoppm"} {
		tools[name] = nilIfEmpty(command.Resolve(name))
	}
	files := inventory(kpse)
	report := map[string]any{"implementation": "go " + runtime.Version(), "engine": identity(path, "--version"),
		"kpsewhich": identity(kpse, "--version"), "files": files, "pdf_tools": tools}
	encoded, err := canonjson.Marshal(report)
	check(err)
	sum := sha256.Sum256(encoded)
	report["fingerprint"] = hex.EncodeToString(sum[:])
	ready := true
	for _, value := range files {
		ready = ready && value != nil
	}
	for _, value := range tools {
		ready = ready && value != nil
	}
	report["ready"] = ready
	return &Doctor{Engine: path, Report: report}
}

func nilIfEmpty(text string) any {
	if text == "" {
		return nil
	}
	return text
}

func identity(path, flag string) map[string]any {
	version := FirstLine(path, flag)
	if version == nil {
		fail("Cannot identify tool: %s", path)
	}
	resolved, err := fspath.Real(path)
	check(err)
	return map[string]any{"path": path, "realpath": resolved, "sha256": command.FileDigest(path), "version": *version}
}

// inventory is Doctor#package_inventory: one kpsewhich start for every package.
func inventory(kpse string) map[string]any {
	cmd := overload.Command(kpse, append([]string{"-engine=luahbtex"}, packages...)...)
	cmd.Env = command.Environment(nil)
	out, _ := cmd.Output()
	found := map[string][]string{}
	for line := range strings.SplitSeq(string(out), "\n") {
		line = strip(line)
		if line != "" {
			found[filepath.Base(line)] = append(found[filepath.Base(line)], line)
		}
	}
	files := map[string]any{}
	for _, name := range packages {
		files[name] = nil
		paths := found[name]
		if len(paths) != 1 {
			continue
		}
		if info, err := os.Stat(paths[0]); err != nil || !info.Mode().IsRegular() {
			continue
		}
		var version any
		if !strings.HasSuffix(name, ".fmt") {
			version = versionLine(paths[0])
		}
		files[name] = map[string]any{"path": paths[0], "sha256": command.FileDigest(paths[0]), "version": version}
	}
	return files
}

// versionLine is the first line naming Provides or fileversion, stripped (nil without one).
func versionLine(path string) any {
	file, err := os.Open(path)
	check(err)
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 1<<26)
	for scanner.Scan() {
		if provides.MatchString(scanner.Text()) {
			return strip(scanner.Text())
		}
	}
	return nil
}

// FormatPath is the lualatex.fmt the doctor found.
func (d *Doctor) FormatPath() string {
	files, _ := d.Report["files"].(map[string]any)
	format, ok := files["lualatex.fmt"].(map[string]any)
	if !ok {
		fail("undefined method 'fetch' for nil")
	}
	path, _ := format["path"].(string)
	return path
}

// Ready reports whether the doctor found the engine's collection prerequisites.
func (d *Doctor) Ready() bool { return d != nil && d.Report["ready"] == true }

// Fingerprint is the doctor report's fingerprint.
func (d *Doctor) Fingerprint() string {
	fp, _ := d.Report["fingerprint"].(string)
	return fp
}

// FirstLine is ToolVersions.first_line: the first line the tool prints (stdout, then
// stderr) for flag, nil if it fails, kept per binary hash and flag in the shared cache.
func FirstLine(path, flag string) *string {
	sum := sha256.Sum256([]byte(command.FileDigest(path) + "\x00" + flag))
	cached := filepath.Join(command.CacheRoot(), "toolchain", "versions", hex.EncodeToString(sum[:])+".json")
	if data, err := os.ReadFile(cached); err == nil {
		var entry struct {
			Line *string `json:"line"`
		}
		if json.Unmarshal(data, &entry) == nil {
			return entry.Line
		}
		_ = os.Remove(cached)
	}
	cmd := overload.Command(path, flag)
	cmd.Env = command.Environment(nil)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if cmd.Run() != nil {
		return nil
	}
	var line *string
	if text := out.String() + errOut.String(); text != "" {
		first, _, _ := strings.Cut(text, "\n")
		stripped := strip(first)
		line = &stripped
	}
	record, err := json.Marshal(map[string]any{"tool": filepath.Base(path), "flag": flag, "line": line})
	check(err)
	writeAtomic(cached, record)
	return line
}

func writeAtomic(path string, data []byte) {
	check(os.MkdirAll(filepath.Dir(path), 0o755))
	temporary := fmt.Sprintf("%s.%d.%s", path, os.Getpid(), randomHex())
	check(os.WriteFile(temporary, data, 0o644))
	check(os.Rename(temporary, path))
}

func randomHex() string {
	buffer := make([]byte, 3)
	_, _ = rand.Read(buffer)
	return hex.EncodeToString(buffer)
}

// HelperIdentity is TexEnvironment's identity of a recorded system helper: its path (found as
// every program is, command.Locate: RELATEX_<NAME>, the configuration's "tools", PATH), real
// path, SHA-256 and first version line.
func HelperIdentity(name, flag string) map[string]any {
	path := command.Resolve(name)
	if path == "" {
		fail("Missing recorded system helper: %s", name)
	}
	return identity(path, flag)
}

// SandboxHelpers are the programs relatex runs inside the TeX sandbox that are not TeX Live's own
// (decision 129, amendment 6): the page counter, the PDF rewriter and epstopdf's Ghostscript.
var SandboxHelpers = []string{"pdfinfo", "qpdf", "ghostscript"}

// SandboxGhostscript is the gs epstopdf is told to run (--gscmd): the one RELATEX_GHOSTSCRIPT or
// the configuration names (chosen), else none, and epstopdf finds gs on the sandbox's own PATH as
// before. A chosen path that names no program is "" with chosen true: the program is missing, never
// replaced by another gs.
func SandboxGhostscript() (path string, chosen bool) {
	path, source := command.Locate("ghostscript")
	if source == "PATH" || source == "" {
		return "", false
	}
	return path, true
}

// helperPrograms are the resolved sandbox helpers, each as found and as its real path (a link
// in ~/.local/bin may point into /opt).
func helperPrograms() []string {
	programs := []string{}
	for _, name := range SandboxHelpers {
		path := command.Resolve(name)
		if name == "ghostscript" {
			path, _ = SandboxGhostscript()
		}
		if path == "" {
			continue
		}
		programs = append(programs, path)
		if resolved, err := fspath.Real(path); err == nil && resolved != path {
			programs = append(programs, resolved)
		}
	}
	return programs
}

// InstallPrefix is the directory the sandbox mounts for a program outside its usual trees: the
// directory holding its bin/ (and so its lib/ and share/), /opt/x for /opt/x/bin/qpdf, else the
// program's own directory. A prefix that would be the file system's root, the home directory or
// one above it narrows to the program's directory, and that to the program alone: the home
// directory is never mounted whole.
func InstallPrefix(program, home string) string {
	directory := filepath.Dir(program)
	if filepath.Base(directory) == "bin" && !tooWide(filepath.Dir(directory), home) {
		return filepath.Dir(directory)
	}
	if !tooWide(directory, home) {
		return directory
	}
	return program
}

// tooWide reports whether a directory is the root or holds the home directory.
func tooWide(directory, home string) bool {
	return filepath.Dir(directory) == directory || home != "" && fspath.Within(directory, home)
}

// mountsFor are the install prefixes of programs that no path in mounted already holds, each once,
// in the order of programs.
func mountsFor(programs, mounted []string, home string) []string {
	result := []string{}
	for _, program := range programs {
		prefix := InstallPrefix(program, home)
		covered := slices.Contains(result, prefix)
		for _, path := range mounted {
			covered = covered || fspath.Within(path, prefix)
		}
		if !covered {
			result = append(result, prefix)
		}
	}
	return result
}

// WrapHelper is Wrap for a sandbox helper (pdfinfo, qpdf, epstopdf and its Ghostscript): the
// sandbox also shows, read-only, the helpers' install prefixes outside its usual trees.
func (d *Doctor) WrapHelper(arguments []string, source, output string, environment map[string]string) []string {
	return d.WrapWith(arguments, source, output, source, environment, d.HelperMounts())
}

// Wrap is TeXSandbox#wrap: the arguments inside bubblewrap, with only the public trees, the
// TeX tree and the run's own directories visible, run in the source directory.
func (d *Doctor) Wrap(arguments []string, source, output string, environment map[string]string) []string {
	return d.WrapIn(arguments, source, output, source, environment)
}

// WrapIn is Wrap with the program run in working, a directory inside source or output: a main
// file in a subdirectory is built there, as `cd sub && lualatex main.tex` would, while the
// whole source stays the readable tree. The program's TMPDIR is the run's own: the workspace's
// when the run has one, else a tmp directory beside TEXMFVAR (Ghostscript writes its temporary
// files there; the sandbox's /tmp holds nothing else).
func (d *Doctor) WrapIn(arguments []string, source, output, working string, environment map[string]string) []string {
	return d.WrapWith(arguments, source, output, working, environment, nil)
}

// sandboxTemporary uses the build's explicit TMPDIR, then a directory named after its output
// in the workspace's _tmp, else tmp beside the run's TEXMFVAR. Builds
// never share one: every sandbox has its own process ids, so two builds' mktexpk both name their
// directory $TMPDIR/mt3.tmp, and the one whose mkdir lost removes the other's on exit (papers5/1289:
// I can't write on file `bbm9.log').
func sandboxTemporary(environment map[string]string, output string) string {
	if temporary := environment["TMPDIR"]; temporary != "" {
		return temporary
	}
	if root := command.Workspace(); root != "" {
		absolute, _ := filepath.Abs(output)
		digest := sha256.Sum256([]byte(absolute))
		return filepath.Join(root, "_tmp", "build-"+hex.EncodeToString(digest[:6]))
	}
	variable, _ := filepath.Abs(environment["TEXMFVAR"])
	return filepath.Join(filepath.Dir(variable), "tmp")
}

func contains(list []string, value string) bool {
	return slices.Contains(list, value)
}

func mkdir(path string) { check(os.MkdirAll(path, 0o755)) }

// names is FontCache::NAMES, the database inside a cache.
var names = filepath.Join("luatex-cache", "generic", "names")

// SeedFontCache is FontCache.seed!: the cache directory a run will use as TEXMFCACHE, holding
// a copy of the shared font-name database; an already seeded one is kept.
func SeedFontCache(cache string, doctor *Doctor) string {
	if isDir(filepath.Join(cache, names)) {
		return cache
	}
	shared := sharedFontCache(doctor)
	// Copied beside the cache and renamed in, since parallel builds may share one cache.
	temporary := fmt.Sprintf("%s.seed-%d-%s", cache, os.Getpid(), randomHex())
	mkdir(filepath.Dir(cache))
	copyTree(filepath.Join(shared, names), temporary)
	mkdir(filepath.Join(cache, filepath.Dir(names)))
	if err := os.Rename(temporary, filepath.Join(cache, names)); err != nil {
		_ = os.RemoveAll(temporary)
		if !fspath.LostRace(err, filepath.Join(cache, names)) {
			fail("%v", err)
		}
	}
	return cache
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func copyTree(from, to string) {
	err := filepath.WalkDir(from, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(from, path)
		target := filepath.Join(to, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		return os.WriteFile(target, data, 0o644)
	})
	check(err)
}

func sharedFontCache(doctor *Doctor) string {
	root := filepath.Join(command.CacheRoot(), "luatex-cache")
	directory := filepath.Join(root, doctor.Fingerprint())
	if isDir(filepath.Join(directory, names)) {
		return directory
	}
	mkdir(root)
	lock, err := os.OpenFile(filepath.Join(root, "build.lock"), os.O_RDWR|os.O_CREATE, 0o644)
	check(err)
	defer func() { _ = lock.Close() }()
	check(lockfile.Lock(lock))
	if !isDir(filepath.Join(directory, names)) {
		buildFontCache(directory, doctor)
	}
	return directory
}

func buildFontCache(directory string, doctor *Doctor) {
	staging := fmt.Sprintf("%s.%d.%s", directory, os.Getpid(), randomHex())
	tool := command.Sibling(doctor.Engine, "luaotfload-tool")
	if !command.IsExecutable(tool) {
		fail("Missing matching luaotfload-tool: %s", tool)
	}
	mkdir(staging)
	environment := map[string]string{"PATH": command.ToolPath(doctor.Engine), "TEXMFVAR": staging, "TEXMFCACHE": staging}
	wrapped := doctor.Wrap([]string{tool, "--update"}, staging, staging, environment)
	stage := command.Run(wrapped, staging, filepath.Join(staging, "update.log"), 600*time.Second, environment)
	if !exitZero(stage["exit"]) || !isDir(filepath.Join(staging, names)) {
		fail("Font name database build failed; see %s/update.log", staging)
	}
	check(os.Rename(staging, directory))
}
