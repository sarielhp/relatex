package nativetrace

import (
	"strings"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

const raceTrace = `<document><page n="1"><line><char c="A" x="1.5" y="2"/><char c="B" x="3" y="4"/></line></page><page n="2"/></document>`

func nativeFailure(run func()) (message string) {
	defer func() {
		switch recovered := recover().(type) {
		case nil:
		case stagefail.Failure:
			message = recovered.Message
		default:
			panic(recovered)
		}
	}()
	run()
	return ""
}

func nativeArgumentFailure(run func()) (message string) {
	defer func() {
		switch recovered := recover().(type) {
		case nil:
		case stagefail.ArgumentError:
			message = recovered.Message
		default:
			panic(recovered)
		}
	}()
	run()
	return ""
}

func TestParseAndMatchTrace(t *testing.T) {
	document := Parse([]byte(raceTrace))
	if len(document.Children) != 1 || document.Children[0].Name != "document" {
		t.Fatalf("document = %+v", document)
	}
	pages := document.Descendants("page")
	if len(pages) != 2 || len(pages[0].Named("line")) != 1 {
		t.Fatalf("pages = %+v", pages)
	}
	if value, ok := pages[0].Attr("n"); !ok || value != "1" {
		t.Errorf("page n = %q, %v", value, ok)
	}
	if value := pages[0].FetchAttr("n"); value != "1" {
		t.Errorf("FetchAttr = %q", value)
	}
	if value, ok := pages[1].Attr("missing"); ok || value != "" {
		t.Errorf("missing attribute = %q, %v", value, ok)
	}
	chars := pages[0].Descendants("char")
	if len(chars) != 2 || chars[0].FetchAttr("c") != "A" || chars[1].FetchAttr("c") != "B" {
		t.Errorf("chars = %+v", chars)
	}
	if got := FirstLine("first\nsecond"); got != "first\n" {
		t.Errorf("FirstLine = %q", got)
	}
	if SplitPages([]byte(raceTrace)) != nil || Pieces([]byte(raceTrace)) != nil {
		t.Error("a small trace was split")
	}
}

func TestConcurrentDecoding(t *testing.T) {
	const workers = 8
	var wait sync.WaitGroup
	for range workers {
		wait.Go(func() {
			document := Parse([]byte(raceTrace))
			if len(document.Descendants("page")) != 2 {
				t.Error("page count changed while reading")
				return
			}
			names := []string{}
			opened := 0
			EachElement([]byte(raceTrace), func(name string, attrs map[string]string, open []*Node) {
				names = append(names, name)
				if name == "char" {
					opened = len(open)
					if attrs["c"] == "" {
						t.Error("char without c")
					}
				}
			})
			if len(names) != 6 || names[0] != "document" || opened != 3 {
				t.Errorf("element walk = %v, opened = %d", names, opened)
			}
		})
	}
	wait.Wait()
}

func TestMalformedTraces(t *testing.T) {
	if got := nativeFailure(func() { Parse([]byte(`<document><page>`)) }); !strings.Contains(got, "Invalid native trace XML") {
		t.Errorf("truncated trace: %q", got)
	}
	if got := nativeFailure(func() { Parse([]byte(`<!DOCTYPE document><document/>`)) }); got != "Native trace declarations forbidden" {
		t.Errorf("declared trace: %q", got)
	}
	if _, err := ParseTree([]byte(`<a/><b/>`)); err == nil || err.Error() != "document has no single root element" {
		t.Errorf("two roots: %v", err)
	}
	if got := nativeFailure(func() {
		EachElement([]byte(`<document><page>`), func(string, map[string]string, []*Node) {})
	}); !strings.Contains(got, "Invalid native trace XML") {
		t.Errorf("truncated walk: %q", got)
	}
}

func TestMalformedAttributes(t *testing.T) {
	if got := nativeArgumentFailure(func() { Float("abc") }); got != `invalid value for Float(): "abc"` {
		t.Errorf("Float: %q", got)
	}
	if got := nativeArgumentFailure(func() { Floats("1.5 nope") }); !strings.Contains(got, "invalid value for Float()") {
		t.Errorf("Floats: %q", got)
	}
	if got := nativeArgumentFailure(func() { Float("") }); got == "" {
		t.Error("empty attribute was accepted")
	}
}
