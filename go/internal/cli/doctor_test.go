package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// With no TeX Live and nothing on PATH, doctor names every required program as missing with its
// install hint for this platform, and is not ready (relatex doctor then exits 1).
func TestDoctorNamesMissingProgramsWithInstallHints(t *testing.T) {
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	t.Setenv("RELATEX_TEXLIVE", empty)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, name := range []string{"RELATEX_ENGINE", "RELATEX_MUTOOL", "RELATEX_QPDF", "RELATEX_CHROMIUM", "RELATEX_BROWSER_ENDPOINT"} {
		t.Setenv(name, "")
	}
	distro := linuxDistro("")
	if runtime.GOOS == "linux" {
		distro = "debian"
	}
	report := diagnose(repositoryRoot(t), distro)
	if report.Ready {
		t.Fatal("ready without any program")
	}
	text := report.text()
	hint := "apt install qpdf"
	if runtime.GOOS == "linux" {
		hint = "sudo apt install qpdf"
	}
	if runtime.GOOS == "windows" {
		hint = "scoop install qpdf"
	}
	for _, want := range []string{"MISSING  lualatex", "MISSING  qpdf             install: " + hint, "(no lualatex)", "Not ready"} {
		if !strings.Contains(text, want) {
			t.Errorf("report lacks %q:\n%s", want, text)
		}
	}
}

// A tool named by its RELATEX_* variable is reported with that source.
func TestDoctorReportsWhereAToolWasFound(t *testing.T) {
	directory := t.TempDir()
	qpdf := filepath.Join(directory, "qpdf-custom")
	if runtime.GOOS == "windows" {
		qpdf += ".exe"
	}
	if err := os.WriteFile(qpdf, []byte("#!/bin/sh\necho qpdf version 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RELATEX_QPDF", qpdf)
	if path, source := resolved("qpdf")(""); path != qpdf || source != "RELATEX_QPDF" {
		t.Errorf("found %q from %q", path, source)
	}
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestDoctorDistroInstallHints(t *testing.T) {
	const upstreamTypst = "sudo install -m 755 typst /usr/local/bin/typst"
	cases := []struct {
		name, goos, release string
		want                linuxDistro
		tool, hint          string
	}{
		{"Debian", "linux", "ID=debian\n", "debian", "mutool", "sudo apt install mupdf-tools"},
		{"Ubuntu", "linux", "ID_LIKE=debian\nID=\"ubuntu\"\n", "ubuntu", "browser", "sudo snap install chromium"},
		{"Fedora", "linux", "ID='fedora'\n", "fedora", "rsvg-convert", "sudo dnf install librsvg2-tools"},
		{"Arch", "linux", "ID=arch\n", "arch", "pdftocairo", "sudo pacman -S --needed poppler"},
		{"Mint", "linux", "# comment\nID=mint\nID_LIKE=\"ubuntu debian\"", "mint", "browser", "sudo apt install chromium"},
		{"Linux Mint", "linux", "ID=linuxmint\nID_LIKE=ubuntu", "linuxmint", "browser", "sudo apt install chromium"},
		{"Ubuntu upstream Typst", "linux", "ID=ubuntu", "ubuntu", "typst", upstreamTypst},
		{"ordered families", "linux", "ID=test\nID_LIKE='other arch debian'", "arch", "lualatex", "sudo pacman -S --needed texlive-meta"},
		{"Fedora upstream Typst", "linux", "ID=fedora", "fedora", "typst", upstreamTypst},
		{"English OCR", "linux", "ID=arch", "arch", "tesseract", "sudo pacman -S --needed tesseract tesseract-data-eng"},
		{"upstream TeX", "linux", "ID=debian", "debian", "biber", "sudo apt install biber (with upstream TeX Live, run tlmgr install biber)"},
		{"unknown", "linux", "ID=unrecognized", "unknown", "qpdf",
			"Debian/Ubuntu: sudo apt install qpdf | Fedora: sudo dnf install qpdf | Arch: sudo pacman -S --needed qpdf"},
		{"no os-release", "linux", "", "unknown", "browser",
			"Debian: sudo apt install chromium | Ubuntu: sudo snap install chromium (set RELATEX_CHROMIUM=/snap/bin/chromium) | Fedora: sudo dnf install chromium | Arch: sudo pacman -S --needed chromium"},
		{"macOS", "darwin", "ID=arch", "", "qpdf", "apt install qpdf"},
		{"Windows", "windows", "ID=fedora", "", "qpdf", "apt install qpdf"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "os-release")
			if tc.release != "" {
				if err := os.WriteFile(file, []byte(tc.release), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			distro := detectDistro(tc.goos, file, filepath.Join(t.TempDir(), "missing"))
			if distro != tc.want {
				t.Fatalf("distro = %q, want %q", distro, tc.want)
			}
			for _, spec := range doctorTools(distro) {
				if spec.name != tc.tool {
					continue
				}
				if !strings.HasPrefix(spec.linux, tc.hint) {
					t.Errorf("%s install_linux = %q, want %q", tc.tool, spec.linux, tc.hint)
				}
				if tc.goos == "windows" && spec.windows != "scoop install qpdf" {
					t.Errorf("install_windows = %q", spec.windows)
				}
				return
			}
			t.Fatalf("doctor omitted %s", tc.tool)
		})
	}
}

func TestDoctorOSReleasePrecedence(t *testing.T) {
	root := t.TempDir()
	local := filepath.Join(root, "etc/os-release")
	vendor := filepath.Join(root, "usr/lib/os-release")
	writeTree(t, root, map[string]string{"usr/lib/os-release": "ID=arch"})
	if got := detectDistro("linux", local, vendor); got != "arch" {
		t.Errorf("missing /etc file: got %q, want arch", got)
	}
	writeTree(t, root, map[string]string{"etc/os-release": "ID=ubuntu"})
	if got := detectDistro("linux", local, vendor); got != "ubuntu" {
		t.Errorf("both files present: got %q, want ubuntu", got)
	}
	if got := detectDistro("linux", root, vendor); got != "unknown" {
		t.Errorf("unreadable /etc file: got %q, want unknown", got)
	}
}

func TestDoctorRemoteBrowserReport(t *testing.T) {
	t.Setenv("RELATEX_CHROMIUM", "missing-local-chrome")
	globalConfig(t, `{"browser":{"endpoint":"http://config.private.invalid:9222"}}`)
	for _, tc := range []struct{ endpoint, source string }{
		{"  ", "config"},
		{" http://env.private.invalid:9222/token ", "RELATEX_BROWSER_ENDPOINT"},
	} {
		t.Setenv("RELATEX_BROWSER_ENDPOINT", tc.endpoint)
		specs := doctorTools("")
		i := slices.IndexFunc(specs, func(spec toolSpec) bool { return spec.name == "browser" })
		if i < 0 {
			t.Fatal("browser missing from doctor")
		}

		check := specs[i].check("")
		if check.Path != "remote browser" || check.Source != tc.source {
			t.Fatalf("unexpected browser path or source for %s", tc.source)
		}
		report := doctorReport{Tools: []toolCheck{check}}
		data, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		for _, output := range []string{report.text(), string(data)} {
			if strings.Contains(output, "private.invalid") || !strings.Contains(output, "remote browser") {
				t.Error("report must identify the remote browser without its address")
			}
		}
	}
}

func TestGuideExplainsUnmeasuredChecksAndPlatformSpecificEPSDoctor(t *testing.T) {
	for _, guide := range []struct {
		file     string
		guidance []string
	}{
		{"accessible-document.md", []string{"For `accessibility.unmeasured`, follow the diagnostic reason", "structural checks may have failed"}},
		{"doctor.md", []string{"Windows lists `epstopdf` on its own", "On Unix, also check the separate Ghostscript (`gs`) entry"}},
		{"install.md", []string{"Windows lists `epstopdf` on its own", "On Unix, also check the separate Ghostscript (`gs`) entry"}},
	} {
		data, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "guide", guide.file))
		if err != nil {
			t.Fatal(err)
		}
		for _, guidance := range guide.guidance {
			if !strings.Contains(string(data), guidance) {
				t.Errorf("%s lacks %q", guide.file, guidance)
			}
		}
	}
}
