package pageverify

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// The lines of the ordinary PDF, short ones of scripts too, read from mutool's trace (mutool draw -F trace): a
// rule of TeX is a stroke of two points or a filled rectangle.

// PageRule is a printed line in bp, y downward from the top of the page.
type PageRule struct {
	Page                     int
	Left, Top, Right, Bottom float64
}

const (
	thinRule = 1.6
	// shortestRule is the shortest line that is read, that of a fraction of single digits in a script.
	shortestRule = 2.0
)

var (
	tracePage = regexp.MustCompile(`<page number="(\d+)"`)
	// bareTracePage begins the record of a page without its number.
	bareTracePage = regexp.MustCompile(`(?m)^<page `)
	tracePath     = regexp.MustCompile(`^\s*<(?:stroke_path linewidth="([^"]+)"|fill_path ).*\btransform="([^"]+)"`)
	tracePoint    = regexp.MustCompile(`^\s*<(?:moveto|lineto) x="([^"]+)" y="([^"]+)"`)
	traceEnd      = regexp.MustCompile(`</(?:stroke|fill)_path>`)
)

type openPath struct {
	stroke float64
	drawn  bool
	matrix []float64
	points [][2]float64
}

type traceReader struct {
	path  *openPath
	page  int
	rules []PageRule
}

// NumberPages writes the page numbers MuPDF before 1.28 leaves out of its trace (Ubuntu 24.04 has 1.23).
func NumberPages(trace []byte) []byte {
	if bytes.Contains(trace, []byte("<page number=")) {
		return trace
	}
	page := 0
	return bareTracePage.ReplaceAllFunc(trace, func([]byte) []byte {
		page++
		return fmt.Appendf(nil, `<page number="%d" `, page)
	})
}

// ReadRules reads the thin rules of a trace; a trace without a page is an error.
func ReadRules(trace io.Reader) ([]PageRule, error) {
	reader := bufio.NewReaderSize(trace, 1<<16)
	found := traceReader{}
	for {
		line, err := reader.ReadString('\n')
		if line != "" {
			found.take(line)
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read the trace of the PDF: %w", err)
		}
	}
	if found.page == 0 {
		return nil, errors.New("the trace of the PDF has no page")
	}
	return found.rules, nil
}

func (t *traceReader) take(line string) {
	if strings.Contains(line, "<page number=") {
		if match := tracePage.FindStringSubmatch(line); match != nil {
			t.page, _ = strconv.Atoi(match[1])
		}
	}
	if strings.Contains(line, "_path") && t.begin(line) {
		return
	}
	if t.path == nil {
		return
	}
	switch match := tracePoint.FindStringSubmatch(line); {
	case match != nil:
		t.path.points = append(t.path.points, [2]float64{decimal(match[1]), decimal(match[2])})
	case strings.Contains(line, "<curveto"):
		t.path = nil
	case traceEnd.MatchString(line):
		t.finish()
	}
}

func (t *traceReader) begin(line string) bool {
	match := tracePath.FindStringSubmatch(line)
	if match == nil {
		return false
	}
	path := &openPath{drawn: match[1] != "", stroke: decimal(match[1])}
	for field := range strings.FieldsSeq(match[2]) {
		path.matrix = append(path.matrix, decimal(field))
	}
	t.path = path
	return true
}

func decimal(text string) float64 {
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0
	}
	return value
}

func (t *traceReader) finish() {
	path := t.path
	t.path = nil
	least, most := 4, 5
	if path.drawn {
		least, most = 2, 3
	}
	if len(path.points) < least || len(path.points) > most || len(path.matrix) < 6 {
		return
	}
	rule := path.bounds()
	half := float64(path.stroke * math.Hypot(path.matrix[0], path.matrix[1]) / 2)
	switch {
	case rule.Bottom-rule.Top < 0.01:
		rule.Top, rule.Bottom = rule.Top-half, rule.Bottom+half
	case rule.Right-rule.Left < 0.01:
		rule.Left, rule.Right = rule.Left-half, rule.Right+half
	case path.drawn:
		return
	}
	width, height := rule.Right-rule.Left, rule.Bottom-rule.Top
	if min(width, height) <= thinRule && max(width, height) >= shortestRule {
		rule.Page = t.page
		t.rules = append(t.rules, rule)
	}
}

// bounds is the box of the path's points on the page.
func (p *openPath) bounds() PageRule {
	m := p.matrix
	found := PageRule{Left: math.Inf(1), Top: math.Inf(1), Right: math.Inf(-1), Bottom: math.Inf(-1)}
	for _, point := range p.points {
		x := float64(m[0]*point[0]) + float64(m[2]*point[1]) + m[4]
		y := float64(m[1]*point[0]) + float64(m[3]*point[1]) + m[5]
		found.Left, found.Right = math.Min(found.Left, x), math.Max(found.Right, x)
		found.Top, found.Bottom = math.Min(found.Top, y), math.Max(found.Bottom, y)
	}
	return found
}
