// Package roles is the registry of document roles (schemas/roles.json): which roles
// the collector, the reading and the document know, and how each output treats a container it has no code of its
// own for. The table is roles_gen.go, written by tools/generate_roles; this file only reads it.
package roles

// Special marks an output whose own code renders the role; Omit one that leaves it out.
const (
	Special = "special"
	Omit    = "omit"
)

// Role is one registry entry. Document is "container", "block" or "" (no document node of that type); BlockAs
// is the document block type of a paragraph set directly in the role's context; the output fields are a tag for
// the output's generic container rendering, Special or Omit ("" for a role that is no container).
type Role struct {
	Name                                 string
	Context, ReadingBlock, StructureNode bool
	Document, BlockAs                    string
	HTML, Markdown, Typst, TypstSource   string
}

var byName = func() map[string]Role {
	found := make(map[string]Role, len(All))
	for _, role := range All {
		found[role.Name] = role
	}
	return found
}()

// Lookup is the role named name.
func Lookup(name string) (Role, bool) {
	role, ok := byName[name]
	return role, ok
}

// Documents lists the roles that are document nodes of that kind ("container" or "block"), in registry order.
func Documents(kind string) []string {
	names := []string{}
	for _, role := range All {
		if role.Document == kind {
			names = append(names, role.Name)
		}
	}
	return names
}

// BlockAs is the document block type of a reading block of type kind: the role's block_as, else kind itself.
func BlockAs(kind string) string {
	if role, ok := byName[kind]; ok && role.BlockAs != "" {
		return role.BlockAs
	}
	return kind
}
