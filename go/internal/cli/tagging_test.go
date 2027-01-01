package cli

import "testing"

func TestTaggingOff(t *testing.T) {
	saved := Name
	t.Cleanup(func() { Name = saved })
	on, off := true, false
	for _, row := range []struct {
		name    string
		tagging *bool
		want    bool
	}{
		{"relatex", nil, false}, {"rlx", nil, true},
		{"relatex", &off, true}, {"rlx", &on, false},
		{"relatex", &on, false}, {"rlx", &off, true},
	} {
		Name = row.name
		if got := taggingOff(&convertOptions{tagging: row.tagging}); got != row.want {
			t.Errorf("%s tagging=%v: taggingOff = %v, want %v", row.name, row.tagging, got, row.want)
		}
	}
}

func TestTaggingOverlay(t *testing.T) {
	dst := &convertOptions{}
	dst.applyOverlay(&convertOptions{tagging: new(false)})
	if dst.tagging == nil || *dst.tagging {
		t.Fatalf("overlay --tag-off: tagging = %v", dst.tagging)
	}
}
