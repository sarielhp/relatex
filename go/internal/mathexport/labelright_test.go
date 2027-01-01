package mathexport

import (
	"strings"
	"testing"
)

const labelledTable = `<math><mtable class="%s"><mtr><mtd intent=":equation-label"><mtext>(1)</mtext></mtd>` +
	`<mtd><mi>x</mi></mtd></mtr></mtable></math>`

func TestLabelsRightMovesNumberLastWithoutSpacer(t *testing.T) {
	for _, class := range []string{"eqnarray", "align", "gather*"} {
		root := ParseRaw(strings.Replace(labelledTable, "%s", class, 1))
		labelsRight(root)
		table := root.Elements()[0]
		row := table.Elements()[0]
		cells := row.Elements()
		if len(cells) != 2 || cells[1].Get("intent") != ":equation-label" || cells[0].Name != "mtd" {
			t.Fatalf("%s: expected 2 cells with number last and no spacer: %s", class, root.String())
		}
		if cells[0].Element(1) == nil || cells[0].Element(1).Name != "mi" {
			t.Fatalf("%s: first cell is not the formula: %s", class, root.String())
		}
		labelStyle := cells[1].Get("style")
		if strings.HasPrefix(labelStyle, ";") {
			t.Errorf("%s: label style has leading semicolon: %q", class, labelStyle)
		}
		if !strings.Contains(labelStyle, "text-align:right") ||
			!strings.Contains(labelStyle, "text-align:-webkit-right") ||
			!strings.Contains(table.Get("style"), "width:100%") {
			t.Errorf("%s: number not right-aligned or table not full width: %s", class, root.String())
		}
	}
}

func TestLabelsRightPreservesExistingStyle(t *testing.T) {
	source := `<math><mtable class="align" style="margin:0"><mtr>` +
		`<mtd intent=":equation-label" style="color:red"><mtext>(1)</mtext></mtd>` +
		`<mtd><mi>x</mi></mtd></mtr></mtable></math>`
	root := ParseRaw(source)
	labelsRight(root)
	table := root.Elements()[0]
	label := table.Elements()[0].Elements()[1]
	if got := table.Get("style"); got != "margin:0;width:100%" {
		t.Errorf("table style = %q, want %q", got, "margin:0;width:100%")
	}
	if got := label.Get("style"); !strings.HasPrefix(got, "color:red;text-align:right") {
		t.Errorf("label style = %q, want existing style preserved", got)
	}
}

func TestLabelsRightLeavesOtherTables(t *testing.T) {
	for _, source := range []string{
		`<math><mtable class="multline"><mtr><mtd><mi>y</mi></mtd><mtd><mi>x</mi></mtd></mtr></mtable></math>`,
		`<math><mtable><mtr><mtd intent=":equation-label"><mtext>(1)</mtext></mtd></mtr></mtable></math>`,
	} {
		root := ParseRaw(source)
		labelsRight(root)
		if root.String() != ParseRaw(source).String() {
			t.Errorf("changed: %s", root.String())
		}
	}
}

func TestBrowserHelpersAppendStyleWithoutOverwriting(t *testing.T) {
	source := `<math><mspace width="-3pt" style="color:blue"/>` +
		`<mpadded lspace="-2pt" style="opacity:0.5"><mi>x</mi></mpadded>` +
		`<mtable columnspacing="1em" style="margin:1em"><mtr><mtd style="color:green"><mi>a</mi></mtd><mtd><mi>b</mi></mtd></mtr></mtable>` +
		`<mover accent="true"><mi>x</mi><mo style="color:red">ˆ</mo></mover></math>`
	root := ParseRaw(source)
	applyVariant(root, "", false)
	elements := root.Elements()
	if got := elements[0].Get("style"); got != "color:blue;margin-inline-start:-3pt" {
		t.Errorf("mspace style = %q", got)
	}
	if got := elements[1].Get("style"); got != "opacity:0.5;position:relative;inset-inline-start:-2pt" {
		t.Errorf("mpadded style = %q", got)
	}
	if got := elements[2].Get("style"); got != "margin:1em;border-spacing:0" {
		t.Errorf("mtable style = %q", got)
	}
	cell := elements[2].Elements()[0].Elements()[0]
	if got := cell.Get("style"); !strings.HasPrefix(got, "color:green;text-align:center;text-align:-webkit-center") {
		t.Errorf("mtd style = %q", got)
	}
	accent := elements[3].Elements()[1]
	if got := accent.Get("style"); !strings.HasPrefix(got, "color:red;font-family:") {
		t.Errorf("accent style = %q", got)
	}
}

// The number of a multline stands on one of its lines; the cells before the others are empty and have lost their mark.
func TestLabelsRightOfMultline(t *testing.T) {
	root := ParseRaw(`<math><mtable class="multline"><mtr><mtd><mtext/></mtd><mtd columnalign="left"><mi>x</mi></mtd></mtr>` +
		`<mtr><mtd intent=":equation-label"><mtext>(1)</mtext></mtd><mtd columnalign="right"><mi>y</mi></mtd></mtr></mtable></math>`)
	labelsRight(root)
	table := root.Elements()[0]
	if got := table.Get("style"); got != "width:100%" {
		t.Errorf("table style = %q", got)
	}
	for index, want := range []string{"left", "right"} {
		cells := table.Elements()[index].Elements()
		if len(cells) != 2 || cells[0].Get("columnalign") != want {
			t.Errorf("line %d does not begin with its formula: %s", index+1, root.String())
		}
	}
}
