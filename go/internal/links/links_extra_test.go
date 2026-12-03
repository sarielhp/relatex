package links

import (
	"strings"
	"testing"
)

// headerWithLinks is a stream header declaring the external-links extension.
func headerWithLinks() map[string]any {
	return map[string]any{
		"protocol":   "0.6",
		"adapter":    "external",
		"extensions": []any{"external-links-0.1"},
	}
}

// linkRow is one hyperref execution record as the collector prints it.
func linkRow(link int64, href string) map[string]any {
	return map[string]any{
		"href":   href,
		"kind":   "external_link",
		"link":   link,
		"seq":    int64(1),
		"source": "hyperref-execution",
		"type":   "definition",
	}
}

// failureOf runs fn and returns the error message it raised, or "" when it did not fail.
func failureOf(fn func()) (message string) {
	defer func() {
		if recovered, ok := recover().(interface{ Error() string }); ok && recovered != nil {
			message = recovered.Error()
		}
	}()
	fn()
	return ""
}

// A definition row is copied with its target percent-encoded, and its surrounding spaces dropped.
func TestDefinitionsCopiesAndEncodesHref(t *testing.T) {
	got := Definitions([]map[string]any{linkRow(7, " https://example.org/a[b] ")})
	if len(got) != 1 {
		t.Fatalf("Definitions returned %d links, want 1", len(got))
	}
	row := got[7]
	if row["href"] != "https://example.org/a%5Bb%5D" {
		t.Errorf("href = %v, want the trimmed, encoded target", row["href"])
	}
	if _, marked := row["unsupported"]; marked {
		t.Errorf("a https target is followable, got unsupported = %v", row["unsupported"])
	}
	if row["source"] != "hyperref-execution" || row["seq"] != int64(1) {
		t.Errorf("the copied row keeps its fields, got %v", row)
	}
}

// A target with no scheme is kept and marked with the reason no reader can follow it.
func TestDefinitionsMarksUnsupportedTargets(t *testing.T) {
	got := Definitions([]map[string]any{linkRow(1, "github.com/x")})
	if got[1]["unsupported"] != "Unsupported external link scheme or target" {
		t.Errorf("unsupported = %v, want the no-scheme reason", got[1]["unsupported"])
	}
}

// A malformed or duplicate execution row is refused, never silently dropped.
func TestDefinitionsRefusesMalformedRows(t *testing.T) {
	cases := map[string]func() map[string]any{
		"missing key": func() map[string]any {
			row := linkRow(1, "https://example.org/")
			delete(row, "seq")
			return row
		},
		"foreign source": func() map[string]any {
			row := linkRow(1, "https://example.org/")
			row["source"] = "elsewhere"
			return row
		},
		"non-integer link": func() map[string]any {
			row := linkRow(1, "https://example.org/")
			row["link"] = "1"
			return row
		},
		"non-positive link": func() map[string]any {
			return linkRow(0, "https://example.org/")
		},
		"non-string href": func() map[string]any {
			row := linkRow(1, "https://example.org/")
			row["href"] = int64(1)
			return row
		},
		"duplicate link": func() map[string]any {
			return linkRow(1, "https://example.org/")
		},
	}
	for name, row := range cases {
		t.Run(name, func(t *testing.T) {
			rows := []map[string]any{row()}
			if name == "duplicate link" {
				rows = append(rows, row())
			}
			message := failureOf(func() { Definitions(rows) })
			if message == "" {
				t.Fatalf("%s: Definitions did not fail", name)
			}
			if name == "non-string href" {
				if !strings.Contains(message, "expected a string") {
					t.Errorf("message = %q, want the href type failure", message)
				}
				return
			}
			if message != "Malformed or duplicate external-link execution" {
				t.Errorf("message = %q, want the malformed-row failure", message)
			}
		})
	}
}

// Spaces, tabs and DEL inside a target are percent-encoded byte by byte.
func TestEncodedHrefPercentEncodesUnsafeBytes(t *testing.T) {
	cases := map[string]string{
		"a b":    "a%20b",
		"a\tb":   "a%09b",
		"a\x7fb": "a%7Fb",
		"a[b]/c": "a[b]/c",
		"plain":  "plain",
	}
	for given, want := range cases {
		if got := EncodedHref(given); got != want {
			t.Errorf("EncodedHref(%q) = %q, want %q", given, got, want)
		}
	}
}

// SafeHref names why a link cannot be followed, and leaves a followable one unmarked.
func TestSafeHrefReasons(t *testing.T) {
	cases := map[string]string{
		"https://example.org/x":      "",
		"http://example.org/x":       "",
		"https://example.org/a b":    "Unsafe external link characters",
		"ftp://example.org/x":        "Unsupported external link scheme or target",
		"https://user@example.org/x": "Unsupported external link scheme or target",
		"mailto:a@b.org":             "",
		"mailto:a@":                  "Malformed external link: unrecognised opaque part for mailtoURL: a@",
		"https://example.org/\x80":   "Malformed external link: URI must be ascii only ",
	}
	for href, want := range cases {
		got, err := SafeHref(href)
		if err != nil {
			t.Errorf("SafeHref(%q) errored: %v", href, err)
			continue
		}
		if want == "" && got != "" {
			t.Errorf("SafeHref(%q) = %q, want followable", href, got)
			continue
		}
		if !strings.HasPrefix(got, want) {
			t.Errorf("SafeHref(%q) = %q, want %q", href, got, want)
		}
	}
}

// Catalog requires the declared extension before it hands out definitions.
func TestCatalogRequiresDeclaredExtension(t *testing.T) {
	records := []map[string]any{headerWithLinks(), linkRow(3, "https://example.org/x")}
	if got := Catalog(records); len(got) != 1 || got[3]["href"] != "https://example.org/x" {
		t.Errorf("Catalog = %v, want link 3 to example.org", got)
	}
	undeclared := []map[string]any{
		{"protocol": "0.6", "adapter": "external"},
		linkRow(3, "https://example.org/x"),
	}
	message := failureOf(func() { Catalog(undeclared) })
	if message != "External links require their declared extension" {
		t.Errorf("message = %q, want the extension failure", message)
	}
	if got := Catalog(nil); len(got) != 0 {
		t.Errorf("Catalog(nil) = %v, want no links", got)
	}
}
