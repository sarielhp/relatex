package media

import "fmt"

// frameSlackSP is how far apart, in scaled points (2bp), a declared frame's edges and the drawing's lie.
const frameSlackSP = 131_564

// Sheet is what one page of the glyph map says of its pictures.
type Sheet struct {
	// Height is the page's, in scaled points; the frames' y runs down from the top, the positions' up.
	Height int64
	// Frames are the declared boxes [left, top, right, bottom] of the pictures that set text.
	Frames [][]int64
	// Lettered are the graphic contexts, printed, that set a glyph on the page.
	Lettered map[string]bool
}

// Overlaid reports whether some picture directly follows another, so that the sheets are worth reading.
func (r *Rendered) Overlaid() bool { return len(r.follows) > 0 }

// Overlay joins xfig's .pdf_t pairs into one figure: a drawing that sets no text, and the picture directly
// after it in a paragraph's items that sets the labels and declares a frame equal to the drawing's box. The
// labels may hang out of the drawing, so only the declared frame tells their place (books 0005, 0006).
func (r *Rendered) Overlay(sheets map[string]Sheet) {
	r.drawing, r.labels = map[pictureKey]any{}, map[pictureKey]any{}
	for key, box := range r.boxes {
		sheet, ok := sheets[fmt.Sprint(key.page)]
		if !ok || sheet.Lettered[fmt.Sprint(key.context)] {
			continue
		}
		for _, next := range r.follows[key.context] {
			over := pictureKey{next, key.page}
			if sheet.Lettered[fmt.Sprint(next)] && sheet.declares(box, r.boxes[over]) {
				r.labels[key], r.drawing[over] = next, key.context
				break
			}
		}
	}
}

// declares reports whether a frame lying in the labels' box equals the drawing's box.
func (s Sheet) declares(drawing, labels []int64) bool {
	if len(drawing) != 4 || len(labels) != 4 {
		return false
	}
	for _, frame := range s.Frames {
		if len(frame) != 4 {
			continue
		}
		box := []int64{frame[0], s.Height - frame[3], frame[2], s.Height - frame[1]}
		if sameBox(box, drawing) && box[0] >= labels[0]-frameSlackSP && box[1] >= labels[1]-frameSlackSP &&
			box[2] <= labels[2]+frameSlackSP && box[3] <= labels[3]+frameSlackSP {
			return true
		}
	}
	return false
}

func sameBox(first, second []int64) bool {
	for i, edge := range first {
		if edge-second[i] > frameSlackSP || second[i]-edge > frameSlackSP {
			return false
		}
	}
	return true
}

// underLabels reports whether the picture is the labels of a drawing already rendered on the page: the
// drawing's crop holds them.
func (r *Rendered) underLabels(context, page any) bool {
	drawing, ok := r.drawing[pictureKey{context, page}]
	return ok && r.rendered[pictureKey{drawing, page}] > 0
}

// follows maps each picture's context to those of the pictures that are the very next item after it.
func follows(records []map[string]any) map[any][]any {
	next := map[any][]any{}
	for _, record := range records {
		if record["kind"] != "flow_candidate" {
			continue
		}
		items, _ := record["items"].([]any)
		for i := 1; i < len(items); i++ {
			before, after := graphicOf(items[i-1]), graphicOf(items[i])
			if before != nil && after != nil && before != after {
				next[before] = append(next[before], after)
			}
		}
	}
	return next
}

func graphicOf(item any) any {
	fields, _ := item.(map[string]any)
	if fields["type"] != "graphic" {
		return nil
	}
	return fields["graphic"]
}
