package frontpage

import "testing"

// papers2/0372, papers5/1210 (aastex 6.3): the source's \href{mailto: ann@x.org} executes a native link whose target
// has a space after the colon. A typed e-mail's link on the same span is the same link: it is not written a second
// time (the browser then measured two anchors where the document listed one), whatever the targets say.
func TestANativeMailtoWithASpaceCoversTheTypedEmailsLink(t *testing.T) {
	link := ExternalLink{Href: "mailto:palice@example.org", Block: "b", Span: 0, Start: 1, HasStart: true,
		Text: "palice@example.org"}
	for range []string{"mailto: palice@example.org", "mailto:%20palice@example.org", "mailto:palice@example.org"} {
		if native := (NativeLink{Block: "b", Span: 0}); !coversTyped(native, link) {
			t.Error("native link does not cover the typed e-mail's link")
		}
	}
	if native := (NativeLink{Block: "b", Span: 0}); !coversTyped(native, link) {
		t.Error("a native link of another target does not cover the link")
	}
	if native := (NativeLink{Block: "b", Span: 0, Start: 40, HasStart: true, Text: "x"}); coversTyped(native, link) {
		t.Error("a native link elsewhere in the span covers the link")
	}
	if native := (NativeLink{Block: "c", Span: 0}); coversTyped(native, link) {
		t.Error("a link of another block covers the link")
	}
}
