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

**Give both builds the same environment.** The PDFs match only when both builds typeset the same
text with the same dates:

- `SOURCE_DATE_EPOCH` and `FORCE_SOURCE_DATE=1`: pin one build time for both, or `\today` and
  the PDF dates differ (set them for your tool's `lualatex` too);
- `TZ`: reLaTeX uses yours, or the host's local time when it is unset;
- `TEXINPUTS`: reLaTeX searches your directories in your order (a shared styles directory such as
  `~/papers/styles//` wins over a copy beside the paper, as it does for your `lualatex`).

See also [Word-level SyncTeX and rlx](rlx.md), the other way to get the file.
