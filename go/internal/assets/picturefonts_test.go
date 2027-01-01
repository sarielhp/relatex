package assets

import "testing"

func TestDrawingFontRecognizesPictureAndXypicPieces(t *testing.T) {
	tests := []struct {
		name string
		font string
		want bool
	}{
		{"picture line segment", "LINE10", true},
		{"picture bold line segment", "LINEW10", true},
		{"picture circle segment", "LCIRCLE10", true},
		{"picture bold circle segment", "LCIRCLEW10", true},
		{"chess diagram", "SkakNew", true},
		{"xypic arrow tip", "XYATIP10", true},
		{"xypic subset arrow tip", "ABCDEF+XYBTIP10", true},
		{"xypic squiggle", "XYBSQL10", true},
		{"xypic circle", "XYCIRC10", true},
		{"xypic dash", "XYDASH10", true},
		{"xypic line", "XYLINE10", true},
		{"xypic Computer Modern tip", "XYCMAT10", true},
		{"xypic Computer Modern tail at 12", "XYCMBT12", true},
		{"xypic Euler tip", "XYEUAT11", true},
		{"xypic Euler tail", "XYEUBT10", true},
		{"xypic Lucida tip", "XYLUAT10", true},
		{"xypic Lucida tail", "XYLUBT12", true},
		{"xypic program face name", "XYATIP-Medium", true},
		{"document serif", "Cmr10", false},
		{"document Latin Modern", "LMRoman10-Regular", false},
		{"tex math italic", "CMMI10", false},
		{"similar prefix", "xyatlas10", false},
		{"diagram label", "Helvetica", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := drawingFont(test.font); got != test.want {
				t.Errorf("drawingFont(%q) = %v, want %v", test.font, got, test.want)
			}
		})
	}
}
