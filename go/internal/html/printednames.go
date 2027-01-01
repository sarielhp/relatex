package html

import "github.com/sarielhp/relatex/internal/htmlkit"

// printedName is the name of a theorem whose head the collector saw print: its title and number. The number may stand before the title.
func printedName(title, printed string) string {
	name, head, number := htmlkit.PrintedTitle(title, printed)
	if numbered := GroupName(name, head); numbered != name || number == "" {
		return numbered
	}
	return name + " " + number
}
