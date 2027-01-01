package pdffonts

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"reflect"
	"slices"
)

// Adding glyphs to a CID-keyed CFF program: its charset, FDSelect and CharStrings are written anew where they stood,
// and the offsets of what follows them corrected in place.

var errCFFAdd = errors.New("a CFF program that cannot be extended")

// cffSection is a part of the program written anew.
type cffSection struct {
	start, end int
	data       []byte
}

// cffOperand is an integer operand of a DICT: its place in the program and its value.
type cffOperand struct{ at, size, value int }

// extendCFF adds a blank glyph and a copy of each CID of copies to the program. It returns their CIDs, the blank one's
// first, none of which is taken. The result is read again and must hold every glyph the program had.
func extendCFF(data []byte, copies []int, taken func(cid int) bool) ([]byte, []int, error) {
	old, err := parseCFFOutlines(data)
	if err != nil {
		return nil, nil, err
	}
	layout, err := readCFFLayout(data)
	if err != nil {
		return nil, nil, err
	}
	glyphs, fds := slices.Clone(old.charStrings), make([]int, len(old.charStrings))
	order := make([]int, len(old.charStrings))
	for cid, gid := range old.cidGlyph {
		order[gid] = cid
	}
	for gid := range fds {
		fds[gid] = old.selectFD(gid)
	}
	if len(old.privates) == 0 || len(old.cidGlyph) != len(glyphs) {
		return nil, nil, errCFFAdd
	}
	glyphs, fds = append(glyphs, blankCharString(old.privates[0])), append(fds, 0)
	for _, cid := range copies {
		gid, ok := old.cidGlyph[cid]
		if !ok {
			return nil, nil, errCFFAdd
		}
		glyphs, fds = append(glyphs, old.charStrings[gid]), append(fds, fds[gid])
	}
	cids := freeCIDs(old.cidGlyph, taken, 1+len(copies), layout.cidCount)
	if cids == nil {
		return nil, nil, errCFFAdd
	}
	order = append(order, cids...)
	layout.sections[0].data, layout.sections[1].data, layout.sections[2].data = writeCharset(order), writeFDSelect(fds), writeIndex(glyphs)
	extended, err := layout.splice(data)
	if err != nil {
		return nil, nil, err
	}
	return extended, cids, sameCFF(old, extended, order, glyphs, fds)
}

// freeCIDs are count CIDs the font does not use, the greatest below its CIDCount first after the ones in use.
func freeCIDs(used map[int]int, taken func(int) bool, count, limit int) []int {
	highest := 0
	for cid := range used {
		highest = max(highest, cid)
	}
	var free []int
	for cid := highest + 1; cid < min(limit, 0xFFFF) && len(free) < count; cid++ {
		if !taken(cid) {
			free = append(free, cid)
		}
	}
	for cid := highest - 1; cid > 0 && len(free) < count; cid-- {
		if _, has := used[cid]; !has && !taken(cid) {
			free = append(free, cid)
		}
	}
	if len(free) < count {
		return nil
	}
	return free
}

// blankCharString is a Type 2 charstring that draws nothing and does not advance.
func blankCharString(private cffPrivate) []byte {
	if private.defaultWidth == 0 {
		return []byte{14} // endchar
	}
	fixed := int32(math.Round(-private.nominalWidth * 65536)) // the width, less the nominal one, as 16.16
	return append(binary.BigEndian.AppendUint32([]byte{255}, uint32(fixed)), 14)
}

// cffLayout is where a program's parts and the operands that point to them stand.
type cffLayout struct {
	sections [3]cffSection // charset, FDSelect, CharStrings
	offsets  []cffOperand  // every operand that is an offset from the program's beginning
	cidCount int
}

func readCFFLayout(data []byte) (*cffLayout, error) {
	r := &cffReader{data: data}
	_, at, err := r.index(int(data[2]))
	if err != nil {
		return nil, err
	}
	tops, end, err := r.index(at)
	if err != nil || len(tops) != 1 {
		return nil, errCFFAdd
	}
	top := dictOperands(tops[0], end-len(tops[0]))
	layout := &cffLayout{cidCount: 8720}
	if count := top[1234]; len(count) == 1 {
		layout.cidCount = count[0].value
	}
	for _, op := range []int{15, 1237, 17, 1236} {
		if len(top[op]) != 1 || top[op][0].size != 5 {
			return nil, errCFFAdd
		}
		layout.offsets = append(layout.offsets, top[op][0])
	}
	dicts, end, err := r.index(top[1236][0].value)
	if err != nil {
		return nil, err
	}
	for _, dict := range slices.Backward(dicts) {
		end -= len(dict)
		private := dictOperands(dict, end)[18]
		if len(private) != 2 || private[1].size != 5 {
			return nil, errCFFAdd
		}
		layout.offsets = append(layout.offsets, private[1])
	}
	glyphs, end, err := r.index(top[17][0].value)
	if err != nil {
		return nil, err
	}
	charset, selector := top[15][0].value, top[1237][0].value
	layout.sections = [3]cffSection{{start: charset, end: charsetEnd(data, charset, len(glyphs))},
		{start: selector, end: selectorEnd(data, selector, len(glyphs))}, {start: top[17][0].value, end: end}}
	for _, section := range layout.sections {
		if section.start < 4 || section.end <= section.start || section.end > len(data) {
			return nil, errCFFAdd
		}
	}
	return layout, nil
}

// dictOperands are the integer operands of a DICT that begins at an offset of the program, by operator (1200 and more
// for the operators of two bytes).
func dictOperands(dict []byte, offset int) map[int][]cffOperand {
	found, operands := map[int][]cffOperand{}, []cffOperand{}
	for at := 0; at < len(dict); {
		switch b0 := int(dict[at]); {
		case b0 == 12 && at+1 < len(dict):
			found[1200+int(dict[at+1])], operands, at = operands, nil, at+2
		case b0 <= 21:
			found[b0], operands, at = operands, nil, at+1
		case b0 == 30:
			next := skipReal(dict, at+1)
			operands, at = append(operands, cffOperand{at: offset + at, size: 0}), next
		default:
			value, next := cffInteger(dict, at)
			operands, at = append(operands, cffOperand{at: offset + at, size: next - at, value: value}), next
		}
	}
	return found
}

// charsetEnd and selectorEnd are the offsets after a charset and an FDSelect of count glyphs.
func charsetEnd(data []byte, at, count int) int {
	if at >= len(data) {
		return 0
	}
	format, pos := data[at], at+1
	if format == 0 {
		return pos + 2*(count-1)
	}
	for gid := 1; gid < count && pos+3 < len(data); {
		left := int(data[pos+2])
		pos += 3
		if format == 2 {
			left, pos = left<<8|int(data[pos]), pos+1
		}
		gid += left + 1
	}
	return pos
}

func selectorEnd(data []byte, at, count int) int {
	if at+3 > len(data) {
		return 0
	}
	if data[at] == 0 {
		return at + 1 + count
	}
	return at + 3 + 3*int(binary.BigEndian.Uint16(data[at+1:])) + 2
}

// splice writes the sections in place of the old ones and moves the offsets of what stands after them.
func (l *cffLayout) splice(data []byte) ([]byte, error) {
	sections := l.sections[:]
	slices.SortFunc(sections, func(a, b cffSection) int { return a.start - b.start })
	patched := slices.Clone(data)
	for _, operand := range l.offsets {
		moved := operand.value
		for _, section := range sections {
			if section.start < operand.value {
				moved += len(section.data) - (section.end - section.start)
			}
		}
		binary.BigEndian.PutUint32(patched[operand.at+1:], uint32(moved)) //nolint:gosec // an offset within the program
	}
	var out bytes.Buffer
	at := 0
	for _, section := range sections {
		if section.start < at {
			return nil, errCFFAdd
		}
		out.Write(patched[at:section.start])
		out.Write(section.data)
		at = section.end
	}
	out.Write(patched[at:])
	return out.Bytes(), nil
}

// sameCFF reads the extended program: the glyphs, their CIDs and dictionaries must be those meant, and all else as it was.
func sameCFF(old *cffOutlines, extended []byte, order []int, glyphs [][]byte, fds []int) error {
	again, err := parseCFFOutlines(extended)
	if err != nil {
		return err
	}
	if !slices.EqualFunc(again.charStrings, glyphs, bytes.Equal) || again.scale != old.scale ||
		!slices.EqualFunc(again.global, old.global, bytes.Equal) || !reflect.DeepEqual(again.privates, old.privates) {
		return errCFFAdd
	}
	for gid, cid := range order {
		if again.cidGlyph[cid] != gid || again.selectFD(gid) != fds[gid] {
			return errCFFAdd
		}
	}
	return nil
}

// writeCharset is a charset of the CIDs of the glyphs after the first: ranges when they are shorter than a list.
func writeCharset(order []int) []byte {
	list, ranges := []byte{0}, []byte{2}
	for at := 1; at < len(order); {
		left := 0
		for at+left+1 < len(order) && order[at+left+1] == order[at]+left+1 {
			left++
		}
		ranges = binary.BigEndian.AppendUint16(ranges, uint16(order[at])) //nolint:gosec // a CID
		ranges = binary.BigEndian.AppendUint16(ranges, uint16(left))      //nolint:gosec // fewer than the glyphs
		at += left + 1
	}
	for _, cid := range order[1:] {
		list = binary.BigEndian.AppendUint16(list, uint16(cid)) //nolint:gosec // a CID
	}
	if len(list) < len(ranges) {
		return list
	}
	return ranges
}

// writeFDSelect is an FDSelect of ranges (format 3).
func writeFDSelect(fds []int) []byte {
	var ranges []byte
	count := 0
	for gid, fd := range fds {
		if gid == 0 || fds[gid-1] != fd {
			ranges = append(binary.BigEndian.AppendUint16(ranges, uint16(gid)), byte(fd)) //nolint:gosec // a glyph index
			count++
		}
	}
	out := binary.BigEndian.AppendUint16([]byte{3}, uint16(count))                 //nolint:gosec // at most the glyphs
	return binary.BigEndian.AppendUint16(append(out, ranges...), uint16(len(fds))) //nolint:gosec // the glyphs
}

// writeIndex is an INDEX of items.
func writeIndex(items [][]byte) []byte {
	total := 1
	for _, item := range items {
		total += len(item)
	}
	size := 1
	for total>>(8*size) != 0 {
		size++
	}
	out := append(binary.BigEndian.AppendUint16(nil, uint16(len(items))), byte(size)) //nolint:gosec // at most 65535 glyphs
	offset := 1
	put := func(value int) {
		for shift := 8 * (size - 1); shift >= 0; shift -= 8 {
			out = append(out, byte(value>>shift))
		}
	}
	put(offset)
	for _, item := range items {
		offset += len(item)
		put(offset)
	}
	for _, item := range items {
		out = append(out, item...)
	}
	return out
}
