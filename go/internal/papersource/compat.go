package papersource

import (
	"fmt"
	"strings"
)

// packageSubstitutes are the compatibility shims that stand in for a package TeX Live lacks, with what the
// warning says (decision 194).
var packageSubstitutes = map[string]string{
	"psfig":    "psfig.sty is not in TeX Live: \\psfig is epsfig's \\includegraphics substitute",
	"ltexpprt": "ltexpprt.sty (the LaTeX 2.09 SIAM proceedings style) is not in TeX Live: taken as loaded, the class's page layout stands",
}

// recordIpeGraphics reports each .ipe graphic the engine did not leave to LaTeX as it is (decision 194): converted
// from the PostScript or PDF it holds (warning), or a placeholder box when it holds neither (alert).
func (s *Source) recordIpeGraphics() {
	for _, entry := range s.report.IpeGraphics {
		if entry.How == "placeholder" {
			s.diagnostics.Add("figure.ipe_placeholder", entry.Path+" is an Ipe drawing in a format relatex cannot read (neither PDF nor EPS): a placeholder box stands in", nil)
			continue
		}
		s.diagnostics.Add("figure.ipe_converted", fmt.Sprintf("%s is an Ipe graphic, read as the %s it holds", entry.Path, entry.How), nil)
	}
}

// recordCompatibility: the compatibility layer's shims and a settled first pass's errors, as
// informational diagnostics (decision 082).
func (s *Source) recordCompatibility() {
	for _, request := range s.report.Compatibility {
		if substitute, ok := packageSubstitutes[request.Shim]; ok {
			s.diagnostics.Add("source.package_substituted", fmt.Sprintf("%s (%s)", substitute, request.Cause), nil)
			continue
		}
		s.diagnostics.Add("source.engine_compatibility", fmt.Sprintf("built under LuaLaTeX with the %s compatibility shim (%s)",
			request.Shim, request.Cause), nil)
	}
	s.recordIpeGraphics()
	// The crash fallback (architecture plan step B3): a hook class switched off, and the records it would have written.
	for _, entry := range s.report.HookFallbacks {
		s.diagnostics.Add("collector.hook_disabled", fmt.Sprintf("the collector's %s hooks stopped the build (%s); built again without them, losing %s",
			entry.Class, entry.Cause, strings.Join(entry.Lost, ", ")), nil)
	}
	for _, entry := range s.report.ReencodedInputs {
		s.diagnostics.Add("source.engine_compatibility", fmt.Sprintf("%s was re-encoded from %s to UTF-8 before the build (decision 143)",
			entry.Path, entry.Encoding), nil)
	}
	if len(s.report.GeneratedFonts) > 0 {
		names := make([]string, 0, len(s.report.GeneratedFonts))
		for _, name := range s.report.GeneratedFonts {
			if name != "" {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			s.diagnostics.Add("fonts.generated_metrics", fmt.Sprintf("generated missing TeX font metrics with mktextfm: %s (decision 158)",
				strings.Join(names, ", ")), nil)
		}
	}
	for _, strategy := range []string{"control", "external"} {
		build := s.report.Results[strategy]
		if len(build.SettlingErrors) > 0 {
			s.diagnostics.Add("source.settling_errors", fmt.Sprintf("the %s build's first pass, before the aux files existed, reported %d error kinds "+
				"that later passes did not (first: %s)", strategy, len(build.SettlingErrors), build.SettlingErrors[0]), nil)
		}
	}
}
