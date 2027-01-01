package mathml

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The collector and the converter have the same pairs, and each sign stands in one.
func TestMirroredSigns(t *testing.T) {
	source, err := os.ReadFile("../../../tex/relatex-external-boxes.lua")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`(?s)local PAIRS = '(.*?)'\s*\.\. '(.*?)'`).FindSubmatch(source)
	if found == nil || string(found[1])+string(found[2]) != mirrorPairs {
		t.Fatalf("the collector has other pairs: %s", found)
	}
	for _, sign := range mirrorPairs {
		if strings.Count(mirrorPairs, string(sign)) != 1 || Mirrored(Mirrored(string(sign))) != string(sign) || Mirrored(string(sign)) == string(sign) {
			t.Errorf("%c", sign)
		}
	}
	for sign, image := range map[string]string{"∈": "∋", "∌": "∉", "R": "R", "=": "=", "ab": "ab"} {
		if got := Mirrored(sign); got != image {
			t.Errorf("%s: %s", sign, got)
		}
	}
}
