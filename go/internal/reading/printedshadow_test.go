package reading

import (
	"errors"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

func shadowStream(labels ...map[string]any) []map[string]any {
	header := map[string]any{"kind": "header", "protocol": "0.6", "adapter": "external", "extensions": []any{"printed-0.1"}}
	records := []map[string]any{header}
	for _, label := range labels {
		label["kind"] = "label"
		records = append(records, label)
	}
	return records
}

func printedField(text string) map[string]any { return map[string]any{"text": text, "scripts": "-"} }

func TestShadowLabelNumbersCountsAgreementAndDisagreement(t *testing.T) {
	records := shadowStream(
		map[string]any{"name": "plain", "number": "3", "printed": printedField("3")},
		map[string]any{"name": "tau", "number": `{$P_{\tau }$}`, "printed": printedField("Pτ")},
		map[string]any{"name": "prime", "number": `{$A'$}`, "printed": printedField("A′")},
		map[string]any{"name": "macro", "number": `{$P_{M\times \R }$}`, "printed": printedField("PM×R")},
		map[string]any{"name": "wrong", "number": "4", "printed": printedField("5")},
		map[string]any{"name": "glyph", "number": "{x}", "printed": map[string]any{"unobserved": "undecoded glyphs"}},
	)
	shadow, ok := labelShadowFromRecords(records)
	if !ok {
		t.Fatal("a stream with printed-0.1 is compared")
	}
	if shadow.Agree != 3 || shadow.Unread != 1 || shadow.Disagree != 1 || shadow.Unobserved != 1 {
		t.Errorf("counts %+v", shadow)
	}
	if len(shadow.Examples) != 1 || !strings.Contains(shadow.Examples[0], "wrong") {
		t.Errorf("examples %v", shadow.Examples)
	}
	if message := shadow.Message(); !strings.Contains(message, "3 agree, 1 override it (disagree), 1 legacy (unobserved)") {
		t.Errorf("message %q", message)
	}
}

func TestShadowLabelNumbersIgnoresStreamsWithoutTheExtension(t *testing.T) {
	records := []map[string]any{{"kind": "header", "protocol": "0.6", "adapter": "external"},
		{"kind": "label", "name": "a", "number": "1"}}
	if _, ok := labelShadowFromRecords(records); ok {
		t.Error("a stream without printed-0.1 is not compared")
	}
}

func TestPrintedLabelShadowRefusesMissingRecordKind(t *testing.T) {
	records := append(shadowStream(), map[string]any{"seq": int64(2)})
	input, err := DecodeStream(records)
	want := stagefail.Failure{Message: `key not found: "kind"`, Lookup: true}
	if input != nil || !errors.Is(err, want) {
		t.Fatalf("DecodeStream() = %v, %v, want %v", input, err, want)
	}
}
