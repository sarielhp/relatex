package core

import "example/typstmath"

type Scope interface {
	Nested() string
}

// Renderer embeds Scope: its method set is Render and Nested.
type Renderer interface {
	Render(c *Ctx) string
	Scope
}

type Theorems interface {
	Lookup(id string) string
}

type Counters struct {
	eq     int
	series map[string]int
	order  []string
}

func (c *Counters) Next() int { c.eq++; return c.eq }

// Bump mutates only by calling Next.
func (c *Counters) Bump() int { return c.Next() }

func (c *Counters) Peek() int { return c.eq }

// Copy has a value receiver: its write is to a copy.
func (c Counters) Copy() Counters { c.eq = 0; return c }

type Labels struct {
	names map[string]string
	pos   int
}

func (l *Labels) Set(key, value string) { l.names[key] = value }

func (l *Labels) Drop(key string) { delete(l.names, key) }

func (l *Labels) Get(key string) string { return l.names[key] }

type Base struct{}

// Widths has an embedded field, which counts one.
type Widths struct {
	Base
	MiniRef float64
}

type Ctx struct {
	Counters *Counters
	Labels   Labels
	Widths   *Widths
	Theorems Theorems
	Math     *typstmath.MathWriter
	Level    int

	renderer Renderer
}

func (c *Ctx) Renderer() Renderer { return c.renderer }

func (c *Ctx) Reset() { c.Counters.Next() }
