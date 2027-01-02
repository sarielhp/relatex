package macroreport

import "strings"

// cursor reads arguments from a token list as TeX's macro call would.
type cursor struct {
	tokens []tok
	at     int
}

func (c *cursor) done() bool { return c.at >= len(c.tokens) }

func (c *cursor) peek() tok {
	if c.done() {
		return tok{kind: space}
	}
	return c.tokens[c.at]
}

func (c *cursor) next() tok {
	t := c.peek()
	c.at++
	return t
}

func (c *cursor) skipSpaces() {
	for !c.done() && c.tokens[c.at].kind == space {
		c.at++
	}
}

// star consumes a * that follows.
func (c *cursor) star() bool {
	c.skipSpaces()
	if !c.peek().is("*") {
		return false
	}
	c.at++
	return true
}

// group is the content of the group that starts here; c stands behind it.
func (c *cursor) group() []tok {
	depth, start := 0, c.at+1
	for ; c.at < len(c.tokens); c.at++ {
		switch c.tokens[c.at].kind {
		case open:
			depth++
		case shut:
			depth--
		}
		if depth == 0 {
			c.at++
			return c.tokens[start : c.at-1]
		}
	}
	return c.tokens[min(start, len(c.tokens)):]
}

// argument is an undelimited argument: a group's content or one token.
func (c *cursor) argument() []tok {
	c.skipSpaces()
	for !c.done() && c.peek().cmd("par") {
		c.at++
		c.skipSpaces()
	}
	if c.done() || c.peek().kind == shut {
		return nil
	}
	if c.peek().kind == open {
		return c.group()
	}
	c.at++
	return c.tokens[c.at-1 : c.at]
}

// optional is a [..] argument, and whether there was one.
func (c *cursor) optional() ([]tok, bool) {
	mark := c.at
	c.skipSpaces()
	if !c.peek().is("[") {
		c.at = mark
		return nil, false
	}
	start, depth := c.at+1, 0
	for c.at++; c.at < len(c.tokens); c.at++ {
		t := c.tokens[c.at]
		switch {
		case t.kind == open:
			depth++
		case t.kind == shut:
			depth--
		case depth == 0 && t.is("]"):
			c.at++
			return c.tokens[start : c.at-1], true
		}
	}
	c.at = mark
	return nil, false
}

// name is the control sequence a definition names: \x, {\x} or \csname x\endcsname; "" for a parameter or
// anything built while TeX runs.
func (c *cursor) name() string {
	c.skipSpaces()
	if c.peek().cmd("csname") {
		c.at++
		return c.csname()
	}
	group := c.argument()
	inner := cursor{tokens: group}
	inner.skipSpaces()
	t := inner.next()
	if t.kind != command {
		return ""
	}
	if t.text == "csname" {
		return inner.csname()
	}
	return t.text
}

// csname is the literal name up to \endcsname, "" when it holds a command or a parameter.
func (c *cursor) csname() string {
	var name strings.Builder
	literal := true
	for !c.done() {
		t := c.next()
		if t.cmd("endcsname") {
			break
		}
		literal = literal && (t.kind == char || t.kind == space)
		name.WriteString(t.text)
	}
	if !literal {
		return ""
	}
	return strings.TrimSpace(name.String())
}

// word is a braced name such as an environment's: "" when it is not plain characters.
func (c *cursor) word() string {
	var name strings.Builder
	for _, t := range c.argument() {
		switch t.kind {
		case char:
			name.WriteString(t.text)
		case space:
		default:
			return ""
		}
	}
	return name.String()
}

// chars consumes the characters that follow and that accept takes.
func (c *cursor) chars(accept func(string) bool) string {
	var run strings.Builder
	for !c.done() && c.peek().kind == char && accept(c.peek().text) {
		run.WriteString(c.next().text)
	}
	return run.String()
}
