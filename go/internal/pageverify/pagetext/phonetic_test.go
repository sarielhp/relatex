// suite: unit
package pagetext

import "testing"

func TestPhoneticLettersAreReadAsPrinted(t *testing.T) {
	for _, test := range [][3]string{{"TeX-tipa10", "Q", "ʕ"}, {"LASY10", "2", "□"}, {"LASYB10", "2", "□"}, {"CMR10", "2", "2"}, {"TeX-tipa8", "@", "ə"}, {"TeX-tipa10", "n", "n"}, {"TeX-tipa10", "SS", "ƿ"}, {"wsuipa10", "Q", "Q"}, {"TeX-xipa10", "ù", "ʂ"}, {"TeX-tipa10", "ŋ", "ŋ"}, {"LMRoman10-Regular", "Q", "Q"}} {
		if got := phonetic(test[0], test[1]); got != test[2] {
			t.Errorf("%s in %s: %s, want %s", test[1], test[0], got, test[2])
		}
	}
}
