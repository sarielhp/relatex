package papersource

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/legacyinput"
	"github.com/sarielhp/relatex/internal/stagefail"
)

var (
	strategies         = []string{"control", "hooks", "tagging", "bridge"}
	externalStrategies = []string{"control", "external"}
	logWarnings        = regexp.MustCompile(`(?i)undefined references|Citation .*undefined|Reference .*undefined|Rerun to get|Please rerun|rerun LaTeX`)
	rerunRequestLine   = regexp.MustCompile(`(?i)[^\n]*(?:Rerun to get|Please rerun|rerun LaTeX)[^\n]*`)
	unsafeName         = regexp.MustCompile(`[\\\x00-\x1f]`)
	// undefinedUse is one reference or citation LaTeX left undefined, by key and page; undefinedSummary its
	// end-of-run notice. The log is read with its line breaks removed (TeX wraps it at 79 columns).
	undefinedUse     = regexp.MustCompile("(?:Reference|Citation) [`']([^']*)' on page (\\S+) undefined")
	undefinedSummary = regexp.MustCompile(`(?i)There were undefined references`)
)

// New verifies the immutable probe and reads the evidence for its completed builds.
func New(root, directory string, options Options, diags *diagnostics.Diagnostics) (*Source, error) {
	resolved, err := fspath.Real(directory)
	if err != nil {
		return nil, evidenceError("Invalid paper evidence: ", systemError{err})
	}
	s := &Source{Root: root, directory: resolved, sourceFonts: options.SourceFonts, authorMath: options.AuthorMath,
		engine: options.Engine, diagnostics: diags, hints: options.Hints, areas: options.Areas}
	if err := s.readProbe(); err != nil {
		return nil, evidenceError("Invalid paper evidence: ", err)
	}
	if options.Areas.WordInks == nil {
		return nil, errors.New("papersource: Options.Areas has no WordInks reader (go/internal/pipeline/areas.go plugs it in)")
	}
	return s, nil
}

func (s *Source) readProbe() error {
	var err error
	s.manifestBytes, err = os.ReadFile(filepath.Join(s.directory, "artifact-manifest.json"))
	if err != nil {
		return systemError{err}
	}
	s.manifest, err = decodeArtifactManifest(s.manifestBytes)
	if err != nil {
		return err
	}
	if err = s.verifyArtifacts(); err != nil {
		return err
	}
	s.selected, err = decodeArtifact(s, "selected-paper.json", decodeSelectedPaper)
	if err != nil {
		return err
	}
	s.report, err = decodeArtifact(s, "probe.json", decodeProbeReport)
	if err != nil {
		return err
	}
	built, err := s.buildInventory()
	if err != nil {
		return err
	}
	if s.selected.HasID != s.report.HasID || s.selected.ID != s.report.ID ||
		s.selected.HasDraw != s.report.HasDraw || s.selected.Draw != s.report.Draw {
		return failuref("Paper identity or build inventory mismatch")
	}
	s.main = s.selected.SelectedMain
	s.job = strings.TrimSuffix(filepath.Base(s.main), filepath.Ext(s.main))
	input, err := s.sourceArtifact(s.main)
	if err != nil {
		return err
	}
	s.inputSHA = digest(input)
	archive, err := s.readArtifact("input/source.zip")
	if err != nil {
		return err
	}
	if digest(archive) != s.selected.ZipSHA256 {
		return failuref("Frozen paper ZIP mismatch")
	}
	s.stages = make(map[string][]PassStage, len(built))
	for _, strategy := range built {
		passes, buildErr := s.verifyBuild(strategy)
		if buildErr != nil {
			return buildErr
		}
		s.stages[strategy] = passes
	}
	s.producer, err = decodeArtifact(s, "source-manifest.json", decodeJSONValue)
	return err
}

// systemError marks file-system and JSON failures that the evidence boundary prefixes.
type systemError struct{ error }

func (e systemError) Unwrap() error { return e.error }

func evidenceError(prefix string, err error) error {
	if system, ok := errors.AsType[systemError](err); ok {
		return failuref("%s%s", prefix, system)
	}
	if failure, ok := errors.AsType[stagefail.Failure](err); ok && failure.Lookup {
		return failuref("%s%s", prefix, failure)
	}
	return err
}

func decodeArtifact[T any](s *Source, name string, decode func([]byte) (T, error)) (T, error) {
	data, err := s.readArtifact(name)
	if err != nil {
		var zero T
		return zero, err
	}
	return decode(data)
}

func digest(bytes []byte) string {
	sum := sha256.Sum256(bytes)
	return hex.EncodeToString(sum[:])
}

// sourceArtifact is the paper file NAME (relative to the archive) as the builds read it, which the
// pass stream, the document identity and every reading of the source mean by the input: the
// archive's bytes, re-encoded to UTF-8 when the probe recorded that (decision 143; legacyinput.AsBuilt
// checks the record against those bytes).
func (s *Source) sourceArtifact(name string) ([]byte, error) {
	original, err := s.readArtifact("input/files/" + name)
	if err != nil {
		return nil, err
	}
	return reencodeSourceArtifact(original, name, s.report)
}

func reencodeSourceArtifact(original []byte, path string, report ProbeReport) ([]byte, error) {
	for _, record := range slices.Backward(report.ReencodedInputs) {
		if record.Path == path {
			hasShim := slices.ContainsFunc(report.Compatibility, func(entry CompatibilityEntry) bool { return entry.Shim == "inputenc" })
			return legacyinput.VerifyReencoding(original, record.Encoding, record.SHA256, record.ReencodedSHA, hasShim)
		}
	}
	return original, nil
}

func (s *Source) buildInventory() ([]string, error) {
	inventory := slices.Sorted(maps.Keys(s.report.Results))
	if sorted := slices.Sorted(slices.Values(strategies)); slices.Equal(inventory, sorted) {
		s.adapter = "bridge"
		return strategies, nil
	}
	if !slices.Equal(inventory, slices.Sorted(slices.Values(externalStrategies))) {
		return nil, failuref("Paper identity or build inventory mismatch")
	}
	s.adapter = "external"
	return externalStrategies, nil
}

// relative checks the logical artifact name before resolving it inside the probe.
func relative(name string) error {
	if name == "" || strings.HasPrefix(name, "/") || unsafeName.MatchString(name) {
		return failuref("Unsafe logical artifact name")
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == "" || part == "." || part == ".." {
			return failuref("Unsafe logical artifact name")
		}
	}
	return nil
}

// artifactPath resolves an inventoried file, unchanged, inside the probe.
func (s *Source) artifactPath(name string) (string, error) {
	name = artifacts.Canonical(name)
	if err := relative(name); err != nil {
		return "", err
	}
	expected, ok := s.manifest[name]
	if !ok {
		return "", failuref("Uninventoried artifact: %s", name)
	}
	path, err := fspath.Real(filepath.Join(s.directory, name))
	if err != nil {
		return "", systemError{err}
	}
	if !fspath.Inside(s.directory, path) {
		return "", failuref("Artifact escapes immutable root")
	}
	actual, err := command.DigestFile(path)
	if err != nil {
		return "", failuref("%v", err)
	}
	if actual != expected {
		return "", failuref("Changed artifact: %s", name)
	}
	return path, nil
}

func (s *Source) readArtifact(name string) ([]byte, error) {
	path, err := s.artifactPath(name)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, systemError{err}
	}
	return data, nil
}

func (s *Source) verifyArtifacts() error {
	current, err := os.ReadFile(filepath.Join(s.directory, "artifact-manifest.json"))
	if err != nil {
		return systemError{err}
	}
	if string(current) != string(s.manifestBytes) {
		return failuref("Paper artifact manifest changed during export")
	}
	for name := range s.manifest {
		if _, err := s.artifactPath(name); err != nil {
			return err
		}
	}
	return nil
}

func (s *Source) verifyBuild(strategy string) ([]PassStage, error) {
	result, ok := s.report.Results[strategy]
	if !ok {
		return nil, missingKey(strategy)
	}
	// A build seeded with converged cross-reference files records them as pass 0.
	first := int64(2)
	if _, seeded := s.manifest[strategy+"/output/pass-0-state.json"]; seeded {
		first = 1
	}
	if !result.HasPasses || result.Passes < first || result.Passes > 5 {
		return nil, failuref("Invalid paper pass count")
	}
	count := result.Passes
	stages := make([]PassStage, 0, count)
	for pass := int64(1); pass <= count; pass++ {
		stage, err := s.verifyPass(strategy, pass, count)
		if err != nil {
			return nil, err
		}
		stages = append(stages, stage)
	}
	if err := s.verifyAuxArtifacts(strategy, count); err != nil {
		return nil, err
	}
	if err := s.verifyFinalLog(strategy, count); err != nil {
		return nil, err
	}
	pdf, err := s.readArtifact(fmt.Sprintf("%s/output/%s.pdf", strategy, s.job))
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(string(pdf), "%PDF-") {
		return nil, failuref("Paper PDF missing or invalid")
	}
	return stages, nil
}

func (s *Source) verifyPass(strategy string, pass, count int64) (PassStage, error) {
	name := fmt.Sprintf("%s/output/pass-%d-stage.json", strategy, pass)
	stage, err := decodeArtifact(s, name, decodePassStage)
	if err != nil {
		return PassStage{}, err
	}
	if stage.HasExit && stage.Exit != 0 {
		settled, err := s.settledPass(strategy, pass, count, stage)
		if err != nil {
			return PassStage{}, err
		}
		if !settled {
			return PassStage{}, failuref("Paper build stage failed")
		}
	}
	if !stage.HasExit || !stage.HasTimeout || stage.Timeout || stage.HasSignal {
		return PassStage{}, failuref("Paper build stage failed")
	}
	return stage, nil
}

func (s *Source) verifyAuxArtifacts(strategy string, count int64) error {
	prevBytes, err := s.readArtifact(fmt.Sprintf("%s/output/pass-%d-state.json", strategy, count-1))
	if err != nil {
		return err
	}
	finalBytes, err := s.readArtifact(fmt.Sprintf("%s/output/pass-%d-state.json", strategy, count))
	if err != nil {
		return err
	}
	final, err := verifyAuxState(prevBytes, finalBytes)
	if err != nil {
		return err
	}
	for name, sha := range final {
		data, err := s.readArtifact(strategy + "/output/" + name)
		if err != nil {
			return err
		}
		if digest(data) != sha {
			return failuref("Paper final auxiliary hash mismatch")
		}
	}
	return nil
}

func (s *Source) verifyFinalLog(strategy string, count int64) error {
	log, err := s.passLog(strategy, count)
	if err != nil {
		return err
	}
	if repeated := rerunLines(log); count > 1 && len(repeated) > 0 {
		previous, logErr := s.passLog(strategy, count-1)
		if logErr != nil {
			return logErr
		}
		if slices.Equal(repeated, rerunLines(previous)) {
			// Both passes asked for the same rerun and their auxiliary state is equal.
			log = rerunRequestLine.ReplaceAllString(log, "")
		}
	}
	printed, err := s.undefinedAsPrinted(log)
	if err != nil {
		return err
	}
	if printed {
		log = undefinedSummary.ReplaceAllString(undefinedUse.ReplaceAllString(strings.ReplaceAll(log, "\n", ""), ""), "")
	}
	if logWarnings.MatchString(log) {
		return failuref("Paper has unresolved references or rerun warnings")
	}
	return nil
}

// undefinedAsPrinted: the references and citations this build left undefined are exactly those the ordinary
// (control) build left undefined, on the same pages: the source prints them so (a shipped .bbl that lacks a
// cited key prints «?», papers6/0912; decision 196: what TeX printed decides), and the conversion reads them as
// printed (reference.unresolved). Any other undefined use, or one without the ordinary build, still refuses.
func (s *Source) undefinedAsPrinted(log string) (bool, error) {
	uses := undefinedUses(log)
	control, built := s.report.Results["control"]
	if len(uses) == 0 || !built || !control.HasPasses || control.Passes < 1 {
		return false, nil
	}
	controlLog, err := s.passLog("control", control.Passes)
	if err != nil {
		return false, err
	}
	return slices.Equal(uses, undefinedUses(controlLog)), nil
}

// undefinedUses are a log's undefined references and citations (kind, key and page), sorted.
func undefinedUses(log string) []string {
	uses := undefinedUse.FindAllString(strings.ReplaceAll(log, "\n", ""), -1)
	slices.Sort(uses)
	return uses
}

// passLog is a pass's log as text, invalid bytes replaced.
func (s *Source) passLog(strategy string, pass int64) (string, error) {
	data, err := s.readArtifact(fmt.Sprintf("%s/output/pass-%d.log", strategy, pass))
	if err != nil {
		return "", err
	}
	return strings.ToValidUTF8(string(data), ""), nil
}

// rerunLines are the lines of a log that ask for another run.
func rerunLines(log string) []string {
	lines := []string{}
	for line := range strings.SplitSeq(log, "\n") {
		if rerunRequestLine.MatchString(line) {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	return lines
}

// settlingFatal is a stop no aux file can settle (decision 082).
var settlingFatal = regexp.MustCompile(`(?m)^! Emergency stop|Fatal error occurred|\(job aborted`)

// settledPass: a failed first pass of an unseeded build is accepted only as a settled one
// (decision 082): its receipt says so, later passes follow, and its own log shows no fatal stop.
func (s *Source) settledPass(strategy string, pass, count int64, stage PassStage) (bool, error) {
	_, seeded := s.manifest[strategy+"/output/pass-0-state.json"]
	if pass != 1 || count < 2 || seeded || !stage.Settled {
		return false, nil
	}
	log, err := s.passLog(strategy, 1)
	if err != nil {
		return false, err
	}
	return !settlingFatal.MatchString(log), nil
}
