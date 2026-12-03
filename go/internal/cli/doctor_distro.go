package cli

import (
	"errors"
	"os"
	"runtime"
	"strings"
)

// The empty distribution keeps the historical install_linux field on non-Linux hosts.
type linuxDistro string

func hostDistro() linuxDistro {
	return detectDistro(runtime.GOOS, "/etc/os-release", "/usr/lib/os-release")
}

func detectDistro(goos, local, vendor string) linuxDistro {
	if goos != "linux" {
		return ""
	}
	data, err := os.ReadFile(local)
	if errors.Is(err, os.ErrNotExist) {
		data, err = os.ReadFile(vendor)
	}
	if err != nil {
		return "unknown"
	}
	var id, like string
	for line := range strings.SplitSeq(string(data), "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		value = strings.Trim(value, `"'`)
		switch key {
		case "ID":
			id = value
		case "ID_LIKE":
			like = value
		}
	}
	for _, family := range append([]string{id}, strings.Fields(like)...) {
		switch family {
		case "mint", "linuxmint", "debian", "ubuntu", "fedora", "arch":
			return linuxDistro(family)
		}
	}
	return "unknown"
}

func (d linuxDistro) choose(debian, ubuntu, fedora, arch string) string {
	switch d {
	case "debian", "mint", "linuxmint":
		return debian
	case "ubuntu":
		return ubuntu
	case "fedora":
		return fedora
	case "arch":
		return arch
	}
	apt := "Debian: " + debian + " | Ubuntu: " + ubuntu
	if debian == ubuntu {
		apt = "Debian/Ubuntu: " + debian
	}
	return apt + " | Fedora: " + fedora + " | Arch: " + arch
}

func (d linuxDistro) packages(debian, fedora, arch string) string {
	if d == "" {
		return "apt install " + debian
	}
	apt := "sudo apt install " + debian
	return d.choose(apt, apt, "sudo dnf install "+fedora, "sudo pacman -S --needed "+arch)
}

func (d linuxDistro) commonPackage(name string) string {
	return d.packages(name, name, name)
}

func (d linuxDistro) texLive() string {
	if d == "" {
		return texLiveLinux
	}
	return d.packages("texlive-full", "texlive-scheme-full", "texlive-meta") +
		" (or run perl ./install-tl from the upstream TeX Live installer)"
}

func (d linuxDistro) mupdf() string {
	upstream := "MuPDF " + pinnedMuPDF() + "x (https://mupdf.com/releases)"
	if d == "" {
		return "MuPDF " + pinnedMuPDF() + " (https://mupdf.com/releases)"
	}
	return d.packages("mupdf-tools", "mupdf", "mupdf-tools") + " — requires " + upstream
}

func (d linuxDistro) typst() string {
	const releases = "https://github.com/typst/typst/releases"
	if d == "" {
		return releases
	}
	const upstream = "sudo install -m 755 typst /usr/local/bin/typst (from the unpacked release for your architecture at " + releases + ")"
	return d.choose(upstream, upstream, upstream, "sudo pacman -S --needed typst")
}

func (d linuxDistro) browser() string {
	if d == "" {
		return "apt install chromium, or RELATEX_CHROMIUM"
	}
	return d.choose("sudo apt install chromium", "sudo snap install chromium (set RELATEX_CHROMIUM=/snap/bin/chromium)", "sudo dnf install chromium",
		"sudo pacman -S --needed chromium")
}

func (d linuxDistro) veraPDF() string {
	const installer = "https://verapdf.org/software/"
	if d == "" {
		return installer
	}
	return "./vera-install (from the unpacked installer at " + installer + ", with Java installed)"
}

func (d linuxDistro) biber() string {
	if d == "" {
		return texLiveLinux
	}
	return d.commonPackage("biber") + " (with upstream TeX Live, run tlmgr install biber)"
}

func (d linuxDistro) ocr() string {
	if d == "" {
		return "apt install tesseract-ocr"
	}
	return d.packages("tesseract-ocr tesseract-ocr-eng", "tesseract tesseract-langpack-eng", "tesseract tesseract-data-eng")
}
