package accessibility

import "testing"

func TestFormulaItemsRequireTextAlternative(t *testing.T) {
	page := `<math id="missing"></math><math id='blank' alttext='   '></math>
<math data-id="other" id = 'silent' alttext="&#8203;"></math>
<math data-id="not-an-id" data-alttext="x = 1"></math>
<math title="x > 0 alttext='fake'" id="real"></math>
<math title='x < y' id="left&amp;right"></math><math alttext="a < b"></math>
<math title="literal <math id='phantom'>" alttext="n"></math>
<math id="partial" alttext="unfinished></math>
<math id="duplicate" alttext="" alttext="x"></math>
<math alttext = 'x > 0'></math><math alttext="+"></math>
<math alttext="&#x221e;"></math><math-example id="skip"></math-example>`
	got := formulaItems([]byte(page))
	want := []string{"missing", "blank", "silent", "", "real", "left&amp;right", "partial", "duplicate"}
	if len(got) != len(want) {
		t.Fatalf("got %d gaps, want %d: %v", len(got), len(want), got)
	}
	for i, id := range want {
		if got[i].Kind != ItemFormula || got[i].IDString != id {
			t.Errorf("gap %d = %v, want formula %q", i, got[i], id)
		}
	}
}
