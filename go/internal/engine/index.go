package engine

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/command"
)

// The index (decision 084): a build whose pass wrote JOB.idx (\makeindex) has makeindex sort
// it into JOB.ind, which \printindex typesets on the next pass, as latexmk does. The indexes a
// paper gives names (imakeidx's \makeindex[name=people], memoir's) are files of their own,
// people.idx, sorted the same way. The request is the digests of the .idx files: makeindex runs
// again only when the entries of one changed.

// indexFiles are the names, without extension, of the index files of this extension that the build has.
func indexFiles(b build, extension string) []string {
	matches, err := filepath.Glob(filepath.Join(globEscape(b.output), "*"+extension))
	check(err)
	var found []string
	for _, path := range matches {
		if isFile(path) {
			found = append(found, strings.TrimSuffix(filepath.Base(path), extension))
		}
	}
	slices.Sort(found)
	return found
}

// indexDigests has a line for each index file of the build with this extension: its SHA-256 and its name; "" without one.
func indexDigests(b build, extension string) string {
	var lines strings.Builder
	for _, name := range indexFiles(b, extension) {
		lines.WriteString(command.FileDigest(filepath.Join(b.output, name+extension)) + " " + name + "\n")
	}
	return lines.String()
}

// indexDigest tells whether an .ind file of the build changed.
func indexDigest(b build) string { return indexDigests(b, ".ind") }

// updateIndex runs makeindex on each .idx file whose entries differ from the ones last sorted, and
// returns the request now answered.
func (p *Probe) updateIndex(b build, indexed string) string {
	request := indexDigests(b, ".idx")
	if request == "" || request == indexed {
		return indexed
	}
	sorted := strings.Split(indexed, "\n")
	for line := range strings.Lines(request) {
		if line = strings.TrimSuffix(line, "\n"); !slices.Contains(sorted, line) {
			_, name, _ := strings.Cut(line, " ")
			p.runIndex(b, name)
		}
	}
	return request
}

// runIndex is makeindex in the sandbox, in the output directory (its .idx), with the paper's
// directory on the style path; its log and receipt numbered beside the build's output. A failed
// run typesets whatever .ind it left, with an alert.
func (p *Probe) runIndex(b build, name string) {
	executable := command.Sibling(p.doctor.Engine, "makeindex")
	if !command.IsExecutable(executable) {
		fail("Selected TeX installation lacks makeindex")
	}
	arguments := []string{executable, "-q", "-o", name + ".ind", "-t", name + ".ilg", name + ".idx"}
	environment := p.environment(b, 1)
	environment["INDEXSTYLE"] = searchPath(b.working, b.source)
	wrapped := p.doctor.WrapIn(arguments, b.source, b.output, b.output, environment)
	receipts, err := filepath.Glob(filepath.Join(globEscape(b.output), "makeindex-*.json"))
	check(err)
	log := filepath.Join(b.output, fmt.Sprintf("makeindex-%d", len(receipts)+1))
	stage := runCommand(wrapped, b.output, log+".log", p.remaining(), environment)
	stage.writeReceipt(log + ".json")
	if succeeded(stage) && isFile(filepath.Join(b.output, name+".ind")) {
		return
	}
	if stage.Timeout {
		fail("makeindex timed out; see %s.log", log)
	}
	p.addDegradation(Degradation{Layer: "engine", Level: "alert", Reason: "makeindex failed on the index entries",
		Effect: "the index is missing or incomplete"})
}
