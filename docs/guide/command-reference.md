# Command reference

`relatex` with no command means `relatex convert` ([Converting a paper](converting.md)).

## Other commands

| Command | Does |
|---|---|
| `relatex export DOCUMENT.json.gz --output DIR [--format FORMAT]` | writes one format (default `html`) from a saved bundle, into a new `DIR/export-<YYYYMMDD-HHMMSS>-<8hex>/`, without rebuilding. (HTML is written as one page, without the browser check or the book split.) The bundle's `layout/` directory must sit beside it. |
| `relatex sync DOCUMENT.json.gz --source FILE --line N` | forward search: where a source line landed in the PDF. `--page N --x BP --y BP` searches backwards. |
| `relatex inspect BUNDLE --node ID` | shows one element of the document (also `--asset`, `--cell`, `--word`) |
| `relatex layers ATTEMPT` | lists an attempt's steps and files |
| `relatex capabilities` | what this build implements |
| `relatex config [DIR]` | the settings a conversion in DIR would use ([Configuration](configuration.md)) |
| `relatex alt draft\|review\|accept\|import` | figure descriptions in `relatex/alt.toml` ([Figure descriptions](figure-descriptions.md)) |
| `relatex synctex [DIR] --main FILE --for PDF` | the word-level SyncTeX for a PDF another tool builds ([page](synctex-other-build.md)) |
| `relatex lint --accessibility [DIR]` | what only you can supply for an accessible export, read from the source in a moment; `--annotate DIR` writes a marked copy of the source to fill in ([Accessibility](accessibility.md#2-lint-what-is-open-in-your-source)) |

## Reports for programs and exit status

The commands that report on a saved bundle or an attempt (`export`, `reconstruct`, `validate`, `inspect`, `sync`, `layers`, `capabilities`, `config`, `tag-pdf` and `alt draft|review|accept|import|set`) print a short text for a person: what they did, where the result is and what went wrong. `--report` prints the JSON report on stdout instead, as `convert` does, for programs to read; a tool that reads the output of one of them passes it. `lint` and `doctor` print text already and give their JSON with `--json`; `synctex` and `alt geometry` print text.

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

Every command prints its options with `-h` (short) or `--help` (with its examples; `-E` shows only the examples), and `relatex help COMMAND` shows the same (`relatex replay --help`). `relatex completion install` sets up tab completion for your shell and `relatex manpage` prints a manual page; `relatex --version` prints `relatex VERSION`.

To check the page in a browser, use `--verify-browser` ([Converting](outputs.md#browser-verification)).
