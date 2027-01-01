# Accessibility (Reference)

> **Looking for the simple step-by-step guide?** Start with the [Step-by-Step Walkthrough for Instructors](../compliant/walkthrough.md) or [Course Accessibility Compliance](../compliant/README.md). This page is the detailed technical reference for `relatex`'s accessibility checks.

Digital accessibility rules for public universities in the US—such as the [ADA Title II web rule](https://www.ada.gov/resources/2024-03-08-web-rule/)—generally point to WCAG 2.1 Level AA (check your institution's official policy for exact rules; at UIUC, see the [UIUC Digital Accessibility Policy](https://access.illinois.edu/ada/digital-accessibility-policy/)). reLaTeX aims its HTML and EPUB at WCAG 2.2 Level AA (which encompasses 2.1 AA), and its tagged PDF at PDF/UA-2. It builds the structure and reports the measured claims and open
checks. It lists what only you can supply, such as a language, figure meaning or table header,
with a file and line where available. It leaves your source intact.

The checks themselves, and what reLaTeX does for you without being asked, are in
[Accessibility checks](accessibility-checks.md); the items only you can supply, with their fixes, are in
[Accessibility items](accessibility-items.md). Figure descriptions have their own page:
[Figure descriptions](figure-descriptions.md).

The workflow, in the order you do it:

1. [Convert](#1-convert)
2. [Lint: what is open in your source](#2-lint-what-is-open-in-your-source)
3. [Describe the figures](#3-describe-the-figures)
4. [Reconvert and read the claims](#4-reconvert-and-read-the-claims)

## 1. Convert

```sh
cd ~/papers/sums
relatex convert . --main M.tex --accessible --output output
```

`--accessible` makes the HTML page, the EPUB and the tagged PDF, measures the page in a browser in both colour schemes (`--verify-browser`) and writes
`html/accessibility.html`, the report to keep with the material. Only this option lets the outputs claim a standard: the same
formats asked for one by one (`--html --epub --pdf-ua --verify-browser`) are measured, but claim nothing. Use `--main` if automatic selection is ambiguous.
Run `relatex --help` for other inputs and options.

- **veraPDF** validates the tagged PDF. Name its launcher once in the global configuration
  (`~/.config/relatex/config.jsonc`: `"tools": {"verapdf": "/path/to/verapdf/verapdf"}`), or put it on
  `PATH`, or set `RELATEX_VERAPDF`. `relatex doctor` shows which one it found. Without it the PDF/UA-2
  claim is withdrawn as `pdfua.unverified`: the PDF is written, never called conforming, and the report
  says veraPDF was not found. veraPDF has no distribution package; its installer is at
  https://verapdf.org/software/ (it needs Java).
- **A failed conversion tries to set earlier products aside** in `_stale/`. The project cache's
  record of the output directory keeps the earlier published files and `_conversion-failed.txt`.
  The error names that record when it can write the note. The next successful conversion clears
  those files. See [When a conversion fails](reruns.md#when-a-conversion-fails).

The first conversion of a paper usually leaves items. They are the next step.

## 2. Lint: what is open in your source

```sh
relatex lint --accessibility --main M.tex
```

reads your LaTeX (it follows `\input`, `\include` and `\subfile`, and reads `relatex/alt.toml`) and
lists the items only you can close, each as `FILE:LINE: kind: what is missing` with the fix, and a
`FILE:LINE: note:` giving the exact text to add:

```text
styles/prefix_latex.tex:22: language: the document declares no language; the export says English
  fix: english as a \documentclass option, or \usepackage[english]{babel} (polyglossia: \setdefaultlanguage{english}; \DocumentMetadata{lang=en})
styles/prefix_latex.tex:22: note: add english to the class options on this line: \documentclass[english,12pt,oneside,fleqn]{memoir} (a class option defines no command; babel, if loaded, takes it); the text reads as English (564 of its 3382 words are frequent English words)
1 items only the author can supply (1 language)
```

Lint reads the latest full product by default. With `--output DIR`, point it at a full product
containing `document.json.gz`, such as the directory named by `--product`. If it also contains
`accessibility.json`, lint merges listed `table_headers` and `use_of_color` items with source findings
at the same place. Where it can, it locates a table at its `\begin{tabular}` and a colour item at its
caption. Otherwise it identifies the float. The report caps the listed items but keeps their full
count. The last line says what else is open or whether these are the report's only open items.
Without a conversion, lint scans the source alone.

| Option | What it gives |
|---|---|
| `--json` | the items as JSON (`kind`, `file`, `line`, `message`, `fix`, `suggestion`, `note`) |
| `--review-page DIR` | `DIR/index.html`: every open item with the source around it, the figures, and the excerpt of the PDF page at each place (`DIR/figs`, `DIR/crops`) |
| `--patch FILE` | the suggestions as a unified diff; apply it in the paper directory with `patch -p1 < FILE` |
| `--accept FILE` | with `--patch`: keep only the items the review page's saved decisions (`relatex/lint.toml`) tick |
| `--annotate DIR` | a **copy** of the source with each place marked, and `DIR/REVIEW.md` ([the marked copy](accessibility-items.md#the-language-patch-and-the-marked-copy)); your files are never changed |
| `--math` | document-level advice about ambiguous bars (`\|x\|`) and speech hints that match no verified formula |
| `--strict` | exit status 1 when anything but advice is listed (otherwise 0) |

The fixes for each kind of item, the language patch and the marked copy are in [Accessibility items](accessibility-items.md).

### Give a math operator a spoken name

If `\Im f` means the image of a map in your paper, put this line near the top
of your main TeX file.

```tex
%% relatex speech: \Im = "image"
```

You can also put the following entry in `relatex/hints.json`. The JSON file takes
precedence over comments. Omit the backslash from the key.

```json
{"speech": {"Im": "image"}}
```

Convert with `--author-math` and check the result in a math reader. The HTML
uses the hint when relatex can verify the author's TeX and identify the operator
and a complete argument. For example, a hint on `\Im` in `\frac{\Im f}{g}`
applies to *f*. In `\frac{\Im}{g}` it cannot apply to the denominator.
The hint can match the printed name “Im” or the standard LaTeX symbol for
`\Im` (ℐ or ℑ). The same support covers `\Re` (ℛ or ℜ). When a formula also
uses the same letter for a variable, a custom macro takes arguments, or
the operator carries a script, check the default reading. The hint may be
skipped to preserve the notation.

After converting, run `relatex lint --accessibility --math`. If you chose a
product directory, pass the same `--output DIR`. The lint points to a hint
that matches no formula in the current conversion. It checks the saved
formulas without running TeX. If you have changed the source or the hints,
convert again before checking. With `--strict`, formulas this check lists also end the command with status 1.
A hint can work in one formula and be skipped in another, so check the
individual readings as well.

A reader that supports MathML intent can say “image of f”. Other readers may
use the default pronunciation. EPUB preserves the hint as `data-intent` and
`data-arg`. Check the reading separately in your EPUB app.

## 3. Describe the figures

A figure's text alternative comes from your LaTeX (`alt={…}`, `\Description`, `\relatexalt`, or an argument
of [a macro of your own](configuration.md#description_macros)) or from `relatex/alt.toml`. The lint lists every figure that has neither, and every unreviewed draft. The file
format, the drafting command and what makes a good description: [Figure descriptions](figure-descriptions.md).

```sh
relatex alt draft . --allow-upload   # after a conversion; the drafting command is yours
relatex alt review .                 # alt-review.html: each figure with its draft
relatex alt accept NAME              # replace NAME with a figure you checked
```

- **Choose what to check first.** `relatex alt rank --html` builds a [priority list](alt-review.md#which-figures-need-attention-first)
  from local checks and any current AI assessments. To request new assessments, use
  `relatex alt rank --allow-upload --limit 3` only if the configured service may receive
  the pictures and text. Each run needs separate permission. Service charges may apply.
- **What is sent where.** reLaTeX has no model of its own: `alt draft` runs the command you set as
  `alt_text.command`, once per figure that has no current draft, and a command that uploads needs
  `--allow-upload` once per paper. With an endpoint and no custom command, reLaTeX uses its built-in describer
  ([Drafting with a model](alt-drafting.md#privacy)).
- **Provenance.** Each entry records who wrote it: `author`, `model` (an open draft), `reviewed` or `sampled`
  ([entry keys](alt-reference.md#entry-keys)). `alt accept` makes a read draft `reviewed`; `alt import` does the
  same for the decisions saved on the review page. A later draft leaves author, reviewed and sampled entries intact.
- **Check the picture as well as the words.** Compare the description with the displayed figure,
  page, crop and caption. If the review page flags an uncertain match, follow
  [Confirming one figure](alt-review.md#confirming-one-figure). Regenerate the page after a new conversion.
- **Open drafts.** A matching draft can supply text to the reader while you review it. It counts
  separately (`image_drafts_reviewed`, warning `alt.unreviewed`). The exporter withholds a model draft
  when it cannot verify the picture. It keeps author, reviewed and sampled descriptions and flags
  an uncertain match with `alt.stale`.
- **The QED mark is automatic.** A proof's end mark drawn as an image (the author's duck) is named
  "End of proof" and is not a figure to describe; the lint does not list it.

You can skip the model: write `alt={…}` in the source, or the entries in `relatex/alt.toml`
(`relatex alt set NAME --alt "…"`).

Formulas with more than one possible meaning can carry drafted meanings too
([Math meanings](figure-descriptions.md#math-meanings)). When `relatex/math-meanings.toml` has entries, the
conversion report (`run.json`, and the output of `--report`) counts them under `math_meanings`: `drafted`
(exported, not yet confirmed), `confirmed`, `corrected`, `rejected`, `held`, `dropped`, `stale` (the formula
changed since the draft) and `skipped` (not exported: below high confidence, or the node already has an intent).

## 4. Reconvert and read the claims

Apply the patch, fix the other items ([items and fixes](accessibility-items.md)), and convert again with the command of section 1;
unchanged stages are reused. Then read:

- **`html/accessibility.html`**, the page to keep (`NAME-accessibility.html` when only `--pdf-ua` is asked for). One row per output: the web page against WCAG 2.2
  Level AA, the EPUB against EPUB Accessibility 1.1, the tagged PDF against PDF/UA-2, each *Claimed* or
  *Not claimed* with its reasons. Then the open items (yours, or reLaTeX's own), the lint's items at
  their `FILE:LINE`, where the descriptions, language and table headers came from (your source,
  `alt.toml`, reviewed or sampled drafts, open drafts, inferred or detected, and none), and the reLaTeX version. It has no
  scripts and reads well with a screen reader.
- **`accessibility.json`** (in the full product when browser verification is requested). `claim` is
  `null` unless the conversion was run with `--accessible` and both axe-core measurements and the structural checks pass. It is then
  `"WCAG 2.2 Level AA"`. `open_items` lists what is left, counted
  per check ([the checks](accessibility-checks.md#the-checks)).
- **`pdf-ua/export.json`** (the tagged PDF is `pdf-ua/JOB.pdf`): `status` is `conforming` only
  when veraPDF accepts the file as PDF/UA-2 and reLaTeX's own checks pass (every glyph bound to its
  element, the structure reading back in the document's order, every page looking as the ordinary
  PDF's), else `tagged` or `failed`. `verapdf.status` records the validation result. reLaTeX keeps
  PDF/UA-2 identification when `conforming` and the web claim holds. `identification.pdfuaid` says
  `kept`, `withdrawn`, `absent` or `unearned`. `unearned` means removal failed. A conversion without
  HTML takes the web claim from an earlier `accessibility.json` named by `--web-report FILE`.
- **The EPUB**: `dcterms:conformsTo` "EPUB Accessibility 1.1 - WCAG 2.2 Level AA" is written only when
  the web claim is made, the package has its page list and no description is a draft. Its other
  accessibility metadata states only what the export shows. The HTML report derives its EPUB row from
  the web claim. Read `dcterms:conformsTo` in the package's `EPUB/package.opf` for its declaration.
  `epubcheck` and DAISY Ace can check the package.

Run the lint again. "Nothing for the author to supply was found in the source." means the scan is clear.
Check each output's claim. The remaining items say what still needs attention.
