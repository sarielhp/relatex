package paperdoc

import (
	"testing"

	"github.com/sarielhp/relatex/internal/mathml"
)

func TestCheckArrayRows(t *testing.T) {
	math := mathml.ParsePaper(`<math xmlns="` + mathml.Namespace + `"><mtable><mtr><mtd/></mtr><mtr><mtd/></mtr></mtable></math>`)
	row := func(path, height string) mathml.ArrayRow {
		return mathml.ArrayRow{Path: path, Height: height, Depth: "0.3600em"}
	}
	first, second := row("/math/mtable[1]/mtr[1]", "0.8400em"), row("/math/mtable[1]/mtr[2]", "0.8400em")
	refused := func(rows ...mathml.ArrayRow) (failed bool) {
		defer func() { failed = recover() != nil }()
		checkArrayRows(&Node{ArrayRows: rows}, math)
		return false
	}
	if refused(first, second) || refused(second) {
		t.Error("the rows of an array are refused")
	}
	for name, rows := range map[string][]mathml.ArrayRow{"none": {}, "another order": {second, first}, "another path": {row("/math/mtable[1]/mtr[3]", "0.8400em")},
		"another unit": {row("/math/mtable[1]/mtr[1]", "8pt")}} {
		if !refused(rows...) {
			t.Errorf("%s: not refused", name)
		}
	}
	second.Close = true
	read := NodeFromMap((&Node{ID: "n", Type: "math", ArrayRows: []mathml.ArrayRow{first, second}}).Map())
	if len(read.ArrayRows) != 2 || read.ArrayRows[1] != second {
		t.Errorf("%+v", read.ArrayRows)
	}
}
