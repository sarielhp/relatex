//go:build !windows

package texsandbox

import (
	"os"
	"path/filepath"
	"strconv"

	"github.com/sarielhp/relatex/internal/command"
)

// Sandboxed is true on Unix: TeX and its helpers run in bubblewrap.
const Sandboxed = true

// publicPaths is TeXSandbox::PUBLIC_PATHS: what a sandboxed program may read besides the TeX tree.
var publicPaths = []string{"/usr", "/bin", "/lib", "/lib64", "/etc/alternatives", "/etc/fonts", "/etc/texmf", "/etc/ld.so.cache",
	"/var/lib/texmf", "/var/cache/fontconfig"}

// readOnly are the paths every sandboxed program may read: the public trees that exist, the TeX
// tree and the format's directory.
func (d *Doctor) readOnly() []string {
	texRoot, ok := d.texRoot()
	if !ok {
		fail("Invalid selected TeX root")
	}
	readOnly := []string{}
	for _, path := range append(append([]string{}, publicPaths...), texRoot, filepath.Dir(d.FormatPath())) {
		if _, err := os.Lstat(path); err == nil && !contains(readOnly, path) {
			readOnly = append(readOnly, path)
		}
	}
	return readOnly
}

// HelperMounts are the install prefixes of the sandbox helpers (decision 129, amendment 6) that the
// sandbox does not already show: a qpdf in /opt/qpdf/bin or ~/.local/bin, named by the configuration
// or a RELATEX_<NAME> variable. A run that mounts them records them in its stage key.
func (d *Doctor) HelperMounts() []string {
	home, _ := os.UserHomeDir()
	programs := helperPrograms()
	// Helpers under the public trees (the usual case) need no TeX tree to tell.
	if len(mountsFor(programs, publicPaths, home)) == 0 {
		return nil
	}
	// A TeX tree that cannot be told (a test engine) shows nothing more here; the sandbox itself
	// still refuses it when a run builds its wrapper (readOnly).
	shown := publicPaths
	if texRoot, ok := d.texRoot(); ok {
		shown = append(append([]string{}, publicPaths...), texRoot)
	}
	return mountsFor(programs, shown, home)
}

// texRoot is the engine's TEXMFROOT, and whether it is a TeX tree (one holding texmf-dist).
func (d *Doctor) texRoot() (string, bool) {
	root := command.Capture(command.Sibling(d.Engine, "kpsewhich"), "-var-value=TEXMFROOT")
	info, err := os.Stat(filepath.Join(root, "texmf-dist"))
	return root, err == nil && info.IsDir()
}

// WrapWith is WrapIn with more directories the program may read: the author's own TeX search
// directories, when a build reproduces the author's (decision 101), or the helpers' install
// prefixes (WrapHelper). They are mounted after /tmp, so one under /tmp stays visible.
// openout_any is "a" inside: luaotfload writes its absolute TEXMFCACHE path, which TeX Live's
// default "p" refuses, and bubblewrap, not TeX, limits what a run may write (amendment 6).
func (d *Doctor) WrapWith(arguments []string, source, output, working string, environment map[string]string, extra []string) []string {
	return d.wrap(arguments, source, output, working, environment, extra, sandboxTemporary(environment, output))
}

// metafontCommand is mktextfm's command (decision 129, amendment 7): in the sandbox, as every other
// TeX run, writing only its scratch directory (also its TMPDIR, so no shared temporary directory is
// shown) and the generated-fonts tree, with the sandbox's openout_any instead of the caller's.
func metafontCommand(engine string, arguments []string, scratch, generated string, environment map[string]string) []string {
	return Current(engine).wrap(arguments, scratch, generated, scratch, environment, nil, scratch)
}

func (d *Doctor) wrap(arguments []string, source, output, working string, environment map[string]string, extra []string,
	temporary string,
) []string {
	binary := command.Resolve("bwrap")
	if binary == "" {
		fail("Missing bubblewrap for untrusted paper compilation")
	}
	readOnly := d.readOnly()
	writable := []string{}
	for _, path := range []string{source, output, environment["TEXMFVAR"], environment["TEXMFCACHE"]} {
		absolute, _ := filepath.Abs(path)
		writable = append(writable, absolute)
	}
	writable = append(writable, temporary)
	for _, path := range writable {
		mkdir(path)
	}
	wrapped := []string{binary, "--unshare-all", "--die-with-parent", "--new-session", "--uid", strconv.Itoa(os.Getuid()),
		"--gid", strconv.Itoa(os.Getgid())}
	for _, path := range readOnly {
		wrapped = append(wrapped, "--ro-bind", path, path)
	}
	wrapped = append(wrapped, "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp")
	for _, path := range extra {
		if _, err := os.Stat(path); err == nil && !contains(readOnly, path) {
			wrapped = append(wrapped, "--ro-bind", path, path)
		}
	}
	if generated := GeneratedFontsDir(); !contains(readOnly, generated) && !contains(writable, generated) {
		if info, err := os.Stat(generated); err == nil && info.IsDir() {
			wrapped = append(wrapped, "--ro-bind", generated, generated)
		}
	}
	for _, path := range writable {
		wrapped = append(wrapped, "--bind", path, path)
	}
	directory, _ := filepath.Abs(working)
	return append(append(wrapped, "--setenv", "TMPDIR", temporary, "--setenv", "openout_any", "a", "--chdir", directory, "--"),
		arguments...)
}
