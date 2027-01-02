package macroreport

import (
	"slices"
	"strings"
)

// Grades say what a tool that replaces a macro by what it stands for has to deal with, from the easiest.
var Grades = []string{"plain", "optional", "conditional", "assigns", "defines", "reads ahead", "catcodes", "unknown"}

const (
	gradePlain = iota
	gradeOptional
	gradeConditional
	gradeAssigns
	gradeDefines
	gradeReadsAhead
	gradeCatcodes
	gradeUnknown // what to put in place of a use is not known
)

// causeWords are the commands that make a body harder than substitution, by grade.
var causeWords = map[int]string{
	gradeConditional: `ifthenelse @ifundefined iftoggle ifbool ifdef ifundef ifcsdef ifcsundef ifdefempty ifstrempty ifblank
ifdefstring ifstrequal IfBooleanTF IfBooleanT IfBooleanF IfNoValueTF IfNoValueT IfNoValueF IfValueTF IfValueT IfValueF
IfBlankTF @ifpackageloaded @ifclassloaded IfFileExists ifdefined ifcsname`,
	gradeAssigns: `def gdef edef xdef let futurelet@ renewcommand setlength addtolength settowidth settoheight settodepth
setcounter addtocounter stepcounter refstepcounter advance multiply divide global setbox savebox sbox usebox@
selectfont fontsize fontfamily fontseries fontshape usefont parindent@ arraystretch@ hypersetup definecolor csdef csgdef
g@addto@macro appto gappto toggletrue togglefalse booltrue boolfalse setkeys pagestyle thispagestyle pagenumbering
numberwithin captionsetup lstset tikzset pgfplotsset geometry linespread`,
	gradeDefines: `newcommand providecommand DeclareRobustCommand newenvironment renewenvironment NewDocumentCommand
RenewDocumentCommand DeclareDocumentCommand NewDocumentEnvironment newtheorem DeclareMathOperator newcounter newlength
newif newsavebox DeclarePairedDelimiter`,
	gradeReadsAhead: `futurelet @ifnextchar kernel@ifnextchar @ifnch xspace peek_meaning:NTF afterassignment aftergroup`,
	gradeCatcodes:   `catcode verb lstinline obeylines obeyspaces @sanitize dospecials @makeother makeatletter scantokens`,
}

// fontSwitches change the font of what follows when no group of the body ends them.
const fontSwitches = `bf it rm sf tt sl sc em bfseries itshape slshape scshape sffamily ttfamily rmfamily mdseries upshape
tiny scriptsize footnotesize small normalsize large Large LARGE huge Huge color boldmath unboldmath`

// grade is the worst cause a definition has and all its causes.
func grade(d Definition, conditionals map[string]bool) (string, []string) {
	causes := map[int]map[string]bool{}
	note := func(at int, why string) {
		if causes[at] == nil {
			causes[at] = map[string]bool{}
		}
		causes[at][why] = true
	}
	if verbatimArguments(d) {
		note(gradeCatcodes, "verbatim argument")
	}
	switch d.form {
	case formCall:
		note(gradeUnknown, "made by a macro: the body is not known")
	case formSymbol, formPaired:
		note(gradeUnknown, "a package builds the command from these arguments")
	}
	if d.Optional {
		note(gradeOptional, "optional argument")
	}
	if strings.HasSuffix(d.By, "DocumentCommand") && strings.Contains(d.Signature, "s") {
		note(gradeOptional, "star")
	}
	if (d.form == formDef || d.form == formNameDef) && delimited(d.Signature) {
		note(gradeReadsAhead, "delimited parameters")
	}
	depth := 0
	d.code = join(d.preset, d.code) // a default runs as the body does
	for i, t := range d.code {
		switch t.kind {
		case open:
			depth++
		case shut:
			depth--
		case command:
			gradeCommand(d, i, depth, conditionals, note)
		}
	}
	worst := gradePlain
	var all []string
	for at := range Grades {
		for why := range causes[at] {
			worst = at
			all = append(all, why)
		}
	}
	slices.Sort(all)
	return Grades[worst], all
}

func gradeCommand(d Definition, i, depth int, conditionals map[string]bool, note func(int, string)) {
	name := d.code[i].text
	why := `\` + name
	switch {
	case d.form == formLet:
		return
	case name == "@ifstar":
		note(gradeOptional, why)
	case conditionals[name] && name != "iff":
		note(gradeConditional, why)
	case depth == 0 && listed(fontSwitches, name):
		note(gradeAssigns, why+" (font or colour)")
	case (name == "def" || name == "gdef" || name == "edef" || name == "xdef") && definesMacro(d.code[i+1:]):
		note(gradeDefines, why)
	default:
		for at, words := range causeWords {
			if listed(words, name) {
				note(at, why)
			}
		}
	}
}

func listed(words, name string) bool { return slices.Contains(strings.Fields(words), name) }

// definesMacro reports whether the \def that precedes these tokens makes a macro with parameters, or one a
// parameter names.
func definesMacro(rest []tok) bool {
	for i, t := range rest {
		if t.kind == open {
			return false
		}
		if t.kind == param || (i == 0 && t.cmd("csname")) {
			return true
		}
	}
	return false
}

// delimited reports whether a parameter text holds anything but #1#2...
func delimited(signature string) bool {
	rest := signature
	for i := 1; i <= 9; i++ {
		rest = strings.ReplaceAll(rest, "#"+string(rune('0'+i)), "")
	}
	return rest != ""
}
