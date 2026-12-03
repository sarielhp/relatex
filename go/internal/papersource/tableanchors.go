package papersource

import (
	"fmt"
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/pdfpaint"
	"github.com/sarielhp/relatex/internal/reading"
)

var captionPhantom = regexp.MustCompile(`\A\{\{\\caption@xref \{([^{}]+)\}\{ on input line [0-9]+\}\}\{[^{}]+\}\{[^{}]*\}\{(section\*\.[0-9]+)\}\{\}\}\s*\z`)
var auxiliaryInput = regexp.MustCompile(`\A\\@input\{([^{}]+\.aux)\}\z`)

// loadTableAnchors binds caption-package labels that bypass the collector's label hook.
// The settled auxiliary file names the destination and the shipped PDF places it in a table.
func (s *Source) loadTableAnchors(input *reading.StreamInput) error {
	wanted := missingNamedLabels(input)
	output := s.adapter + "/output/"
	aux := s.job + ".aux"
	if len(wanted) == 0 || len(input.RichTablePresences) == 0 || s.manifest[output+aux] == "" || s.manifest[s.streamPath+".glyphs.jsonl"] == "" {
		return nil
	}
	labels, err := s.auxiliaryTableAnchors(output, aux, wanted)
	if err != nil {
		return err
	}
	if len(labels) == 0 {
		return nil
	}
	pdf, err := s.pdf()
	if err != nil {
		return err
	}
	names := map[string]bool{}
	for _, anchor := range labels {
		names[anchor] = true
	}
	destinations := pdfpaint.NamedDestinations(pdf, names)
	if len(destinations) == 0 {
		return nil
	}
	input.TableAnchors, err = s.matchTableAnchors(input.FlowCandidates, labels, destinations)
	return err
}

func missingNamedLabels(input *reading.StreamInput) map[string]bool {
	wanted := map[string]bool{}
	for _, ref := range input.References {
		name, ok := ref.Target.(string)
		if !ok {
			continue
		}
		if named, seen := wanted[name]; !seen || named {
			wanted[name] = ref.Selector == `\hyperref`
		}
	}
	for _, label := range input.Labels {
		if name, ok := label.Name.(string); ok {
			wanted[name] = false
		}
	}
	for name, named := range wanted {
		if !named {
			delete(wanted, name)
		}
	}
	return wanted
}

// The settled job's \@input paths are relative to its output directory, including nested inputs.
func (s *Source) auxiliaryTableAnchors(output, aux string, wanted map[string]bool) (map[string]string, error) {
	anchors := map[string]string{}
	seenFiles := map[string]bool{}
	files := []string{aux}
	for len(files) > 0 {
		file := files[0]
		files = files[1:]
		if seenFiles[file] {
			continue
		}
		seenFiles[file] = true
		if relative(file) != nil || s.manifest[output+file] == "" {
			return nil, nil // The available evidence cannot establish label uniqueness.
		}
		data, err := s.readArtifact(output + file)
		if err != nil {
			return nil, err
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			line = strings.TrimSpace(line)
			if match := auxiliaryInput.FindStringSubmatch(line); match != nil {
				files = append(files, path.Clean(match[1]))
				continue
			}
			recordAuxiliaryAnchor(line, wanted, anchors)
		}
	}
	maps.DeleteFunc(anchors, func(_ string, anchor string) bool { return anchor == "" })
	return anchors, nil
}

func recordAuxiliaryAnchor(line string, wanted map[string]bool, anchors map[string]string) {
	entry, labelLine := strings.CutPrefix(line, `\newlabel{`)
	if !labelLine {
		return
	}
	name, value, _ := strings.Cut(entry, "}")
	if !wanted[name] {
		return
	}
	match := captionPhantom.FindStringSubmatch(value)
	if _, seen := anchors[name]; !seen && match != nil && match[1] == name {
		anchors[name] = match[2]
		return
	}
	anchors[name] = ""
}

type tableBounds struct {
	left, top, right, bottom float64
}

func (s *Source) matchTableAnchors(candidates []*reading.FlowCandidate, labels map[string]string,
	destinations map[string]pdfpaint.Destination) ([]reading.TableAnchor, error) {
	pages := map[int]map[int64]tableBounds{}
	for _, dest := range destinations {
		pages[dest.Page] = nil
	}
	owners := make(map[int64][]*reading.FlowItem, len(candidates))
	for _, candidate := range candidates {
		if owner, ok := candidate.Owner.(int64); ok {
			owners[owner] = candidate.Items
		}
	}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		if _, wanted := pages[page.Page]; wanted {
			pages[page.Page] = paintedTableBounds(page, owners)
		}
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	result := []reading.TableAnchor{}
	for label, anchor := range labels {
		dest, found := destinations[anchor]
		if !found {
			continue
		}
		if table := uniqueTableAt(dest, pages[dest.Page]); table > 0 {
			result = append(result, reading.TableAnchor{Label: label, Anchor: anchor, Table: table, Page: int64(dest.Page)})
		}
	}
	slices.SortFunc(result, func(a, b reading.TableAnchor) int { return strings.Compare(a.Label, b.Label) })
	return result, nil
}

func paintedTableBounds(page glyphMapPage, owners map[int64][]*reading.FlowItem) map[int64]tableBounds {
	glyphs := page.Glyphs
	count := len(glyphs.Text)
	if len(glyphs.DX) != count || len(glyphs.DY) != count || len(glyphs.EX) != count || len(glyphs.Owner) != count ||
		len(glyphs.Slot) != count || len(glyphs.Flags) != count || len(glyphs.Font) != count || len(glyphs.Char) != count {
		return nil
	}
	bounds := map[int64]tableBounds{}
	var x, y int64
	for i := range count {
		x, y = x+glyphs.DX[i], y+glyphs.DY[i]
		items := owners[glyphs.Owner[i]]
		slot := glyphs.Slot[i]
		if slot < 1 || slot > int64(len(items)) {
			continue
		}
		table, _ := items[slot-1].Table.(int64)
		if table <= 0 {
			continue
		}
		// Omitting a table glyph can turn overlapping tables into an apparent unique match.
		if _, transformed := page.Matrices[strconv.Itoa(i+1)]; transformed || glyphs.Flags[i]&unknownPosition != 0 {
			return nil
		}
		metric := page.Metrics[fmt.Sprintf("%d:%d", glyphs.Font[i], glyphs.Char[i])]
		if len(metric) < 3 {
			return nil
		}
		width := int64(math.Round(float64(metric[0]) * (1 + float64(glyphs.EX[i])/1_000_000)))
		glyph := tableBounds{geometry.SPToBP(float64(x)), geometry.SPToBP(float64(y - metric[1])),
			geometry.SPToBP(float64(x + width)), geometry.SPToBP(float64(y + metric[2]))}
		if box, seen := bounds[table]; seen {
			glyph = tableBounds{math.Min(box.left, glyph.left), math.Min(box.top, glyph.top),
				math.Max(box.right, glyph.right), math.Max(box.bottom, glyph.bottom)}
		}
		bounds[table] = glyph
	}
	return bounds
}

func uniqueTableAt(dest pdfpaint.Destination, tables map[int64]tableBounds) int64 {
	const rounding = 0.01 // PDF /XYZ values are rounded to a thousandth of a bp.
	var match int64
	for table, box := range tables {
		if dest.X < box.left-rounding || dest.X > box.right+rounding || dest.Y < box.top-rounding || dest.Y > box.bottom+rounding {
			continue
		}
		if match != 0 {
			return 0
		}
		match = table
	}
	return match
}
