package links

import "testing"

// \href{mailto:}{name@host} (third cohort 718) names no address: the link is malformed, and the
// conversion goes on with its text read plain.
func TestAnEmptyMailtoIsMalformed(t *testing.T) {
	reason, err := SafeHref("mailto:")
	if err != nil || reason != "Malformed external link: missing opaque part for mailto URL" {
		t.Fatalf("SafeHref(mailto:) = %q, %v", reason, err)
	}
	if reason, err := SafeHref("mailto:a@b.org"); err != nil || reason != "" {
		t.Fatalf("SafeHref(mailto:a@b.org) = %q, %v", reason, err)
	}
}

// A TeX escape in a link target is the character it escapes (25/rect_net's DOI, 2001-2\_9): the
// href is followed, not rejected as a malformed address.
func TestTargetHrefResolvesTeXEscapes(t *testing.T) {
	cases := map[string]string{
		`http://dx.doi.org/10.1007/978-1-4684-2001-2\_9`: "http://dx.doi.org/10.1007/978-1-4684-2001-2_9",
		`https://x.org/a\#b\%20c\&d\~e`:                  "https://x.org/a#b%20c&d~e",
		"https://x.org/plain":                            "https://x.org/plain",
	}
	for given, want := range cases {
		got := TargetHref(given)
		if got != want {
			t.Errorf("TargetHref(%q) = %q, want %q", given, got, want)
		}
		if reason, err := SafeHref(EncodedHref(got)); err != nil || reason != "" {
			t.Errorf("SafeHref(%q) = %q, %v", got, reason, err)
		}
	}
}

// An address without its scheme was no link on the page (papers3/0567, papers2/0476, papers3/0564).
func TestCompletedHrefGivesAnAddressItsScheme(t *testing.T) {
	for given, want := range map[string]string{
		"www.wolfgang-ehrhardt.de/Polylog.pdf": "http://www.wolfgang-ehrhardt.de/Polylog.pdf",
		"ann.author@example.org":               "mailto:ann.author@example.org",
		"10.1103/PhysRevMaterials.7.014201":    "https://doi.org/10.1103/PhysRevMaterials.7.014201",
		"doi:10.31649/2311-1429-219-2-9-113":   "https://doi.org/10.31649/2311-1429-219-2-9-113",
		"mailto://bob@example.org":             "mailto:bob@example.org",
		"http:mattgiguere.github.io/KFME":      "http://mattgiguere.github.io/KFME",
		"https:/example.org":                   "https://example.org",
		"mailto://host/path":                   "mailto://host/path",
		"http:notes":                           "http:notes",
		"https://www.example.org":              "https://www.example.org",
		"github.com/x":                         "http://github.com/x",
		"tensorflow.org":                       "http://tensorflow.org",
		"cs.ox.ac.uk/people/x.pdf":             "http://cs.ox.ac.uk/people/x.pdf",
		"code.py":                              "code.py",
		"figs/plot.pdf":                        "figs/plot.pdf",
		"../x.org/y":                           "../x.org/y",
		"numpy.polyfit":                        "numpy.polyfit",
		"www.pdf":                              "www.pdf",
		"notes@home":                           "notes@home",
		"10.5/x":                               "10.5/x",
		"mailto:a@b.org":                       "mailto:a@b.org",
	} {
		got := CompletedHref(given)
		if got != want {
			t.Errorf("CompletedHref(%q) = %q, want %q", given, got, want)
		}
		if reason, err := SafeHref(got); got != given && (err != nil || reason != "") {
			t.Errorf("%q is not safe: %q %v", got, reason, err)
		}
	}
}
