package sourcealt

import (
	"strings"
	"testing"
)

func TestReadSubfigureAlts(t *testing.T) {
	ev := Read([]map[string]any{
		{"code": "figure_alt", "figure": int64(1), "sub": int64(2), "alt": "A box"},
		{"code": "figure_alt", "figure": int64(1), "sub": int64(1), "alt": "A circle"},
		{"code": "graphic_alternative", "use": int64(1), "figure": int64(1), "sub": int64(1)},
		{"code": "graphic_alternative", "use": int64(2), "figure": int64(1), "sub": int64(2)},
	})
	for _, tc := range []struct {
		use  int64
		want string
	}{
		{use: int64(1), want: "A circle"},
		{use: int64(2), want: "A box"},
	} {
		got, ok := ev.For(tc.use)
		if !ok {
			t.Fatalf("For(%d) not found", tc.use)
		}
		if got.Alt != tc.want {
			t.Errorf("For(%d).Alt = %q, want %q", tc.use, got.Alt, tc.want)
		}
		if !got.Macro {
			t.Errorf("For(%d).Macro = false, want true", tc.use)
		}
	}
}

func TestReadPictureSub(t *testing.T) {
	ev := Read([]map[string]any{
		{"code": "picture_alternative", "graphic": int64(7), "figure": int64(1), "sub": int64(1)},
		{"code": "figure_alt", "figure": int64(1), "sub": int64(1), "alt": "A circle"},
		{"code": "figure_alt", "figure": int64(1), "sub": int64(2), "alt": "A box"},
	})
	got, ok := ev.ForPicture(int64(7))
	if !ok {
		t.Fatal("ForPicture(7) not found")
	}
	if got.Alt != "A circle" {
		t.Errorf("ForPicture(7).Alt = %q, want %q", got.Alt, "A circle")
	}
}

// The words in an argument of the author's macro (decision 277) describe a graphic or a picture whose own keys say nothing, before its
// figure's description; a long text is the long description too.
func TestTheWordsOfTheAuthorsMacroDescribe(t *testing.T) {
	long := "A circle. " + strings.Repeat("It is drawn with a thin line. ", 8)
	ev := Read([]map[string]any{
		{"code": "figure_alt", "figure": int64(1), "alt": "The whole figure"},
		{"code": "graphic_alternative", "use": int64(1), "figure": int64(1), "described": "A box."},
		{"code": "graphic_alternative", "use": int64(2), "alt": "Its key", "described": "A box."},
		{"code": "graphic_alternative", "use": int64(3), "described": long},
		{"code": "picture_alternative", "graphic": int64(7), "described": "A drawn box."},
	})
	for use, want := range map[int64]string{1: "A box.", 2: "Its key", 3: "A circle."} {
		if got, ok := ev.For(use); !ok || got.Alt != want {
			t.Errorf("For(%d) = %q, %v; want %q", use, got.Alt, ok, want)
		}
	}
	if got, _ := ev.For(int64(3)); got.Long != strings.TrimSpace(long) {
		t.Errorf("the long text is %q", got.Long)
	}
	if got, ok := ev.ForPicture(int64(7)); !ok || got.Alt != "A drawn box." {
		t.Errorf("ForPicture(7) = %q, %v", got.Alt, ok)
	}
}
