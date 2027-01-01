package typstsource

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The pairs of columns of an align have equal room at the sides and between them, those of a flalign all of it between
// them, and the numbers stand at the right edge, as amsmath sets them (books/0001 p. 12).
func TestSpreadColumns(t *testing.T) {
	typst, err := exec.LookPath("typst")
	if err != nil {
		t.Skip("typst is not installed")
	}
	// Four boxes of 1cm in a line of 10cm: 6cm are free.
	const four = `$#box(width: 1cm)&#box(width: 1cm)&#box(width: 1cm)&#box(width: 1cm)$`
	call := func(options, row string) string {
		return `#ltd-spread(2, math.equation(block: true, numbering: none, ` + four + `)` + options + `, (lead, room, pad) => [#metadata((lead, room, pad).map(it => it / 1cm)) <found> $` + row + `$ <ltd-aligned>])` + "\n"
	}
	const plain = `#box(width: 1cm)&#box(width: 1cm)&#h(room)#box(width: 1cm)&#box(width: 1cm)`
	const numbered = `#h(lead)` + plain + `&#h(pad)#box(width: 0.5cm)`
	const left = `& #box(width: 0.5cm)#h(lead) & ` + plain + `#h(pad)`
	source := tagClearance + "\n#set page(width: 10cm, height: 9cm, margin: 0cm)\n#set text(size: 10pt)\n" +
		call("", plain) + call(", flush: true", plain) + call("", numbered) + call(", flush: true", numbered) +
		call(", left: true", left) + call(", left: true, flush: true", left)
	file := filepath.Join(t.TempDir(), "main.typ")
	if err = os.WriteFile(file, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(typst, "query", file, "<found>", "--field", "value").Output()
	if err != nil {
		t.Fatalf("typst query: %v", err)
	}
	var found [][3]float64
	if err := json.Unmarshal(output, &found); err != nil {
		t.Fatal(err)
	}
	// The number of the third takes 0.5cm of the 2cm at the right; that of the fourth stands the width of an m from the formula.
	const em, half = 0.29, 0.176
	want := [][3]float64{{0, 2, 0}, {0, 6, 0}, {2, 2, 1.5}, {0, 5.5 - em, em},
		// A number at the left takes its room before the first pair, which stands in the middle's place where that is further.
		{1.5, 2, 2}, {half, 5.5 - half, 0}}
	if len(found) != len(want) {
		t.Fatalf("found %d displays: %s", len(found), output)
	}
	for i, row := range want {
		for j, length := range row {
			if math.Abs(found[i][j]-length) > 0.02 {
				t.Errorf("display %d: lead, room, pad = %.2f, want %.2f", i+1, found[i], row)
				break
			}
		}
	}
}
