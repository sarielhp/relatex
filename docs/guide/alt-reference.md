# Figure descriptions: reference

## Entry keys

An entry of `relatex/alt.toml` ([the descriptions file](alt-in-latex.md#the-descriptions-file)) holds:

| Key | Meaning |
|---|---|
| `alt` | the description; one line, or `"""` for several (line breaks become spaces) |
| `long` | the long (short) description, about 40 words: a disclosure after the figure on the page, read after the alternative (`aria-describedby`, `aria-details`) |
| `details` | optional, only when a reader needs more (about 150 words): "More about this figure" inside that disclosure, on the page and in the EPUB only; needs `long` |
| `decorative` | `true` for decoration: an empty alternative screen readers skip (no `alt` needed) |
| `provenance` | who wrote the text: `"author"` (you; the default when the key is absent), `"model"` (a draft nobody has reviewed), `"reviewed"` (a draft a person accepted), `"sampled"` (AI-reviewed and closed after an author sample) |
| `sha256` | the figure the text was written for; reLaTeX fills it in for drafts. When the figure changes, reLaTeX tells you the text may be out of date |
| `model`, `prompt`, `drafted`, `rested_on`, `reviewed` | where a draft came from, what it rested on (`ipe`, `trace`, `bitmap`, `ocr` or `image`: the figure's Ipe source, a trace of its PDF, a PDF that is one bitmap, the text OCR (tesseract) read in a PNG or JPEG figure, or the picture only) and when it was accepted (written by reLaTeX) |

## Commands, settings and diagnostics

| Command | Effect |
|---|---|
| `relatex alt draft [DIR] [--output DIR] [--allow-upload] [--limit N] [--redraft]` | draft missing descriptions with `alt_text.command` |
| `relatex alt review [DIR] [--output DIR]` | write `alt-review.html` and print the counts |
| `relatex alt accept NAME… \| --all [DIR] [--paper DIR]` | mark drafts reviewed |
| `relatex alt import FILE [DIR] [--paper DIR]` | apply the review page's saved decisions: accepted drafts reviewed, edited texts yours |
| `relatex lint --accessibility [DIR] [--main FILE] [--output DIR] [--math] [--strict] [--json] [--annotate DIR]` | list what only you can supply, from the source (see [Accessibility](accessibility.md#2-lint-what-is-open-in-your-source)); `--annotate` writes a marked copy of the source with `alt={TODO: …}` / `alt={DRAFT: …}` placeholders and `REVIEW.md` |

| Setting (global configuration only) | Default | Meaning |
|---|---|---|
| `alt_text.command` | `null` | the describing program and its arguments, as a list |
| `alt_text.uploads` | `true` | the command sends figures off the machine: approval needed per paper |
| `alt_text.model` | the first of `models`, else the program's name | the name drafts record in `model` |
| `alt_text.endpoint` | `null` | the service's address, passed as `RELATEX_DESCRIBER_ENDPOINT` |
| `alt_text.models` | `null` | model names in order, passed as `RELATEX_DESCRIBER_MODELS` |
| `alt_text.key_file` | `null` | the file holding the API key (owner-only access on Unix, restricted ACL on Windows), passed as `RELATEX_DESCRIBER_KEY_FILE` |
| `alt_text.timeout_seconds` | `120` | per figure, 1 to 3600 |

| Diagnostic | Level | Meaning |
|---|---|---|
| `alt.invalid` | alert | `relatex/alt.toml` could not be read; none of it is used |
| `alt.stale` | warning | a description was written for an earlier version of its figure |
| `alt.unreviewed` | warning | some descriptions are drafts nobody has reviewed |
| `alt.unmatched` | whatever | entries for figures the paper does not have |
