package mathsource

import (
	"strings"
	"testing"
)

func spansOf(text string, textMacros ...string) []*Span {
	return NewSourceText(text, textMacros).Spans
}

// scalarSlice is the substring covering the Unicode scalar range [start, stop).
func scalarSlice(text string, start, stop int) string {
	return string([]rune(text)[start:stop])
}

func TestSourceTextFindsTheMathSpans(t *testing.T) {
	text := "a $x$ b $$y$$ c \\(z\\) d \\[w\\] e \\alpha\n" +
		"% $commented$ and \\$9 and \\verb|$no$|\n" +
		"$\\text{if $x$}$ \\begin{equation}q\\end{equation} \\mymacro"
	spans := spansOf(text, "mymacro")
	want := [][3]string{
		{"inline", "", "x"},
		{"display", "", "y"},
		{"inline", "", "z"},
		{"display", "", "w"},
		{"inline", "", `\text{if $x$}`},
		{"environment", "equation", "q"},
		{"inline", "", `\mymacro`},
	}
	if len(spans) != len(want) {
		t.Fatalf("spans = %d, want %d: %+v", len(spans), len(want), spans)
	}
	for index, span := range spans {
		if span.Form != want[index][0] || span.Environment != want[index][1] || span.Body != want[index][2] {
			t.Errorf("span %d = %+v, want %v", index, span, want[index])
		}
		if covered := scalarSlice(text, span.Start, span.Stop); !strings.Contains(covered, want[index][2]) {
			t.Errorf("span %d covers %q, which does not hold %q", index, covered, want[index][2])
		}
	}
}

func TestSourceTextSpansReportLinesAndBodies(t *testing.T) {
	text := "one\ntwo $a +\n b$ three\n\\begin{align}\nc &= d \\\\[2pt]\ne &= f\n\\end{align}\n"
	spans := spansOf(text)
	if len(spans) != 2 {
		t.Fatalf("spans = %+v, want an inline and an environment span", spans)
	}
	if span := spans[0]; span.Form != "inline" || span.Line != 2 || span.EndLine != 3 || span.Body != "a +\n b" {
		t.Errorf("inline span = %+v", span)
	}
	if span := spans[1]; span.Form != "environment" || span.Environment != "align" ||
		span.Line != 4 || span.EndLine != 7 || span.Body != "\nc &= d \\\\[2pt]\ne &= f\n" {
		t.Errorf("align span = %+v", span)
	}
}

func TestSourceTextKeepsUnclosedMathOutOfTheSpans(t *testing.T) {
	for _, text := range []string{"$abc", "\\[abc", "$$abc", "\\begin{equation}abc", "\\verb|x",
		"\\begin{verbatim}abc", "\\(", "\\begin"} {
		if spans := spansOf(text); len(spans) != 0 {
			t.Errorf("%q: spans = %+v, want none", text, spans)
		}
	}
	if spans := spansOf("\\begin{verbatim}$x$\\end{verbatim}$y$"); len(spans) != 1 || spans[0].Body != "y" {
		t.Errorf("verbatim spans = %+v, want only $y$", spans)
	}
}

func checkRows(t *testing.T, text string, want ...string) {
	t.Helper()
	rows := RowSpans(text, spansOf(text)[0])
	if len(rows) != len(want) {
		t.Fatalf("%q: rows = %v, want %q", text, rows, want)
	}
	for index, row := range rows {
		if got := scalarSlice(text, row[0], row[1]); got != want[index] {
			t.Errorf("%q: row %d = %q, want %q", text, index, got, want[index])
		}
	}
}

func TestRowSpansLocateTheRowsOfMultiRowDisplays(t *testing.T) {
	checkRows(t, "x \\begin{align}\na &= b \\\\\nc &= d\n\\end{align} y", "a &= b", "c &= d")
	checkRows(t, "\\begin{gather*}\nα \\\\ β\n\\end{gather*}", "α", "β")
	// \begin{alignat}{n}: the column count is not part of the first row.
	checkRows(t, "\\begin{alignat}{2}\na &= b \\\\ c &= d\n\\end{alignat}", "a &= b", "c &= d")
	checkRows(t, "\\begin{alignat*}{2} {x} \\\\ y \\end{alignat*}", "{x}", "y")
}

func TestRowSpansRefuseOtherSpans(t *testing.T) {
	text := "a $x$ b"
	for _, span := range []*Span{
		spansOf(text)[0],
		{Form: "environment", Environment: "equation", Body: "x"},
		{Form: "environment", Environment: "align"},
		{Form: "environment", Environment: "align", Body: "zzz", Start: 0, Stop: len(text)},
		{Form: "environment", Environment: "align", Body: "x", Start: -1},
		{Form: "environment", Environment: "align", Body: "x", Start: len(text), Stop: 0},
	} {
		if rows := RowSpans(text, span); rows != nil {
			t.Errorf("RowSpans(%q, %+v) = %v, want nil", text, span, rows)
		}
	}
}

func TestColumnArgumentIsTheLeadingGroup(t *testing.T) {
	for _, test := range []struct{ body, want string }{
		{"{2} rest", "{2}"},
		{" \n{2} rest", " \n{2}"},
		{"rest", ""},
		{"{2 rest", ""},
	} {
		if got := columnArgument(test.body); got != test.want {
			t.Errorf("columnArgument(%q) = %q, want %q", test.body, got, test.want)
		}
	}
}

func TestBodyRangeLocatesTheBodyInsideTheDelimiters(t *testing.T) {
	text := "a $x$ b $$y z$$ c \\(w\\)"
	want := []string{"x", "y z", "w"}
	spans := spansOf(text)
	if len(spans) != len(want) {
		t.Fatalf("spans = %+v, want %d", spans, len(want))
	}
	for index, span := range spans {
		start, stop, ok := BodyRange(text, span)
		if !ok || scalarSlice(text, start, stop) != want[index] {
			t.Errorf("BodyRange(%+v) = %d, %d, %t, want %q", span, start, stop, ok, want[index])
		}
	}
	multi := "αβ $γδ$"
	if start, stop, ok := BodyRange(multi, spansOf(multi)[0]); !ok || start != 4 || stop != 6 {
		t.Errorf("BodyRange(%q) = %d, %d, %t, want 4, 6, true", multi, start, stop, ok)
	}
	for _, span := range []*Span{
		{Form: "inline"},
		{Form: "inline", Body: "zzz", Start: 0, Stop: len(text)},
		{Form: "inline", Body: "x", Start: -1},
		{Form: "inline", Body: "x", Start: 3, Stop: 1},
	} {
		if _, _, ok := BodyRange(text, span); ok {
			t.Errorf("BodyRange(%+v) found a body it should not", span)
		}
	}
}

func TestSourceTextCountsNestedEnvironmentsAndComments(t *testing.T) {
	text := "\\begin{align}a\\begin{align}b\\end{align}c % \\end{align}\nd\\end{align}"
	spans := spansOf(text)
	if len(spans) != 1 || spans[0].Body != "a\\begin{align}b\\end{align}c % \\end{align}\nd" {
		t.Errorf("nested spans = %+v", spans)
	}
}
