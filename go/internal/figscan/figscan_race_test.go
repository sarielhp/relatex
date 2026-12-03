package figscan

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

// ipePDF is a one-page PDF with an embedded Ipe source, enough for the pure Go reader.
func ipePDF(source string) []byte {
	return []byte("%PDF-1.4\n" +
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n" +
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 /MediaBox [0 0 300 200] >>\nendobj\n" +
		"3 0 obj\n<< /Type /Page /Parent 2 0 R >>\nendobj\n" +
		fmt.Sprintf("4 0 obj\n<< /Type /Ipe /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(source), source))
}

// TestPDFReaderEdges: a malformed PDF yields empty page boxes and no source instead of panicking,
// and a stream whose length runs past the file is an error.
func TestPDFReaderEdges(t *testing.T) {
	for _, data := range [][]byte{nil, {}, []byte("%PDF-1.7"), []byte("1 0 obj\n<< /Type /Page >>\nendobj")} {
		file := parsePDF(data)
		if boxes := file.pageBoxes(); len(boxes) != 0 {
			t.Errorf("pageBoxes of malformed %q = %v", data, boxes)
		}
		if source, err := file.ipeSource(); source != nil || err != nil {
			t.Errorf("ipeSource of malformed %q = %q, %v", data, source, err)
		}
	}
	broken := []byte("1 0 obj\n<< /Type /Ipe /Length 9999 >>\nstream\n<x/>\nendstream\nendobj")
	if source, err := parsePDF(broken).ipeSource(); err == nil || source != nil {
		t.Errorf("a stream past the file = %q, %v", source, err)
	}
}

// TestPureReadersConcurrently: parsing, page boxes, the embedded source and the path syntax are
// read-only, so many goroutines read one file and get the same answers.
func TestPureReadersConcurrently(t *testing.T) {
	source := `<ipe version="70005"><page><text pos="10 90">Some words</text></page></ipe>`
	pdf := ipePDF(source)
	file := parsePDF(pdf)
	boxes := file.pageBoxes()
	if len(boxes) != 1 || boxes[0].Width() != 300 || boxes[0].Height() != 200 {
		t.Fatalf("page boxes %v", boxes)
	}

	if _, err := Scan(pdf, 0, nil); err == nil {
		t.Error("page 0 was read")
	}
	if _, err := Scan(pdf, 1, &Box{}); err == nil || !strings.Contains(err.Error(), "empty box") {
		t.Errorf("an empty box = %v", err)
	}
	if parseMatrix("1 2 3") != identity || parseMatrix("bogus") != identity {
		t.Error("a malformed matrix is not the identity")
	}
	if parts := parsePath("0 0 m 10 0 l 20 20 30 20 30 30 u", identity); len(parts) != 2 ||
		parts[0].Shape != ShapePolyline || parts[1].Shape != ShapeSpline {
		t.Errorf("path parts %+v", parts)
	}

	errs := make(chan error, 8)
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 100 {
				if got := file.pageBoxes(); len(got) != 1 || got[0] != boxes[0] {
					errs <- errors.New("page boxes changed")
					return
				}
				embedded, err := file.ipeSource()
				if err != nil || string(embedded) != source {
					errs <- errors.New("embedded source changed")
					return
				}
				if parts := parsePath("0 0 m 10 0 l 10 10 l h", identity); len(parts) != 1 || parts[0].Shape != ShapePolygon {
					errs <- errors.New("path changed")
					return
				}
				for _, text := range []string{"", "m", "l 1 2", "e", "a 1 2", "1e999 1 m", "h"} {
					_ = parsePath(text, identity)
				}
			}
		})
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}
