package macroreport

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Trial builds the paper with some of its files replaced and says how the result differs from the original; "" when it
// does not.
type Trial func(files map[string]string) (difference string, err error)

// PDFChanges is in the reason of every macro that stays because a build showed that it has to.
const PDFChanges = "the PDF changes"

// Careful is no macro: among those to keep, it asks for a copy that stays closer to the paper, see Rewritten.Closer.
const Careful = "{}"

// Proven is a rewriting whose pages are those of the original.
type Proven struct {
	Rewritten
	Trials int
}

// Prove rewrites the paper and has the result built. Where it differs, it looks for the macro that makes the
// difference by halving, leaves that one in the paper, and goes on with the others.
// The suspects go first, all together. After mostTrials builds the macros
// not yet shown to be harmless stay too. ok is false when even the paper without any change differs.
func Prove(rewrite func(keep map[string]string) Rewritten, try Trial, mostTrials int, progress func(string)) (proven Proven, ok bool, err error) {
	all := rewrite(nil)
	p := &prover{rewrite: rewrite, try: try, names: all.touched(), keep: map[string]string{}, most: mostTrials}
	if len(p.names) == 0 {
		return Proven{Rewritten: all}, true, nil
	}
	for {
		result, difference, failed := p.prefix(len(p.names))
		if failed != nil || difference == "" {
			return Proven{result, p.trials}, failed == nil, failed
		}
		progress(difference)
		if all.Closer && p.keep[Careful] == "" {
			p.keep[Careful] = PDFChanges
			progress("now closer to the paper: with braces and \\xspace where they may print something")
			continue
		}
		if len(all.Suspects) > 0 { // one build may spare a long search
			maps.Copy(p.keep, all.Suspects)
			progress("these stay: " + strings.Join(sorted(all.Suspects), ", "))
			all.Suspects = nil
			continue
		}
		if name := p.named(difference); name != "" {
			p.keep[name] = PDFChanges + " without it: " + difference
			progress(`\` + name + " stays")
			continue
		}
		found, difference, failed := p.search(difference)
		switch {
		case failed != nil:
			return Proven{}, false, failed
		case p.trials >= p.most:
			return p.settle()
		}
		if found == 0 { // nothing is known to be harmless yet: is the paper as it is?
			if _, here, failed := p.prefix(0); failed != nil || here != "" {
				return Proven{Trials: p.trials}, false, failed
			}
		}
		p.keep[p.names[found]] = PDFChanges + " without it: " + difference
		progress(`\` + strings.TrimPrefix(p.names[found], `\`) + " stays")
	}
}

var commandName = regexp.MustCompile(`\\([\p{L}@]+)`)

// named is the macro that LaTeX's message is about, \x in "Command \x already defined": trying it costs one build, the search many.
func (p *prover) named(difference string) string {
	for _, found := range slices.Backward(commandName.FindAllStringSubmatch(difference, -1)) { // an undefined name ends the line LaTeX shows
		if name := found[1]; slices.Contains(p.names, name) && p.keep[name] == "" {
			return name
		}
	}
	return ""
}

// touched are the macros the rewriting replaced or removed, in order.
func (r Rewritten) touched() []string {
	names := append(sorted(r.Replaced), r.Removed...)
	slices.Sort(names)
	return slices.Compact(names)
}

type prover struct {
	rewrite func(map[string]string) Rewritten
	try     Trial
	names   []string
	keep    map[string]string
	good    int // the macros before it are harmless together
	trials  int
	most    int
}

// search halves the macros not known to be harmless until one is left, and says what it changes.
func (p *prover) search(difference string) (found int, what string, err error) {
	bad := len(p.names)
	for bad-p.good > 1 && p.trials < p.most {
		middle := (p.good + bad) / 2
		_, here, failed := p.prefix(middle)
		if failed != nil {
			return 0, "", failed
		}
		if here == "" {
			p.good = middle
		} else {
			bad, difference = middle, here
		}
	}
	return bad - 1, difference, nil
}

// untested marks the macros left alone in a trial.
const untested = "not tested"

// prefix tries the paper with only the first count macros written out.
func (p *prover) prefix(count int) (Rewritten, string, error) {
	keep := map[string]string{}
	for _, name := range p.names[count:] {
		keep[name] = untested
	}
	maps.Copy(keep, p.keep)
	result := p.rewrite(keep)
	p.trials++
	difference, err := p.try(result.Files)
	return result, difference, err
}

// settle ends the search with the macros known to be harmless.
func (p *prover) settle() (Proven, bool, error) {
	for _, name := range p.names[p.good:] {
		if p.keep[name] == "" {
			p.keep[name] = "the search for what changes the PDF ended before it"
		}
	}
	result, difference, err := p.prefix(p.good)
	return Proven{result, p.trials}, err == nil && difference == "", err
}
