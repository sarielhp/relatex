package engine

import (
	"fmt"
	"slices"
	"strings"
)

const unsettledReason = "the auxiliary files still changed in LaTeX pass "

// startAfresh forgets what an earlier build of this strategy left unsettled: only the last build is delivered, and its files start the next
// conversion (a rejected seed, or a build without a compatibility layer it needs, comes before it).
func (p *Probe) startAfresh(b build) {
	if b.strategy != "external" {
		return
	}
	p.lock.Lock()
	defer p.lock.Unlock()
	p.unsettled = false
	p.degradations = slices.DeleteFunc(p.degradations, func(d Degradation) bool { return strings.HasPrefix(d.Reason, unsettledReason) })
}

// reportUnsettled says that the last pass still changed the files the next one would read, and which: a paper can write another value in
// each pass, without a word in its log. The PDF is that of the last pass, and its files are no start for the next build.
func (p *Probe) reportUnsettled(b build, previous, state map[string]string) {
	names := []string{}
	for name := range state {
		if previous[name] != state[name] {
			names = append(names, name)
		}
	}
	if b.strategy != "external" || previous == nil || len(names) == 0 {
		return
	}
	slices.Sort(names)
	p.unsettled = true
	p.addDegradation(Degradation{Layer: "engine", Level: "warning",
		Reason: fmt.Sprintf("%s%d: %s", unsettledReason, mostPasses, strings.Join(names[:min(len(names), 5)], ", ")),
		Effect: "numbers and references are those of the last pass"})
}
