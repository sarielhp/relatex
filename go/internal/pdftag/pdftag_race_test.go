package pdftag

import (
	"sync"
	"testing"
)

// raceStreams are truncated, unbalanced and adversarial content streams.
var raceStreams = [][]byte{
	[]byte("("), []byte("(unterminated"), []byte("<41"), []byte("[1 2"), []byte("<< /A 1"),
	[]byte("<< /A (x) /B [1 2"), []byte("BI /W 1 /H 1 ID x"), []byte("BI /W 1 ID (not an image) EI"),
	[]byte("]"), []byte("\\"), []byte("% only a comment"), []byte("42 true null /Name"),
	[]byte("\x00\x01\x02"), []byte("BT /F1 10 Tf (ab) Tj ET"),
}

// racePackets are malformed qpdf dictionaries, one defect each.
var racePackets = []string{
	`{"qpdf":`, `{"qpdf":[{"jsonversion":2},`, `null`, `[]`, `{"qpdf":[]}`,
	`{"qpdf":[{"jsonversion":1},{}]}`, `{"qpdf":[{"jsonversion":2},{"obj:x":{"value":1}}]}`,
	`{"qpdf":[{"jsonversion":2},{"trailer":{"value":[]}}]}`,
	`{"qpdf":[{"jsonversion":2},{"obj:2 0 R":{}}]}`,
}

// TestConcurrentMalformedParsing: lexer, string decoding and qpdf dictionary parsing run side
// by side on malformed input; each call either refuses or returns, never panics.
func TestConcurrentMalformedParsing(t *testing.T) {
	bodies := [][]byte{nil, []byte(`\\`), []byte(`\`), []byte(`\7`), []byte(`\777`), []byte(`\q`), []byte("\r\n"), []byte(`(nested)`)}
	parse := func(content []byte) {
		defer func() {
			if raised := recover(); raised != nil {
				t.Errorf("parseContent(%q) panicked: %v", content, raised)
			}
		}()
		_, _ = parseContent(content)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 25 {
				for _, content := range raceStreams {
					parse(content)
				}
				for _, body := range bodies {
					_ = literalBytes(body)
					_ = hexBytes(append(append([]byte("<"), body...), '>'))
				}
				for _, packet := range racePackets {
					if _, _, err := decodeQPDF([]byte(packet)); err == nil {
						t.Errorf("decodeQPDF accepted malformed packet %s", packet)
					}
				}
			}
		})
	}
	wg.Wait()
}
