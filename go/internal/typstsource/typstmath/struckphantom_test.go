package typstmath

import (
	"strings"
	"testing"
)

// struckBar is \pmb{\overline{\phantom{a}}} as LuaMML writes it: three copies, each pulled back.
func struckBar() string {
	copyOf := `<mpadded width="0pt"><mstyle><mover><mspace width="5.266pt"/><mo>‾</mo></mover></mstyle></mpadded>`
	back := `<mspace width="-5.266pt"/><mspace width="0.022em"/>`
	return `<mrow><mspace width="-0.044em"/>` + copyOf + back + copyOf + back + copyOf + `</mrow><mspace width="-0.542em"/>`
}

// papers6/0519's \fcom{a}: the heavy bar stands over the letter, not beside it.
func TestStruckPhantomBarAccentsTheLetter(t *testing.T) {
	got := (&MathWriter{}).Convert(`<math>` + struckBar() + `<mi>a</mi><mo>=</mo></math>`)
	if !strings.Contains(got, "overline(a)") || strings.Contains(got, "overline(thick)") {
		t.Errorf("math = %q", got)
	}
}

// A bar pulled back over several nodes has no one base: it is left as it was.
func TestStruckPhantomBarDoesNotTakeAFence(t *testing.T) {
	got := (&MathWriter{}).Convert(`<math>` + struckBar() + `<mo>‖</mo><mi>x</mi><mo>‖</mo></math>`)
	if strings.Contains(got, "overline(‖)") || strings.Contains(got, "overline(||)") {
		t.Errorf("math = %q", got)
	}
}
