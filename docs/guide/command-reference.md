# Command reference

`relatex` with no command means `relatex convert` ([Converting a paper](converting.md)).

## Other commands

| Command | Does |
|---|---|
| `relatex export DOCUMENT.json.gz --output DIR [--format FORMAT]` | writes one format (default `html`) from a saved bundle, into a new `DIR/export-<YYYYMMDD-HHMMSS>-<8hex>/`, without rebuilding. (HTML is written as one page, without the browser check or the book split.) The bundle's `layout/` directory must sit beside it. |
| `relatex sync DOCUMENT.json.gz --source FILE --line N` | forward search: where a source line landed in the PDF (`--column`, `--end-line` and `--end-column` narrow it). `--page N --x BP --y BP` searches backwards, and `--open-editor` opens what it finds. |
| `relatex inspect BUNDLE --node ID` | shows one element of the document (also `--asset`, `--table ID --cell`, `--word`, `--mathml`) |
| `relatex layers ATTEMPT [--stage NAME]` | lists an attempt's steps and files, or the record of one step |
| `relatex capabilities` | what this build implements |
| `relatex verify [PRODUCT_DIRECTORY\|PAPER]` | compares the finished web page, as a browser draws it, with the PDF: words, pictures, links and every formula; lists what differs; needs a browser; `--all` every finding, `--pictures DIR` a cut-out of both sides for each, `--json` for programs, `--llm` one line each for a language model; exit status 4 with findings, 0 without (`convert --verify` does it after a conversion) |
| `relatex config [DIR]` | the settings a conversion in DIR would use ([Configuration](configuration.md)) |
| `relatex alt draft\|review\|accept\|import\|set\|rank` | figure descriptions in `relatex/alt.toml` ([Figure descriptions](figure-descriptions.md)) |
| `relatex alt describe FIGURE`, `relatex alt geometry NAME` | one figure alone: a model's description of it; the shapes and labels read from it ([reference](alt-reference.md)) |
| `relatex collect`, `relatex reconstruct`, `relatex validate` | for developers: the recorded TeX run as a bundle; a PDF from the saved page graphics; a check of a saved document |
| `relatex demo-sync -o DIR` | a page with the paper and its source side by side, each word linked to its place ([example](../demo/sync/index.html)) |
| `relatex bibclean FILE.bib` | repairs a bibliography so that Typst can read it |
| `relatex math draft` | model-drafted math meanings in `relatex/math-meanings.toml` ([Figure descriptions](figure-descriptions.md#math-meanings)) |
| `relatex math review` | the review page (figures and math meanings) and each meaning with its name ([Math meanings](figure-descriptions.md#math-meanings)) |
| `relatex math confirm\|correct\|reject` | your decision on a drafted meaning, by name |
| `relatex synctex [DIR] --main FILE --for PDF` | the word-level SyncTeX for a PDF another tool builds ([SyncTeX with another build tool](synctex-other-build.md)) |
| `relatex lint --accessibility [DIR]` | what only you can supply for an accessible export, read from the source in a moment; `--annotate DIR` writes a marked copy of the source to fill in ([Accessibility](accessibility.md#2-lint-what-is-open-in-your-source)) |
| `relatex-ui [--accessibility] [FILE.tex]` | a local page in your browser that converts a paper and leads through its open items and figures ([walkthrough](../compliant/walkthrough.md#steps-1-to-4-in-a-browser-window)) |

## Reports for programs and exit status

The commands that report on a saved bundle or an attempt (`export`, `reconstruct`, `validate`, `inspect`, `sync`, `layers`, `capabilities`, `config`, `tag-pdf` and `alt draft|review|accept|import|set`) print a short text for a person: what they did, where the result is and what went wrong. `--report` prints the JSON report on stdout instead, as `convert` does, for programs to read. `lint` and `doctor` print text already and give their JSON with `--json`; `synctex` and `alt geometry` print text.

`--report` prints the JSON run report on stdout instead of the one-line summary,
with the attempt directory and diagnostics at `warning` and above on stderr (`--no-report` is the default). The
report is `run.json` in the attempt directory, written either way.

The default human output returns 0 when conversion writes its products, even with diagnostics.
With `--report`, a full conversion normally returns 3 because its products have unverified parts,
even if there are no warnings. Status 1 means failure. Status 2 means a wrong option.

## Options, help, completion and the manual page

`relatex` with nothing to convert says so the same way. Wrong options are reported with a
suggestion (`relatex convert --no-chache` says `unknown flag`; `relatex conver` says
`Did you mean "convert"?`); abbreviated options (`--out`), options in another case (`--HTML`) and
`--no_cache` for `--no-cache` are errors, one spelling per option.

Every command prints its options with `-h` (short) or `--help` (with its examples; `-E` shows only the examples), and `relatex help COMMAND` shows the same (`relatex replay --help`). `relatex completion install` sets up tab completion for your shell (`relatex completion uninstall` removes it), `relatex manpage` prints a manual page and `relatex manpage --man-install` installs it for `man`; `relatex --version` prints `relatex VERSION`.

To check the page in a browser, use `--verify-browser` ([Converting](outputs.md#browser-verification)).
