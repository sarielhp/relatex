package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/fspath"
)

// An approval to send figures or formulas holds for one paper, and so do its descriptions. With --output, or with a configured output directory
// that several papers share, the product at hand may be that of another paper.

// owner is what is known about whose conversion a product is.
type owner int

const (
	ownerUnknown owner = iota
	ownerThis
	ownerOther
)

// productOwner tells whether the product is a conversion of the paper: by its place in the paper's own project, by the source files its
// document records, or by the last conversion that wrote it. The second result is the other paper, when known.
func (p altPlace) productOwner(bundle map[string]any) (owner, string) {
	output := realpathOrSame(p.output)
	if fspath.Within(realpathOrSame(projectScratch(p.directory)), output) || sameSources(bundle, p.directory) {
		return ownerThis, ""
	}
	attempts := attemptsOf(output)
	if len(attempts) == 0 {
		return ownerUnknown, ""
	}
	input := recordText(filepath.Join(attempts[0], "run.json"), "input")
	if input == "" {
		return ownerUnknown, ""
	}
	paper := realpathOrSame(p.directory)
	if resolved := realpathOrSame(input); resolved == paper || filepath.Dir(resolved) == paper {
		return ownerThis, ""
	}
	return ownerOther, input
}

// sameSources tells whether each TeX file the conversion read, and there is one, is in the paper unchanged.
func sameSources(bundle map[string]any, directory string) bool {
	sources, _ := bundle["source_map"].(map[string]any)
	files, _ := sources["source_files"].(map[string]any)
	found := false
	for name, digest := range files {
		if !strings.EqualFold(filepath.Ext(name), ".tex") {
			continue
		}
		if !filepath.IsLocal(name) {
			return false
		}
		data, err := os.ReadFile(filepath.Join(directory, filepath.FromSlash(name)))
		sum := sha256.Sum256(data)
		if err != nil || hex.EncodeToString(sum[:]) != digest {
			return false
		}
		found = true
	}
	return found
}

// realpathOrSame is the path without its links, or the path itself when it does not exist.
func realpathOrSame(path string) string {
	if resolved, err := fspath.RealAbs(path); err == nil {
		return resolved
	}
	return path
}

// documentToSend is the last conversion's document for a command that sends parts of it away: the product must be known to be this paper's.
func (p altPlace) documentToSend() map[string]any {
	bundle := p.bundle()
	if whose, _ := p.productOwner(bundle); whose != ownerThis {
		failRuntime("%s is not known to be a conversion of %s as it is now, and your approval to send its content holds for that paper alone: "+
			"convert the paper again, or name its own product with --output", p.output, p.directory)
	}
	return requireMap(bundle["document"])
}
