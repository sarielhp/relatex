package fontmodel

import (
	"errors"
	"testing"
)

func TestVPLNumber(t *testing.T) {
	cases := map[[2]string]int64{{"C", "A"}: 65, {"O", "101"}: 65, {"D", "65"}: 65, {"H", "41"}: 65}
	for input, want := range cases {
		if got, err := ParseVPLNumber(input[0], input[1]); err != nil || got != want {
			t.Errorf("ParseVPLNumber(%q, %q) = %d, %v, want %d", input[0], input[1], got, err, want)
		}
	}
	if _, err := ParseVPLNumber("D", "256"); !errors.Is(err, fontError("Unsupported virtual font slot")) {
		t.Errorf("slot 256: %v", err)
	}
	if _, err := ParseVPLNumber("O", "9"); !errors.Is(err, fontError("Malformed virtual font slot")) {
		t.Errorf("octal 9: %v", err)
	}
}
