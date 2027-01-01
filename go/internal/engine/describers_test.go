// suite: unit
package engine

import "testing"

func TestTheModuleOfDescriptionMacrosIsLoadedWithTheSettingOnly(t *testing.T) {
	if line := describersLine(nil); line != "" {
		t.Errorf("without macros: %q", line)
	}
	want := "\\AddToHook{begindocument/before}{\\RequirePackage{relatex-describers}\\csname ltd@describer\\endcsname{my@pic}{2}" +
		"\\csname ltd@describer\\endcsname{inputpdft}{3}}\n"
	if line := describersLine([]string{"my@pic=2", "inputpdft=3"}); line != want {
		t.Errorf("%q", line)
	}
}
