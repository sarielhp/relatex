package macroreport

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const bodyWidth = 100

// GradeCount is how many of the paper's own macros have a grade, and how often they are used.
type GradeCount struct {
	Grade  string `json:"grade"`
	Macros int    `json:"macros"`
	Uses   int    `json:"uses"`
}

// Summary are the numbers of a report, for the paper's own files (style files with the paper are counted apart).
type Summary struct {
	Commands     int          `json:"commands"`
	Environments int          `json:"environments"`
	Declarations int          `json:"declarations"`
	Switches     int          `json:"switches"`
	Unused       int          `json:"unused"`
	NotSeen      int          `json:"notSeenNotCertain"`
	Twice        int          `json:"definedTwice"`
	Hides        int          `json:"hidesStandard"`
	Settings     int          `json:"changesSettings"`
	Switched     int          `json:"dependsOnSwitch"`
	Style        int          `json:"inStyleFiles"`
	Grades       []GradeCount `json:"grades"`
}

// Summary counts the report.
func (r Report) Summary() Summary {
	s := Summary{}
	for _, grade := range Grades {
		s.Grades = append(s.Grades, GradeCount{Grade: grade})
	}
	for _, m := range r.Macros {
		if m.Style {
			s.Style++
			continue
		}
		s.count(m)
	}
	return s
}

func (s *Summary) count(m Macro) {
	switch m.Kind {
	case "command":
		s.Commands++
	case "environment":
		s.Environments++
	case "declaration":
		s.Declarations++
	default:
		s.Switches++
	}
	s.Unused += one(m.Unused)
	s.NotSeen += one(m.Unsure)
	s.Twice += one(m.Twice)
	s.Hides += one(m.Hides && !m.Setting && m.Inside == "")
	s.Settings += one(m.Hides && m.Setting)
	s.Switched += one(m.Switched)
	if i := slices.Index(Grades, m.Grade); i >= 0 {
		s.Grades[i].Macros++
		s.Grades[i].Uses += m.TextUses + m.MacroUses + m.TokenUses
	}
}

func one(b bool) int {
	if b {
		return 1
	}
	return 0
}

// display is a macro's name as the author writes it.
func (m *Macro) display() string {
	switch m.Kind {
	case "command":
		return `\` + m.Name
	case "switch":
		return `\` + m.Name
	}
	return "{" + m.Name + "}"
}

func (m *Macro) place() string { return fmt.Sprintf("%s:%d", m.File, m.Line) }

func places(definitions []Definition) string {
	var list []string
	for _, d := range definitions {
		place := fmt.Sprintf("%s:%d (%s)", d.File, d.Line, d.By)
		if d.InForce == "yes" {
			place += " [in force]"
		}
		list = append(list, place)
	}
	return strings.Join(list, ", ")
}

// Text is the report for the author: the numbers, the groups worth acting on, then every macro.
func (r Report) Text() string {
	var out strings.Builder
	r.summaryText(&out)
	own, style := r.split()
	group(&out, own, "Unused (nothing in the text reaches them)", func(m Macro) (string, bool) {
		return m.place() + noteText(m), m.Unused
	})
	group(&out, own, "Not seen in use, but not certain", func(m Macro) (string, bool) { return m.place() + "  " + m.Doubt, m.Unsure })
	group(&out, own, "Defined twice", func(m Macro) (string, bool) { return places(m.Definitions), m.Twice })
	group(&out, own, "Replaces a command of LaTeX or of a package", func(m Macro) (string, bool) {
		return m.place() + "  " + m.By + noteText(m), m.Hides && !m.Setting && m.Inside == ""
	})
	group(&out, own, "\\providecommand of a name that was already defined (no effect)", func(m Macro) (string, bool) {
		return m.place(), m.NoEffect
	})
	group(&out, own, "Depends on a switch", func(m Macro) (string, bool) { return conditionText(m), m.Switched })
	r.switchText(&out)
	table(&out, "All macros of the paper's files", own)
	styleText(&out, style)
	if len(r.ByCommand) > 0 {
		fmt.Fprintf(&out, "\nAlso defined, by a command and not written out (TeX saw it): \\%s\n", strings.Join(r.ByCommand, `, \`))
	}
	if len(r.Notes) > 0 {
		out.WriteString("\nNotes\n")
		for _, note := range r.Notes {
			out.WriteString("  " + note + "\n")
		}
	}
	return printable(out.String())
}

// printable writes the control characters of the source out, so that none reaches the terminal as an instruction.
func printable(report string) string {
	var out strings.Builder
	for _, r := range report {
		if unicode.IsControl(r) && r != '\n' {
			fmt.Fprintf(&out, `\x%02x`, r)
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

func (r Report) split() (own, style []Macro) {
	for _, m := range r.Macros {
		if m.Style {
			style = append(style, m)
		} else {
			own = append(own, m)
		}
	}
	return own, style
}

func (r Report) summaryText(out *strings.Builder) {
	s := r.Summary()
	fmt.Fprintf(out, "Macros of %s\n\n", r.Main)
	fmt.Fprintf(out, "In the paper's own files: commands %d, environments %d, theorem-like declarations %d, switches %d. In style files with the paper: %d.\n",
		s.Commands, s.Environments, s.Declarations, s.Switches, s.Style)
	fmt.Fprintf(out, "Unused %d, defined twice %d, replacing a standard command %d, changing a LaTeX setting %d, depending on a switch %d.\n",
		s.Unused, s.Twice, s.Hides, s.Settings, s.Switched)
	if s.NotSeen > 0 {
		fmt.Fprintf(out, "Not seen in use, but not certain to be unused (the reasons are below): %d.\n", s.NotSeen)
	}
	if late := r.definedLate(); late > 0 {
		fmt.Fprintf(out, "Defined after \\begin{document}: %d.\n", late)
	}
	out.WriteString("\nHow hard to replace by what they stand for (macros, uses):\n")
	for _, g := range s.Grades {
		if g.Macros > 0 {
			fmt.Fprintf(out, "  %-12s %4d %6d\n", g.Grade, g.Macros, g.Uses)
		}
	}
}

// group lists the macros that in selects, with what it says of each.
func group(out *strings.Builder, macros []Macro, title string, in func(Macro) (string, bool)) {
	var lines []string
	for _, m := range macros {
		if detail, ok := in(m); ok && m.Kind != "switch" {
			lines = append(lines, fmt.Sprintf("  %-22s %s", m.display(), detail))
		}
	}
	if len(lines) > 0 {
		fmt.Fprintf(out, "\n%s: %d\n%s\n", title, len(lines), strings.Join(lines, "\n"))
	}
}

// lateNote marks a macro defined after \begin{document}; the printed report only counts these, as some papers define all theirs there.
const lateNote = "defined in the text"

func (r Report) definedLate() int {
	count := 0
	for _, m := range r.Macros {
		count += one(!m.Style && slices.Contains(m.Notes, lateNote))
	}
	return count
}

func noteText(m Macro) string {
	notes := slices.DeleteFunc(slices.Clone(m.Notes), func(note string) bool { return note == lateNote })
	if len(notes) == 0 {
		return ""
	}
	return "  (" + strings.Join(notes, "; ") + ")"
}

func conditionText(m Macro) string {
	var list []string
	for _, d := range m.Definitions {
		var tests []string
		for _, c := range d.Conditions {
			switch {
			case c.Argument:
				tests = append(tests, "inside an argument of "+c.Test)
			case c.Branch > 0:
				tests = append(tests, "else of "+c.Test)
			default:
				tests = append(tests, c.Test)
			}
		}
		item := fmt.Sprintf("%s:%d", d.File, d.Line)
		if len(tests) > 0 {
			item += " " + strings.Join(tests, ", ")
		}
		if d.InForce == "yes" {
			item += " [in force]"
		}
		list = append(list, item)
	}
	return strings.Join(list, "; ")
}

func (r Report) switchText(out *strings.Builder) {
	if len(r.Switches) == 0 {
		return
	}
	out.WriteString("\nSwitches at \\begin{document}\n")
	for _, s := range r.Switches {
		what := s.Value
		if s.Kind == "tested" {
			what = s.Value + " (the paper asks whether it is)"
		}
		fmt.Fprintf(out, "  %-22s %s\n", `\`+s.Name, what)
	}
}

// table is two lines a macro: what it is, then its body.
func table(out *strings.Builder, title string, macros []Macro) {
	fmt.Fprintf(out, "\n%s (uses: in the text + in other macros)\n", title)
	for _, m := range macros {
		if m.Kind == "switch" {
			continue
		}
		arguments := fmt.Sprintf("%d args", m.Args)
		if m.Optional {
			arguments += "+optional"
		}
		grade := m.Grade
		if m.Kind == "declaration" {
			grade = "declaration"
		}
		fmt.Fprintf(out, "  %-22s %-15s %4d+%-4d %-11s %s %s\n", m.display(), arguments, m.TextUses, m.MacroUses, grade, m.By, m.place())
		switch {
		case m.form == formCall:
			out.WriteString("      = (not known)\n")
		case m.Body != "":
			fmt.Fprintf(out, "      = %s\n", shownBody(m.Body))
		}
		if len(m.Causes) > 0 && m.Grade != "plain" {
			fmt.Fprintf(out, "      because: %s\n", strings.Join(m.Causes, ", "))
		}
	}
}

func clip(body string) string {
	body = strings.Join(strings.Fields(body), " ")
	if utf8.RuneCountInString(body) <= bodyWidth {
		return body
	}
	return string([]rune(body)[:bodyWidth-3]) + "..."
}

// shownBody is a body on one line, a space at either end made visible: it is part of the body.
func shownBody(body string) string {
	shown := clip(body)
	if strings.TrimLeft(body, " ") != body {
		shown = "␣" + shown
	}
	if strings.TrimRight(body, " ") != body {
		shown += "␣"
	}
	return shown
}

// styleText lists per style file how many macros it defines and which of them the paper uses.
func styleText(out *strings.Builder, macros []Macro) {
	var files []string
	for _, m := range macros {
		if !slices.Contains(files, m.File) {
			files = append(files, m.File)
		}
	}
	if len(files) > 0 {
		out.WriteString("\nStyle and class files with the paper (--json has them in full)\n")
	}
	for _, file := range files {
		count := 0
		var used []string
		for _, m := range macros {
			if m.File != file {
				continue
			}
			count++
			if m.TextUses > 0 && m.Kind != "switch" {
				used = append(used, m.display())
			}
		}
		fmt.Fprintf(out, "  %s: %d defined; named in the text: %s\n", file, count, clip(cmpOr(strings.Join(used, " "), "none")))
	}
}

func cmpOr(a, b string) string {
	if a == "" {
		return b
	}
	return a
}
