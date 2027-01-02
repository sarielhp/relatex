# Configuration

reLaTeX works without any configuration. Settings come from three places, each overriding the one
before:

1. the built-in defaults;
2. your global file, `~/.config/relatex/config.jsonc` (`$XDG_CONFIG_HOME/relatex/config.jsonc`
   when `XDG_CONFIG_HOME` is set; on Windows `%APPDATA%\relatex\config.jsonc`);
3. the paper's own `relatex/config.jsonc`, in the paper directory;

and command-line flags override all three. Nested objects (`main`, `browser`, `description_macros`, `alt_text`,
`math_meanings`, `tools`, `overload_stop`) are merged key by key; other values are replaced.

The files are JSON with comments (`//`, `/* */`) and trailing commas allowed. An unknown key or a
value of the wrong type stops the conversion with the file named, so a typo never silently
changes a conversion:

```text
relatex: error: relatex/config.jsonc: unknown setting "jobz"
```

The paper's `relatex/config.jsonc` is read when the input is a `.tex` file or a directory, not a ZIP file; of the one in a
ZIP file only `description_macros` is read, which says what the paper's own macros mean. It is part
of the paper, so changing it counts as a change to the source.

## The config command

```sh
relatex config                 # the settings a conversion here would use, and the files read
relatex config ~/papers/sums   # the same for another directory
relatex config --init          # write the commented global template
relatex config . --init-project  # write ./relatex/config.jsonc with project-settable settings commented out
```

Neither `--init` form overwrites an existing file.

`--init` writes the complete template, with every setting at its default. `--init-project` writes
the project-settable settings commented out (omitting the global-only `alt_text`, `math_meanings`, `tools`, `cache`,
`texlive` and `overload_stop` keys), so the new file changes nothing: the paper's file
overrides the global one key by key, so uncomment only the settings you mean to set for this
paper.

## Settings

| Setting | Default | Meaning |
|---|---|---|
| `main.ignore` | `["prefix.tex", "prelim.tex"]` | file names skipped during automatic main selection (compared without case, by base name) |
| `formats` | `["html", "epub", "markdown"]` | formats written by default: any of `markdown`, `html`, `typst-source`, `typst`, `json`, `json.gz`, `pdf`, `epub`, `pdf-ua`. Explicit format switches such as `--epub` or `--format` replace the configured list |
| `author_math` | `null` | your own TeX in Markdown formulas and the meaning your macros give HTML and EPUB formulas (`\norm`, `^\top`): `true`, `false`, or `null` for "whenever Markdown, HTML or EPUB is written" (`--[no-]author-math`) |
| `output` | `"."` | where results go, relative to the directory reLaTeX runs in (`--output`): by default that directory itself, each format in an entry of its own (`html/`, `markdown/`, `NAME.epub`), and nothing else |
| `work` | `"cache"` | where attempts and the stage cache go: `"cache"` keeps them under `~/.cache/relatex/p/<8-hex>/` (`w/` for attempts, `c/` for the stage cache), so the output holds only results; `"output"` keeps attempts in `_work/`, the stage cache in `_cache/stages/`, and the full product in `_product/` of an output directory given with `-o` (never in the paper's own directory, which keeps using the cache) |
| `jobs` | `2` | parallel LaTeX builds, 1 to 8 (`--jobs`) |
| `source_fonts` | `true` | link the paper's own fonts in HTML and Markdown (`--[no-]source-fonts`) |
| `fold_steps` | `false` | fold long derivations in the web page: of `A = … ≤ … < … = B` it shows `A < B`, and a click shows every step (`--[no-]fold-steps`) |
| `open_formulas` | `false` | in the web page a button opens a long formula of the text on lines of its own, one for each step, and a display wider than the window breaks into its steps (`--[no-]open-formulas`; adds the script `formulas.js`) |
| `description_macros` | `{}` | your own macros that take a picture's description as an argument they do not print, each with the number of that argument: see [description_macros](#description_macros) |
| `browser` | see below | the browser for `--verify-browser` |
| `alt_text` | see below | the command that drafts figure descriptions (global file only) |
| `math_meanings` | see below | the model that drafts the meanings of ambiguous formula parts (global file only) |
| `tools` | see below | explicit paths of the programs reLaTeX starts (global file only) |
| `cache` | `null` | the directory reLaTeX keeps its caches in (the stage cache, the font-name database, the unpacked resources); `null` is `~/.cache/relatex` (`%LOCALAPPDATA%\relatex` on Windows). `RELATEX_CACHE_ROOT`, then `XDG_CACHE_HOME` (as `XDG_CACHE_HOME/relatex`), override it (global file only) |
| `texlive` | `null` | the TeX Live tree, the directory holding `bin/` and `texmf-dist/`; `null` is the tree of `tools.lualatex`, else `~/.texlive` (on Windows the tree of the `lualatex` on `PATH`, else the newest `texlive\YYYY`). `RELATEX_TEXLIVE` overrides it (global file only) |
| `overload_stop` | see below | stop when the computer is overloaded (global file only) |

### overload_stop

Linux, global file only, off by default. When it is on, reLaTeX looks at the computer once a second and before every
program it starts. When the computer is overloaded it stops with an explanation and exit status 75, together with the
programs it had started, and it does not start until the computer is calm again. Nothing is wrong with the document then:
run fewer jobs at once.

| Setting | Default | Meaning |
|---|---|---|
| `overload_stop.enabled` | `false` | whether to look at all |
| `overload_stop.load_per_core` | `2.5` | the highest load average over the last minute, for each processor (on 20 processors a load of 50); `null` for no limit |
| `overload_stop.free_memory_percent` | `12` | the least memory that must be available, in percent of all of it; `null` for no limit |

### browser

| Setting | Default | Meaning |
|---|---|---|
| `browser.endpoint` | `null` | a remote Chrome's DevTools `http://` address (typically host and port, such as `"http://192.0.2.10:9223"`). `null` starts a local Chromium, Chrome or Edge. `RELATEX_BROWSER_ENDPOINT` overrides it |
| `browser.sessions` | `null` | the most pages checked at once, 1 to 64; `null` means 6 on a remote endpoint and half the processors (at least 2) locally |
| `browser.token_file` | `null` | a file holding a bearer token, for an endpoint that requires one (sent to `ace_endpoint` too) |
| `browser.ace_endpoint` | `null` | a remote DAISY Ace HTTP service (`http://` address, such as `"http://192.0.2.10:9223/ace"`) for development EPUB checks; `RELATEX_ACE_ENDPOINT` overrides it |

The page is handed to the browser by reLaTeX itself, so a remote browser needs no access to your
files or to the internet.

### Examples

A global file that always writes the EPUB and uses a remote browser:

```jsonc
// ~/.config/relatex/config.jsonc
{
  "formats": ["markdown", "html", "epub"],
  "browser": { "endpoint": "http://192.0.2.10:9223" },
}
```

A paper whose directory also holds a second document:

```jsonc
// ~/papers/sums/relatex/config.jsonc
{ "main": { "ignore": ["prefix.tex", "prelim.tex", "response-to-referees.tex"] } }
```

`main.ignore` replaces the default list, so repeat `prefix.tex` and `prelim.tex` if you still want
them ignored.

### description_macros

If your pictures go through a macro of your own that takes a description and does not print it, name the
macro and the argument in the paper's `relatex/config.jsonc`:

```latex
\newcommand{\mypicture}[2]{\includegraphics{figures/#1}}   % #2 describes the picture
\newcommand{\widepicture}[3][width=5cm]{\includegraphics[#1]{figures/#2}}
```

```jsonc
{ "description_macros": { "mypicture": 2, "widepicture": 3 } }
```

The number is the one the macro's definition uses: `2` is `#2`, and an optional argument is `#1`. Every
picture the macro places gets the description: an included file, a TikZ picture, a LaTeX `picture`
(also xfig's `.pdf_t`). A text over 150 characters becomes the long description, with its first sentence as the
short one. An `alt={…}` of the picture itself wins; an empty argument describes nothing. If the document has no
such macro, or the macro has no such argument, reLaTeX warns (`alt.macro_unusable`).

### alt_text

The command that drafts figure descriptions (`relatex alt draft`). Read from the global file
only: a paper's `relatex/config.jsonc` that sets it is refused, so a paper from someone else can never
choose a program to run. See [Drafting figure descriptions](alt-drafting.md).

| Setting | Default | Meaning |
|---|---|---|
| `alt_text.command` | `null` | the program and its arguments, as a list (`["~/bin/describe-figure"]`); reLaTeX appends the figure file and writes the prompt on its standard input |
| `alt_text.drawings_first` | `false` | `relatex alt draft` describes diagrams itself and sends only the other figures to the command |
| `alt_text.uploads` | `true` | the command sends figures off this machine; each paper then needs your approval once (`relatex alt draft --allow-upload`). `false` for a local model |
| `alt_text.model` | `null` | the name drafts record (default: the first of `alt_text.models`, otherwise the program's file name) |
| `alt_text.timeout_seconds` | `120` | per figure, 1 to 3600 |
| `alt_text.endpoint`, `alt_text.models`, `alt_text.key_file` | `null` | the address of a model service, the models to try in order, and the file that holds its key. With a `command`, reLaTeX hands them to it; without one it calls the service itself ([the service and its key](alt-drafting.md#the-services-settings-and-its-key)) |

### math_meanings

The model that drafts what ambiguous formula parts mean (`relatex math draft`). Read from the global
file only, like `alt_text`. Each unset key falls back to the same key of `alt_text`. See
[Math meanings](figure-descriptions.md#math-meanings).

| Setting | Default | Meaning |
|---|---|---|
| `math_meanings.endpoint` | `alt_text.endpoint` | the service address |
| `math_meanings.models` | `alt_text.models`, else `["lumen/deepseek-v4.1-flash-1214"]` | model names in order |
| `math_meanings.key_file` | `alt_text.key_file` | the file holding the API key |

### tools

Where the programs reLaTeX starts are, when `PATH` and TeX Live's own directory do not find them:
a MuPDF unpacked from a zip, a Chrome in your home directory, a second TeX Live. Read from the
global file only, for the same reason as `alt_text`. Each setting is `null` (find the program as
usual) or the program's path; `~` is your home directory, and on Windows backslashes are doubled
(`"C:\\Users\\me\\mupdf\\mutool.exe"`) or written as `/`.

| Setting | Program | Overridden by |
|---|---|---|
| `tools.lualatex` | the engine; TeX Live's other programs (kpsewhich, biber, bibtex, makeindex, epstopdf) are taken from its directory, and its tree is the TeX Live tree | `--engine`, `RELATEX_ENGINE` |
| `tools.mutool` | MuPDF 1.28.x | `RELATEX_MUTOOL` |
| `tools.qpdf` | qpdf | `RELATEX_QPDF` |
| `tools.pdfinfo`, `tools.pdftocairo`, `tools.pdftotext`, `tools.pdftoppm` | poppler | `RELATEX_PDFINFO`, ... |
| `tools.tesseract` | OCR of figure text | `RELATEX_TESSERACT` |
| `tools.typst` | Typst, for `--compile-typst` and the Typst PDF | `RELATEX_TYPST` |
| `tools.browser` | Chromium, Chrome or Edge for `--verify-browser` | `RELATEX_CHROMIUM`; `browser.endpoint` uses a remote browser instead |
| `tools.verapdf` | veraPDF, the PDF/UA-2 validator | `RELATEX_VERAPDF` |
| `tools.ghostscript` | Ghostscript (`gs`), which epstopdf runs for EPS figures | `RELATEX_GHOSTSCRIPT` |
| `tools.rsvg-convert` | the rasterizer of the redrawn-figure check | `RELATEX_RSVG_CONVERT` |
| `tools.zstd` | compression of the project cache | `RELATEX_ZSTD` |
| `tools.fc-list` | fontconfig's list of installed fonts | `RELATEX_FC_LIST` |
| `tools.bwrap` | bubblewrap, the TeX sandbox (Linux) | `RELATEX_BWRAP` |

pdfinfo, qpdf and Ghostscript run inside the TeX sandbox. When one of them lives outside the
directories the sandbox always shows (`/usr`, `/bin`, `/lib`, the TeX Live tree), the sandbox also
shows its install directory, read-only: `/opt/qpdf` for `/opt/qpdf/bin/qpdf`, `~/.local` for
`~/.local/bin/pdfinfo`, but only `~/bin` for `~/bin/qpdf`, never your whole home directory.

A path that names no program is reported missing; reLaTeX never falls back to another copy of the
program. `relatex doctor` lists every program with its path and where it came from (`config`,
`RELATEX_...`, `TeX Live`, `beside lualatex`, `PATH`). In the configuration, name the ones you want to choose yourself:

```jsonc
{
  "tools": {
    "mutool": "C:\\Users\\me\\scoop\\apps\\mupdf\\1.28.5\\mutool.exe",
    "browser": "~/opt/chrome/chrome"
  }
}
```

## Command-line options without a setting

`--main FILE`, `--engine PATH` (the `lualatex` to use), `--work DIR`, `--cache DIR` / `--no-cache`,
`--resume`, `--force`, `--split`, `--synctex` and its variants, `--publish`, `--report`,
`--verify-browser`, `--verify`, `--accessible`, `--pdf-ua`, `--web-report FILE`, `--compile-typst`, `--no-layout`, `--no-sync`,
`--hermetic`, `--product DIR`, `--layout-viewer`, `--tag-off` / `--tag-on`, `--allow-fallback image`. See
[Converting a paper](converting.md) and `relatex --help`.

`--tag-off` switches off the tagging a document asks LaTeX itself for (`\DocumentMetadata`). The build is then several times
faster; reLaTeX makes its own tagged PDF either way.

`--allow-fallback image` lets Markdown and Typst show a formula they cannot express as a picture
taken in the browser, instead of failing. Pictures of formulas are not accessible; prefer to report
the formula.

## Environment variables

| Variable | Effect |
|---|---|
| `RELATEX_BROWSER_ENDPOINT`, `RELATEX_ACE_ENDPOINT` | override `browser.endpoint` and `browser.ace_endpoint` |
| `RELATEX_CHROMIUM` | the local browser to start, overriding `tools.browser` (on Linux, Chromium then Google Chrome in `/usr/bin`; on Windows, Microsoft Edge) |
| `RELATEX_TEXLIVE` | the TeX Live tree, overriding `texlive` (default `~/.texlive`); reLaTeX uses `bin/<platform>/lualatex` in it |
| `RELATEX_ENGINE` | the `lualatex` to use, overriding the tree (`--engine` overrides both). Without either, reLaTeX uses `tools.lualatex`, then the selected tree's `lualatex`, then `lualatex` on `PATH` |
| `RELATEX_QPDF`, `RELATEX_MUTOOL`, `RELATEX_PDFINFO`, `RELATEX_PDFTOTEXT`, `RELATEX_PDFTOCAIRO`, `RELATEX_PDFTOPPM`, `RELATEX_TESSERACT`, `RELATEX_TYPST`, `RELATEX_VERAPDF`, `RELATEX_GHOSTSCRIPT`, `RELATEX_RSVG_CONVERT`, `RELATEX_ZSTD`, `RELATEX_FC_LIST`, `RELATEX_BWRAP` | the path of that helper program, instead of `tools` or the one on `PATH` |
| `RELATEX_CACHE_ROOT` | the directory reLaTeX keeps its caches in, overriding `XDG_CACHE_HOME` and `cache` |
| `XDG_CACHE_HOME` | the cache base, overriding `cache` (default `~/.cache`); reLaTeX uses `relatex/` in it |
| `XDG_CONFIG_HOME` | the configuration root (default `~/.config`) |
| `SOURCE_DATE_EPOCH`, `FORCE_SOURCE_DATE` | passed to LuaLaTeX (with `FORCE_SOURCE_DATE=1`, `\today` is that date); `SOURCE_DATE_EPOCH` also dates the EPUB. A build with another date never shares a cache entry |
| `TEXINPUTS`, `BIBINPUTS`, `BSTINPUTS` | search paths for local builds. The TeX and BibTeX build uses `BSTINPUTS` when `TEXINPUTS` or `BIBINPUTS` is also set. The Typst bibliography lookup can use `BSTINPUTS` on its own |
| `NO_COLOR` | no colour in terminal messages |
| `RELATEX_TRACE=1` | prints the time of each step |

BibTeX, Biber, makeindex, kpsewhich and epstopdf are taken from the same directory as the
`lualatex` reLaTeX uses.
