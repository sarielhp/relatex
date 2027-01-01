# Tagged PDF

The ordinary LuaLaTeX PDF can already contain author-supplied tags. reLaTeX makes a separate
PDF/UA-2 candidate. It tags the already-built pages from its document model and checks that they
look like the ordinary PDF.

```sh
relatex --pdf-ua                 # NAME-tagged.pdf, the tagged PDF
relatex --accessible             # HTML, EPUB and the tagged PDF, with accessibility.html
relatex tag-pdf                  # tag the last conversion's PDF again (see below)
```

The tagged PDF is opt-in. Use `--pdf-ua`, `--accessible`, or the `pdf-ua` format.
It needs the page layout. Its runtime depends on the document.

## What it does

- Builds a structure tree from the model: headings, paragraphs, lists, tables with their headers,
  notes, captions, links and contents.
- Binds each painted glyph to its structure element by paint order, and checks the position. A
  page it cannot prove is reported, not guessed.
- Sets the document language and the title (the front matter, else the first heading).
- Gives each figure its description as `/Alt` and its long description as an associated file
  ([Figure descriptions](figure-descriptions.md)). A figure with no description gets its file
  name as alternative text and the diagnostic `pdfua.undescribed`. A validator can accept that
  placeholder. Write a description a reader can use.
- Reports `pdfua.unplaced` when it cannot associate a figure with any marked content.
  Check that each named figure is visible and that a screen reader reaches it in order.
  The PDF stays `tagged` even if veraPDF passes. In the report, `tagging.images` includes
  decorative pictures and unnamed link icons. These count toward `images_excluded` and
  stay out of `unplaced`. The latter lists each missing figure by source file or document ID.
- Attaches each formula's MathML as an associated file.
- Checks its own work: every glyph bound, the structure reading back in the document's order, every
  page looking as the ordinary PDF's.

## What it does not do

- It does not make an accessible document of an inaccessible source. What only you can supply
  (figure descriptions, for one) stays open; see
  [Accessibility](accessibility.md).
- It does not claim more than it measured. The file says PDF/UA-2 in its metadata only when
  reLaTeX's checks and veraPDF pass and the web claim holds. Read `export.json` for both decisions.
  `status` can be `tagged`, `failed` or `conforming`. `identification.pdfuaid` records whether the
  identification was `kept`, `withdrawn`, `absent` or `unearned`.
- Check the result with your screen reader and viewer. See [Listen to the result](accessible-document.md#7-listen-to-the-result).
- It does not bind a PDF that differs from the one reLaTeX read: the content is bound through the
  model's layout, so a PDF from another build can fail the checks.

## veraPDF

When veraPDF is installed, reLaTeX runs it on the result (the PDF/UA-2 profile) and reports its
verdict. Name its launcher in `~/.config/relatex/config.jsonc` (`"tools": {"verapdf": "..."}`), put
`verapdf` on `PATH`, or set `RELATEX_VERAPDF`; `relatex doctor` shows which it found. Without it
the PDF is still tagged, but `verapdf.status` says it was not found and the file is never
`conforming`. veraPDF's installer is at https://verapdf.org/software/ (it needs Java).

## `relatex tag-pdf`

`relatex tag-pdf` tags the PDF of the last conversion again, from its saved model and layout, and writes
`pdf-ua2/NAME.pdf` and `export.json` beside them. Give a directory to name another product; it must hold one PDF:

```text
$ relatex tag-pdf
Tagged .../product/pdf-ua2/sums.pdf (PDF/UA-2, conforming)
  language: en
  diagnostics: 1 entry
    code=pdfua.undescribed message=1 graphics have no description ...
```

- `--pdf FILE` tags another build of the same document; `--target FILE` chooses where the
  tagged PDF is written.
- `--web-report accessibility.json` is the web page's measurement from an earlier conversion. The
  PDF/UA-2 identification is kept only when the page's claim is held too
  ([the accessibility workflow](accessibility.md)). A conversion with HTML supplies it by itself.
- `--report` prints the JSON report instead of the text.

For the reasoning behind this route and the one LaTeX's own tagging takes, see the
[design FAQ](../design-faq.md#tagged-pdf).
