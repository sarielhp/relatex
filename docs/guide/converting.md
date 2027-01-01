# Converting a paper

## The short version

```sh
cd ~/papers/sums          # holds sums.tex
relatex sums.tex --accessible   # HTML, EPUB and tagged PDF, checked, with accessibility.html
relatex                         # HTML, EPUB and Markdown: ./html/, ./sums.epub and ./markdown/
relatex --epub                  # only sums.epub (a format flag selects the formats)
relatex --all                   # all formats except the tagged PDF and the layout view of Typst
```

`relatex` with no command means `relatex convert`. An unchanged paper can reuse cached stages.
Build times depend on the paper and the machine.

## What reLaTeX reads

**A `.tex` file, a directory or a ZIP file.** `relatex [convert] [TEX_FILE_OR_ZIP_OR_DIRECTORY]`.
The default is the current directory. A `.tex` file selects the main file in its directory. The conversion works
on a snapshot (a ZIP) of the directory. It leaves your source files intact.
The snapshot excludes output, cache and scratch paths and review files such as `relatex/alt.toml`
([Figure descriptions](figure-descriptions.md)). It follows links to regular files inside the
source directory. It reports and skips other links and special files. The build runs in a sandbox with no network
on Linux; the limits and the isolation are in [How it works](how-it-works.md#input-limits-and-build-isolation).
The TeX files your own build finds through `TEXINPUTS` are found the same way: [TeX search paths](texinputs.md).

**The main file** is chosen in this order:

1. `--main FILE` (a path inside the paper, ending in `.tex`);
2. else the only `.tex` file at the top level, not counting `prefix.tex` and `prelim.tex`;
3. else the only `.tex` file anywhere whose text has `\begin{document}` outside a comment;
4. else the remaining candidate after checking arXiv's top-level marks, dropping candidates included
   by another candidate, and preferring candidates in the root directory, in that order.

If these rules still leave several candidates, reLaTeX stops and lists the candidates:

```text
Conversion failed in input: Cannot tell which file is the main one. Candidates:
  a.tex
  b.tex
Choose one with --main FILE, or list the others under main.ignore in relatex/config.jsonc
Evidence: …/p/<8-hex>/w/c-<id>
```

Every failure reads this way: the step that failed and the message first, the evidence directory
on the last line ([Troubleshooting](troubleshooting.md#when-a-conversion-fails)). A workspace
created for the run is removed if it stays empty.

To make the choice permanent, put the other files under `main.ignore` in the paper's
`relatex/config.jsonc` (see [Configuration](configuration.md)):

```jsonc
{ "main": { "ignore": ["b.tex"] } }
```

The main file's name is the job name: `sums.tex` gives `sums.pdf` and `sums.epub`.

## Formats

The default formats are HTML, EPUB and Markdown. A format flag (`--html`, `--markdown`, `--epub`, `--typst`,
`--pdf-ua` and so on) or `--format` (a comma-separated list) selects exactly the formats named: the
defaults apply only when you name none.

| Format name | Flag | Writes |
|---|---|---|
| `html` | `--html` | `html/index.html`: the reading page (a book: contents page and chapter files) |
| `markdown` | `--markdown` | `markdown/document.md` |
| `epub` | `--epub` | `NAME.epub`: EPUB 3 |
| `typst-source` | `--typst` | `typst/main.typ`: a Typst project with editable labels and references where they can be carried over |
| `typst` | `--typst-layout` | `typst-layout/document.typ`: Typst that reproduces the reading page instead |
| `json` | `--json` | `json/document.json`: the document model |
| `json.gz` | `--json-gz` | `json-gz/document.json.gz` |
| `pdf` | `--pdf` | a PDF reconstructed from the page graphics (a development aid; not your PDF) |

For example, `relatex --format html,epub` writes only the page and the EPUB.

`--all` leaves out the tagged PDF (`pdf-ua`), which is opt-in; `--pdf-ua` writes `NAME-tagged.pdf`. `--accessible` is the
accessibility conversion: it adds HTML, EPUB and the tagged PDF, measures the page in a browser
(`--verify-browser`) and writes `accessibility.html`, the report to keep ([Accessibility](accessibility.md#1-convert)).

What each format contains is in [What reLaTeX writes](outputs.md).

## What you see, and the exit status

**On the terminal.** The default output is for a person. While it converts, reLaTeX shows a busy
indicator with the current stage on stderr (only when stderr is a terminal; a pipe or a file gets
nothing). At the end it prints one line on stdout, with the place of what you asked for (for
`--typst`, the `typst` directory), the number of errors and warnings, and the run report:

```text
Conversion succeeded: /home/you/sums/typst (0 errors, 1 warning; report ~/.cache/relatex/p/db2189c1/w/c-1fyecb/run.json)
```

A conversion that stops reads `Conversion failed in <step>: <the first error>`, and names the folder with its logs. Diagnostics of level
`error` and above are listed first on stderr, at most ten, then `and N more in <report>`; the
report holds them all, warnings included.

The default human output returns 0 when conversion writes its products, even with diagnostics.
Status 1 means failure. Status 2 means a wrong option. `relatex` with nothing to convert says so the same way.
`--report` prints the JSON report on stdout instead of that line, and a full conversion then normally returns 3
because its products have unverified parts, even if there are no warnings
([Command reference](command-reference.md#reports-for-programs-and-exit-status)).

## Where to go next

- [What reLaTeX writes](outputs.md): the entries per format and the product.
- [Reruns and the cache](reruns.md): caching, `--force`, `--resume`, and what a failed conversion leaves.
- [TeX search paths](texinputs.md): `TEXINPUTS`, `BIBINPUTS`, `--hermetic`.
- [Command reference](command-reference.md): the other commands, `--report`, completion, the manual page.
- [Click-to-source](rlx.md): word-level SyncTeX and `rlx` (latexmk-style builds); with another build tool,
  [`relatex synctex`](synctex-other-build.md).
