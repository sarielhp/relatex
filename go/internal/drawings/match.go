package drawings

import (
	"errors"
	"path"
	"strings"
)

// ErrNoDrawing is that of a figure LaTeX did not draw: an image file, or a picture of another package.
var ErrNoDrawing = errors.New("LaTeX drew no TikZ or xy-pic picture there")

// Book is the drawings of one run, found by where they start in the source.
type Book struct {
	at map[place][]*Record
}

type place struct {
	file string
	line int
}

// NewBook orders the drawings of a run.
func NewBook(records []Record) *Book {
	book := &Book{at: map[place][]*Record{}}
	for index := range records {
		record := &records[index]
		where := placeOf(record.File, record.Line)
		book.at[where] = append(book.at[where], record)
	}
	return book
}

func placeOf(file string, line int) place {
	return place{file: path.Clean(strings.ReplaceAll(file, `\`, "/")), line: line}
}

// Describe puts the drawing that starts at a line of a file into words. Two drawings that start on one line cannot be told apart.
func (b *Book) Describe(file string, line int) (Words, error) {
	switch records := b.at[placeOf(file, line)]; len(records) {
	case 0:
		return Words{}, ErrNoDrawing
	case 1:
		return Describe(records[0])
	}
	return Words{}, errors.New("several drawings start on this line")
}
