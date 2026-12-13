# How reLaTeX works

This page is for people who build on reLaTeX or want to know why they can trust its output. For the
reasoning behind it see [Why LuaLaTeX](../why-lualatex.md); for the JSON it produces see
[the document model](document-model.md).

## How the checking works

reLaTeX reads the document from the typeset result.

1. **It builds your paper twice.** Once exactly as you would (the *ordinary* build), and once
   with reLaTeX's recording packages loaded (the *instrumented* build). The recording packages
   watch TeX typeset: every glyph with its font and position, which paragraph, heading, list,
   table, footnote or theorem it belongs to, every label and reference, and each formula as
   MathML (through `luamml`). Both builds must compile and settle. A stable unresolved reference or citation can be
   exported as it printed, with a diagnostic.
2. **It reads the document from what was typeset**, not from your source text. Reading order,
   numbering, references and citations are what the PDF shows.
3. **It checks the result.** Each output is written from that one document, which is checked
   against its schemas. The bundle is validated before export. With `--verify-browser`, a browser (Chromium, locally or remote) loads
   the page offline and checks that the blocks, formulas, references and notes survived into the
   page and render; it also runs the axe-core accessibility checker in both themes.
4. **What it could not reproduce, it reports.** Instead of stopping, reLaTeX writes the export
   and lists each loss as a diagnostic with a level, from `error` (content lost) down to
   `whatever` (informational). See [Diagnostics](diagnostics.md).

The run report says what was and was not verified. A normal conversion is reported as
`"qualified": false` and its formats as `generated_unverified` or `compiled_unverified` if compiled. The full comparison against the
ordinary PDF (that recording did not change it, that every word and formula of the PDF is in the
page, read by checkers written independently of the converter) is the project's acceptance
suite, run by the developers on test papers. It is not part of `relatex` itself.

The fonts in the reading page are your paper's own fonts where their files can be linked, and
browser fonts otherwise. The page is a faithful reading copy, not a picture of the PDF: line
breaks, page breaks and exact spacing are the browser's.

## Input limits and build isolation

ZIP limits are 256 MiB compressed, 2 GiB unpacked, 256 MiB per entry, and 100,000
entries. The ZIP reader refuses encrypted entries, symbolic links and special files.

**Build isolation.** On Linux the sandbox has no network. It sees the paper, the TeX Live tree,
system libraries and fonts, and the search paths configured for a local build. See
[TeX search paths](texinputs.md) and [Windows](windows.md#known-limits).

## The project cache

reLaTeX keeps its work outside your paper ([reruns](reruns.md)), in a project cache:

```text
~/.cache/relatex/p/<8-hex>/
  w/c-<id>/                        one attempt: every step's files and logs
  c/                               finished steps, reused by later runs
  product/                         the latest full product bundle
```

`~/.cache` is `$XDG_CACHE_HOME` when set. The two newest attempts are kept; older ones are removed, and the kept ones
are compressed with zstd when it is installed.

## Bookkeeping files of a product

- `provenance.json` holds the source's SHA-256, the main file and the settings used; the run also records the TeX
  search path as you wrote it in `run.json` and in the output's `provenance.json` (`tex_search_path`).
- When stage caching writes a receipt, it is kept as `stage.json`.
- `run.json` is the run report, written in the attempt directory (`relatex layers ATTEMPT` lists an attempt's steps).

## Performance notes

Checking author TeX takes another typesetting run. It took about 10 s in one 480-formula example
(`--no-author-math` skips that work).

Accessibility timings, from one machine on 2026-11-16 at nice 19; actual times vary. A book with 411 figure
descriptions (reviewed earlier): `lint --accessibility` 50 s, `--review-page` 60 s, `--patch` 51 s, the `--accessible`
conversion 2220 s on a quiet machine and 6272 s under load. A set of 8 homework papers sharing one prefix: 46 to 108 s of
compute per document, reconversion 50 to 93 s, and about 1.5 minutes of author time in all for the one shared-prefix
item (the language).

## Development tools and the archived Ruby program

Independent acceptance (checking an export against an authored proof of the paper) is a
development tool of the reLaTeX repository, not part of the product: `relatex verify` and the
options `--verify`, `--authored-proof` and `--frozen-pdf` of the archived Ruby program are not in
the help and stop with a message saying so. To check the page in a browser, use `--verify-browser`.

