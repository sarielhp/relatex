package drawings

import (
	"fmt"
	"slices"
	"strings"
)

// The lengths a description keeps to (docs/guide/alt-good-descriptions.md); a large diagram may have more details than are usual.
const (
	altLength    = 150 // characters
	longWords    = 60
	detailsWords = 300
)

// Words is a drawing in words: a short text alternative, what it holds, and the details of its arrows.
type Words struct {
	Alt, Long, Details string
}

// Describe puts a drawing into words, or says why it cannot.
func Describe(record *Record) (Words, error) {
	found, err := understand(record)
	if err != nil {
		return Words{}, err
	}
	if err := found.name(); err != nil {
		return Words{}, err
	}
	words := Words{Alt: found.short()}
	rows, arrows := found.rows()+found.looks(), found.arrows()
	all := len(strings.Fields(rows)) + len(strings.Fields(arrows))
	switch {
	case all <= longWords:
		words.Long = rows + " " + arrows
	case all > detailsWords:
		return Words{}, fmt.Errorf("its description would have %d words", all)
	case len(strings.Fields(rows)) <= longWords:
		words.Long, words.Details = rows, arrows
	default:
		words.Long, words.Details = found.shape()+". The details name them one by one.", rows+" "+arrows
	}
	return words, nil
}

// name puts the words of all objects and labels into plain text, with the alphabet of a letter where two names are told apart by it.
func (d *diagram) name() error {
	fullNames := map[string]string{} // a plain name and the same name with its alphabets
	alphabets := false
	each := func(pieces []Piece) error {
		plain, err := say(pieces, false)
		if err != nil {
			return err
		}
		full, err := say(pieces, true)
		if err != nil {
			return err
		}
		if other, met := fullNames[plain]; met && other != full {
			alphabets = true
		}
		fullNames[plain] = full
		return nil
	}
	for index := range d.objects {
		if err := each(d.objects[index].words); err != nil {
			return err
		}
	}
	for index := range d.joins {
		for _, label := range d.joins[index].labels {
			if err := each(label); err != nil {
				return err
			}
		}
	}
	for index := range d.objects {
		d.objects[index].name, _ = say(d.objects[index].words, alphabets)
	}
	for index := range d.joins {
		joined := &d.joins[index]
		for _, label := range joined.labels {
			said, _ := say(label, alphabets)
			joined.names = append(joined.names, said)
		}
	}
	d.callObjects()
	return nil
}

// callObjects gives each object the name it is called by in a sentence: two objects of one name are the first and the second.
func (d *diagram) callObjects() {
	count, met := map[string]int{}, map[string]int{}
	for index := range d.objects {
		count[d.objects[index].name]++
	}
	for index := range d.objects {
		object := &d.objects[index]
		object.called = object.name
		if count[object.name] > 1 {
			object.called = "the " + ordinal(met[object.name]) + " " + object.name
			met[object.name]++
		}
	}
}

var ordinals = []string{"first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth"}

func ordinal(index int) string {
	if index < len(ordinals) {
		return ordinals[index]
	}
	return fmt.Sprintf("number %d", index+1)
}

// shape is how many objects there are, in how many rows, and what joins them.
func (d *diagram) shape() string {
	lines := 0
	for _, joined := range d.joins {
		if joined.style.plain() {
			lines++
		}
	}
	shape := fmt.Sprintf("A diagram of %d objects", len(d.objects))
	if rows := d.objects[len(d.objects)-1].row; rows > 1 && !d.free {
		shape += fmt.Sprintf(" in %d rows", rows)
	}
	var joined []string
	if arrows := len(d.joins) - lines; arrows > 0 {
		joined = append(joined, counted(arrows, "arrow"))
	}
	if lines > 0 {
		joined = append(joined, counted(lines, "line"))
	}
	return shape + ", joined by " + strings.Join(joined, " and ")
}

// short is the alternative text: the shape of the diagram, and its objects when they are few.
func (d *diagram) short() string {
	shape := d.shape()
	names := make([]string, len(d.objects))
	for index := range d.objects {
		names[index] = d.objects[index].name
	}
	if full := shape + ": " + strings.Join(names, "; ") + "."; len([]rune(full)) <= altLength {
		return full
	}
	return shape + "."
}

func counted(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", count, noun)
}

// rows lists the objects as they stand.
func (d *diagram) rows() string {
	var (
		text strings.Builder
		row  int
	)
	last := d.objects[len(d.objects)-1].row
	for index, object := range d.objects {
		switch {
		case object.row == row || d.free && index > 0:
			text.WriteString("; ")
		case d.free:
			text.WriteString("The objects: ")
		case last == 1:
			text.WriteString("The objects from left to right: ")
		default:
			if index > 0 {
				text.WriteString(". ")
			}
			fmt.Fprintf(&text, "Row %d: ", object.row)
		}
		row = object.row
		text.WriteString(object.name)
	}
	return text.String() + "."
}

// plain tells that a join has no head, hook or bar: a line.
func (s style) plain() bool {
	return s.heads == 0 && s.back == 0 && !s.hooked && !s.barred && !s.tailed
}

// noun is what arrows of this style are called.
func (s style) noun(many bool) string {
	var words []string
	if s.weight != "" {
		words = append(words, s.weight)
	}
	if s.colour != "" {
		words = append(words, s.colour)
	}
	if s.line != "" {
		words = append(words, s.line)
	}
	if s.double {
		words = append(words, "double")
	}
	if s.hooked {
		words = append(words, "hooked")
	}
	thing := "arrow"
	if s.heads == 0 && s.back == 0 {
		thing = "line"
	} else if s.back > 0 && s.heads > 0 {
		words = append(words, "two-way")
	}
	if many {
		thing += "s"
	}
	noun := strings.Join(append(words, thing), " ")
	switch {
	case s.heads > 1:
		noun += " with two heads"
	case s.barred:
		noun += " from a bar"
	case s.tailed:
		noun += " with a tail"
	case s.plain() && s.double:
		noun += " (equality)"
	}
	return noun
}

// arrows says every arrow, those of one style together.
func (d *diagram) arrows() string {
	var order []style
	groups := map[style][]join{}
	for _, joined := range d.joins {
		if joined.style.back > 0 && joined.style.heads == 0 {
			joined.from, joined.to = joined.to, joined.from
			joined.style.heads, joined.style.back = joined.style.back, 0
		}
		if groups[joined.style] == nil {
			order = append(order, joined.style)
		}
		groups[joined.style] = append(groups[joined.style], joined)
	}
	sentences := make([]string, len(order))
	for index, drawn := range order {
		noun := drawn.noun(len(groups[drawn]) > 1)
		sentences[index] = strings.ToUpper(noun[:1]) + noun[1:] + ": " + strings.Join(d.chains(groups[drawn]), "; ") + "."
	}
	return strings.Join(sentences, " ")
}

// chains says arrows of one style: arrows that follow one another along a row are said in one go, as a sequence is read.
func (d *diagram) chains(joins []join) []string {
	var said []string
	for len(joins) > 0 {
		chain := []join{joins[0]}
		joins = slices.Delete(joins, 0, 1)
		for !chain[0].style.plain() {
			next := slices.IndexFunc(joins, func(other join) bool { return d.follows(&chain[len(chain)-1], &other) })
			if next < 0 {
				break
			}
			chain = append(chain, joins[next])
			joins = slices.Delete(joins, next, next+1)
		}
		said = append(said, d.chain(chain))
	}
	return said
}

// follows tells that an arrow goes on where another ends, in the same row and the same direction.
func (d *diagram) follows(first, second *join) bool {
	a, b, c := &d.objects[first.from], &d.objects[first.to], &d.objects[second.to]
	if d.free {
		return second.from == first.to && d.passed(first.to) && first.from != first.to && second.to != first.from
	}
	return second.from == first.to && a.row == b.row && b.row == c.row && (b.column-a.column)*(c.column-b.column) > 0
}

// passed tells that one arrow comes to an object and one leaves it, and nothing else touches it.
func (d *diagram) passed(object int) bool {
	in, out := 0, 0
	for _, joined := range d.joins {
		if joined.to == object {
			in++
		}
		if joined.from == object {
			out++
		}
	}
	return in == 1 && out == 1
}

func (d *diagram) chain(joins []join) string {
	first := &joins[0]
	from := d.objects[first.from].called
	if len(joins) == 1 {
		return d.single(first)
	}
	steps := make([]string, len(joins))
	for index := range joins {
		step := "to " + d.objects[joins[index].to].called
		if names := joins[index].names; len(names) > 0 {
			step = "by " + strings.Join(names, " and ") + " " + step
		}
		steps[index] = step
	}
	return "from " + from + " " + strings.Join(steps, " then ")
}

func (d *diagram) single(joined *join) string {
	from, to := d.objects[joined.from].called, d.objects[joined.to].called
	path := "from " + from + " to " + to
	switch {
	case joined.from == joined.to:
		path = "from " + from + " back to itself"
	case joined.style.plain() || joined.style.back > 0:
		path = "between " + from + " and " + to
	}
	if len(joined.names) == 0 {
		return path
	}
	return strings.Join(joined.names, " and ") + ", " + path
}
