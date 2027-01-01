# Word-level SyncTeX and rlx

SyncTeX connects your PDF and your source: click in the viewer and the editor jumps to the source,
or the reverse. reLaTeX writes a SyncTeX file with a record for every word, and `rlx` builds it
the way latexmk builds a PDF.

## Word-level, not line-level

TeX's own SyncTeX file (`lualatex -synctex=1`) is line-level. A click lands on the line of a
paragraph, often the first or the last, and a click in a formula, a table or a package's macro
may land in the package. reLaTeX's file comes from its map of every word to the source file, line
and column it was typeset from, so a click can land on a word when its source position is known and the viewer passes the column.

The same click (page 1, at 150 bp, 370 bp) asked of both files with the `synctex` program that
comes with TeX Live:

```text
$ synctex edit -o 1:150:370:p.pdf        # relatex's p.synctex.gz
Input:/home/you/sums/p.tex
Line:8
Column:5

$ synctex edit -o 1:150:370:q.pdf        # the same source built with -synctex=1
Input:/home/you/sums/./q.tex
Line:8
Column:-1
```

The column is the difference: `-1` means TeX's file cannot say. The file's format is ordinary
SyncTeX (version 1, gzip-compressed), so a viewer or editor that reads SyncTeX reads it as it
reads any other, with no plugin. The author uses it daily with Emacs and a modified Okular; whether a
stock viewer passes the column on to the editor depends on the viewer. In your setup:

1. Build with `rlx` (below), which writes `NAME.synctex.gz` beside `NAME.pdf`, where a viewer looks
   for it.
2. Configure the viewer's inverse search to call your editor with the file and line as usual. A
   viewer that passes the column on to the editor puts the cursor on the word; one that passes
   only the line works as before. For Emacs, for example, the command is `emacsclient +%l:%c %f`, or `emacsclient +%l %f` where the viewer
   has no column.
3. For forward search, the viewer asks for a source position. It can reach a word when the file
   has the matching range and the viewer uses it.

The same lookups are in `relatex sync` ([how to ask it](#relatex-sync)).

## rlx

`rlx` is the same program under another name (the installer links it). It builds the PDF and the
SyncTeX file and puts them beside the main file:

```text
$ cd ~/papers/sums
$ rlx
wrote sums.pdf, sums.synctex.gz (4s)
$ rlx
up to date: sums.pdf, sums.synctex.gz
```

- It skips the page graphics, the model and the exports, so it is fast. It seeds the instrumented
  LuaLaTeX build with the previous run's auxiliary files. TeX runs more passes if needed.
- When nothing changed (sources, toolchain, reLaTeX itself) it says `up to date` and builds
  nothing.
- It copies `sums.bbl` when there is a bibliography.
- It reads `TEXINPUTS` as `lualatex` does, so a shared styles directory is found the same way;
  `--hermetic` builds with the paper's own files and the TeX tree only ([TeX search paths](texinputs.md)).
- `--synctex-native` writes TeX's own file instead, `--no-synctex` none, `--report` prints the JSON
  run report, `--no-publish` skips copying the build products beside the main file.
- Deleting a product or editing a source rebuilds. Exit status 0 when the products were written, even with warnings.
- Naming a format (`rlx --html`) runs a full conversion too, into `html/` and the other format entries, and still publishes the PDF beside the main file.
- `relatex` itself writes a SyncTeX file only when asked, with `--synctex` or `--synctex-native` ([SyncTeX files](outputs.md#synctex-files)).

## `relatex synctex`: a PDF another tool built

If your tool builds the PDF (latexmk, a plain `lualatex`), run `relatex synctex . --main sums.tex --for sums.pdf &`
beside your build: it installs `sums.synctex.gz` only when your PDF is byte for byte the PDF reLaTeX built.
The options, the exit statuses and what to keep equal in both builds are in
[reLaTeX's SyncTeX with another build tool](synctex-other-build.md).

## `relatex sync`

`relatex sync` asks the saved document bundle the same two questions, as text or JSON, for a tool
of your own:

```sh
relatex sync json-gz/document.json.gz --source sums.tex --line 42
relatex sync json-gz/document.json.gz --page 1 --x 120 --y 300
```

The first lists the words a source line produced, with their boxes on the page; `--column`,
`--end-line` and `--end-column` narrow the selection. The second lists the words at a point of a
PDF page, in bp measured from the top left of the page. `--open-editor` with `--editor-argv` opens
the first match in your editor. `relatex inspect BUNDLE --word ID` shows one word with its place
in the PDF and in the source ([The document model](document-model.md)).
