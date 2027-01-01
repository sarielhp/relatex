# Accessibility checks and what reLaTeX does for you

What reLaTeX does for accessibility, each with where it is described:

- **Standards**: the web page and EPUB aim at WCAG 2.2 Level AA, the EPUB at EPUB Accessibility 1.1, the tagged PDF at
  PDF/UA-2 ([Accessibility](accessibility.md)).
- **A measured claim per output**: each output is *Claimed* or *Not claimed* with its reasons, after axe-core
  in a browser, reLaTeX's structural checks and, for the PDF, veraPDF ([section 4](accessibility.md#4-reconvert-and-read-the-claims)).
- **Structure from what TeX typeset**: headings that never skip a level, table headers where the typesetting
  marks them, landmarks, a skip link, theorems and proofs as named groups, footnotes and the bibliography in their
  roles ([what reLaTeX does without you](#what-relatex-does-without-you)).
- **Math readers can speak**: MathML written for speech, with a text alternative and the author's TeX
  ([what reLaTeX does without you](#what-relatex-does-without-you)).
- **Language** of the document and of passages in other languages, from babel, polyglossia or the class.
- **Reading comfort**: colour contrast repaired with each change recorded, keyboard focus, reduced motion,
  forced colours, light and dark themes ([what reLaTeX does without you](#what-relatex-does-without-you)).
- **Figure descriptions**: drafted for your review and kept in `alt.toml`, never invented silently
  ([Figure descriptions](figure-descriptions.md)).
- **A lint of what only you can supply** (a language, a figure's meaning, a table's header row), each at its
  file and line; reLaTeX never edits your source ([section 2](accessibility.md#2-lint-what-is-open-in-your-source)).
- **Tagged PDF** from the same model, the pages unchanged ([Tagged PDF](tagged-pdf.md)).

<a id="the-checks"></a>
**The export's checks** (`accessibility.json`). Most are reLaTeX's own and need nothing from you; the
ones with an author's fix are marked.

| Check | WCAG | Passes when |
|---|---|---|
| `language_declared`, `language_parts` | 3.1.1, 3.1.2 | the reading page uses the declared or confidently detected language. Other-language passages have a known tag |
| `image_alternatives` | 1.1.1 | every image has a text alternative or is marked decorative (yours) |
| `image_drafts_reviewed` | 1.1.1 | no alternative is an unreviewed model draft (yours) |
| `formula_alternatives` | 1.1.1 | every `<math>` has a text alternative (reLaTeX writes it) |
| `table_headers` | 1.3.1 | every data table has header cells (from a rule, a hint of yours, or recognised from the typesetting) |
| `use_of_color` | 1.4.1 | no caption names colours, or you attested it (yours) |
| `heading_levels`, `images_of_text` | 2.4.6, 1.4.5 | levels do not skip; no text is a picture |
| `landmarks`, `named_groups` | 1.3.1 | banner, `main`, bibliography landmark; theorems and proofs named |
| `focus_visible`, `reduced_motion`, `forced_colors`, `non_text_contrast` | 2.4.7, 2.3.3, 1.4.11 | the stylesheet's focus, motion, forced-colour and 3:1 rules hold in both themes |

The tagged PDF's diagnostics (`pdfua.invalid`, `pdfua.undescribed`, `pdfua.unverified`, …) are in
[Diagnostics](diagnostics.md).

## What reLaTeX does without you

Structure, reading order and MathML come from what TeX typeset. The export aims to keep prose as
text, tables as cells and formulas as MathML. The report flags pictures used in place of text.

- **Headings** take their level from the nesting and never skip. **Table headers** are set where the
  typesetting marks them (a longtable head, booktabs rules, a full-width rule under the first rows).
  reLaTeX can also infer headers from cell contents and bold text. A formula-only header can
  carry the formula's text alternative as its accessible name.
- **Skip link**, **landmarks** (banner, `main`, contents, a bibliography section as `doc-bibliography`),
  every theorem-like environment and proof as a named group, footnotes as `doc-footnote`.
  If a saved document identifies a note as an endnote, its reference, body and return link
  say “Endnote” and the EPUB marks it as an endnote.
- **Keyboard focus** (a 2 px outline at 3:1 on every background), **reduced motion**, **forced colours**
  and 3:1 **rules and borders**, in both themes; the page follows the system colour scheme.
- **Colour contrast**: a text colour below 4.5:1 is darkened (light theme) or lightened (dark) by the
  smallest change keeping its hue, each change recorded (`color.low_contrast`); text you hid stays hidden
  and is `aria-hidden`.
- **Math** is MathML written for speech (named operators, invisible function application, grouped
  brackets) with an `alttext` for software without MathML, and the author's TeX as an annotation when
  proved. A display formula wider than the screen scrolls in a named, keyboard-reachable box.
  When available, keyboard focus announces the equation number or the table caption.
- **Language** from babel, polyglossia, `\DocumentMetadata{lang=…}` or a class option; passages in
  another language (`\foreignlanguage`, `otherlanguage`) carry their own tags when known.
  EPUB includes both `lang` and `xml:lang` for these passages. With no
  declaration, reLaTeX uses a confident detection or falls back to English with
  `language.undeclared`. It reports unknown language names as `language.unknown`.
- **Link names**: a link with no readable text gets one (the formula's text, the target, "Reference: …");
  links back from footnotes are at least 24 × 24 px.
- **HTML and EPUB** mark PDF page breaks that can be mapped into the reading order. In EPUB each
  marker uses `doc-pagebreak` and the printed page number. The navigation document lists the pages.
  A package exported from a saved bundle has no page list. Convert to get one.
- **Tagged PDF**: the ordinary PDF with a structure tree (headings, paragraphs, lists, tables, notes,
  captions, links, contents), the language, the title (front matter, else the first heading), each figure's
  description as `/Alt` and its long description as an associated file, each formula's MathML as an
  associated file. The pages are not typeset again; it needs the layout (not `--no-layout`). A figure
  without a description gets its file name as alternative text (`pdfua.undescribed`). A validator
  can accept that placeholder. The figure still needs a meaningful alternative.

Check the result in a screen reader and PDF viewer. See [Listen to the result](accessible-document.md#7-listen-to-the-result).

The reasons are in the [design FAQ](../design-faq.md): [what the accessibility claim is](../design-faq.md#accessibility-claim),
[the tagged PDF](../design-faq.md#tagged-pdf), [how table headers are decided](../design-faq.md#tables),
[spoken math](../design-faq.md#math-speech), [figure descriptions](../design-faq.md#figure-descriptions) and
[what a failed conversion leaves behind](../design-faq.md#diagnostics).
