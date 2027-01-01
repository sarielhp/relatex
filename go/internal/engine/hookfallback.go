package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The crash fallback (architecture plan step B3): when the collector build fails where the ordinary build compiled,
// and its output names the hook class whose code raised the error (relatex.lua's show_error_hook writes
// "relatex-hook-class: CLASS" to the terminal and the log while a guard runs that class's code), the collector build
// runs again with the class switched off (\ltd@hookoff@CLASS defined before the collector loads; the guards in tex/
// read it). The records the class would have written are declared lost (probe.json hook_fallbacks, the diagnostic
// collector.hook_disabled). A failure that names no class, or a class already switched off, fails as before.

// hookClass is the breadcrumb the collector writes after a TeX error inside a guarded hook.
var hookClass = regexp.MustCompile(`(?m)^relatex-hook-class: ([A-Za-z@:_-]+)\s*$`)

// hookRecords are the records each runtime class writes, declared lost when it is switched off. Any other class
// loses the records of its hooks (tex/relatex-hooks.json lists them by target).
var hookRecords = map[string][]string{
	"pdfstring":    {"heading PDF strings (heading records, type pdf_string)"},
	"caption-head": {"printed caption heads (printed_fact caption head)"},
	"describers":   {"descriptions in arguments of the author's own macros"},
	"@lbibitem":    {"bibliography entries"},
	"@makecaption": {"caption contexts", "printed caption heads"},
}

// HookFallback is one class the crash fallback switched off: the error that named it and the records lost.
type HookFallback struct {
	Class, Cause string
	Lost         []string
}

// maxHookFallbacks bounds the retries: one, with the failing class off (a second failure is not chased: a guard bug
// could otherwise switch off class after class and hide itself behind a "successful" export).
const maxHookFallbacks = 1

// buildWithHookFallback retries the collector build with the failing hook class switched off, at most
// maxHookFallbacks times. built is in strategy order.
func (p *Probe) buildWithHookFallback(built []BuildResult) []BuildResult {
	external := slices.Index(p.strategies(), "external")
	for range maxHookFallbacks {
		if external < 0 || built[external].Compiled || !p.ordinaryCompiled(built) {
			return built
		}
		class, cause := p.failingHookClass()
		if class == "" || p.hookSwitchedOff(class) {
			return built
		}
		lost := slices.Clone(hookRecords[class])
		if lost == nil {
			lost = []string{"the records of the hooks on \\" + class}
		}
		p.hookFallbacks = append(p.hookFallbacks, HookFallback{Class: class, Cause: cause, Lost: lost})
		fmt.Fprintf(os.Stderr, "engine: collector build failed in hook class %s (%s); building again without it\n", class, cause)
		for _, part := range []string{"working", "output"} {
			check(os.RemoveAll(filepath.Join(p.Directory, "external", part)))
		}
		built[external] = p.variant("external")
	}
	return built
}

func (p *Probe) hookSwitchedOff(class string) bool {
	return slices.ContainsFunc(p.hookFallbacks, func(entry HookFallback) bool { return entry.Class == class })
}

// ordinaryCompiled: the ordinary build compiled. A collector-only probe (ExternalOnly) has none: the breadcrumb
// alone, which only the collector's own code writes, lets it fall back.
func (p *Probe) ordinaryCompiled(built []BuildResult) bool {
	control := slices.Index(p.strategies(), "control")
	return control < 0 || built[control].Compiled
}

// failingHookClass is the class the collector build's output names last, with the error line before it. TeX's
// terminal output of each pass (pass-N.log, the latest first) is read, then the job's own logs (JOB.log): the
// breadcrumb goes to both, and either may be cut short when the run stops.
func (p *Probe) failingHookClass() (string, string) {
	for _, path := range hookLogs(filepath.Join(p.Directory, "external", "output")) {
		log := readLog(path)
		matches := hookClass.FindAllStringSubmatchIndex(log, -1)
		if len(matches) == 0 {
			continue
		}
		match := matches[len(matches)-1]
		return log[match[2]:match[3]], errorLine(log[:match[0]])
	}
	return "", ""
}

// hookLogs are the build's logs in reading order: the pass logs from the latest, then the other logs.
func hookLogs(output string) []string {
	logs, _ := filepath.Glob(filepath.Join(output, "*.log"))
	passes := []string{}
	others := []string{}
	for _, path := range logs {
		if strings.HasPrefix(filepath.Base(path), "pass-") {
			passes = append(passes, path)
		} else {
			others = append(others, path)
		}
	}
	slices.SortFunc(passes, func(a, b string) int { return passNumber(b) - passNumber(a) })
	slices.Sort(others)
	return append(passes, others...)
}

func passNumber(path string) int {
	var number int
	if _, err := fmt.Sscanf(filepath.Base(path), "pass-%d.log", &number); err != nil {
		return 0
	}
	return number
}

// errorLine is the last TeX error line ("! ...") before the breadcrumb, else the last line.
func errorLine(before string) string {
	lines := strings.Split(strings.TrimSpace(before), "\n")
	for _, line := range slices.Backward(lines) {
		if strings.HasPrefix(line, "! ") {
			return strings.TrimSpace(line)
		}
	}
	return strings.TrimSpace(lines[len(lines)-1])
}

// hookOffLine switches the fallback's classes off before the collector loads; "" without any.
func (p *Probe) hookOffLine() string {
	var line strings.Builder
	for _, entry := range p.hookFallbacks {
		fmt.Fprintf(&line, "\\expandafter\\def\\csname ltd@hookoff@%s\\endcsname{}\n", entry.Class)
	}
	return line.String()
}
