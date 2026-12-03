package notes

import "github.com/sarielhp/relatex/internal/evidence"

// ExpectedMark is the text a recorded note number prints: a literal or kernel symbol as
// LiteralNumber reads it, else the symbols its boxes and math wrap (ifacconf's \hbox{$\star$}\relax
// prints ⋆). A number that prints nothing is nil, so any printed mark differs from it.
func ExpectedMark(number string) *string {
	return expectedMark(number)
}

func expectedMark(number string) *string {
	if text := evidence.LiteralNumber(number); text != nil {
		return text
	}
	if printed := evidence.PrintedMark(number); printed != "" {
		return &printed
	}
	return nil
}
