# `relatex doctor`

`relatex doctor` lists the programs reLaTeX starts: where each was found, its version, and how to
install one that is missing. `relatex doctor PAPER` checks a paper's classes, packages and styles
instead ([the packages of your paper](#packages-of-your-paper)). Run it after installing, and whenever a conversion fails for a reason
that sounds like a missing tool.

Example output (abbreviated), with three programs missing.

```text
$ relatex doctor
relatex 0.3.129 (linux/amd64)

Programs
  ok       lualatex         ~/.texlive/bin/x86_64-linux/lualatex (TeX Live)
                            This is LuaHBTeX, Version 1.24.0 (TeX Live 2026)
  ok       kpsewhich        ~/.texlive/bin/x86_64-linux/kpsewhich (beside lualatex)
                            kpathsea version 6.4.2
  MISSING  qpdf             install: sudo apt install qpdf
  optional zstd             install: sudo apt install zstd
                            without it: stage caches stay uncompressed (larger on disk)
  ...

TeX Live  ~/.texlive
Sandbox   bubblewrap: TeX sees the source, its output and the TeX tree only
Cache     ~/.cache/relatex
Temporary /tmp/you/relatex
Config    ~/.config/relatex/config.jsonc

Accessibility
  ok       browser          HTML WCAG 2.2 AA and EPUB Accessibility 1.1 claims
  missing  verapdf          PDF/UA-2 Tagged PDF claim
                            install: ...
  ok       tesseract        optional: OCR of text in rasterized figures or drawn as strokes
  Accessibility claims unavailable: PDF/UA-2 (verapdf).

Not ready: install the missing required programs above.
```

Each line says `ok`, `MISSING` (required) or `optional`. The exit status is 1 when a required program
or a TeX file reLaTeX needs is missing, else 0; `--json` prints the same as JSON for a script.
The `Accessibility` block summarizes the programs behind `--accessible` claims (`browser` for HTML
WCAG 2.2 AA and EPUB Accessibility 1.1, `verapdf` for PDF/UA-2, and optional `tesseract` for figure
OCR) followed by a one-line readiness summary.
`relatex doctor --fix-tools` (without a paper argument) repairs any configured path under `tools` in
your global configuration that no longer points to an existing executable, keeping a dated `.bak`
copy beside it and printing a `Fixed tools` block.
The source shown is where reLaTeX found the program: a `RELATEX_*` variable, the configuration,
TeX Live, beside the engine, a platform default browser install (`default`), or `PATH`.
On Linux, compare the reported engine path with `command -v lualatex` if a standalone build gives different results. Run the reported executable for the standalone build, or select the shell engine with `RELATEX_ENGINE`. For a remote browser, text and JSON show `remote browser` and its source.
`RELATEX_BROWSER_ENDPOINT` takes precedence over the global `browser.endpoint` setting (shown as `config`).
The endpoint address stays private.
On Linux, the `Temporary` line defaults to `/tmp/<user>/relatex`. If `/tmp` is tight, set `TMPDIR` to another directory (not `/tmp` or `/var/tmp`, which reLaTeX replaces at start-up), or set `RELATEX_TMP_ROOT`, and reLaTeX uses that location instead.

## Required programs

Without one of these reLaTeX cannot convert:

| Program | What it is for |
|---|---|
| `lualatex`, `kpsewhich`, `luaotfload-tool`, `vftovp` | the engine and TeX Live's file and font tools |
| `mutool` | the page graphics and figures (the MuPDF series reLaTeX was built against; `doctor` names it) |
| `qpdf` | handling PDFs, among them figures |
| `pdfinfo`, `pdftocairo`, `pdftotext`, `pdftoppm` | poppler: PDF facts, figures and page images |
| `bwrap` (Linux) | the sandbox the paper is built in; see [Troubleshooting](troubleshooting.md) |

## Optional programs, and what a missing one costs

| Program | Without it |
|---|---|
| `biber`, `bibtex` | a paper whose bibliography needs that program needs it; without it the `.bbl` beside the main file is the only way in |
| `makeindex` | papers that build an index with `\makeindex` need it |
| `epstopdf` | papers with EPS figures need it to convert them |
| `ghostscript` (`gs`, Unix only) | epstopdf runs it: without it EPS figures are not converted |
| `typst` | `--compile-typst` cannot run; the Typst source is still written |
| browser (Chromium or Edge, or `RELATEX_CHROMIUM`, or a remote one in the configuration) | no browser rendering of the HTML (screenshots, MathML checks); `--verify-browser` cannot verify and publishes with `browser.unverified` |
| `verapdf` | the tagged PDF is not validated and is never called `conforming` ([Tagged PDF](tagged-pdf.md)) |
| `zstd` | the cache is kept uncompressed |
| `rsvg-convert` | the check that a redrawn SVG figure matches its source reports a render failure instead of a verdict |
| `tesseract` | no OCR of text inside bitmap figures; their alt-text drafts rest on the picture alone |
| `mktextfm`, `mf` | fonts with no ready TFM metrics (Metafont fonts) cannot be generated, and the build fails on them |
| `fc-list` | installed system fonts are not found; papers that load them by name (fontspec) fall back to TeX Live fonts |

On Linux, doctor reads `/etc/os-release` and falls back to `/usr/lib/os-release` when the first file is absent.
It checks `ID` before the families in `ID_LIKE` and shows the install command for Debian, Ubuntu, Linux Mint,
Fedora or Arch. Linux Mint installs Chromium with `sudo apt install chromium`. When the distribution cannot
be identified, doctor labels the alternatives. The JSON field `install_linux` carries the same hint.
For the upstream TeX Live installer and the required MuPDF series, see [Installing relatex](install-manual.md).
On Windows the hints use Scoop or the vendor's installer. [Windows installation](windows.md)

## TeX files

After the programs, `doctor` asks `kpsewhich` for the TeX files reLaTeX's own support needs and
lists any it cannot find (`missing TeX files: ...`). That means the TeX Live installation is
incomplete or the wrong one is on the path; the global configuration's `texlive` setting (and `cache` for cache storage), `RELATEX_TEXLIVE`, or `RELATEX_ENGINE` points reLaTeX at
another.

## Packages of your paper

Give `doctor` a paper (a `.tex` file, a directory or a ZIP, as `relatex` takes) and it checks the paper
instead: it reads the main file and the files it inputs, looks up each document class, package, Beamer
theme, TikZ library and bibliography style they name with `kpsewhich` (unless the paper ships the file
itself), and says whether the bibliography needs biber or BibTeX and whether that program is installed. For an EPS paper, run plain `relatex doctor` and check `epstopdf`. Windows lists `epstopdf` on its own. On Unix, also check the separate Ghostscript (`gs`) entry. For a browser-verified export, check the browser entry.

```text
$ relatex doctor paper.tex
Paper     paper.tex (1 source file read)
Checked   3 classes, packages and styles: 0 bundled in the paper, 1 missing
  MISSING  nosuchpkgxyz.sty         paper.tex:2 (\usepackage)
                                    install: tlmgr install nosuchpkgxyz (the TeX Live package may be named differently; --tlmgr looks it up)
Bibliography  none needs a program
Not complete by design: only the files the source names are checked; the packages those load are not followed.

Not ready: install the missing files and programs above.
```

`--tlmgr` asks `tlmgr` which TeX Live package holds each missing file (slow; it needs the network).
`--main FILE` names the main file when `doctor` cannot choose it. The exit status is 1 when something
is missing.

The check is not complete by design: a package that another package loads is not followed, so a paper
that passes can still stop on a missing file during conversion. Look for an error such as
`File x.sty not found` in the engine log. Install the file with `tlmgr install NAME` or put it
in the paper directory ([Troubleshooting](troubleshooting.md)).
