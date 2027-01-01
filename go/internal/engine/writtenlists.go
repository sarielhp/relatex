package engine

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/command"
)

// writtenEntry is a line of an auxiliary file by which LaTeX writes an entry of a list into JOB.EXT at the end of a pass: the
// table of contents, and the list of any float that a package or the author declares (lol, loa, tdo).
var writtenEntry = regexp.MustCompile(`\\@writefile\s*\{([A-Za-z0-9]+)\}`)

// noLists are extensions that are never a list, whatever an auxiliary file says. TeX, or a program it starts, reads a file of the
// first kinds by name, and in the output directory before the paper's own; those of the last line are written by every pass.
var noLists = strings.Fields("tex ltx latex dtx ins sty cls clo cfg def fd lua bib bst bbx cbx lbx dbx ist mst mf mp ldf enc map tfm vf otf ttf " +
	"xmpdata idx pgf tikz dat " +
	"pdf log fls")

var listExtension = regexp.MustCompile(`\A[A-Za-z0-9]+\z`)

// listName reports whether a file can be the list JOB.EXT of such a line.
func listName(name string) bool {
	extension := strings.TrimPrefix(filepath.Ext(name), ".")
	return listExtension.MatchString(extension) &&
		!slices.Contains(noLists, strings.ToLower(extension))
}

// writtenLists are the lists of a build that its auxiliary files write, JOB.EXT, each with its digest. A pass prints a list as
// the pass before wrote it, so that one that starts without it prints it empty. LaTeX writes it from the auxiliary files, which
// the records of the passes compare; the digest is for a package that writes its list by itself.
func writtenLists(b build) map[string]string {
	lists := map[string]string{}
	check(filepath.WalkDir(b.output, func(path string, entry os.DirEntry, err error) error {
		// An included chapter has its own auxiliary file, in its directory; pass-N.aux and supplied.aux are copies.
		if err != nil || !entry.Type().IsRegular() || filepath.Ext(path) != ".aux" ||
			strings.HasPrefix(entry.Name(), "pass-") || strings.HasPrefix(entry.Name(), "supplied.") {
			return err
		}
		for _, line := range writtenEntry.FindAllStringSubmatch(readLog(path), -1) {
			name := b.job + "." + line[1]
			if path := filepath.Join(b.output, name); lists[name] == "" && listName(name) && isFile(path) {
				lists[name] = command.FileDigest(path)
			}
		}
		return nil
	}))
	return lists
}
