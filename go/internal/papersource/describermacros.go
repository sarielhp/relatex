package papersource

import "fmt"

// declareDescriptionMacros tells of each macro the setting description_macros names that the document does not define, or that has no
// such argument: its pictures would stay undescribed without a word.
func (s *Source) declareDescriptionMacros(records []map[string]any) {
	if s.diagnostics == nil {
		return
	}
	for _, record := range records {
		if record["kind"] != "diagnostic" || record["code"] != "description_macro" {
			continue
		}
		why := fmt.Sprintf("it has no argument %v (it takes %v)", record["argument"], record["parameters"])
		if record["defined"] != true {
			why = "the document defines no such macro"
		}
		if record["unhookable"] == true {
			why = "LaTeX's hooks cannot be put on its definition"
		}
		s.diagnostics.Add("alt.macro_unusable", fmt.Sprintf("description_macros in relatex/config.jsonc names \\%v: %s", record["name"], why), nil)
	}
}
