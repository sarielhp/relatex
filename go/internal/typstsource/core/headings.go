package core

// Headings is the headings unit's state, read by others (decision 204): a node's heading level and whether it is a
// heading, whether a heading is run in, and whether it prints a number. The unit installs its own type; until it
// does, no node is a heading.
type Headings interface {
	Level(id string) (int, bool)
	RunIn(id string) bool
	Numbered(id string) bool
	// BeginPass starts a pass: no segment, no shifted label, no format, and the heading plan made again.
	BeginPass(c *Ctx)
}

type noHeadings struct{}

func (noHeadings) Level(string) (int, bool) { return 0, false }
func (noHeadings) RunIn(string) bool        { return false }
func (noHeadings) Numbered(string) bool     { return false }

func (noHeadings) BeginPass(*Ctx) {}
