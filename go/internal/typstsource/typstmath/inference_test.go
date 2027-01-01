package typstmath

import (
	"strings"
	"testing"
	"time"
)

func proofLine(x, foot, width string) string { return placedRule(x, foot, width, "0.4", black) }

func proofTree(entries ...string) string {
	return `<math><mpadded depth="20pt" height="40pt" width="200pt"><mrow>` + strings.Join(entries, "") + `</mrow></mpadded></math>`
}

func name(x, y, text string) string { return placed(x, y, "<mtext>"+text+"</mtext>") }

// A rule of inference is a fraction with its names beside the line, and a tree of them fractions in fractions (papers/0229).
func TestProofTreesAreFractions(t *testing.T) {
	premises := placed("30", "13", "<mi>A</mi>") + placed("60", "13", "<mi>B</mi>")
	convertMathml(t, proofTree(premises, proofLine("28", "8", "50"), placed("45", "0", "<mi>C</mi>")),
		`display(frac(display(A quad B), display(C)))`)
	convertMathml(t, proofTree(premises, name("10", "7", "cut"), proofLine("28", "8", "50"), name("81", "7", "r"), placed("45", "0", "<mi>C</mi>")),
		`display("cut" thin frac(display(A quad B), display(C)) thin "r")`)
	// Two rules beside one another over a third, each with the name next to it.
	convertMathml(t, proofTree(placed("30", "26", "<mi>A</mi>"), proofLine("28", "21", "12"), name("43", "20", "l"), placed("30", "13", "<mi>B</mi>"),
		placed("90", "26", "<mi>D</mi>"), name("70", "20", "r"), proofLine("88", "21", "12"), placed("90", "13", "<mi>E</mi>"),
		proofLine("28", "8", "72"), placed("60", "0", "<mi>C</mi>")),
		`display(frac(display(frac(display(A), display(B)) thin "l" quad "r" thin frac(display(D), display(E))), display(C)))`)
	// An axiom has nothing over its line; the brackets of an assumption stand close to it.
	convertMathml(t, proofTree(proofLine("28", "8", "20"), placed("30", "0", "<mi>C</mi>")), `display(frac("", display(C)))`)
	convertMathml(t, proofTree(name("30", "13", "["), placed("33", "13", "<mi>A</mi>"), name("41", "13", "]"), proofLine("28", "8", "20"), placed("33", "0", "<mi>C</mi>")),
		`display(frac(display("[" A "]"), display(C)))`)
}

// A tree of more lines than three, or with a double line, keeps the places TeX gave its parts: as fractions every line would be as wide as
// all that stands on it, names too (papers/0229).
func TestTallProofTreesAreDrawn(t *testing.T) {
	step := func(foot, baseline string) string {
		return proofLine("28", foot, "50") + placed("45", baseline, "<mi>C</mi>")
	}
	tall := proofTree(placed("45", "52", "<mi>A</mi>"), step("47", "39"), step("34", "26"), step("21", "13"), step("8", "0"),
		placed("10", "7", `<mstyle mathsize="50%"><mi>I</mi></mstyle>`))
	double := proofTree(placed("45", "13", "<mi>A</mi>"), proofLine("28", "10", "50"), step("8", "0"))
	for lines, tree := range map[int]string{4: tall, 2: double} {
		writer := new(MathWriter)
		got := writer.Convert(tree)
		if strings.Contains(got, "frac") || strings.Count(got, "rect(") != lines || writer.TakeLost() != "" {
			t.Errorf("%d lines: %s", lines, got)
		}
	}
	if got := new(MathWriter).Convert(tall); !strings.Contains(got, "text(size: 0.5em, $I$)") {
		t.Errorf("the name's size: %s", got)
	}
}

// Two rows over one line, or two entries under it, are a table.
func TestTablesWithALineAreNoTrees(t *testing.T) {
	sum := placed("20", "26", "<mn>12</mn>") + placed("20", "13", "<mn>3</mn>") + proofLine("10", "8", "30") + placed("20", "0", "<mn>15</mn>")
	for _, stack := range []string{proofTree(sum), proofTree(twoRows(), across("4", "200"))} {
		if got := new(MathWriter).Convert(stack); strings.Contains(got, "frac") {
			t.Errorf("written as %s", got)
		}
	}
}

func TestStacksInStacksAreWrittenOnce(t *testing.T) {
	stack := "<mi>x</mi>"
	for range 25 {
		stack = `<mpadded depth="20pt" height="40pt" width="40pt"><mrow>` + placed("5", "20", stack) + placed("5", "10", "<mi>a</mi>") + across("4", "20") +
			placed("5", "-6", "<mi>b</mi>") + `</mrow></mpadded>`
	}
	started := time.Now()
	new(MathWriter).Convert("<math>" + stack + "</math>")
	if took := time.Since(started); took > 5*time.Second {
		t.Errorf("took %v", took)
	}
}
