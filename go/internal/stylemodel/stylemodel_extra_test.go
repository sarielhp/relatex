package stylemodel

import (
	"testing"
)

// validMap is a complete, valid observed style in its document.json form.
func validMap() map[string]any {
	return map[string]any{"source": "nfss-font-id", "font_id": int64(17), "font_name": "LMRoman10-Regular",
		"size_sp": int64(655_360), "encoding": "TU", "family": "lmr", "series": "m", "shape": "n", "generic": "serif"}
}

// failMessage runs f and returns the message of the stage failure it raises.
func failMessage(t *testing.T, f func()) (message string) {
	t.Helper()
	defer func() {
		t.Helper()
		recovered := recover()
		if recovered == nil {
			t.Fatal("no failure raised")
		}
		err, ok := recovered.(interface{ Error() string })
		if !ok {
			t.Fatalf("raised %T, not an error", recovered)
		}
		message = err.Error()
	}()
	f()
	return ""
}

func TestStyleToMapRoundTripsThroughDecodeStyle(t *testing.T) {
	style := Style{Source: "nfss-font-id", FontID: 17, FontName: "LMRoman10-Regular", SizeSP: 655_360,
		Encoding: "TU", Family: "lmr", Series: "m", Shape: "n", Generic: "serif"}
	encoded := StyleToMap(style)
	if len(encoded) != len(Fields) {
		t.Fatalf("encoded %d fields, want %d", len(encoded), len(Fields))
	}
	decoded, ok := DecodeStyle(encoded)
	if !ok || decoded != style {
		t.Fatalf("round trip %v, ok %v, want %v", decoded, ok, style)
	}
	if Validate(encoded)["font_id"] != int64(17) {
		t.Fatalf("Validate did not return its input: %v", encoded)
	}
}

func TestDecodeStyleRejectsMissingOrMistypedFields(t *testing.T) {
	if _, ok := DecodeStyle(validMap()); !ok {
		t.Fatal("a valid map was rejected")
	}
	extra := validMap()
	extra["extra"] = true
	if _, ok := DecodeStyle(extra); ok {
		t.Fatal("an extra field was accepted")
	}
	for _, key := range []string{"font_id", "size_sp"} {
		mistyped := validMap()
		mistyped[key] = float64(1)
		if _, ok := DecodeStyle(mistyped); ok {
			t.Errorf("a float %s was accepted", key)
		}
	}
	for _, key := range []string{"source", "font_name", "encoding", "family", "series", "shape", "generic"} {
		mistyped := validMap()
		mistyped[key] = int64(1)
		if _, ok := DecodeStyle(mistyped); ok {
			t.Errorf("an integer %s was accepted", key)
		}
	}
}

func TestValidateRefusesNonObjectsAndInvalidStyles(t *testing.T) {
	cases := map[string]func(){
		"non-object":         func() { Validate("text") },
		"missing field":      func() { Validate(map[string]any{"source": "nfss-font-id"}) },
		"mistyped field":     func() { m := validMap(); m["font_id"] = "17"; Validate(m) },
		"unsupported series": func() { m := validMap(); m["series"] = "zz"; Validate(m) },
		"bad generic":        func() { m := validMap(); m["generic"] = "cursive"; Validate(m) },
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			if message := failMessage(t, call); message == "" {
				t.Fatal("empty message")
			}
		})
	}
}

func TestPropertiesRefusesAnInvalidStyle(t *testing.T) {
	invalid := validMap()
	invalid["shape"] = "zz"
	if message := failMessage(t, func() { Properties(invalid) }); message == "" {
		t.Fatal("empty message")
	}
}

func TestStyleSizeSPReadsTheSizeAndRefusesBadValues(t *testing.T) {
	if size := styleSizeSP(validMap()); size != 655_360 {
		t.Fatalf("size %d", size)
	}
	if message := failMessage(t, func() { styleSizeSP(map[string]any{}) }); message != `key not found: "size_sp"` {
		t.Fatalf("missing size message %q", message)
	}
	if message := failMessage(t, func() { styleSizeSP(map[string]any{"size_sp": "large"}) }); message != "expected an integer, got string" {
		t.Fatalf("mistyped size message %q", message)
	}
}

func TestSizeAndCSSReadRelativeOrPixelSizes(t *testing.T) {
	if size := Size(validMap(), 327_680); size != "2.000000rem" {
		t.Fatalf("relative size %q", size)
	}
	if size := Size(validMap(), 0); size != "13.283520px" {
		t.Fatalf("pixel size %q", size)
	}
	if css := CSS(validMap(), 655_360); css != "font-weight:400;font-style:normal;font-variant-caps:normal;font-size:1.000000rem;font-family:serif" {
		t.Fatalf("css %q", css)
	}
	unknown := validMap()
	unknown["generic"] = "unknown"
	if css := CSS(unknown, 655_360); css[len(css)-len("font-family:inherit"):] != "font-family:inherit" {
		t.Fatalf("unknown family css %q", css)
	}
	invalid := validMap()
	invalid["series"] = "zz"
	if message := failMessage(t, func() { CSS(invalid, 655_360) }); message == "" {
		t.Fatal("empty message")
	}
}

func TestStyleErrorPrintsItsMessage(t *testing.T) {
	err := ValidateStyle(Style{})
	if err == nil || err.Error() != "Invalid observed text font" {
		t.Fatalf("validate empty style = %v", err)
	}
}

func TestCompactCSSOfOmitsDefaultsAndDuplicateFamily(t *testing.T) {
	style, ok := DecodeStyle(validMap())
	if !ok {
		t.Fatal("DecodeStyle failed")
	}
	got, err := CompactCSSOf(style, 655_360, `"TeX Gyre Termes", serif`, true)
	if err != nil {
		t.Fatalf("CompactCSSOf error = %v", err)
	}
	if got != `font-family:"TeX Gyre Termes", serif` {
		t.Fatalf("CompactCSSOf body default = %q", got)
	}
	bold := style
	bold.Series = "bx"
	bold.SizeSP = 786_432
	got, err = CompactCSSOf(bold, 655_360, `"TeX Gyre Termes", serif`, true)
	if err != nil {
		t.Fatalf("CompactCSSOf bold error = %v", err)
	}
	if got != `font-weight:700;font-size:1.200000rem;font-family:"TeX Gyre Termes", serif` {
		t.Fatalf("CompactCSSOf bold = %q", got)
	}
	got, err = CompactCSSOf(style, 655_360, `"TeX Gyre Termes", serif`, false)
	if err != nil {
		t.Fatalf("CompactCSSOf keep defaults error = %v", err)
	}
	if got != `font-weight:400;font-style:normal;font-variant-caps:normal;font-size:1.000000rem;font-family:"TeX Gyre Termes", serif` {
		t.Fatalf("CompactCSSOf keep defaults = %q", got)
	}
	got, err = CompactCSSOf(style, 0, "", true)
	if err != nil {
		t.Fatalf("CompactCSSOf pixel base error = %v", err)
	}
	if got != `font-weight:400;font-style:normal;font-variant-caps:normal;font-size:13.283520px;font-family:serif` {
		t.Fatalf("CompactCSSOf pixel base = %q", got)
	}
}
