package overload

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/ojson"
)

// machine writes made-up /proc files of a computer with 20 processors and 30 GB of memory.
func machine(t *testing.T, load, availableKilobytes string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"loadavg": load + " 9.00 5.00 3/900 4242\n",
		"meminfo": "MemTotal:       31457280 kB\nMemFree:          100000 kB\nMemAvailable:   " + availableKilobytes + " kB\n",
		"stat":    "cpu  1 2 3\n" + strings.Repeat("cpu0 1 2 3\n", 20) + "intr 5\n",
	}
	for name, status := range map[string]string{"10": "ruby", "11": "ruby", "12": "lualatex"} {
		files[name+"/status"] = "Name:\t" + status + "\nVmRSS:\t 2097152 kB\n"
	}
	for name, text := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func look(root string) (reading, bool) { return read(root, processors(root)) }

func TestLimits(t *testing.T) {
	for _, c := range []struct {
		name, load, available string
		limits                Limits
		over                  bool
	}{
		{"calm", "12.00", "15728640", DefaultLimits, false},
		{"at the load limit", "50.00", "15728640", DefaultLimits, false},
		{"above the load limit", "50.01", "15728640", DefaultLimits, true},
		{"another load limit", "50.01", "15728640", Limits{LoadPerCore: 3, FreeMemoryPercent: 12}, false},
		{"no load limit", "300.00", "15728640", Limits{FreeMemoryPercent: 12}, false},
		{"little memory at a low load", "13.00", "3145728", DefaultLimits, true},
		{"no memory at all", "13.00", "0", DefaultLimits, true},
		{"no memory limit", "13.00", "3145728", Limits{LoadPerCore: 2.5}, false},
	} {
		seen, ok := look(machine(t, c.load, c.available))
		if !ok || seen.over(c.limits) != c.over {
			t.Errorf("%s: over = %v (read %v), want %v", c.name, seen.over(c.limits), ok, c.over)
		}
	}
}

// A computer without these files, or with files that say something else, is never overloaded.
func TestUnreadableMachine(t *testing.T) {
	if _, ok := look(t.TempDir()); ok {
		t.Error("a directory without the files was read")
	}
	for _, name := range []string{"loadavg", "meminfo", "stat"} {
		root := machine(t, "99.00", "1000")
		if err := os.WriteFile(filepath.Join(root, name), []byte("nothing here\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, ok := look(root); ok {
			t.Errorf("a %s that holds something else was read", name)
		}
	}
}

func TestSection(t *testing.T) {
	for _, c := range []struct {
		section any
		want    *Limits
	}{
		{nil, nil},
		{ojson.Object{}, nil},
		{ojson.Object{{"enabled", false}, {"load_per_core", int64(1)}}, nil},
		{ojson.Object{{"enabled", true}}, &DefaultLimits},
		{ojson.Object{{"enabled", true}, {"load_per_core", int64(4)}, {"free_memory_percent", canonjson.Float(7.5)}}, &Limits{4, 7.5}},
		{ojson.Object{{"enabled", true}, {"load_per_core", nil}}, &Limits{0, DefaultLimits.FreeMemoryPercent}},
	} {
		got := limitsOf(c.section)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("limitsOf(%v) = %v, want %v", c.section, got, c.want)
		}
	}
}

// The first and the last line each say it all: many readers see only one end of the output.
func TestMessage(t *testing.T) {
	root := machine(t, "63.20", "3145728")
	t.Setenv(procVariable, root)
	log := filepath.Join(t.TempDir(), "deep", "overload.log")
	saved := hooks
	t.Cleanup(func() { hooks = saved })
	hooks = Hooks{LogPath: func() string { return log }}
	seen, _ := look(root)
	for when, first := range map[moment]string{momentStart: "relatex did not start", momentRunning: "relatex stopped itself"} {
		var out strings.Builder
		tell(&out, when, seen, DefaultLimits)
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		for _, line := range []string{lines[0], lines[len(lines)-1]} {
			if !strings.HasPrefix(line, first+" because this computer is overloaded. Your document is fine.") {
				t.Errorf("an end of the message is %q", line)
			}
		}
		for _, want := range []string{"63.20. The limit is 50.0 (2.5 for each of the 20 processors).  <-- too much",
			"3.0 of 30.0 GB, 10%. The limit is 12%.  <-- too much", "4.0 GB in 2 processes", "do\nnot retry in a loop", ConfigPath(), log} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("the message lacks %q:\n%s", want, out.String())
			}
		}
	}
	noted, err := os.ReadFile(log)
	if err != nil || strings.Count(string(noted), "\n") != 2 || !strings.Contains(string(noted), "load 63.2 on 20 processors") {
		t.Errorf("the log holds %q (%v)", noted, err)
	}
}

// Every program relatex starts is started through Command or CommandContext, after a look at the
// machine; resourcestager is a build tool that ships in no binary.
func TestEveryProgramStartLooksFirst(t *testing.T) {
	direct := regexp.MustCompile(`\bexec\.Command(Context)?\(|\bos\.StartProcess\(`)
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (entry.Name() == "overload" || entry.Name() == "resourcestager" || entry.Name() == "testdata") {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, readErr := os.ReadFile(path)
		if direct.Match(data) {
			t.Errorf("%s starts a program without overload.Command", path)
		}
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
}

func BenchmarkOff(b *testing.B) {
	saved := limits.Swap(nil)
	defer limits.Store(saved)
	for b.Loop() {
		check(momentRunning)
	}
}

func BenchmarkLook(b *testing.B) {
	count := processors("/proc")
	for b.Loop() {
		if seen, ok := read("/proc", count); ok {
			_ = seen.over(DefaultLimits)
		}
	}
}
