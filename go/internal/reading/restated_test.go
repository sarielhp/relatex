package reading

import "testing"

// A restated assumption (\begin{assp}{\ref*{ass:1}{$^*$}}, arXiv hunt 2307.15863) records the
// unexpanded number "\ref *{ass:1}{$^*$} ": it prints the number of the label it names, then the rest.
// An unknown label, a chain of restated numbers and an ordinary number stay as recorded.
func TestRestatedNumberIsTheNamedLabelsNumberThenTheRest(t *testing.T) {
	numbers := map[any]string{"ass:1": "1", "chain": `\ref *{ass:1}{$^*$} `}
	for number, want := range map[string]string{
		`\ref *{ass:1}{$^*$} `: `1{$^*$} `, `\ref*{ass:1}$^*$`: `1$^*$`, `\ref *{missing}{$^*$}`: `\ref *{missing}{$^*$}`,
		`\ref *{chain}{$^*$}`: `\ref *{chain}{$^*$}`, "3.1": "3.1",
	} {
		got := expandRestatedNumber(&LabelRecord{Number: number}, numbers).Number
		if got != want {
			t.Errorf("%q: %q, want %q", number, got, want)
		}
	}
	if got := referenceNumber(`1{$^*$} `); got == nil || *got != "1*" {
		t.Errorf("the expanded number prints %v, want 1*", got)
	}
}
