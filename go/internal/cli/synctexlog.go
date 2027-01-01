package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/synctexout"
)

// synctexManifestFormat is the "format" of the manifest --log writes: raised on an incompatible change.
const synctexManifestFormat = 1

// synctexOutcomes are the manifest's outcomes by exit status.
var synctexOutcomes = map[int]string{0: "installed", 1: "failed", 2: "refused", 3: "no_pdf", 4: "superseded"}

// synctexLogHelp is what the synctex command's help says of --log and its manifest.
const synctexLogHelp = "--log PATH keeps the log of relatex's LuaLaTeX build, whatever the exit status, when the build ran to its " +
	"end (a run that a signal stops, or whose build left no log, writes nothing), and then PATH.json, which describes the run. The log reads as a plain " +
	"lualatex run's: the paper's own file names and line numbers, and the box warnings of relatex's PDF. Lines relatex's " +
	"instrumentation caused begin with \"relatex: \": drop them. PATH.json has format (1; raised on an incompatible change), " +
	"relatex_version, exit_status, outcome (installed, refused, no_pdf, superseded, failed), started_at, finished_at, engine, " +
	"engine_version, tagging (on, off), main, pdf, log_maps_to_original_sources (false: do not use the log's line numbers), adaptations (what " +
	"relatex changed to compile a paper written for pdfLaTeX; empty: the box warnings are a plain build's) and " +
	"sources (the paper's files the build read, relative to DIRECTORY, each \"sha256:\" and the digest of the content the build read). " +
	"See docs/guide/synctex-other-build.md"

// errSignalled stops the log's writing when a signal is stopping the run.
var errSignalled = errors.New("stopped by a signal")

// logPath is --log's file, checked: it must not be a file the run reads or installs.
func (r *synctexRun) logPath(name string) string {
	if name == "" {
		return ""
	}
	path := expandPath(name)
	if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() {
		fail("--log takes a file, not " + name)
	}
	kept := []string{r.pdf, synctexout.Path(r.pdf)}
	if main := strVal(r.options.main); main != "" {
		kept = append(kept, filepath.Join(r.input, main))
	}
	for _, file := range kept {
		if path == file || path+".json" == file {
			fail("--log would overwrite " + filepath.Base(file))
		}
	}
	return path
}

// keepLog reads the build's log while its attempt is there. The build made nothing else when it
// failed (sources nil): the paper's files are then those of the paper's directory.
func (r *synctexRun) keepLog(sources map[string]string) {
	if r.log == "" || r.engineLog != nil || r.attempt == "" {
		return
	}
	r.engineLog = synctexout.ReadEngineLog(r.attempt, r.input, func(path string) bool {
		if sources != nil {
			return sources[path] != ""
		}
		info, err := os.Stat(filepath.Join(r.input, filepath.FromSlash(path)))
		return err == nil && info.Mode().IsRegular()
	})
}

// report writes the log and its manifest once the command's end is known, then lets it end that way. A
// log that cannot be written is a warning: it never changes what the run did or its exit status.
func (r *synctexRun) report() {
	ending := recover()
	if ending == nil {
		return
	}
	if r.log != "" {
		if err := r.writeLog(ending); errors.Is(err, errSignalled) {
			select {} // the signal's own exit comes
		} else if err != nil {
			fmt.Fprintln(os.Stderr, "relatex synctex: the log was not written: "+err.Error())
		}
	}
	panic(ending)
}

func (r *synctexRun) writeLog(ending any) error {
	status := 1
	if request, ok := ending.(*exitRequest); ok {
		status = request.status
	}
	return stopping.uninterrupted(func() error {
		if stopping.signalled.Load() {
			return errSignalled
		}
		r.keepLog(nil)
		if r.engineLog == nil {
			return nil
		}
		return synctexout.WriteLog(r.log, r.engineLog.Text, append(ojson.Pretty(r.manifest(status)), '\n'))
	})
}

// manifest describes the run that made the log.
func (r *synctexRun) manifest(status int) ojson.Object {
	tagging := "off"
	if r.engineLog.Tagged {
		tagging = "on"
	}
	digests := map[string]any{}
	for path, digest := range r.engineLog.Sources {
		digests[path] = "sha256:" + digest
	}
	adaptations := []any{}
	for _, name := range r.engineLog.Adaptations {
		adaptations = append(adaptations, name)
	}
	return ojson.Object{{"format", synctexManifestFormat}, {"relatex_version", version(r.root)}, {"exit_status", status},
		{"outcome", synctexOutcomes[status]}, {"started_at", r.started.Format(time.RFC3339)},
		{"finished_at", time.Now().Format(time.RFC3339)}, {"engine", r.options.engine}, {"engine_version", r.engineLog.EngineVersion},
		{"tagging", tagging}, {"main", r.engineLog.Main}, {"pdf", r.inPaper(r.pdf)},
		{"log_maps_to_original_sources", r.engineLog.MapsToSources}, {"adaptations", adaptations}, {"sources", digests}}
}

// inPaper is a path relative to the paper's directory, the path itself when it is outside.
func (r *synctexRun) inPaper(path string) string {
	if !fspath.Within(r.input, path) {
		return path
	}
	return filepath.ToSlash(strings.TrimPrefix(strings.TrimPrefix(path, r.input), string(filepath.Separator)))
}
