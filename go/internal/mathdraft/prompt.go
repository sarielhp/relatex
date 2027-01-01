package mathdraft

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/mathintent"
)

// PromptVersion names the instructions a math draft was made with (decision 207).
const PromptVersion = "math-draft-2"

// Prompt builds the one text-only user message asking about question q.
func Prompt(q Question) string {
	var b strings.Builder
	b.WriteString("You name the meaning of ambiguous parts of ONE formula from a paper, from a fixed list of concepts.\n")
	b.WriteString("You never write MathML, intent syntax or speech.\n\n")
	writeFormula(&b, q)
	writeCandidates(&b, q.Candidates)
	b.WriteString("CONTEXT (the formula is marked [[ ... ]]):\n" + q.Context + "\n\n")
	writeVocabulary(&b)
	b.WriteString("ANSWER:\nReturn exactly one JSON object and nothing else:\n")
	b.WriteString(`{"node":"<a candidate path>","suggestions":[{"concept":"<a vocabulary name, or plain, or unknown>",` +
		`"args":["<node path>",...],"confidence":"high|medium|low",` +
		`"evidence":"<a short quote copied from the TeX or CONTEXT above that supports this meaning>"}]}` + "\n")
	b.WriteString("Give one to three suggestions for that candidate, best first, each a different concept with its own evidence. " +
		"One is fine: add another only when the context leaves it possible, never to fill the list.\n")
	b.WriteString("args are the concept's argument node paths in order, relative to the candidate node " +
		"(child-index paths, for example \"0\" is its first child).\n")
	b.WriteString("Use confidence \"high\" only when the context states the meaning. " +
		"plain and unknown are answers of their own: give them as the only suggestion.\n")
	b.WriteString("Never suggest a concept the author rejected for that candidate.\n")
	return b.String()
}

// writeFormula writes the verified TeX, or the compact MathML when TeX is unavailable.
func writeFormula(b *strings.Builder, q Question) {
	if q.TeX != "" {
		b.WriteString("FORMULA TeX:\n" + q.TeX + "\n\n")
		return
	}
	b.WriteString("FORMULA: TeX unavailable. MathML:\n" + q.MathML + "\n\n")
}

// writeCandidates writes one line per candidate: path, kind, node text and the concepts the author
// rejected for it.
func writeCandidates(b *strings.Builder, candidates []Candidate) {
	b.WriteString("CANDIDATES:\n")
	for _, candidate := range candidates {
		fmt.Fprintf(b, "%s  %s  %s", candidate.Path, candidate.Kind, candidate.Text)
		if len(candidate.Rejected) > 0 {
			b.WriteString("  (rejected by the author: " + strings.Join(candidate.Rejected, ", ") + ")")
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
}

// writeVocabulary writes every concept from mathintent, then plain and unknown.
func writeVocabulary(b *strings.Builder) {
	b.WriteString("VOCABULARY (name, arity, description):\n")
	specs := append(mathintent.Vocabulary(), mathintent.Extended()...)
	for _, spec := range specs {
		fmt.Fprintf(b, "%s  %s  %s\n", spec.Name, arity(spec), spec.Fallback)
	}
	b.WriteString("plain  0  the structural reading is right (creates no draft)\n")
	b.WriteString("unknown  0  the context does not determine the meaning (creates no draft)\n\n")
}

// arity formats a concept's argument range as 1, 2, 2+ or 0-1.
func arity(spec mathintent.Spec) string {
	if spec.Max < 0 {
		return fmt.Sprintf("%d+", spec.Min)
	}
	if spec.Min == spec.Max {
		return strconv.Itoa(spec.Min)
	}
	return fmt.Sprintf("%d-%d", spec.Min, spec.Max)
}
