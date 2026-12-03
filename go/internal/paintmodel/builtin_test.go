package paintmodel

import (
	"encoding/base64"
	"testing"
)

// eurosym's feymr10 as LuaTeX embeds it in slides/0016 (no /Encoding in the font dictionary): the cleartext part of
// its program names byte 101 "e" (the euro sign's glyph).
const feymr10Cleartext = "%!PS-AdobeFont-1.0: TeX-feymr10 1.0\n/FontInfo 12 dict dup begin\nend readonly def\n" +
	"/FontName /TeX-feymr10 def\n/Encoding 256 array\n0 1 255 {1 index exch /.notdef put} for\n" +
	"dup 101 /e put\nreadonly def\ncurrentdict end\ncurrentfile eexec\n"

func TestBuiltInEncodingVector(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte(feymr10Cleartext))
	got, err := decodeEncodingVector(map[string]any{BuiltInKey: encoded})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != (namedSlot{code: "101", name: "e"}) {
		t.Errorf("built-in vector = %v", got)
	}
	refused := []struct{ program, message string }{
		{"/Encoding StandardEncoding def\n", "Built-in Type 1 encoding is not one explicit array"},
		{feymr10Cleartext + feymr10Cleartext, "Built-in Type 1 encoding is not one explicit array"},
		{"/Encoding 256 array\ndup 101 /e put\n1 index pop\nreadonly def\n", "Built-in Type 1 encoding is not one explicit array"},
		{"/Encoding 256 array\ndup 101 /e put\ndup 101 /f put\nreadonly def\n", "Invalid built-in Type 1 encoding entry"},
		{"/Encoding 256 array\ndup 256 /e put\nreadonly def\n", "Invalid built-in Type 1 encoding entry"},
	}
	for _, test := range refused {
		program := base64.StdEncoding.EncodeToString([]byte(test.program))
		_, err := decodeEncodingVector(map[string]any{BuiltInKey: program})
		assertRefusal(t, err, test.message)
	}
	// The key alone: beside /Differences, or without its program, it is no built-in encoding.
	if _, err := decodeEncodingVector(map[string]any{BuiltInKey: encoded, "/Differences": []any{}}); err == nil {
		t.Error("mixed evidence accepted")
	}
	_, missingEncoding := decodeEncodingVector(nil)
	assertRefusal(t, missingEncoding, "Named slot binding requires explicit PDF encoding differences")
}
