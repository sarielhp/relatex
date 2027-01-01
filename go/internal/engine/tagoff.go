package engine

import (
	"os"
	"path/filepath"
)

// tagOffLine is the line the build wrapper starts with under --tag-off: relatex-tagoff.tex drops
// the keys of the document's \DocumentMetadata that switch tagging on and makes \tagpdfsetup a
// no-op, because LaTeX tagging makes LuaLaTeX several times slower (author decision 2026-12-20).
func tagOffLine(off bool) string {
	if off {
		return "\\input{relatex-tagoff.tex}\n"
	}
	return ""
}

// stageTagOff gives a build that has no collector tree (the plain settle) the one file its
// tag-off wrapper line inputs, in the directory its TEXINPUTS names.
func (p *Probe) stageTagOff(collector string) {
	if !p.options.TagOff {
		return
	}
	check(os.MkdirAll(collector, 0o755))
	data, err := os.ReadFile(filepath.Join(p.options.Root, "tex", "relatex-tagoff.tex"))
	check(err)
	check(os.WriteFile(filepath.Join(collector, "relatex-tagoff.tex"), data, 0o644))
}
