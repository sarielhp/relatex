package authormath

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// restarts: TeX stops a run after 100 errors in one paragraph, or at an emergency stop; the
// run then starts again after the candidate it stopped in. Each start leaves that candidate behind, so it comes to an end by itself; the
// limit holds only for a paper that stops TeX all the time. All of the runs together have typesetTime.
const (
	restarts    = 60
	typesetTime = 600 * time.Second
)

var (
	stoppedFile   = regexp.MustCompile(`\((?:\./)?(c\d{5})\.tex`)
	candidateName = regexp.MustCompile(`\Ac\d{5}\z`)
)

// Typesetter is the retypesetting run both checks share: the author's TeX (decision 064) and the
// formula TeX written from MathML (decision 141). Each candidate is a file NAME.tex in Directory
// (named by CandidateID); one LuaLaTeX run through the paper's own math collector inputs them all
// after Header (the class, packages and macros), and restarts after a candidate TeX gave up on.
type Typesetter struct {
	Directory string
	Header    string
	Doctor    *texsandbox.Doctor
	// ResourceRoot is the repository root holding the collector (tex/) the run loads.
	ResourceRoot string
	Attempt      string // RELATEX_ATTEMPT, the run's name in the collector's records
}

// CandidateID is the file name of the index-th candidate (from 0).
func CandidateID(index int) string { return fmt.Sprintf("c%05d", index+1) }

// Typeset returns each candidate's MathML list in the order TeX made them, by candidate id.
// A candidate TeX did not typeset has no entry.
func (t *Typesetter) Typeset(ids []string) (_ map[string][]string, err error) {
	defer recoverMath(&err)
	if t == nil || t.Doctor == nil {
		return nil, stagefail.Failure{Message: "missing TeX toolchain"}
	}
	return t.typeset(ids), nil
}

func (t *Typesetter) typeset(ids []string) map[string][]string {
	results := map[string][]string{}
	remaining := ids
	fonts := texsandbox.NewFontGenerator(t.Doctor.Engine)
	deadline := time.Now().Add(typesetTime)
	for attempt := range restarts {
		if len(remaining) == 0 || !time.Now().Before(deadline) {
			break
		}
		t.write(remaining)
		t.run(attempt, fonts, deadline)
		maps.Copy(results, t.formulas(attempt))
		stopped := t.stoppedIn()
		if stopped == "" {
			break
		}
		remaining = after(remaining, stopped)
	}
	return results
}

// after is the ids after stopped; none when stopped is not among them.
func after(ids []string, stopped string) []string {
	for index, id := range ids {
		if id == stopped {
			return ids[index+1:]
		}
	}
	return nil
}

// stoppedIn is the candidate a stopped run was reading, from the files its log shows opened.
func (t *Typesetter) stoppedIn() string {
	bytes, err := os.ReadFile(filepath.Join(t.Directory, "paper.log"))
	if err != nil {
		return ""
	}
	log := Scrub(bytes)
	if !strings.Contains(log, "Fatal error occurred") && !strings.Contains(log, "Emergency stop") {
		return ""
	}
	matches := stoppedFile.FindAllStringSubmatch(log, -1)
	if len(matches) == 0 {
		return ""
	}
	return matches[len(matches)-1][1]
}

func (t *Typesetter) write(ids []string) {
	inputs := make([]string, len(ids))
	for index, id := range ids {
		inputs[index] = "\\input{" + id + "}"
	}
	writeFile(filepath.Join(t.Directory, "paper.tex"),
		t.Header+"\n\\begin{document}\n"+strings.Join(inputs, "\n")+"\n\\end{document}\n")
	writeFile(filepath.Join(t.Directory, "inject.tex"),
		"\\AddToHook{begindocument/before}{\\RequirePackage{relatex-external}}\n\\input{paper.tex}\n")
}

// run is one LuaLaTeX run in the TeX sandbox, as the paper's builds run (decision 129, amendment
// 7): it typesets the author's own macros, so it may write only its directory, and openout_any is
// the sandbox's, not the caller's. The collector (tex/) is shown read-only beside the TeX tree. On
// Windows the run gets TeX's own limits instead (D1).
func (t *Typesetter) run(attempt int, fonts *texsandbox.FontGenerator, deadline time.Time) {
	tex, _ := filepath.Abs(filepath.Join(t.ResourceRoot, "tex"))
	environment := texsandbox.WithGeneratedFonts(map[string]string{"PATH": command.ToolPath(t.Doctor.Engine),
		"TEXINPUTS": command.SearchList(".", tex, ""), "LUAINPUTS": command.SearchList(tex, ""),
		"TEXFORMATS": filepath.Dir(t.Doctor.FormatPath()), "TEXMFVAR": filepath.Join(t.Directory, "texmf-var"),
		"TEXMFCACHE":     texsandbox.SeedFontCache(filepath.Join(t.Directory, "texmf-cache"), t.Doctor),
		"RELATEX_STREAM": filepath.ToSlash(filepath.Join(t.Directory, fmt.Sprintf("stream-%d.jsonl", attempt))),
		"RELATEX_MATHML": filepath.ToSlash(filepath.Join(t.Directory, "paper-luamml-mathml.html")), "RELATEX_ATTEMPT": t.Attempt,
		"RELATEX_PASS": "1", "RELATEX_INPUT": command.FileDigest(filepath.Join(t.Directory, "paper.tex")),
		"RELATEX_STRATEGY": "external", "RELATEX_AUTHOR_MATH": "1"})
	arguments := []string{t.Doctor.Engine, "-fmt=lualatex", "-interaction=nonstopmode", "-no-shell-escape", "-jobname=paper",
		"inject.tex"}
	logPath := filepath.Join(t.Directory, "paper.run.log")
	runFontPass(fonts, logPath, deadline, t.Doctor, arguments, t.Directory, tex, environment)
}

// formulas: candidate id => the MathML of its formulas, in order. Each candidate file's formulas
// carry it as their source; an alignment's rows share the entity of its cells.
func (t *Typesetter) formulas(attempt int) map[string][]string {
	math := readStreamMathRows(filepath.Join(t.Directory, fmt.Sprintf("stream-%d.jsonl", attempt)))
	if len(math) == 0 {
		return map[string][]string{}
	}
	entities := map[Reference]string{}
	for _, row := range math {
		if !row.hasGroup {
			continue
		}
		row.entity.checkKey(len(entities) == 0)
		if entities[row.entity] == "" {
			entities[row.entity] = candidateOf(row.sourceFile)
		}
	}
	found := map[string][]string{}
	for _, row := range math {
		row.entity.checkKey(len(entities) == 0)
		name := entities[row.entity]
		if row.hasSource {
			name = ""
			if !row.hasGroup {
				name = candidateOf(row.sourceFile)
			}
		}
		if name != "" {
			found[name] = append(found[name], row.mathml)
		}
	}
	return found
}

func candidateOf(file string) string {
	name := candidateBaseName(file)
	if candidateName.MatchString(name) {
		return name
	}
	return ""
}

func nilToEmpty(value any) any {
	if value == nil {
		return ""
	}
	return value
}

// CollectorDigest is the digest of the collector's files (tex/*), which a cached retypesetting
// depends on.
func CollectorDigest(root string) string { return collectorDigest(root) }

// Difference is "" when two MathML trees have the same structure (decision 064's projection:
// element names, text and mathvariant), else where they first differ.
func Difference(original, typeset string) string { return difference(original, typeset) }
