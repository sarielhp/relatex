// suite: unit
package browser

import "testing"

func TestOnlyTheNamedSmallCopyOfAPictureIsAccepted(t *testing.T) {
	image := func(srcset string, width any) imageObservation {
		return readImage(map[string]any{"srcset": srcset, "natural_width": width, "natural_height": int64(64), "rem": 16.0})
	}
	fails := func(check func()) (failed bool) {
		defer func() { failed = recover() != nil }()
		check()
		return false
	}
	if got := smallCopy(image("figs/a-1x.png 1x, figs/a.svg 1.5x", nil), "figs/a.svg"); got != "figs/a-1x.png" {
		t.Errorf("copy %q", got)
	}
	if got := smallCopy(readImage(map[string]any{}), "figs/a.svg"); got != "" {
		t.Errorf("a picture without a copy has %q", got)
	}
	for _, srcset := range []string{"figs/b-1x.png 1x, figs/a.svg 1.5x", "figs/a-1x.png 1x, figs/b.svg 1.5x", "figs/a-1x.png 1x", "http://x.org/a.png 1x, figs/a.svg 1.5x"} {
		if !fails(func() { smallCopy(image(srcset, nil), "figs/a.svg") }) {
			t.Errorf("%q passed", srcset)
		}
	}
	span := readImageSpan(map[string]any{"id": "a", "asset": "b", "width_sp": int64(14907638), "height_sp": int64(3159378)})
	if fails(func() { validateSmallCopy(image("", int64(302)), span, 655360) }) {
		t.Error("a copy of the shown size failed")
	}
	if !fails(func() { validateSmallCopy(image("", int64(151)), span, 655360) }) {
		t.Error("a copy of another size passed")
	}
}
