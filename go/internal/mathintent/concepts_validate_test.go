package mathintent

import "testing"

func TestValidateAccepts(t *testing.T) {
	intents := []string{
		"transpose:postfix($a)",
		"transpose($a)",
		"inverse($a)",
		"power($b,$e)",
		"power:infix($b,$e)",
		"probability",
		"norm(absolute-value($x))",
		"x",
		"_x",
		"-1.5",
		"$a",
		"partial-derivative($f,$x,2,$y,1)",
		"derivative($y,$x,2)",
		"dot:postfix($speech-a1)",
		"dot-dot-dot",
		":equation-label",
	}
	for _, intent := range intents {
		if err := Validate(intent); err != nil {
			t.Errorf("Validate(%q) = %v, want nil", intent, err)
		}
	}
}

func TestValidateRejects(t *testing.T) {
	intents := []string{
		"",
		"power($a)",
		"power($a,$b,$c)",
		"power:postfix($a,$b)",
		"power($a,$b",
		"power($a,)",
		"power($a, $b)",
		"power(a$,$b)",
		"\\transpose($a)",
		"norm($a))",
		"$",
		"$1",
		"norm($a) x",
		"norm())",
	}
	for _, intent := range intents {
		if err := Validate(intent); err == nil {
			t.Errorf("Validate(%q) = nil, want error", intent)
		}
	}
}

func TestValidateBuildRoundTrip(t *testing.T) {
	for _, spec := range Vocabulary() {
		counts := []int{spec.Min}
		if spec.Max >= 0 && spec.Max != spec.Min {
			counts = append(counts, spec.Max)
		}
		for _, n := range counts {
			args := make([]string, n)
			for i := range args {
				args[i] = string(rune('a' + i))
			}
			intent, err := Build(spec.Name, args)
			if err != nil {
				t.Fatalf("Build(%q, %d args) = %v", spec.Name, n, err)
			}
			if err := Validate(intent); err != nil {
				t.Errorf("Validate(Build(%q, %d args)) = %v, intent %q", spec.Name, n, err, intent)
			}
		}
	}
}
