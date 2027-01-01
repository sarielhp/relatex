# reLaTeX's SyncTeX with another build tool

If another tool builds your PDF (latexmk or a plain `lualatex`), `relatex synctex` gives that
PDF reLaTeX's word-level SyncTeX file. A viewer that uses the recorded column can jump to the word. Run it beside your own build, in the background:

```text
$ relatex synctex . --main sums.tex --for sums.pdf &
$ lualatex -interaction=nonstopmode -synctex=1 sums.tex   # your build, as usual
relatex synctex: installed sums.synctex.gz (9s)
```

What it does:

1. It builds what the word-level SyncTeX needs and nothing else: the instrumented LuaLaTeX build
   (seeded with the previous run's auxiliary files), and the SyncTeX writer. It skips page graphics,
   HTML, MathML, browser checks, EPUB and the bundle.
2. The build uses the `.bbl` beside the main file when it can. If it is missing or biblatex
   rejects its format, reLaTeX can run BibTeX or Biber.
3. It waits (`--wait SECONDS`, default 600) for `--for PDF` to be written after it started, and
   for the file to stop growing.
4. It installs `sums.synctex.gz` only when your PDF is byte for byte the PDF reLaTeX built, except
   the trailer `/ID` (LuaTeX hashes the build directory into it). It writes `sums.synctex.gz.tmp`
   and renames it over `sums.synctex.gz`, so a viewer that reloads SyncTeX never reads half a file.
   It never writes the PDF or anything else beside the paper.
5. Otherwise it leaves your SyncTeX file alone and says why on one line, naming the sources that
   changed while it built (an edit, or the `.bbl` your tool rewrote: the next build matches) or the
   first page that differs.

**A preview from another engine (`--replace-pdf`).** XeLaTeX's own SyncTeX names the right files
where LuaLaTeX's can send clicks into a package (a TikZ library), and its PDF never equals
reLaTeX's LuaLaTeX build. With `--replace-pdf` your tool builds a quick preview with XeLaTeX, and
reLaTeX replaces the whole pair with its own: it notes the first PDF written after it started
(its SHA-256), builds, writes `sums.pdf.tmp` and then `sums.synctex.gz.tmp`, and, if `sums.pdf` is
still the file it noted and every source still holds what its build read, renames the SyncTeX
file into place first and the PDF second. A viewer that rereads the SyncTeX file when the PDF
changes finds the new one already there; one that rereads a changed SyncTeX file sees it beside
the old PDF during the brief interval between the two renames. Otherwise (a newer build wrote the
PDF, or you edited a source) it installs nothing: `relatex synctex: superseded: …`, exit status 4.
The viewer shows XeLaTeX's PDF first, then LuaLaTeX's when the replacement is ready. This suits
papers whose two builds look alike.

Exit status: 0 installed, 2 refused (`relatex synctex: refused: …`), 3 no new PDF within
`--wait`, 4 superseded (`--replace-pdf` only), 1 failed. SIGTERM or SIGINT stop it with every program it started (LuaLaTeX in its
sandbox included) and remove its working files. On Unix it runs at nice 19.

**The build's log (`--log PATH`).** relatex's LuaLaTeX log describes the PDF you read after a
replacement, which another engine's log does not. With `--log PATH` relatex keeps that log at
`PATH`, whatever the exit status, and then writes `PATH.json`, which says what the log describes.
Both are written to a temporary file and renamed, over the previous run's; the directory is made
when it is missing. A run that a signal stops, or whose build left no log (or was cut off by its
time limit), writes neither, so an earlier pair stays.

The log reads as a plain `lualatex` log: your own file names (`./paper.tex`), and the line numbers
of your files. **Every line relatex's instrumentation caused begins with `relatex: `**: drop those
lines before reading the log. They hold whole parenthesised blocks, so the parentheses that tell
the current file stay balanced without them. The box warnings are those of the PDF relatex built:
the same messages, amounts, lines and order as a plain `lualatex` build, except when relatex had to adapt
a paper written for pdfLaTeX (`adaptations` below is then not empty, and the PDFs differ too).
Other known differences:

- the closing summary (memory use, `Output written on …`, PDF statistics) is missing, and one `)`
  at the end closes relatex's own wrapper file;
- no external program may run, so `epstopdf` warns that shell escape is off;
- register numbers (`\count329`) and the paths of luaotfload's caches differ, and a file found
  through a relative `TEXINPUTS` directory such as `../styles` is named by its absolute path;
- after an error that stops the build, the log may name the error without its `l.NN` line.

`PATH.json` is a stable interface; `format` is raised on an incompatible change (new fields may
be added without one):

| Field | Meaning |
|---|---|
| `format` | `1` |
| `relatex_version` | the relatex that ran |
| `exit_status`, `outcome` | `0` `installed`, `1` `failed`, `2` `refused`, `3` `no_pdf`, `4` `superseded` |
| `started_at`, `finished_at` | ISO 8601 times with the time zone |
| `engine`, `engine_version` | the `lualatex` that ran, and `LuaHBTeX 1.24.0 (TeX Live 2026)` |
| `tagging` | `on` when the PDF was built with LaTeX's tagging, else `off` |
| `main`, `pdf` | the main file and `--for`'s PDF, relative to DIRECTORY (absolute when outside it) |
| `log_maps_to_original_sources` | `false`: a file's lines moved in relatex's copy; do not use the line numbers |
| `adaptations` | what relatex changed to compile a paper written for pdfLaTeX (`[]` for most) |
| `sources` | each file of the paper the build read, relative to DIRECTORY, with `sha256:` and the digest of the content it read |

`sources` leaves out the files of the TeX distribution and those found outside DIRECTORY. It names the
`.bbl` when the build typeset yours, else the `.bib` and `.bst` files it was made from. After an
edit during the run (exit 4) the digests are those of the text the log describes, not of the edited file.

**Give both builds the same environment.** The PDFs match only when both builds typeset the same
text with the same dates:

- `SOURCE_DATE_EPOCH` and `FORCE_SOURCE_DATE=1`: pin one build time for both, or `\today` and
  the PDF dates differ (set them for your tool's `lualatex` too);
- `TZ`: reLaTeX uses yours, or the host's local time when it is unset;
- `TEXINPUTS`: reLaTeX searches your directories in your order (a shared styles directory such as
  `~/papers/styles//` wins over a copy beside the paper, as it does for your `lualatex`).

See also [Word-level SyncTeX and rlx](rlx.md), the other way to get the file.
