package xmltree

import (
	"strings"
	"sync"
	"testing"
)

// TestConcurrentParseAndRewriters reads one document and its raw forms from many goroutines.
func TestConcurrentParseAndRewriters(t *testing.T) {
	document := `<r a="1"><one>t1</one>text<two x="y"><deep>t2</deep></two><one>t3</one></r>`
	root, err := Parse(document)
	if err != nil {
		t.Fatal(err)
	}
	content := root.Content()
	characters := []byte("ok\x00\xed\xa0\x80&#x15;tail")
	normalized := []byte("<r a='x\ny'>body</r>")
	wantCharacters := string(Characters(characters))
	wantNormalized := string(AttributeWhitespace(normalized))
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 50 {
				parsed, err := Parse(document)
				if err != nil {
					t.Errorf("Parse: %v", err)
					return
				}
				if got := parsed.Content(); got != content {
					t.Errorf("Content = %q, want %q", got, content)
					return
				}
				if got := string(Characters(characters)); got != wantCharacters {
					t.Errorf("Characters = %q, want %q", got, wantCharacters)
					return
				}
				if got := string(AttributeWhitespace(normalized)); got != wantNormalized {
					t.Errorf("AttributeWhitespace = %q, want %q", got, wantNormalized)
					return
				}
			}
		})
	}
	wait.Wait()
}

func TestMalformedAndHostileInputs(t *testing.T) {
	for _, input := range []string{
		`<a><b></a>`, `<a><b>`, `<a/><b/>`, "<a>\xff</a>", `<a b="c`,
		`<!DOCTYPE lolz [<!ENTITY lol "lol"><!ENTITY lol2 "&lol;&lol;">]><lolz>&lol2;</lolz>`,
	} {
		if _, err := Parse(input); err == nil {
			t.Errorf("Parse(%q) succeeded, want an error", input)
		}
	}
	for _, data := range [][]byte{
		[]byte("<a b='unterminated"), []byte("<![CDATA[no end"),
		[]byte("\x00\x01\x1f"), []byte(strings.Repeat("<a>", 2000)), {0xed, 0xa0, 0x80, 0xef, 0xbf, 0xbf},
	} {
		if Characters(data) == nil || AttributeWhitespace(data) == nil {
			t.Errorf("a rewriter returned nil for %q", data)
		}
	}
}
