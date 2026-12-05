package rubyuri

import (
	"errors"
	"testing"
)

func sameString(t *testing.T, label string, got, want *string) {
	t.Helper()
	if got == nil || want == nil {
		if got != want {
			t.Errorf("%s = %v, want %v", label, render(got), render(want))
		}
		return
	}
	if *got != *want {
		t.Errorf("%s = %q, want %q", label, *got, *want)
	}
}

func render(value *string) string {
	if value == nil {
		return "nil"
	}
	return *value
}

func assertURI(t *testing.T, got *URI, want URI) {
	t.Helper()
	if got == nil {
		t.Fatal("Parse returned a nil URI")
	}
	sameString(t, "Scheme", got.Scheme, want.Scheme)
	sameString(t, "Userinfo", got.Userinfo, want.Userinfo)
	sameString(t, "Host", got.Host, want.Host)
	sameString(t, "Opaque", got.Opaque, want.Opaque)
	sameString(t, "Query", got.Query, want.Query)
}

func TestParseAbsolute(t *testing.T) {
	cases := []struct {
		text string
		want URI
	}{
		{"http://example.com/path?q=1#frag", URI{Scheme: new("http"), Host: new("example.com"), Query: new("q=1")}},
		{"HTTP://User:Pass@example.com:8080/a", URI{Scheme: new("http"), Userinfo: new("User:Pass"), Host: new("example.com")}},
		{"HTTP://Example.COM:8080/a", URI{Scheme: new("http"), Host: new("Example.COM")}},
		{"HTTP://@host/", URI{Scheme: new("http"), Host: new("host")}},
		{"http://[::1]:80/x", URI{Scheme: new("http"), Host: new("[::1]")}},
		{"http://[v1.fe80::a]/", URI{Scheme: new("http"), Host: new("[v1.fe80::a]")}},
		{"http://", URI{Scheme: new("http"), Host: new("")}},
		{"http:", URI{Scheme: new("http")}},
		{"http:?q", URI{Scheme: new("http"), Query: new("q")}},
		{"http:/path?q", URI{Scheme: new("http"), Query: new("q")}},
		{"http:/", URI{Scheme: new("http")}},
		{"mailto:a@b.com", URI{Scheme: new("mailto"), Opaque: new("a@b.com")}},
		{"mailto:a@b.com,c@b.com?subject=x", URI{Scheme: new("mailto"), Opaque: new("a@b.com,c@b.com?subject=x")}},
		{"urn:isbn:123", URI{Scheme: new("urn"), Opaque: new("isbn:123")}},
		{"x:%41", URI{Scheme: new("x"), Opaque: new("%41")}},
	}
	for _, c := range cases {
		got, err := Parse(c.text)
		if err != nil {
			t.Errorf("Parse(%q) error: %v", c.text, err)
			continue
		}
		assertURI(t, got, c.want)
	}
}

func TestParseRelative(t *testing.T) {
	for _, text := range []string{"a/b", "/path#frag", "?q", "#frag", ""} {
		got, err := Parse(text)
		if err != nil {
			t.Errorf("Parse(%q) error: %v", text, err)
			continue
		}
		assertURI(t, got, URI{})
	}
	got, err := Parse("//host/path?q")
	if err != nil {
		t.Fatalf("Parse(//host/path?q) error: %v", err)
	}
	assertURI(t, got, URI{Host: new("host"), Query: new("q")})
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"h\u00e9llo", `URI must be ascii only "h\u00E9llo"`},
		{"http://exa mple.com", `bad URI(is not URI?): "http://exa mple.com"`},
		{"a b", `bad URI(is not URI?): "a b"`},
		{"http://[::1", `bad URI(is not URI?): "http://[::1"`},
		{"http://[not-ip]/", `bad URI(is not URI?): "http://[not-ip]/"`},
		{"http://[::1%25eth0]/", `bad URI(is not URI?): "http://[::1%25eth0]/"`},
		{"http://host:abc/", `bad URI(is not URI?): "http://host:abc/"`},
	}
	for _, c := range cases {
		_, err := Parse(c.text)
		if err == nil {
			t.Errorf("Parse(%q) returned no error", c.text)
			continue
		}
		var invalid InvalidURIError
		ok := errors.As(err, &invalid)
		if !ok {
			t.Errorf("Parse(%q) error type %T, want InvalidURIError", c.text, err)
			continue
		}
		if invalid.Error() != c.want {
			t.Errorf("Parse(%q) error = %q, want %q", c.text, invalid.Error(), c.want)
		}
	}
}

func TestMailtoQueryOnly(t *testing.T) {
	got, err := Parse("mailto:?subject=x")
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	assertURI(t, got, URI{
		Scheme: new("mailto"),
		Opaque: new("?subject=x"),
		Query:  new("subject=x"),
	})
}

func TestBadPercent(t *testing.T) {
	for _, text := range []string{"http://host/#bad%zz", "http://host/#bad%4", "/x%"} {
		if _, err := Parse(text); err == nil {
			t.Errorf("Parse(%q) returned no error", text)
		}
	}
}

func TestInspectAndDump(t *testing.T) {
	cases := []struct {
		text    string
		inspect string
		dump    string
	}{
		{"a\nb", `"a\nb"`, `"a\nb"`},
		{"h\u00e9", `"hé"`, `"h\u00E9"`},
		{"a\x00b", `"a\u0000b"`, `"a\x00b"`},
	}
	for _, c := range cases {
		if got := Inspect(c.text); got != c.inspect {
			t.Errorf("Inspect(%q) = %q, want %q", c.text, got, c.inspect)
		}
		if got := Dump(c.text); got != c.dump {
			t.Errorf("Dump(%q) = %q, want %q", c.text, got, c.dump)
		}
	}
}

func TestMailtoErrors(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"mailto:", "missing opaque part for mailto URL"},
		{"mailto:nope", "unrecognised opaque part for mailtoURL: nope"},
		{"mailto:a@b@c", "unrecognised opaque part for mailtoURL: a@b@c"},
	}
	for _, c := range cases {
		_, err := Parse(c.text)
		if err == nil {
			t.Errorf("Parse(%q) returned no error", c.text)
			continue
		}
		var component InvalidComponentError
		ok := errors.As(err, &component)
		if !ok {
			t.Errorf("Parse(%q) error type %T, want InvalidComponentError", c.text, err)
			continue
		}
		if component.Error() != c.want {
			t.Errorf("Parse(%q) error = %q, want %q", c.text, component.Error(), c.want)
		}
	}
}
