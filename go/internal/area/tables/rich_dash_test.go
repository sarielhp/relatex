package tables

import "testing"

// A dashed rule's end halves (arydshln \hdashline) are rules with a fixed height and a running
// depth: the flow observes them as running rules and the table's painted rules cover them.
func TestRunningRuleWithRunningDepthIsCovered(t *testing.T) {
	observed := &Diagnostic{
		Code: "unclassified_running_rule", Table: int64(14), HasTable: true, Page: int64(22), Width: int64(131072),
		Height: int64(26214), Depth: int64(runningSize), BoxHeight: int64(26214), BoxDepth: int64(0), BoxKind: "hlist",
	}
	painted := RichEvent{
		Type: "rule", Table: int64(14), Page: int64(22),
		Rule: &NativeRule{
			Table: int64(14), Page: int64(22), Width: int64(131072),
			Height: int64(26214), Depth: int64(runningSize), BoxHeight: int64(26214), BoxDepth: int64(0), BoxKind: "hlist",
		},
	}
	e := &rich{events: []RichEvent{painted}, diagnostics: []*Diagnostic{observed}}
	e.removeProvenDiagnostics(int64(14))
	if len(e.diagnostics) != 0 {
		t.Fatalf("diagnostics left: %v", e.diagnostics)
	}
}
