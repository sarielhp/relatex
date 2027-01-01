# Troubleshooting

Start from what you see. To check that the tools are installed, run `relatex doctor`; to check that one paper can be
built here, run `relatex doctor PAPER` ([`relatex doctor`](doctor.md)).

- The conversion stopped with an error message: [When a conversion fails](#when-a-conversion-fails), then
  [the build stopped: common causes](troubleshooting-build.md).
- The conversion finished but the result looks wrong: [The export looks wrong](#the-export-looks-wrong).
- A message about a sandbox inside a container: [Inside Docker](#inside-docker-tex-sandbox-is-unavailable).
- You want the logs of a run that succeeded: [Logs and evidence](#logs-and-evidence-of-a-successful-run).

## When a conversion fails

A failed conversion ends with a `Conversion failed in STEP:` line naming the step that failed and the reason,
then where it stopped and the folder with its files, and exits with status 1 (with `--report`
the first line is `relatex: error:` instead, as tools read it):

```text
Conversion failed in engine: LuaLaTeX failed on the paper: Undefined control sequence.
  at paper.tex:3: Hello \undefinedmacro
  Evidence: ~/.cache/relatex/p/34ce8363/w/c-kke1my
```

The steps are `input` (reading the paper, choosing the main file), `engine` (the LaTeX builds),
`reconcile` (reading the document), `layout`, `synchronize`, `export` and `publish`.

**The evidence directory** is the failed attempt itself, kept in the cache; the line `Evidence:` names it. Inside:

```text
run.json                         the run report
layers/01-input/input/files/     the snapshot of your paper that was built
layers/02-engine/source-probe-*/control/output/   the ordinary build: pass-1.log, pass-2.log, …, NAME.log, bibtex-1.log, …
layers/02-engine/source-probe-*/external/output/  the instrumented build, the same files
layers/03-reconcile/diagnostics.json              every diagnostic, when the run got that far
```

`pass-N.log` is the LaTeX log of pass N; the last one is the one that decided. Files of a
finished attempt are compressed with zstd after the run (`*.zst`); `zstd -d` restores them.

The message you got is probably one of those in [The build stopped: common causes](troubleshooting-build.md); the
table of [source problems to check](troubleshooting-build.md#source-problems-to-check) covers builds that finish with
missing content.

## The export looks wrong

**Characters show as `�`.** A glyph had no Unicode mapping (`text.unmapped_glyph`,
`math.unmapped_glyph`, level error). See [Diagnostics](diagnostics.md).

**A reference prints as plain text, not a link.** Look for `reference.*` and `label.*` alerts.

**Fonts differ from the PDF.** The page uses your fonts where their files could be linked, and
browser fonts otherwise (`fonts.source_unavailable`). The fonts are files in `fonts/` beside the page; keep
that directory with the page when you copy it.

**A drawing's labels are not selectable.** TikZ and other drawings without an image file are
shown as a crop of the PDF (`figure.rendered_from_pdf`). Verified SVG labels can remain
selectable (`figure.picture_text`). The fallback diagnostic `figure.picture_text_fallback`
explains when labels remain outlines.

**A formula is too wide.** Display formulas scroll sideways inside their own box; the page itself
does not.

**Something is missing and no diagnostic says so.** That is a bug. Keep the attempt directory
and its `run.json`. Report it at [the issues page](https://github.com/sarielhp/relatex/issues) with the exact
diagnostic, if there is one, and a small source that reproduces the result. Do not post a document that is not public.

**A macro of yours comes out wrong.** Look for it in the warnings of `relatex paper.tex --report`. Then put the macro and one use of it in a
file of ten lines and convert that: if it is still wrong, it is a bug, and this file is the best report.

## Inside Docker: TeX sandbox is unavailable

Inside a container, bubblewrap cannot create its sandbox with Docker's default settings, and the conversion stops with `TeX sandbox is unavailable`. Start the container with `--security-opt systempaths=unconfined`, and with `--security-opt seccomp=unconfined` and `--security-opt apparmor=unconfined` where your host enforces them:

```sh
docker run --security-opt systempaths=unconfined --security-opt seccomp=unconfined \
  --security-opt apparmor=unconfined -it ubuntu:26.04
```

## Logs and evidence of a successful run

The human success line gives the path to `run.json`. The JSON report names the attempt under
`directory`. It holds every step's files
under `layers/`, the LaTeX logs as above, and `run.json`. reLaTeX keeps the two newest attempts
per paper in `~/.cache/relatex/p/<8-hex>/w/c-<id>`, where `<8-hex>` stands for the paper. `relatex layers ATTEMPT` lists an
attempt's steps.

To start over completely, run with `--no-cache`, which runs every stage afresh. You can also delete
the paper's directory under `~/.cache/relatex/p/`; the success line, which ends in `report PATH`, shows which one it is.
