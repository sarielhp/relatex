package xmltree

import (
	"strings"
	"testing"
)

func TestParseBuildsElementTree(t *testing.T) {
	root, err := Parse(`<root a="1" b="2"><one>t1</one>text<two x="y"><deep>t2</deep></two><one>t3</one></root>`)
	if err != nil {
		t.Fatal(err)
	}
	if root.Name != "root" {
		t.Fatalf("root name = %q, want root", root.Name)
	}
	if root.Attrs["a"] != "1" || root.Attrs["b"] != "2" {
		t.Fatalf("attrs = %v, want a=1 b=2", root.Attrs)
	}
	elements := root.Elements()
	if len(elements) != 3 {
		t.Fatalf("elements = %d, want 3", len(elements))
	}
	names := []string{elements[0].Name, elements[1].Name, elements[2].Name}
	if strings.Join(names, ",") != "one,two,one" {
		t.Fatalf("element names = %v, want one,two,one", names)
	}
	ones := root.Named("one")
	if len(ones) != 2 || ones[0].Content() != "t1" || ones[1].Content() != "t3" {
		t.Fatalf("Named(one) = %d elements, want t1 and t3", len(ones))
	}
	if got := root.Content(); got != "t1textt2t3" {
		t.Fatalf("Content = %q, want t1textt2t3", got)
	}
	if deep := elements[1].Named("deep"); len(deep) != 1 || deep[0].Content() != "t2" {
		t.Fatalf("deep content = %v, want t2", elements[1].Children)
	}
}

func TestParseExpandsEntitiesAndKeepsText(t *testing.T) {
	root, err := Parse("<r a=\"&lt;&amp;\">  a&lt;&amp;&#65;<![CDATA[b<c]]>\n</r>")
	if err != nil {
		t.Fatal(err)
	}
	if root.Attrs["a"] != "<&" {
		t.Fatalf("attr = %q, want expanded entities", root.Attrs["a"])
	}
	if got := root.Content(); got != "  a<&Ab<c\n" {
		t.Fatalf("Content = %q, want entities expanded, CDATA raw and whitespace kept", got)
	}
}

func TestParseUsesLocalNames(t *testing.T) {
	root, err := Parse(`<x:root xmlns:x="urn:x" x:k="v" plain="w"/>`)
	if err != nil {
		t.Fatal(err)
	}
	if root.Name != "root" {
		t.Fatalf("name = %q, want the local name", root.Name)
	}
	if root.Attrs["k"] != "v" || root.Attrs["plain"] != "w" {
		t.Fatalf("attrs = %v, want k and plain", root.Attrs)
	}
}

func TestParseRejectsBrokenDocuments(t *testing.T) {
	cases := []struct {
		name string
		text string
	}{
		{"empty", ""},
		{"no root", "<?xml version=\"1.0\"?><!-- only a comment -->"},
		{"two roots", "<a/><b/>"},
		{"mismatched tags", "<a><b></a>"},
		{"unterminated", "<a>"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if _, err := Parse(test.text); err == nil {
				t.Fatalf("Parse(%q) succeeded, want an error", test.text)
			}
		})
	}
}

func TestEmptyTraversalAndContent(t *testing.T) {
	empty := &Node{Name: "empty"}
	if elements := empty.Elements(); len(elements) != 0 {
		t.Fatalf("Elements = %v, want none", elements)
	}
	if named := empty.Named("x"); len(named) != 0 {
		t.Fatalf("Named = %v, want none", named)
	}
	if got := empty.Content(); got != "" {
		t.Fatalf("Content = %q, want empty", got)
	}
	text := &Node{Text: "leaf"}
	if got := text.Content(); got != "leaf" {
		t.Fatalf("text Content = %q, want leaf", got)
	}
}

func TestCharactersKeepsReadableData(t *testing.T) {
	cases := []string{
		"plain text",
		"tabs\tnewlines\ncarriage\r",
		"legal references &#65;&#x41;&#x9;&#xA;&#xD;&#xE000;&#x10FFFF;",
		"the replacement character \uFFFD stays",
		"entities &amp;&lt; are not references",
		"a bare & and &# and &#xZZ; and &#65",
		"two replacement characters \uFFFD\uFFFD",
	}
	for _, data := range cases {
		if got := string(Characters([]byte(data))); got != data {
			t.Fatalf("Characters(%q) = %q, want it unchanged", data, got)
		}
	}
}

func TestCharactersReplacesUnreadable(t *testing.T) {
	cases := []struct {
		name string
		data string
		want string
	}{
		{"raw control", "a\x15b", "a\uFFFDb"},
		{"unit separator", "\x1F", "\uFFFD"},
		{"illegal reference", "a&#x15;b", "a\uFFFDb"},
		{"padded reference", "&#x0015;", "\uFFFD"},
		{"nul reference", "&#0;", "\uFFFD"},
		{"surrogate reference", "&#xD800;", "\uFFFD"},
		{"beyond unicode", "&#x110000;", "\uFFFD"},
		{"long hex reference", "&#xFFFFFFFFFFFF;", "\uFFFD"},
		{"long decimal reference", "&#999999999999;", "\uFFFD"},
		{"noncharacter fffe", "x\xEF\xBF\xBEy", "x\uFFFDy"},
		{"noncharacter ffff", "\xEF\xBF\xBF", "\uFFFD"},
		{"surrogate utf8", "\xED\xA0\x80", "\uFFFD"},
		{"mixed", "a\x15b&#x15;c\xEF\xBF\xBEd", "a\uFFFDb\uFFFDc\uFFFDd"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := string(Characters([]byte(test.data))); got != test.want {
				t.Fatalf("Characters(%q) = %q, want %q", test.data, got, test.want)
			}
		})
	}
}

func TestAttributeWhitespaceNormalizesEveryTagForm(t *testing.T) {
	cases := []struct {
		name string
		data string
		want string
	}{
		{"double quoted", "<a b=\"x\ny\">", `<a b="x y">`},
		{"single quoted", "<a b='x\ty'>", `<a b='x y'>`},
		{"crlf pair", "<a b=\"x\r\ny\rz\">", "<a b=\"x y z\">"},
		{"greater than in a quote", `<a b="x>y">`, `<a b="x>y">`},
		{"self closing", "<a b=\"x\ny\"/>", "<a b=\"x y\"/>"},
		{"internal subset", "<!DOCTYPE s [\n<!ENTITY x \"y\">\n]><s/>", "<!DOCTYPE s [\n<!ENTITY x \"y\">\n]><s/>"},
		{"declaration", "<!DOCTYPE s SYSTEM \"x\">", "<!DOCTYPE s SYSTEM \"x\">"},
		{"processing instruction", "<?pi a\nb?>", "<?pi a\nb?>"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := string(AttributeWhitespace([]byte(test.data))); got != test.want {
				t.Fatalf("AttributeWhitespace(%q) = %q, want %q", test.data, got, test.want)
			}
		})
	}
}

func TestAttributeWhitespaceToleratesUnterminatedInput(t *testing.T) {
	cases := []struct {
		name string
		data string
		want string
	}{
		{"comment", "<!-- a\nb", "<!-- a\nb"},
		{"cdata", "<![CDATA[a\nb", "<![CDATA[a\nb"},
		{"declaration", "<!DOCTYPE a\nb", "<!DOCTYPE a\nb"},
		{"tag", "<a b=\"x\ny", "<a b=\"x y"},
		{"bare less than", "a < b", "a < b"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := string(AttributeWhitespace([]byte(test.data))); got != test.want {
				t.Fatalf("AttributeWhitespace(%q) = %q, want %q", test.data, got, test.want)
			}
		})
	}
}
