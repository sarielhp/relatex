# Manual installation

The [one-line installer](install.md) does steps 1 and 2 below for you. Use this page when you want to do them by hand, or when your distribution is not supported by the installer.

Choose Linux for a sandboxed conversion, or Windows for a native conversion of sources you trust. The reader of the finished HTML or EPUB does not need TeX or relatex.

## 1. Install TeX and the PDF utilities on Linux

The tested TeX installation is upstream TeX Live 2026 with LuaLaTeX. Download and unpack the TeX Live installer. From its directory, start the installer:

```sh
perl ./install-tl
```

Choose the full scheme and an installation directory you can write to. This includes the LaTeX kernel, latex-lab, luamml, tagpdf and the font tools. Add the binary directory shown at the end to your PATH. If relatex finds a different tree, set `texlive` in the global configuration to the directory containing `bin` and `texmf-dist`.

The table gives distribution package names if you prefer the system TeX. Distributions can ship older TeX files. A package name alone does not establish compatibility. Check the installed programs and TeX files in step 3.

| Distribution | TeX Live including LuaLaTeX | Required PDF tools and sandbox | Optional browser | Optional OCR for English figures |
|---|---|---|---|---|
| Debian | `texlive-full` | `bubblewrap mupdf-tools poppler-utils qpdf` | `chromium` | `tesseract-ocr tesseract-ocr-eng` |
| Ubuntu | `texlive-full` | `bubblewrap mupdf-tools poppler-utils qpdf` | `chromium` snap | `tesseract-ocr tesseract-ocr-eng` |
| Fedora | `texlive-scheme-full` | `bubblewrap mupdf poppler-utils qpdf` | `chromium` | `tesseract tesseract-langpack-eng` |
| Arch | `texlive-meta`, plus language collections for your paper | `bubblewrap mupdf-tools poppler qpdf` | `chromium` | `tesseract tesseract-data-eng` |

With upstream TeX already installed, use just the command for your distribution. To use the distribution's TeX instead, add its TeX package from the table to that command.

**Debian or Ubuntu**

```sh
sudo apt install bubblewrap mupdf-tools poppler-utils qpdf
```

**Fedora**

```sh
sudo dnf install bubblewrap mupdf poppler-utils qpdf
```

**Arch**

```sh
sudo pacman -S --needed bubblewrap mupdf-tools poppler qpdf
```

MuPDF supplies `mutool`. Use **1.28.x**. Some distributions ship an older series (Debian and Ubuntu ship 1.23.10). If your distribution ships another series, download a 1.28.x source release from [mupdf.com/releases](https://mupdf.com/releases), build and install it separately with `make` and a C compiler (into `/usr/local` or a prefix of your own), and point the global `tools.mutool` setting (or `RELATEX_MUTOOL`) at its `mutool` executable. Poppler supplies `pdfinfo`, `pdftotext`, `pdftoppm` and `pdftocairo`. Bubblewrap must be allowed to create a sandbox as your regular user.

Install the optional packages for the features you use.

- **Browser measurement.** Install Chromium for `--verify-browser` or `--accessible`. On Linux, relatex tries `/usr/bin/chromium` and then `/usr/bin/google-chrome`. For an executable elsewhere, set `tools.browser`, for example to `/snap/bin/chromium` on Ubuntu.
- **Typst compilation.** Install the `typst` package on Arch. On Debian, Ubuntu, Linux Mint and Fedora, unpack the upstream Typst binary release for your architecture and put `typst` on PATH. Ubuntu’s confined Typst snap cannot read the build files under `~/.cache/relatex`. You can write editable Typst source without the compiler. [Typst releases](https://github.com/typst/typst/releases)
- **OCR.** Tesseract can read labels in figure images for drafting descriptions. Install its language data as well. OCR does not explain what a figure means.
- **Tagged PDF validation.** Install the veraPDF CLI with Java for the PDF/UA-2 check: download and unpack the installer from <https://verapdf.org/software/>, then run `./vera-install`. Put its launcher on PATH or set `tools.verapdf` (or `RELATEX_VERAPDF`) to its path.
- **Bibliographies, indexes and EPS.** Depending on your sources, TeX may also need BibTeX or Biber, makeindex and epstopdf with Ghostscript. The paper check in step 3 can identify the bibliography program.

## 2. Install the Linux binaries

For a binary release, download `SHA256SUMS` and the matching `relatex-VERSION-linux-ARCH.tar.gz` into
an empty directory. Choose `amd64` for x86-64 or `arm64` for AArch64. From that directory, verify the
archive, unpack it, and install the two programs and the `rlx` alias.

```sh
sha256sum --check --ignore-missing SHA256SUMS &&
  tar -xzf relatex-*-linux-*.tar.gz &&
  mkdir -p "$HOME/bin" &&
  install -m 755 relatex try_arxiv "$HOME/bin/" &&
  ln -sfn relatex "$HOME/bin/rlx"
export PATH="$HOME/bin:$PATH"
relatex doctor
```

### Build from source

Download the public source release and unpack it, or open your existing source checkout. Start in the directory containing `Makefile` and `go/`. Install Make and Go **1.26.5 or later**. Check your distribution's Go version or use the Go release for your processor. The public source Makefile builds with Go and Make alone. The development checkout also uses Ruby **3.3.8** for its build scripts. Ruby is not required to run the installed program.

```sh
make build
make install
export PATH="$HOME/bin:$PATH"
```

The build produces `build/relatex` with its resources embedded. The install target puts `relatex` and the `rlx` alias in your own `bin` directory. The public source release also installs `try_arxiv` there. Add the PATH line to your shell profile if needed for new terminals.

To reproduce the binary archives in the development checkout, run `tools/package_linux_release`
with Go, Ruby, GNU tar and gzip. It writes the archives and `SHA256SUMS` under `build/release/`.

## Windows

Use the Windows release zip for your processor (amd64 or arm64). Put the executables in a directory on PATH. Install TeX Live 2026 for Windows, MuPDF 1.28.x, Poppler and qpdf. Edge can run the browser checks. Windows does not isolate Lua code in a system sandbox. Convert only papers you trust. MiKTeX is unsupported. See [Windows installation and paths](windows.md).

## macOS

Native conversion is unsupported. The Unix build requires Linux bubblewrap. Use a Linux virtual machine for conversion and copy the finished files to the Mac. Safari with VoiceOver can read the exported page.

## 3. Check the installation and convert a paper

```sh
relatex doctor
```

Each program has a path and source when found. `MISSING` means required. `optional` is followed by what you lose without it. Also read the MuPDF version note, the missing TeX files, the selected TeX tree, the `Temporary` directory and the sandbox line. If `/tmp` is short of space on Linux, set `TMPDIR` to another directory (not `/tmp` or `/var/tmp`) or `RELATEX_TMP_ROOT` before running `relatex`. `Ready.` and exit status 0 mean the required executables and TeX files were found. A MuPDF version warning can still appear. Status 1 means something required is missing. [Installation checks](doctor.md) explains the rest of the report.

In the paper directory, substitute your main file's name for `paper.tex`. For a complete example you can type yourself, use [Making your document accessible](accessible-document.md).

```sh
relatex doctor paper.tex
lualatex -halt-on-error paper.tex
relatex paper.tex
```

If your source uses `\includegraphics{plot.eps}` and standalone LuaLaTeX reports a missing converted PDF, run this beside the EPS and retry the standalone build. Use each figure's actual name.

```sh
epstopdf --outfile=plot-eps-converted-to.pdf plot.eps
```

reLaTeX prepares EPS files in its build copy before running LuaLaTeX. You can try the conversion directly after a standalone EPS failure. If conversion fails, check `epstopdf` in `relatex doctor`. Windows lists `epstopdf` on its own. On Unix, also check the separate Ghostscript (`gs`) entry. On Linux, compare `command -v lualatex` with the engine path in `relatex doctor`. To use that shell engine for both builds, set `export RELATEX_ENGINE="$(command -v lualatex)"`. [Engine configuration](configuration.md#environment-variables)

Paper doctor checks files your source names. A standalone build lets you catch TeX errors before conversion. Repeat LuaLaTeX if references remain unresolved. The conversion writes `html/index.html` and `markdown/document.md` by default. Keep their figure and font directories with them. To check the HTML in a browser, run the next command and open `html/accessibility.html`.

```sh
relatex paper.tex --html --verify-browser
```
