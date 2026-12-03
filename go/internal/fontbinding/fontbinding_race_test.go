package fontbinding

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/fontmodel"
)

// raceVF builds a virtual font that defines one base font by name.
func raceVF(name string) []byte {
	data := []byte{247, 202, 0}
	data = append(data, make([]byte, 8)...)
	definition := append([]byte{243, 0}, make([]byte, 12)...)
	definition = append(definition, 0, byte(len(name)))
	definition = append(definition, name...)
	return append(append(data, definition...), 248)
}

func writeRaceEncoding(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "font.pfb")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestConcurrentBindingHelpers(t *testing.T) {
	encoding := writeRaceEncoding(t, "%!PS-AdobeFont-1.0\n/Encoding 256 array\n"+
		"0 1 255 {1 index exch /.notdef put} for\ndup 65 /A put\ndup 66 /B put\n")
	vf := raceVF("cmr10")
	const workers = 8
	var wait sync.WaitGroup
	for range workers {
		wait.Go(func() {
			packets := VirtualPackets(vpl, []int64{65, 66})
			if len(packets) != 2 {
				t.Errorf("packets = %v", packets)
				return
			}
			slots, err := fontmodel.PacketSlotsMap(packets)
			if err != nil || slots["65"] != 66 || slots["66"] != 67 {
				t.Errorf("slots = %v, %v", slots, err)
			}
			if got := VFFonts(vf); len(got) != 1 || got[0] != "cmr10" {
				t.Errorf("VFFonts = %v", got)
			}
			builtin := BuiltinEncoding(encoding)
			if len(builtin) != 256 || builtin["65"] != "A" || builtin["66"] != "B" || builtin["0"] != ".notdef" {
				t.Errorf("BuiltinEncoding = %v", builtin)
			}
		})
	}
	wait.Wait()
}

func TestVirtualPacketsMalformedAndEmpty(t *testing.T) {
	if got := failure(func() { VirtualPackets("", nil) }); got != "Virtual slot binding requires one font at index zero" {
		t.Errorf("empty description: %q", got)
	}
	if got := failure(func() { VirtualPackets(vpl, []int64{67}) }); got != "Missing virtual font character" {
		t.Errorf("missing slot: %q", got)
	}
	if got := failure(func() { VirtualPackets(strings.Repeat("x", 4_194_305), nil) }); got == "" {
		t.Error("oversized description was accepted")
	}
	if packets := VirtualPackets(vpl, nil); len(packets) != 0 {
		t.Errorf("empty slot list = %v", packets)
	}
}

func TestBuiltinEncodingMalformedAndEmpty(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent.pfb")
	if got := failure(func() { BuiltinEncoding(missing) }); got == "" {
		t.Error("a missing font file was accepted")
	}
	overflow := writeRaceEncoding(t, "/Encoding 256 array\ndup 99999999999999999999999 /A put\n")
	if got := failure(func() { BuiltinEncoding(overflow) }); !strings.Contains(got, "invalid value for Integer()") {
		t.Errorf("overflow code: %q", got)
	}
	outOfRange := writeRaceEncoding(t, "/Encoding 256 array\ndup 300 /A put\n")
	if got := BuiltinEncoding(outOfRange); len(got) != 0 {
		t.Errorf("out-of-range code = %v", got)
	}
	empty := writeRaceEncoding(t, "%!PS-AdobeFont-1.0\n")
	if got := BuiltinEncoding(empty); len(got) != 0 {
		t.Errorf("font without an encoding = %v", got)
	}
}

func TestVFFontsUnknownAndEmptyNames(t *testing.T) {
	if got := VFFonts(nil); len(got) != 0 {
		t.Errorf("empty data = %v", got)
	}
	if got := VFFonts([]byte{0, 1, 2, 3}); len(got) != 0 {
		t.Errorf("garbage data = %v", got)
	}
	for _, name := range []string{"../evil", "bad name", "a/b"} {
		if got := VFFonts(raceVF(name)); len(got) != 0 {
			t.Errorf("unsafe name %q = %v", name, got)
		}
	}
}
