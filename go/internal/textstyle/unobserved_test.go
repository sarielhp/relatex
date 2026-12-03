package textstyle

import (
	"github.com/sarielhp/relatex/internal/canonjson"
	"testing"
)

// A family observed through NFSS (not a PostScript or Computer Modern face) supplies the face of
// a direct font named by its suffix; without the observation the font stays unstyled.
func TestUnobservedTeXFontUsesKnownFamilyAndFaceSuffix(t *testing.T) {
	base := map[string]any{"source": "nfss-font-id", "font_id": int64(21), "font_name": "LMRoman12-Regular", "size_sp": int64(786_432),
		"encoding": "TU", "family": "abc", "series": "m", "shape": "n", "generic": "serif"}
	row := map[string]any{"kind": "font", "type": "unobserved", "font": int64(18), "font_name": "abcb",
		"size_sp": int64(720_896)}
	want := map[string]any{"source": "unobserved-tex-font-id", "font_id": int64(18), "font_name": "abcb", "size_sp": int64(720_896),
		"encoding": "unknown", "family": "abc", "series": "b", "shape": "n", "generic": "serif"}
	if got := UnobservedStyle(row, Catalog{21: base}); !canonjson.Equal(got, want) {
		t.Fatalf("unobserved style = %v", got)
	}
	if got := UnobservedStyle(row, Catalog{}); got != nil {
		t.Fatalf("style without a known family = %v", got)
	}
}

func TestUnobservedPostScriptFontReadsItsFaceName(t *testing.T) {
	faces := map[string][2]string{"ptmr": {"m", "n"}, "ptmb": {"b", "n"}, "ptmrc": {"m", "sc"},
		"ptmbc": {"b", "sc"}, "phvbc": {"b", "sc"}, "pcrro": {"m", "sl"}}
	for name, want := range faces {
		row := map[string]any{"kind": "font", "type": "unobserved", "font": int64(54), "font_name": name,
			"size_sp": int64(786_432)}
		got := UnobservedStyle(row, Catalog{})
		if got["font_name"].(string) != name || got["series"].(string) != want[0] ||
			got["shape"].(string) != want[1] || got["family"].(string) != name[:3] {
			t.Fatalf("%s style = %v", name, got)
		}
	}
	row := map[string]any{"kind": "font", "type": "unobserved", "font": int64(54), "font_name": "unkb",
		"size_sp": int64(786_432)}
	if got := UnobservedStyle(row, Catalog{}); got != nil {
		t.Fatalf("unknown PostScript family = %v", got)
	}
}

// cmssdc10 (papers5/1441's raw \font title) is ot1cmss.fd's cmss/sbc/n: semibold condensed sans.
func TestUnobservedCmssdcIsSemiboldCondensedSans(t *testing.T) {
	row := map[string]any{"kind": "font", "type": "unobserved", "font": int64(16), "font_name": "cmssdc10",
		"size_sp": int64(1_310_720)}
	want := map[string]any{"source": "unobserved-tex-font-id", "font_id": int64(16), "font_name": "cmssdc10", "size_sp": int64(1_310_720),
		"encoding": "unknown", "family": "cmss", "series": "sbc", "shape": "n", "generic": "sans-serif"}
	if got := UnobservedStyle(row, Catalog{}); !canonjson.Equal(got, want) {
		t.Fatalf("cmssdc10 style = %v", got)
	}
}

func TestUnobservedComputerModernFontReadsItsFaceName(t *testing.T) {
	row := map[string]any{"kind": "font", "type": "unobserved", "font": int64(20), "font_name": "cmti10",
		"size_sp": int64(786_432)}
	want := map[string]any{"source": "unobserved-tex-font-id", "font_id": int64(20), "font_name": "cmti10", "size_sp": int64(786_432),
		"encoding": "unknown", "family": "cmr", "series": "m", "shape": "it", "generic": "serif"}
	if got := UnobservedStyle(row, Catalog{}); !canonjson.Equal(got, want) {
		t.Fatalf("cmti10 style = %v", got)
	}
	row["font_name"] = "cmti"
	if got := UnobservedStyle(row, Catalog{}); got != nil {
		t.Fatalf("a face without its design size = %v", got)
	}
}
