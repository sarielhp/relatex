# Figure descriptions: reference

## Entry keys

An entry of `relatex/alt.toml` ([the descriptions file](alt-in-latex.md#the-descriptions-file)) holds:

| Key | Meaning |
|---|---|
| `alt` | the description; one line, or `"""` for several (line breaks become spaces) |
| `long` | the long (short) description, about 40 words: a disclosure after the figure on the page, read after the alternative (`aria-describedby`, `aria-details`) |
| `details` | optional, only when a reader needs more (about 150 words): "More about this figure" inside that disclosure, on the page and in the EPUB only; needs `long` |
| `decorative` | `true` for decoration: an empty alternative screen readers skip (no `alt` needed) |
| `covers` | `"figure"`: the text describes all pictures of the figure together (written by `relatex alt set --whole-figure`) |
| `provenance` | who wrote the text: `"author"` (you; the default when the key is absent), `"model"` (a draft nobody has reviewed), `"reviewed"` (a draft a person accepted), `"sampled"` (AI-reviewed and closed after an author sample) |
| `sha256` | the figure the text was written for; reLaTeX fills it in for drafts. When the figure changes, reLaTeX tells you the text may be out of date |
| `view` | `whole` records that a plain file hash refers to the whole first page. Specific pages, crops and quarter turns are recorded in `sha256`. Let the review tools record the view. |
| `model`, `prompt`, `drafted`, `rested_on`, `reviewed` | where a draft came from, what it rested on (`ipe`, `trace`, `bitmap`, `ocr` or `image`: the figure's Ipe source, a trace of its PDF, a PDF that is one bitmap, the text OCR (tesseract) read in a PNG or JPEG figure, or the picture only) and when it was accepted (written by reLaTeX) |

## Commands, settings and diagnostics

| Command | Effect |
|---|---|
| `relatex alt draft [DIR] [--output DIR] [--allow-upload] [--limit N] [--redraft] [--drawings]` | draft missing descriptions with `alt_text.command`; `--drawings` describes diagrams without a model ([how](alt-drafting.md#diagrams-without-a-model)) |
| `relatex alt rank [DIR] [--html] [--output DIR] [--figure NAME] [--model NAME] [--allow-upload] [--limit N] [--start-at N] [--report]` | [prioritize figure descriptions to check](alt-review.md#which-figures-need-attention-first), using local results unless you request new reviews |
| `relatex alt review [DIR] [--output DIR] [--priorities [--model NAME]]` | write `alt-review.html` and print the counts. Add `--priorities` to link local checks and cached assessments to the forms offline |
| `relatex alt review [DIR] [--output DIR] --confirm-view TOKEN` | confirm the description of one stale figure after [checking its current view](alt-review.md#confirming-one-figure) |
| `relatex alt accept NAME… \| --all [DIR] [--paper DIR] [--output DIR]` | mark drafts reviewed |
| `relatex alt import FILE [DIR] [--paper DIR] [--output DIR] [--strict]` | apply the review page's saved decisions: accepted drafts reviewed, edited texts yours |
| `relatex lint --accessibility [DIR] [--main FILE] [--output DIR] [--math] [--strict] [--json] [--annotate DIR] [--review-page DIR] [--patch FILE [--accept FILE]]` | list what only you can supply, from the source (see [Accessibility](accessibility.md#2-lint-what-is-open-in-your-source)); `--annotate` writes a marked copy of the source with `alt={TODO: …}` / `alt={DRAFT: …}` placeholders and `REVIEW.md` |

| Setting (global configuration only) | Default | Meaning |
|---|---|---|
| `alt_text.command` | `null` | the describing program and its arguments, as a list |
| `alt_text.drawings_first` | `false` | `alt draft` describes diagrams itself and sends only the other figures to the command |
| `alt_text.uploads` | `true` | the command sends figures off the machine: approval needed per paper |
| `alt_text.model` | the first of `models`, else the program's name | the name drafts record in `model` |
| `alt_text.endpoint` | `null` | the service's address, passed as `RELATEX_DESCRIBER_ENDPOINT` |
| `alt_text.models` | `null` | model names in order, passed as `RELATEX_DESCRIBER_MODELS` |
| `alt_text.key_file` | `null` | the file holding the API key (owner-only access on Unix, restricted ACL on Windows), passed as `RELATEX_DESCRIBER_KEY_FILE` |
| `alt_text.timeout_seconds` | `120` | per figure, 1 to 3600 |

| Diagnostic | Level | Meaning |
|---|---|---|
| `alt.invalid` | alert | `relatex/alt.toml` could not be read; none of it is used |
| `alt.stale` | warning | the figure file, page, crop or rotation could not be verified against the description |
| `alt.unreviewed` | warning | some descriptions are drafts nobody has reviewed |
| `alt.unmatched` | whatever | entries for figures the paper does not have |
| `alt.too_long` | warning | a draft is over the length limits; it is kept whole, for you to shorten |
| `alt.macro_unusable` | warning | the setting `description_macros` names a macro or an argument that the document does not have |
