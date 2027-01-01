# reLaTeX on Windows

reLaTeX runs natively on Windows 10 and 11, on x86-64 and on arm64, with TeX Live for Windows.
MiKTeX is not supported yet. Everything in the rest of this reference manual holds on Windows too; this page
covers what differs: installing, checking the installation, and the known limits.

## Install

### 1. reLaTeX

Download the ZIP file for your computer from the [latest release](https://github.com/sarielhp/relatex/releases/latest):

- `relatex-VERSION-windows-amd64.zip` for most computers;
- `relatex-VERSION-windows-arm64.zip` for one with a Snapdragon or other ARM processor.

Unpack it into a folder of your own, for example `C:\Users\YOU\relatex`, and add that folder to your `PATH`: press the Windows key, type
*environment*, open **Edit environment variables for your account**, select **Path**, **Edit**, **New**, and enter the folder. Open a new
terminal afterwards (Windows key, type *terminal*). The ZIP file holds `relatex.exe`, `relatex-ui.exe` (the same work in a browser window),
`rlx.exe`, a `README-windows.txt` and the licence.

If you use [scoop](https://scoop.sh), this does the same and also installs the PDF tools of step 3:

```powershell
scoop install https://github.com/sarielhp/relatex/releases/latest/download/relatex.json
```

If the latest release has no Windows files, build the programs yourself. It needs only [Go](https://go.dev/dl/):

```powershell
git clone https://github.com/sarielhp/relatex
cd relatex\go
go build -o ..\ .\cmd\relatex .\cmd\relatex-ui
```

### 2. TeX Live

Install TeX Live 2026 for Windows with `install-tl-windows.exe` from
<https://tug.org/texlive/windows.html>, the full scheme (or a smaller scheme plus the packages
`relatex doctor` names as missing). reLaTeX finds the TeX Live whose `lualatex` is on `PATH`, else
the newest `texlive\YYYY` on the system drive (`C:\texlive\2026`) or in your profile
(`%USERPROFILE%\texlive\2026`), so TeX Live need not be on `PATH`. `RELATEX_TEXLIVE` names another
tree, and the `tools.lualatex` setting another engine.

TeX Live ships only x86-64 programs for Windows. On an arm64 machine they run under Windows' x64
emulation. reLaTeX itself runs natively. See the measured example below for one comparison.

### 3. The PDF tools

| Program | What for | Install |
|---|---|---|
| MuPDF (`mutool`) **1.28.x** | layout capture, figures, table and text paint | `scoop install mupdf` |
| qpdf | PDF normalization, tagging | `scoop install qpdf` |
| Poppler (`pdfinfo`, `pdftotext`, `pdftoppm`, `pdftocairo`) | page images, figure geometry | `scoop install poppler` |
| Typst (optional) | the PDF of `--compile-typst` | `scoop install typst` |
| zstd (optional) | cache compression | `scoop install zstd` |
| rsvg-convert (optional) | check of redrawn SVG figures | `scoop install rsvg-convert` |
| tesseract (optional) | OCR of text in bitmap figures | `scoop install tesseract` |
| a browser | the checks of the page, and with them every accessibility claim | Microsoft Edge, part of Windows |
| veraPDF (optional) | the claim of the tagged PDF | from <https://verapdf.org/software/> (it needs Java); name it as `verapdf` in `tools` (step 4) |

MuPDF must be a 1.28 release (1.28.0 to 1.28.x): a different series changes the structured text and
the SVG forms reLaTeX reads, and `relatex doctor` warns about it. If scoop has moved on to a newer
series, download 1.28.x from <https://mupdf.com/releases> and name it in the configuration (below).

### 4. Programs that are not on PATH

A program you unpacked yourself is named by path in the `tools` section of your configuration,
`%APPDATA%\relatex\config.jsonc` (`relatex config --init` writes a commented one). Backslashes are
doubled in JSON, or written as `/`:

```jsonc
{
  "tools": {
    "mutool": "C:\\Users\\me\\mupdf-1.28.5\\mutool.exe",
    "lualatex": "D:/texlive/2026/bin/windows/lualatex.exe",
    "browser": "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe"
  }
}
```

The `RELATEX_*` variables (`RELATEX_MUTOOL`, `RELATEX_ENGINE`, `RELATEX_CHROMIUM`, ...) override
these. A path that names no program is reported missing; reLaTeX never falls back to another copy.
See [Configuration](configuration.md#tools).

## Check the installation

```powershell
relatex doctor
```

It lists every program reLaTeX starts with its path, its version and where it was found (`config`,
a `RELATEX_*` variable, `TeX Live`, `beside lualatex`, `PATH`), and how to install a missing one.
It also names the TeX files kpsewhich cannot find, the sandbox mode, the cache, temporary and
configuration directories, and whether long paths are enabled. It exits with status 1 while a
required program is missing, and ends with `Ready.` when everything is there. A scoop shim is
reported as the program it starts.

Then convert a paper as on Linux:

```powershell
cd C:\Users\me\papers\sums
relatex sums.tex --accessible
```

## Where reLaTeX keeps its files

| What | Where |
|---|---|
| configuration | `%APPDATA%\relatex\config.jsonc` |
| cache (stage cache, projects, the TeX font cache) | `%LOCALAPPDATA%\relatex` |
| temporary files | `%TEMP%\relatex` |

`XDG_CONFIG_HOME` and `XDG_CACHE_HOME` still override the first two when set.

## Known limits

- **No sandbox.** On Linux, TeX runs inside bubblewrap. It sees the paper, its output, the TeX tree, system libraries and
  fonts, and configured search paths for local builds. Windows has no such sandbox, so TeX runs with its own file limits only: no shell
  escape, `openin_any=p` and `openout_any=p`. These constrain TeX's file operations. Lua code
  in a paper can still reach any file you can.
  Every export records this as the `sandbox.none` diagnostic (alert). **Convert only papers you
  trust.**
- **Your own fonts.** Without the sandbox, luaotfload's font database also indexes the fonts
  installed in Windows. A paper that asks for a font by name can then get one Linux would not
  find, and the build can differ from a Linux build.
- **Names Windows cannot store.** A paper with a file named `aux.tex`, `con.sty` or another device
  name, a name with `< > : " | ? *`, or a name that ends with a dot or a space is refused with an
  `input.unsafe` error naming the file. The ZIP reader rejects paths that collide after Unicode normalization.
  Names that differ only in case are distinct on case-sensitive filesystems. Two figures whose names differ only in case (`Plot.pdf` and `plot.pdf`) are exported
  under distinct names with a `figures.case_twins` warning: identical bytes share the first name, a
  different file takes a number (`plot-2.pdf`). reLaTeX never renames a source file, because TeX would
  then read another file than you wrote.
- **Long paths.** reLaTeX's own file access has no length limit, but TeX, MuPDF, qpdf and Poppler
  stop at 260 characters unless long paths are enabled (`LongPathsEnabled`, which
  `relatex doctor` reports; an administrator enables it in the registry or with a group policy).
  Otherwise keep the paper's directory and your user name short.
- **Files held open.** A PDF viewer that locks the file it shows (Acrobat; SumatraPDF does not)
  can stop reLaTeX from replacing the PDF. reLaTeX retries for two seconds, then names the file
  as in use by another program.
- **Line ends.** Sources with CRLF line ends are fine. `relatex/alt.toml` and the sources the
  accessibility tools patch keep the line ends they have.
- **Hashes.** PDF provenance, helper program hashes, font paths and rendered figure bytes can differ from a
  Linux conversion. The MuPDF build can also affect paint evidence. reLaTeX uses `mutool draw -N`
  for paint capture to disable the ICC workflow there.

## Same text as on Linux

This comparison used three papers and two books on one arm64 laptop and one Linux machine.
The laptop ran Windows 11, emulated TeX Live 2026 and MuPDF 1.28.5 from Scoop. Linux used x86-64
and MuPDF 1.28.2. Both used the same converter revision and build date. The text and nodes matched
in these five runs. Actual results and timings depend on the source and installed tools.

| Document | What it exercises | Strings | Linux | Windows (arm64) |
|---|---|---|---|---|
| Paper 1 | a plain paper | 10112 | 16 s | 54 s |
| Paper 2 | BibTeX, EPS figures | 31422 | 36 s | 132 s |
| Paper 3 | BibTeX, files in subdirectories | 5014 | 15 s | 118 s |
| `testmath` | amsmath's test book | 17728 | 27 s | 77 s |
| `amsldoc` | amsmath's user guide | 20146 | 32 s | 101 s |

The times are whole conversions (JSON, HTML, Markdown, EPUB) with an empty project cache; the
laptop's TeX ran emulated. Windows took roughly three to eight times as long in this comparison.
These differences were observed:

- the PDF's hash and everything that records it (layout, source map, SyncTeX, text and table
  paint), since the PDF names its producer build;
- the MuPDF helper's hash (another build) and `capabilities.helpers.bwrap` (no sandbox);
- the font files' `source`, the absolute path of the font in the TeX Live tree of each machine;
- EPS figures: TeX Live's Ghostscript for Windows converts them to slightly different PDF bytes,
  so their files and names in `assets` differ, not their place in the text;
- In an earlier run without `-N`, the Windows MuPDF build traced figure labels as `ICCBased(...)`
  instead of `DeviceRGB`. That run reported `text.paint_unverified` and left out the colours and
  linked source fonts. Paint capture now uses `-N`.

## Troubleshooting

- **`relatex doctor` says MISSING for a program you installed.** scoop installs into
  `%USERPROFILE%\scoop\shims`, which must be on `PATH` (open a new terminal after installing), or
  name the program in `tools`. A program named in `tools` that does not exist is reported as
  "config names no program here".
- **The first conversion is slow.** reLaTeX unpacks its resources and luaotfload builds its font
  database once. Biber can also unpack files into `%TEMP%` on its first run.
- **`luaotfload` reports "no writeable cache path".** The run's font cache must be writable; it lies
  under `%LOCALAPPDATA%\relatex`. Check that the folder is not read-only or redirected.
- **"cannot be stored on Windows".** A file name of the paper is one Windows refuses (above).
- **An error names a path with `\\?\`.** That is Windows' long-path form; the path is too long for
  a TeX tool. Enable long paths or shorten the directories.

The general [Troubleshooting](troubleshooting.md) page (evidence directories, logs, diagnostics)
holds on Windows too. Follow the attempt path printed in the error. With the default cache it is
under `%LOCALAPPDATA%\relatex\p\`.
