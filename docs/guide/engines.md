# pdfLaTeX and XeLaTeX sources

reLaTeX builds everything with **LuaLaTeX**, because its recording packages are written in Lua.
Use `--engine PATH` to choose a LuaLaTeX executable. Most sources written for pdfLaTeX or XeLaTeX build under LuaLaTeX
unchanged: `inputenc` (UTF-8), `fontenc`, `fontspec`, `unicode-math`, `polyglossia` and `iftex`
all work. For the rest reLaTeX has two fallbacks.

## The compatibility layer

The first build starts without the compatibility layer. reLaTeX checks the first-pass log for
these causes after a failed build. Certain warnings can also trigger a retry after a successful build.

| The log shows | Typical cause | Shim |
|---|---|---|
| `! Undefined control sequence.` for a pdfTeX primitive (`\pdfoutput`, `\pdfliteral`, `\pdfstrcmp`, …) | arXiv's customary `\pdfoutput=1`, or `xy` | `pdftex` |
| `! Undefined control sequence.` for `\pdffilesize` | `\usepackage[pdftex]{graphicx}`, which names the pdfTeX graphics driver, reading a PDF figure | `pdftex` |
| `! Font \TU/fontawesomepro/...` not loadable | `\usepackage[pro]{fontawesome5}`: LuaLaTeX loads the commercial Pro fonts at once, pdfLaTeX only when an icon is used | `fontawesome` (the Free fonts stand in) |
| "pdfTeX version 1.40.0 or higher is needed" | the `xy` package's PDF driver | `pdftex` |
| an undefined XeTeX primitive (`\XeTeXlinebreaklocale`, …) | XeLaTeX-only code | `xetex` |
| "works only with XeTeX" | `xunicode` | `xetex` |
| an undefined `\setmainfont`, `\setsansfont`, `\setmonofont`, `\newfontfamily` or `\defaultfontfeatures` | an engine branch that calls them before loading `fontspec` | `fontspec` |

If it finds one, it starts the build again from nothing with a small package,
`relatex-compat`, loaded before your main file. The package only defines names that are still
undefined:

- `pdftex`: the pdfTeX primitive names mapped to their LuaTeX equivalents, without
  `\pdftexversion`, so `iftex` and `ifpdf` still see LuaTeX and take their LuaTeX branch;
- `fontawesome`: the `fontawesomepro` families declared as `fontawesomefree` ones; an icon only Pro has is
  reported by the package as not found;
- `xetex`: XeTeX's parameters as inert registers and its other primitives as commands that do
  nothing; `xunicode` treated as loaded;
- `fontspec`: the font commands load `fontspec` when first used.

Each available shim can be added once. If a warning-driven retry breaks an otherwise successful
build, reLaTeX drops the new shims and rebuilds with the earlier settings.

The layer is part of the build that the export is read from and checked against, so it is not a
loss. It is recorded: the terminal shows a line such as

```text
engine: compatibility layer pdftex (undefined \pdfoutput)
```

and the export carries the diagnostic `source.engine_compatibility` (level `whatever`, hidden from
the terminal summary).

## Errors on the first pass

Some documents report errors on the very first pass, before the `.aux` file exists, and build
cleanly afterwards; per-page footnote symbols (`\MakePerPage{footnote}` with `\fnsymbol`) are an
example. latexmk forgives this, and so does reLaTeX: the first pass of a build that starts without
an `.aux` file runs without `-halt-on-error`. If it fails but wrote its `.aux` file and did not stop
fatally, its errors are recorded and the build goes on. Every later pass must run without error,
and the final pass must be clean. The recorded errors appear as the diagnostic
`source.settling_errors` (level `whatever`).

## BibTeX and multibyte letters

BibTeX works on bytes: a first name that begins with an accented letter (Željko) gets the first
byte of the letter as its initial. pdfLaTeX's `inputenc` lets that pass; LuaTeX stops with "String
contains an invalid utf-8 sequence". reLaTeX makes the `.bbl` valid UTF-8 after BibTeX: each cut
letter becomes U+FFFD (the letter itself is lost) and the engine alert says so. Biber, or a `.bib`
with `{\v Z}` for such names, keeps the letter.

## What still does not work

- The input encoding shim can convert working files to UTF-8 when the source declares a single
  recognised legacy encoding, such as `latin1` or `cp1252`. Convert the files yourself when
  the shim cannot handle their encoding.
- XeTeX-only packages beyond `xunicode`, such as `xeCJK` and `xgreek`.
- pdfTeX's `\pdfmdfivesum` and `\pdffilemoddate`.
- Packages that need shell escape or Python: `minted`, `pythontex`.
- Figures meant for a DVI driver (`graphicx` with `dvips`, `\special{psfile=…}`): they are not
  in a PDF build. EPS files themselves are fine: reLaTeX converts each `.eps` in the paper to PDF
  with TeX Live's `epstopdf` before the build.
