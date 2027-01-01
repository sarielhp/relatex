package pagetext

import "testing"

func TestAnAddressIsComparedWithoutWhatThePageCompletes(t *testing.T) {
	for given, want := range map[string]string{
		"10.1103/Phys.7":                 "10.1103/Phys.7",
		"https://doi.org/10.1103/Phys.7": "10.1103/Phys.7",
		"http://www.example.org/":        "www.example.org",
		" https://github.com/x_y":        "github.com/x_y",
		"mailto:a%40b.org":               "a@b.org",
		"https://doi.example.org/1":      "doi.example.org/1",
		"mailto://a@b.org":               "a@b.org",
		"doi:10.1103/Phys.7":             "10.1103/Phys.7",
		"http:example.org/x":             "example.org/x",
	} {
		if got := address(given); got != want {
			t.Errorf("address(%q) = %q, want %q", given, got, want)
		}
	}
}
