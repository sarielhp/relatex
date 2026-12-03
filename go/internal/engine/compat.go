package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/command"
)

// compatibilityRequests are the shims a failed pass's log asks for, each with the error that asked.
func compatibilityRequests(log string) []CompatRequest {
	requests := []CompatRequest{}
	add := func(shim, cause string) {
		if !hasShim(requests, shim) {
			requests = append(requests, CompatRequest{Shim: shim, Cause: cause})
		}
	}
	for _, name := range undefinedNames(log) {
		if shim := shimForName(name); shim != "" {
			add(shim, `undefined \`+name)
		}
	}
	for _, refusal := range packageRefusals {
		if match := refusal.pattern.FindString(log); match != "" {
			add(refusal.shim, match)
		}
	}
	return append(requests, warningRequests(log)...)
}

const undefinedControlSequence = "! Undefined control sequence.\n"

// lastName is the undefined name that ends the first context line after the error.
var lastName = regexp.MustCompile(`\\([A-Za-z@]+)\s*\z`)

func undefinedNames(log string) []string {
	names := []string{}
	for rest := log; ; {
		index := strings.Index(rest, undefinedControlSequence)
		if index < 0 {
			return names
		}
		rest = rest[index+len(undefinedControlSequence):]
		context, _, _ := strings.Cut(rest, "\n")
		if match := lastName.FindStringSubmatch(context); match != nil && !slices.Contains(names, match[1]) {
			names = append(names, match[1])
		}
	}
}

// compatibilityLine loads the layer with the shims applied so far; "" without any.
func (p *Probe) compatibilityLine() string {
	options := []string{}
	for _, shim := range compatibilityShims {
		if hasShim(p.compatibility, shim) {
			options = append(options, shim)
		}
	}
	if len(options) == 0 {
		return ""
	}
	return "\\RequirePackage[" + strings.Join(options, ",") + "]{relatex-compat}\n"
}

func hasShim(requests []CompatRequest, shim string) bool {
	return slices.ContainsFunc(requests, func(request CompatRequest) bool { return request.Shim == shim })
}

func validCompatibility(requests []CompatRequest) bool {
	for i, request := range requests {
		if request.Cause == "" || !slices.Contains(compatibilityShims, request.Shim) || hasShim(requests[:i], request.Shim) {
			return false
		}
	}
	return true
}

// newCompatibilityRequests checks each build's first pass for shims it still needs (decision 082).
func (p *Probe) newCompatibilityRequests(built []BuildResult) []CompatRequest {
	found := []CompatRequest{}
	for index, strategy := range p.strategies() {
		path := filepath.Join(p.Directory, strategy, "output", "pass-1.log")
		if !isFile(path) {
			continue
		}
		// A build that compiled asks only for what its first pass's warnings show (decision 082, amendment 1).
		asked := warningRequests
		if !built[index].Compiled {
			asked = compatibilityRequests
		}
		for _, request := range asked(readLog(path)) {
			if !hasShim(p.compatibility, request.Shim) && !hasShim(found, request.Shim) {
				found = append(found, request)
			}
		}
	}
	return found
}

// buildWithCompatibility tries an exact kept layer once. A rejected attempt leaves no
// auxiliary files, private TeX caches or diagnostics for ordinary discovery to inherit.
func (p *Probe) buildWithCompatibility(buildAll func() []BuildResult) []BuildResult {
	if p.options.ExternalOnly && p.seed != nil && (len(p.seed.compatibility) != 0 || p.seed.retryPlain) {
		command.Trace("engine: trying kept seed and compatibility layer")
		p.compatibility = slices.Clone(p.seed.compatibility)
		alerts, fonts := len(p.degradations), slices.Clone(p.generatedFonts)
		built := buildAll()
		result := built[0]
		if result.Compiled && !result.UnresolvedReferencesOrRerun && result.ExtractionError == "" && len(p.newCompatibilityRequests(built)) == 0 {
			return built
		}
		command.Trace("engine: retrying plain compatibility discovery")
		check(os.RemoveAll(filepath.Join(p.Directory, "external")))
		p.compatibility, p.seed, p.reencoded = nil, nil, nil
		p.degradations, p.generatedFonts = p.degradations[:alerts], fonts
	}
	built := buildAll()
	for range compatibilityShims {
		requests := p.newCompatibilityRequests(built)
		if len(requests) == 0 {
			break
		}
		p.compatibility = append(p.compatibility, requests...)
		for _, request := range requests {
			fmt.Fprintf(os.Stderr, "engine: compatibility layer %s (%s)\n", request.Shim, request.Cause)
		}
		p.removeBuilds()
		before, shims := built, p.compatibility[:len(p.compatibility)-len(requests)]
		built = buildAll()
		if allCompiled(before) && !allCompiled(built) {
			// A layer that only a warning asked for must not break a build that compiled (cite keys with
			// accented letters under t1text's luainputenc): the plain build stands.
			fmt.Fprintln(os.Stderr, "engine: compatibility layer dropped, the build with it does not compile")
			p.compatibility = shims
			p.removeBuilds()
			built = buildAll()
			break
		}
	}
	return built
}

func allCompiled(built []BuildResult) bool {
	for _, b := range built {
		if !b.Compiled {
			return false
		}
	}
	return true
}

// removeBuilds clears every strategy's working and output directories.
func (p *Probe) removeBuilds() {
	for _, strategy := range p.strategies() {
		for _, part := range []string{"working", "output"} {
			check(os.RemoveAll(filepath.Join(p.Directory, strategy, part)))
		}
	}
}
