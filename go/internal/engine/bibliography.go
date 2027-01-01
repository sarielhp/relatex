package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/bibstyle"
	"github.com/sarielhp/relatex/internal/command"
)

var (
	bibliographyRecord = regexp.MustCompile(`\\(?:bibdata|bibstyle|citation)\{`)
	bibliographyData   = regexp.MustCompile(`\\bibdata\{([^}]*)\}`)
)

// bibliographyRequest is SourceProbe#bibliography_request: [processor, signature] of what the
// build asks the bibliography processor for, nil when it asks for nothing (or reads a
// supplied JOB.bbl instead).
func (p *Probe) bibliographyRequest(b build) []string {
	bcf := filepath.Join(b.output, b.job+".bcf")
	if isFile(bcf) {
		if suppliedBibliography(b, len(bibFiles(b.source)) == 0) {
			return nil
		}
		return []string{"biber", command.FileDigest(bcf)}
	}
	records := []string{}
	for _, line := range lines(strings.ToValidUTF8(bibstyle.Auxiliary(b.output, b.job), "\uFFFD")) {
		if bibliographyRecord.MatchString(line) {
			records = append(records, line)
		}
	}
	joined := strings.Join(records, "")
	databases := []string{}
	for _, match := range bibliographyData.FindAllStringSubmatch(joined, -1) {
		for name := range strings.SplitSeq(match[1], ",") {
			databases = append(databases, stripText(name))
		}
	}
	if len(databases) == 0 {
		return nil
	}
	missing := false
	for _, name := range databases {
		if !strings.HasSuffix(name, ".bib") {
			name += ".bib"
		}
		missing = missing || !isFile(filepath.Join(b.working, name))
	}
	if suppliedBibliography(b, missing) {
		return nil
	}
	return []string{"bibtex", hexDigest([]byte(joined))}
}

// bibFiles is Dir.glob('**/*.bib', base: source).
func bibFiles(source string) []string {
	found := []string{}
	err := filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path != source && strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(entry.Name(), ".bib") {
			found = append(found, path)
		}
		return nil
	})
	check(err)
	return found
}

// suppliedBibliography: an arXiv-style paper ships its JOB.bbl without the databases that
// made it; LaTeX reads the supplied file instead of a failing BibTeX run.
func suppliedBibliography(b build, databasesMissing bool) bool {
	return databasesMissing && isFile(filepath.Join(b.working, b.job+".bbl"))
}

// runBibliography is SourceProbe#run_bibliography: biber or BibTeX in the sandbox, its log
// and receipt numbered beside the build's output.
func (p *Probe) runBibliography(b build, name string) {
	executable := command.Sibling(p.doctor.Engine, name)
	if !command.IsExecutable(executable) {
		fail("Selected TeX installation lacks %s", name)
	}
	arguments := []string{executable, b.job}
	if name == "biber" {
		// The control file by path, not --input-directory: biber resolves a database written as
		// "./book.bib" against its input directory, and the author meant the source directory
		// (biber runs there; the class notes, 2026-10-30). Bare names still search BIBINPUTS.
		arguments = []string{executable, "--output-directory", b.output, filepath.Join(b.output, b.job+".bcf")}
	}
	environment := p.environment(b, 1)
	authorBib, authorBst := p.options.Host.bibliographyPaths()
	environment["BIBINPUTS"] = bibliographyPath(authorBib, b.working, b.source, b.output)
	environment["BSTINPUTS"] = bibliographyPath(authorBst, b.working, b.source)
	// biber runs where TeX ran (the main file's directory), BibTeX in the output (its .aux).
	working := b.output
	if name == "biber" {
		working = b.working
	}
	wrapped := p.doctor.WrapWith(arguments, b.source, b.output, working, environment, p.options.Host.mounts())
	receipts, err := filepath.Glob(filepath.Join(b.output, name+"-*.json"))
	check(err)
	log := filepath.Join(b.output, fmt.Sprintf("%s-%d", name, len(receipts)+1))
	stage := runCommand(wrapped, working, log+".log", p.remaining(), environment)
	stage.writeReceipt(log + ".json")
	if name == "bibtex" {
		p.repairBibtexUTF8(filepath.Join(b.output, b.job+".bbl"))
	}
	if !succeeded(stage) {
		p.bibliographyErrors(b, name, stage, log)
	}
}

// bibliographyErrors is SourceProbe#bibliography_errors: a bibliography with warnings or
// errors is typeset from the .bbl the processor still wrote; on errors a supplied JOB.bbl
// stands in for it, with an alert. A fatal error, a timeout or no .bbl stops the conversion.
func (p *Probe) bibliographyErrors(b build, name string, stage Stage, log string) {
	written := filepath.Join(b.output, b.job+".bbl")
	if stage.Timeout || !stage.HasExit || stage.Exit < 1 || stage.Exit > 2 || !isFile(written) {
		fail("%s failed; see %s.log", name, log)
	}
	if name == "bibtex" && stage.Exit == 1 {
		return
	}
	supplied := filepath.Join(b.working, b.job+".bbl")
	effect := "entries it rejected are missing"
	if isFile(supplied) {
		check(copyFile(supplied, written))
		effect = "the paper's supplied " + b.job + ".bbl is typeset instead"
	}
	p.addDegradation(Degradation{Layer: "engine", Level: "alert", Reason: name + " reported errors in the bibliography database",
		Effect: effect})
}

// repairBibtexUTF8 makes the .bbl BibTeX wrote valid UTF-8. BibTeX works on bytes: a first name
// that begins with a multibyte letter (Željko) gets the letter's first byte as its initial, which
// pdfLaTeX's inputenc passes on but LuaTeX refuses ("String contains an invalid utf-8 sequence").
// The cut bytes become U+FFFD, the letter that is lost, and the loss is recorded.
func (p *Probe) repairBibtexUTF8(written string) {
	data, err := os.ReadFile(written)
	if err != nil || utf8.Valid(data) {
		return
	}
	check(os.WriteFile(written, []byte(strings.ToValidUTF8(string(data), "�")), 0o644))
	p.addDegradation(Degradation{Layer: "engine", Level: "alert", Reason: "bibtex cut a multibyte letter in the bibliography (an initial of a name that starts with an accented letter)",
		Effect: "each cut letter is typeset as U+FFFD; use an ASCII-safe .bib or biber for such names"})
}

// addDegradation records a degradation once.
func (p *Probe) addDegradation(degradation Degradation) {
	p.lock.Lock()
	defer p.lock.Unlock()
	if slices.Contains(p.degradations, degradation) {
		return
	}
	p.degradations = append(p.degradations, degradation)
}

// Both the settle and the final builds honour a shipped bibliography until biblatex rejects it.
// On papers2/0310 BibTeX would replace the author's \texttt with an undefined \url.
func (p *Probe) updateBibliography(b build, bibliography []string, log string) []string {
	if shippedBibliography(b) {
		if !rejectedBibliography.MatchString(strings.ReplaceAll(log, "\n", "")) {
			return bibliography
		}
		p.setAsideRejectedBibliography(b)
		// A rejected shipped file displaced the seed's processor output. Rebuild it.
		if bibliographyDigest(b) == "" {
			bibliography = nil
		}
	}
	if bibliography == nil && p.seed != nil && p.seed.retryPlain {
		// The bibliography of the last build was a start only. A processor that fails must not leave it in place, and a document
		// that asks for no processor any more has no claim to it.
		check(removeIfPresent(filepath.Join(b.output, b.job+".bbl")))
	}
	if signature := p.bibliographyRequest(b); signature != nil && !slices.Equal(signature, bibliography) {
		p.runBibliography(b, signature[0])
		bibliography = signature
	}
	return bibliography
}
