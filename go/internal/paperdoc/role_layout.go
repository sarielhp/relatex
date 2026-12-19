package paperdoc

import "github.com/sarielhp/relatex/internal/frontpage"

// RoleLayoutPage aliases frontpage.RoleLayoutPage for document.json consumers.
type RoleLayoutPage = frontpage.RoleLayoutPage

// RoleLayoutBox aliases frontpage.RoleLayoutBox for document.json consumers.
type RoleLayoutBox = frontpage.RoleLayoutBox

// applyRoleMarks stamps RoleMark on math nodes whose formula ID was marked role_mark: true by the
// collector (inline script math inside authors/address/email roles, excluding footnotes and page
// decorations). It is a no-op when roleMarks is empty (older stored probes).
func applyRoleMarks(doc *Document, occurrences []MathOccurrenceIn, roleMarks map[int64]bool) {
	if doc == nil || len(roleMarks) == 0 {
		return
	}
	formulas := make(map[string]int64, len(occurrences))
	for _, occ := range occurrences {
		formulas[occ.ID] = occ.Formula
	}
	for _, node := range doc.Nodes {
		if node == nil || node.Type != "math" {
			continue
		}
		if formula, ok := formulas[node.Provenance.InspectionKey]; ok && roleMarks[formula] {
			node.RoleMark = true
		}
	}
}
