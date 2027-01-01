package mathexport

import (
	"slices"
	"strings"
	"testing"
)

func TestWhatATildeSays(t *testing.T) {
	const x, sign, normal, two = `<mi>𝑥</mi>`, `<mo>∼</mo>`, `<mi>𝒩</mi><mo>(</mo><mn>0</mn><mo>,</mo><mn>1</mn><mo>)</mo>`, `<msub><mo>∼</mo><mn>2</mn></msub>`
	const marked = `<mover><mo>∼</mo><mi>iid</mi></mover>`
	data := `<msub><mi>𝑝</mi>` + letters("data") + `</msub>`
	for form, want := range map[string]string{
		x + sign + `<mi>𝑦</mi>`:                                similarSign,
		x + two + `<mi>𝑦</mi>`:                                 similarSign,
		x + marked + normal:                                    drawnFrom,
		x + marked + `<mi>𝑦</mi>`:                              drawnFrom,
		x + sign + data:                                        tildeSign,
		sign + `<mi>𝑝</mi>`:                                    tildeSign,
		sign + `<msup>` + x + `<mn>3</mn></msup>`:              similarSign,
		`<mo>(</mo>` + x + `<mo>,</mo>` + sign + `<mo>)</mo>`:  tildeSign,
		`<mo>(</mo>` + x + `<mo>/</mo><mi>∼</mi><mo>)</mo>`:    tildeSign,
		x + `<mo>/</mo><mi>∼</mi><mo>→</mo><mi>𝑌</mi>`:         tildeSign,
		x + `<mo>/</mo><mrow>` + two + `</mrow><mo>+</mo>` + x: tildeSign,
	} {
		root := ParseRaw("<math><mrow>" + form + "</mrow></math>")
		heardWhole(root)
		got := ""
		for _, node := range withSelf(root) {
			if markSign(node) == "∼" {
				got = node.Get("intent")
			}
		}
		if got != want {
			t.Errorf("%s: %q, want %q", form, got, want)
		}
	}
}

func TestTheLastBarOfALengthIsNoLabelledLine(t *testing.T) {
	const bar, closing = `<mo stretchy="false">|</mo>`, `<msubsup><mo stretchy="false">|</mo><mi>𝑝</mi><mo>∗</mo></msubsup>`
	const plain = `<msub><mo stretchy="false">|</mo><mi>𝑎</mi></msub>`
	for form, want := range map[string]bool{
		`<mi>𝑢</mi>` + closing:                                              true,
		bar + `<mi>𝑥</mi>` + closing:                                        false,
		bar + `<mi>𝑥</mi>` + plain + `<mi>𝑢</mi>` + closing:                 true,
		`<mi>𝑓</mi>` + plain + `<mo>+</mo><mi>𝑢</mi>` + closing:             true,
		bar + `<mi>𝑥</mi>` + bar + `<mo>+</mo><mi>𝑢</mi>` + closing:         true,
		`<mo>|</mo><mo>(</mo><mi>𝑢</mi>` + closing + `<mo>)</mo><mo>|</mo>`: true,
	} {
		root := ParseRaw("<math><mrow>" + form + "</mrow></math>")
		row := root.Elements()[0]
		nameLabelledFences(row)
		got := slices.ContainsFunc(withSelf(row), func(node *Node) bool { return strings.HasPrefix(node.Get("intent"), "_(_vertical,_line,_sub") })
		if got != want {
			t.Errorf("%s: %v, want %v", form, got, want)
		}
	}
}

// s | y ∼ 𝒩(y, 1) was heard as "s divides y" (papers4/1003).
func TestABarBeforeADistributionIsACondition(t *testing.T) {
	const (
		normal = `<mi>𝑦</mi><mo>∼</mo><mi>𝒩</mi><mo>(</mo><mi>𝑦</mi><mo>,</mo><mn>1</mn><mo>)</mo>`
		bar    = `<mo>|</mo>`
	)
	for form, want := range map[string]string{
		`<mi>𝑠</mi>` + bar + normal: conditionBar,
		`<mo>(</mo><mi>𝑠</mi><mo>)</mo>` + bar + `<mi>𝑥</mi><mo>,</mo>` + normal: conditionBar,
		`<mi>𝑑</mi>` + bar + `<mi>𝑛</mi><mo>=</mo>` + normal:                     "",
		`<mi>𝑑</mi>` + bar + `<mi>𝑛</mi><mo>∼</mo><mi>𝑚</mi>`:                    "",
		bar + normal: "",
	} {
		root := ParseRaw("<math><mrow>" + form + "</mrow></math>")
		for _, node := range withSelf(root) {
			if signOf(node) == "|" {
				if got := signName(node); got != want {
					t.Errorf("%s: %q, want %q", form, got, want)
				}
			}
		}
	}
}

func TestADivisorInAListWithIndependence(t *testing.T) {
	const start = `<mi>𝑋</mi><mo>⫫</mo><mi>𝑌</mi>`
	for form, want := range map[string]string{
		start + `<mo>|</mo><mi>𝑍</mi>`:                          conditionBar,
		start + `<mo>,</mo><mi>𝑍</mi><mo>|</mo><mi>𝑊</mi>`:      conditionBar,
		start + `<mo>,</mo><mi>𝑑</mi><mo>∣</mo><mi>𝑛</mi>`:      "",
		`<mi>𝑎</mi><mo>,</mo>` + start + `<mo>|</mo><mi>𝑧</mi>`: conditionBar,
	} {
		root := ParseRaw("<math><mrow>" + form + "</mrow></math>")
		for _, node := range withSelf(root) {
			if among(signOf(node), "|∣") {
				if got := signName(node); got != want {
					t.Errorf("%s: %q, want %q", form, got, want)
				}
			}
		}
	}
}
