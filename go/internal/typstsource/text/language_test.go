package text

import "testing"

func TestTypstLanguageSplitsTheRegion(t *testing.T) {
	cases := map[string]string{"de": `lang: "de"`, "de-AT": `lang: "de", region: "AT"`, "grc": `lang: "grc"`}
	for tag, want := range cases {
		if got := TypstLanguage(tag); got != want {
			t.Errorf("TypstLanguage(%q) = %s; want %s", tag, got, want)
		}
	}
}
