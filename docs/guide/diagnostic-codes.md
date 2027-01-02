# Diagnostic code reference

The codes below are grouped by subject, most severe first in each group. For the levels, how to read the report and
what to do about the common ones see [Diagnostics](diagnostics.md). The full registry is `profiles/diagnostics.json`.
The codes `collector.*`, `pagelist.*` and `*.untreed` are left out here: they record small differences inside the program and ask nothing
of you. They are in the registry only.

## `accessibility`

| Code | Level | Meaning |
|---|---|---|
| `accessibility.unmeasured` | whatever | axe-core could not finish on the page (an exception, or longer than its time limit); the export carries no accessibility measurement. |
| `accessibility.violations` | whatever | axe-core found WCAG 2.x A/AA violations in the light or dark theme, or a structural check (alternatives, table headers, heading levels, language, images of text) has gaps; the report lists the gaps. |

## `algorithm`

| Code | Level | Meaning |
|---|---|---|
| `algorithm.indentation_unknown` | alert | The indentation of a line of an algorithm is not known, so it stands at the indentation of the line above it, or at the left edge. The message names the algorithm. |
| `algorithm.block_rules_omitted` | warning | The upright rule that algorithm2e draws beside a block is left out. |

## `alt`

| Code | Level | Meaning |
|---|---|---|
| `alt.invalid` | alert | relatex/alt.toml could not be read (the message names the line); no figure description from it is used until it is fixed. |
| `alt.stale` | warning | The file, page or crop for a description in relatex/alt.toml could not be verified. Run relatex alt review to check the current figure. Author, reviewed and sampled descriptions remain in use. Model drafts with an uncertain match are withheld. |
| `alt.unreviewed` | warning | Figure descriptions from relatex/alt.toml are model drafts nobody has reviewed; the page uses them as the figures' text alternatives, and the accessibility report counts them under image_drafts_reviewed until accepted. |
| `alt.too_long` | warning | A figure description drafted by relatex alt draft is over the length limits (alternative 200 characters, long description 60 words) even after the describer was asked once to shorten it; the draft is kept whole, never cut, for the author to shorten in review. |
| `alt.macro_unusable` | warning | The setting `description_macros` names a macro that the document does not define, or an argument it does not have. Pictures placed by it get no description from it. |
| `alt.unmatched` | whatever | relatex/alt.toml has entries for figure names the paper does not have (a figure removed or renamed); they are kept and unused. |

## `author`

| Code | Level | Meaning |
|---|---|---|
| `author.inferred` | warning | No `\author` is declared; the names under the title are taken as the authors, for the metadata of the EPUB. Declare them with `\author`. |

## `browser`

| Code | Level | Meaning |
|---|---|---|
| `browser.page_too_large` | error | A page the browser checks would load is over the size one browser tab is known to handle (16 MiB or 160,000 elements); it is never sent to the browser, and the export is published without its browser verification. A book is checked one chapter at a time, so only a single chapter, or a book whose split failed, reaches this. |
| `browser.page_differs` | error | The check in the browser found that the page differs from the document in some way. The page is written; the message names the first difference, and nothing after it was checked. Please [report it](https://github.com/sarielhp/relatex/issues). |
| `browser.unverified` | whatever | The browser timed out or could not be reached on every attempt; the export is published without its browser verification. |

## `citation`

| Code | Level | Meaning |
|---|---|---|
| `citation.unlinked_in_math` | alert | Citations typeset inside a formula print there as text, without links to the bibliography. |
| `citation.unverified` | alert | Citation evidence could not be verified; citations and bibliography entries are plain text, without links. |
| `citation.undefined` | alert | A cited key has no bibliography item, as in the ordinary build: TeX printed «?» for it, kept as unlinked text. |
| `citation.not_in_section` | warning | A cited key has no item in the bibliography of its own reference section (biblatex), but in those of several others: the ordinary PDF's link leads nowhere, and the citation is text without a link. |
| `citation.unclear` | warning | The records do not tell the entry of a cited key: it stands in several bibliographies, or its entry is not in the document. The citation is text without a link. |
| `citation.link_number_differs` | warning | A citation link recorded a number other than its bibliography entry (natbib compressed ranges); the link uses the entry. |
| `citation.repeated_key` | warning | A bibliography key names more than one item (a repeated or empty \bibitem key); as in LaTeX, its citations link to the last of them. |

## `code`

| Code | Level | Meaning |
|---|---|---|
| `code.foreign_block` | alert | Something that is no line of code (a formula, a list) stands inside a listing. It is kept in its place, and a screen reader hears it as part of the listing. |
| `code.words_behind` | warning | Words that a listing prints behind its code in the colour of the paper are left out, because nobody sees them. Most often a comma is missing in the options of the listing. |

## `color`

| Code | Level | Meaning |
|---|---|---|
| `color.low_contrast` | warning | A text colour of the PDF reads below 4.5:1 on the light page or on the author's fill behind it (WCAG 1.4.3); the light theme shows it with the smallest lightness change that reads, hue kept, and the document records each one (ink_adjustments). |

## `content`

| Code | Level | Meaning |
|---|---|---|
| `content.rule_omitted` | warning | A painted rule (table border, separator or \rule) is not reproduced. |

## `destinations`

| Code | Level | Meaning |
|---|---|---|
| `destinations.unread` | warning | The places some links lead to could not be read from the PDF. Those links are matched in another way or stay plain text. |

## `figure`

| Code | Level | Meaning |
|---|---|---|
| `figure.ipe_placeholder` | alert | An .ipe graphic holds neither PDF nor EPS (an Ipe XML drawing); a placeholder box stands in for it. |
| `figure.rendered_from_pdf` | warning | A figure without an inspectable source (such as a TikZ picture) is a crop of the PDF. Labels are text where `figure.picture_text` reports verified SVG text. |
| `figure.source_unsupported` | warning | A picture whose source the converter cannot bind (a class's own image outside the paper, an unsupported format) is not reproduced. |
| `figure.ipe_converted` | warning | An .ipe graphic is read as the PDF or EPS its file holds and converted like an .eps figure. |
| `figure.picture_text_fallback` | warning | A figure drawn by TeX keeps its labels as outlines (a picture of the text): the text form did not render like the crop, or a glyph or font could not be read. |
| `figure.citation_link_lost` | warning | A citation TeX set inside a picture could not be carried into its drawing's SVG; the citation prints as plain text in the drawing. |
| `figure.decorative_inferred` | whatever | Images that show nothing to describe (at most 2 pt, or a drawn rule thinner than 2 pt and at least 20 pt long, or a drawn mark of at most 6 pt repeated three times or more, such as a theme's item bullet) are marked decorative with provenance inferred; a sidecar entry replaces the mark. |
| `figure.icon_named` | whatever | Small included icons are named by their file names (orcid* reads "ORCID iD", the cas templates' cas-email and cas-url read "Email" and "URL") with provenance inferred; a sidecar entry replaces the name. |
| `figure.picture_text` | whatever | Figures drawn by TeX (TikZ, PGF and other pictures cropped from the PDF) show their labels as SVG text in the document's fonts, checked against the crop's own drawing. |

## `figures`

| Code | Level | Meaning |
|---|---|---|
| `figures.case_twins` | warning | Two figures whose source names differ only in case (Plot.pdf and plot.pdf) would overwrite each other on Windows and macOS. Identical bytes share the first name; different ones take a number for the second (plot-2.pdf). The source is not renamed. |

## `float`

| Code | Level | Meaning |
|---|---|---|
| `float.body_missing` | alert | A float keeps its caption, but its body (an image format or content the reading did not retain) is missing. |
| `float.split` | warning | A float broken across pages (a figure in a beamer frame with allowframebreaks, its image on one slide and its caption on the next) is kept as its parts where they were set; its caption is not joined to its body. |

## `fonts`

| Code | Level | Meaning |
|---|---|---|
| `fonts.source_unavailable` | warning | Source fonts could not be verified and linked; browser fonts substitute, so glyph shapes and widths differ. |
| `fonts.generated_metrics` | whatever | TeX font metrics (.tfm) missing from TeX Live were generated on demand with mktextfm into the shared cache tree. |

## `frontmatter`

| Code | Level | Meaning |
|---|---|---|
| `frontmatter.unsupported` | alert | Title, authors and abstract were not typed (reLaTeX does not know the commands of this class for them, or they gave no value); they remain in the body as ordinary text. A value left out names its printed text ("printed text «…»"). |
| `frontmatter.abstract_missing` | warning | The abstract TeX printed holds a formula no block binds; title and authors are typed without it, the message names the abstract's printed beginning, and the body keeps whatever is printed. |
| `frontmatter.email_unbound` | warning | An e-mail printed in the front matter is typed for no author: no mark, name or order on the page says whose it is. |
| `frontmatter.decoration_unowned` | warning | Header or footer glyphs without a reading owner (a URL in a running foot) are not kept as page decorations. |

## `graphic`

| Code | Level | Meaning |
|---|---|---|
| `graphic.transform_unsupported` | warning | A scale or rotation applied to a group of graphics is not reproduced; the graphics keep their natural size. |

## `heading`

| Code | Level | Meaning |
|---|---|---|
| `heading.drawn_in_picture` | warning | A beamer theme draws the frame title inside a picture (a TikZ node), so the title is not a heading: it stays text where the slide prints it. |
| `heading.inferred` | warning | Lines set by hand as headings (bold, large or small capitals) are announced as headings. They look as before. Set them with `\section`. |

## `index`

| Code | Level | Meaning |
|---|---|---|
| `index.unstructured` | alert | The typeset index does not read as the entries of its .ind file; it prints as plain paragraphs, its page numbers unlinked. |
| `index.anchor_unplaced` | warning | An index entry whose paragraph the reading did not keep has no anchor; its page links lead elsewhere or nowhere. |
| `index.locator_unplaced` | warning | An index page number is not found in its entry's printed text; it prints unlinked. |
| `index.page_unmatched` | warning | An index page number has no anchor of its term issued on that page; it prints unlinked. |

## `input`

| Code | Level | Meaning |
|---|---|---|
| `input.unsafe` | fatal | A source file name cannot be stored on Windows (reserved device name, forbidden character, or trailing dot or space) (two figures whose names differ only in case are not refused: see figures.case_twins); rename the file in the source. |
| `input.included_pdf_only` | fatal | Every page is an included PDF, so there is no LaTeX text to convert. |
| `input.symlink_skipped` | warning | A symbolic link in the source directory was left out of the snapshot: it dangles (an editor's lock file), leaves the source directory, or names a directory. Links to files inside the source are kept with their target's content. |
| `input.name_skipped` | warning | A file in the source directory has a name that cannot be stored portably in the snapshot (a backslash or control character) and was left out; if TeX reads it, the build fails with TeX's own error. |
| `input.special_skipped` | warning | A socket, FIFO or device in the source directory was left out of the snapshot. |

## `label`

| Code | Level | Meaning |
|---|---|---|
| `label.ambiguous` | alert | A label is defined more than once; references to it print as unlinked text. |
| `label.unresolved_math_row` | alert | The display-math row a label names was not found; references to it print as unlinked text. |
| `label.unresolved_owner` | alert | The numbered element a label names was not found; references to it print as unlinked text. |
| `label.multiply_defined` | warning | A label name is defined more than once; as in LaTeX, references use the last definition. |
| `label.unowned_marker` | warning | A label TeX set on no element (a class's affiliation mark, a counter stepped by a paper's own macro) whose uses print its number; the export has no target for it and names its printed text. |
| `label.unowned_unreferenced` | whatever | A label without a numbered owner (often a class's page label) that nothing references; nothing visible is lost. |

## `language`

| Code | Level | Meaning |
|---|---|---|
| `language.undeclared` | warning | The source declares no language (babel, polyglossia or a class option); the export is marked as English, which a screen reader may mispronounce (WCAG 3.1.1). |
| `language.unknown` | warning | A language the source selects has no known BCP 47 tag; its text is not marked with a language (WCAG 3.1.1, 3.1.2). |
| `language.detected` | warning | The source declares no language; relatex detected it from the text with certainty and marks the export with it. Declare it in the source (babel, polyglossia or \DocumentMetadata lang) to make it the author's (WCAG 3.1.1). |

## `layout`

| Code | Level | Meaning |
|---|---|---|
| `layout.absent` | alert | The page layout (each glyph bound to the paint that drew it in the PDF, and the page graphics) could not be proven; the export ships without it: no layout view, and no page-level evidence for the text. |
| `layout.incomplete` | warning | MuPDF drew the pages past content it could not read (a shading whose function it does not support) and left that content out of every extraction alike: the glyphs are bound as ever, and the layout view's page graphics lack what it painted. |

## `link`

| Code | Level | Meaning |
|---|---|---|
| `link.unsupported` | warning | A link whose target no reader can follow, or that wraps a graphic or another link, prints as its plain text. |

## `list`

| Code | Level | Meaning |
|---|---|---|
| `list.context_unsupported` | alert | A list in an unexpected environment (itemize inside center) reads without its list structure. |
| `list.in_drawing` | warning | A list set inside a drawing (an enumerate in a TikZ node) prints only in the drawing's image; the diagnostic names its printed text. |

## `math`

| Code | Level | Meaning |
|---|---|---|
| `math.unmapped_glyph` | error | A formula glyph has no Unicode mapping (its font has none); it prints as U+FFFD. |
| `math.negation_lost` | error | A slash TeX prints through a sign of a formula (\not, \slashed) is not on that sign in the exported formula, which may say the opposite of the paper. |
| `math.letter_style_lost` | alert | A letter TeX prints in bold or in another alphabet (calligraphic, blackboard, sans-serif) is a plain letter in the exported formulas: Unicode has no such letter, or the formula and the page have different letters. |
| `math.number_in_formula` | alert | The printed number of an equation was not told from its formula; it reads and stands as a part of the formula. |
| `math.unreviewed` | warning | Model-drafted math meanings from relatex/math-meanings.toml are exported in document.json as MathML intent without the author's confirmation; decide on them with relatex math review. |
| `math.held` | warning | Drafted math meanings are held back until the author confirms them: transpose, hermitian-transpose and adjoint always, and the suggestions for a part with several likely meanings. The formulas keep no intent; decide on them with relatex math review. |
| `math.stale` | warning | Math meaning entries in relatex/math-meanings.toml match no formula of the paper because its hash changed; they are unused. |
| `math.dropped` | warning | Math meaning entries in relatex/math-meanings.toml fit no formula node or arity, or use a concept that needs reader support; they are unused. |
| `math.invalid` | warning | relatex/math-meanings.toml could not be read (the message names the line); no math meaning from it is used until it is fixed. |
| `math.alignment_unrowed` | warning | A display alignment row whose native row was not recognized reads as part of its formula, without its own row (a tag on it may not link). |
| `math.nodes_unread` | warning | Some nodes of a formula were not met in the reading flow; the formula prints in full from its MathML. |
| `math.nothing_visible` | warning | A formula has no visible nodes the reading could verify (its box holds a paragraph); it prints from its MathML. |
| `math.color_unread` | warning | A part of a formula has a colour the collector could not read (a spot colour, a word or glyph in several colours, a \colorbox ground); that part is shown in the text's colour, the others keep theirs. |
| `math.color_unpainted` | warning | A formula has a colour in which the PDF paints no character (a coloured rule alone); that part is shown in the text's colour. |
| `math.stroke_unread` | warning | A formula has a line drawn with LaTeX's line fonts that is no \cancel, \bcancel, \xcancel or \cancelto over a part of it (a word struck out in text, a \line of the author's own); the line is not shown or read, the rest of the formula is. |
| `math.source_differs` | whatever | The author's TeX, typeset again with standard packages and the kept macros, gives a different formula; Markdown keeps the TeX derived from its MathML. |
| `math.source_missing` | whatever | A formula has no recorded source position (math a class or bibliography typeset); Markdown keeps the TeX derived from its MathML. |
| `math.source_outside_paper` | whatever | A formula was read from a file outside the paper (a class or package); Markdown keeps the TeX derived from its MathML. |
| `math.source_rows_differ` | whatever | An alignment's rows in the source do not match its typeset rows; Markdown keeps the TeX derived from its MathML. |
| `math.source_unlocated` | whatever | A formula's text was not found uniquely at its recorded position; Markdown keeps the TeX derived from its MathML. |
| `math.source_untested` | whatever | The author's TeX was found but not verified; Markdown keeps the TeX derived from its MathML. |
| `math.formula_tex_unverified` | whatever | Some formulas have no TeX written from their MathML: it did not typeset again, with amsmath, amssymb and bm alone, to the same MathML. They keep MathML only in the tagged PDF and the HTML annotation, and Markdown keeps its other math paths. |

## `note`

| Code | Level | Meaning |
|---|---|---|
| `note.uncalled` | alert | A footnote body has no call in the text; the note is kept but nothing links to it. |
| `note.number_differs` | warning | A footnote mark could not be matched to its recorded number; the printed mark is kept and linked. |
| `note.title_mark` | warning | An author note whose mark the class prints in the author line; the note is kept, its mark is not linked. |
| `note.unlinked_call` | warning | A footnote call whose text never comes as a footnote (REVTeX footinbib puts it in the bibliography) prints its mark, unlinked. |
| `note.empty_body` | warning | A footnote's body never reached the page (for example a `\footnote` inside an `\hbox` theorem title); its printed call links an empty note. |

## `notice`

| Code | Level | Meaning |
|---|---|---|
| `notice.picture_unavailable` | warning | A picture in a notice of the first page (a licence badge) is not shown, because its file could not be read. |

## `paragraph`

| Code | Level | Meaning |
|---|---|---|
| `paragraph.interrupted` | warning | A paragraph is split around material printed inside it (a float, a page break with other content); its text keeps its order. |

## `pdfua`

| Code | Level | Meaning |
|---|---|---|
| `pdfua.failed` | alert | The tagged PDF (pdf-ua, see [the tagged PDF route](../design-faq.md#tagged-pdf)) was not written: route 2 could not tag the ordinary PDF (the message says why, for example a conversion without layout); the other outputs are unaffected. |
| `pdfua.invalid` | alert | veraPDF rejects the tagged PDF as PDF/UA-2 (the message names the failed rules); the file is written, but it does not conform and pdf-ua/export.json says so. |
| `pdfua.figure_font` | alert | An included figure's font makes veraPDF reject the tagged PDF; the message names the figure file, the font, the failed rule and the program that made the figure, so the author can re-export it. The claim is withdrawn as for pdfua.invalid. |
| `pdfua.font_unidentified` | alert | An included figure's font subset has no character map (no cmap, post names or ToUnicode), and reLaTeX could not identify some of its glyphs from the original font installed on the machine: they read as U+FFFD in the tagged PDF. The message names the font; installing it lets reLaTeX identify the glyphs. |
| `pdfua.claimed` | alert | The tagged PDF still has unearned PDF/UA-2 identification because reLaTeX could not remove it. This can happen when the PDF passes validation but lacks the web claim. Read `pdf-ua/export.json` for the verdict. |
| `pdfua.font_cmap_added` | warning | An included figure embedded a non-symbolic TrueType font whose program has only the Unicode platform's cmap subtable, which PDF/UA-2 (8.4.5.7) does not accept; the tagged PDF's copy names that same subtable as Microsoft Unicode (3,1) as well (glyphs, widths and outlines unchanged, the figure file untouched). The message names the figure and the font so the author can re-export. |
| `pdfua.font_unwrapped` | warning | An included figure embedded a font as a whole TrueType collection, which PDF does not allow; the tagged PDF embeds the one face the font names instead (glyphs and their data unchanged, the figure file untouched). The message names the figure and the font so the author can re-export. |
| `pdfua.header_unread` | warning | A formula in a table header could not be read, so its alternative text in the tagged PDF is its characters without structure. The message names the formula. |
| `pdfua.unplaced` | warning | A figure has no tagged content. Check that it appears on the page and in the reading order. Report a missing visible figure with its page and file name. |
| `pdfua.undescribed` | warning | One or more graphics lack a usable text alternative. The tagger uses the file name as a placeholder. Supply a meaningful description in the source or the sidecar. |
| `pdfua.unfaithful` | warning | Route 2's own checks fail for the tagged PDF: a page could not be bound to the layout and is all artifact, the structure does not read back as the document, or a page does not look as the ordinary PDF's; it is not called conforming. |
| `pdfua.unverified` | whatever | The tagged PDF was not validated: veraPDF is not installed (tools.verapdf in the global configuration, RELATEX_VERAPDF, or verapdf on PATH) or gave no report. |

## `proof`

| Code | Level | Meaning |
|---|---|---|
| `proof.qed_untyped` | whatever | A customized end-of-proof mark prints as its own content (text, math or a rule) without the end-of-proof type. |

## `reference`

| Code | Level | Meaning |
|---|---|---|
| `reference.page_unverified` | alert | A page reference (\pageref) prints a page that is not the printed number of a page its target is set on, or the page is unknown; it prints as unlinked text. |
| `reference.unresolved` | alert | A reference has no verified target or printed number; it prints as unlinked text. |
| `reference.unlinked_in_math` | warning | A reference inside a formula (\eqref in math) prints its number in the formula but is not a link. |

## `sandbox`

| Code | Level | Meaning |
|---|---|---|
| `sandbox.none` | alert | TeX ran without an operating-system sandbox (Windows has none for it): only TeX's own limits applied (no shell escape, files read and written only below the run, openin_any and openout_any p), so a paper's code could still read the user's files. |

## `source`

| Code | Level | Meaning |
|---|---|---|
| `source.package_substituted` | warning | A LaTeX 2.09-era package TeX Live no longer has (psfig, ltexpprt) was replaced by a built-in substitute; the message names it. Figures and text are kept, details of the old package's layout may differ. |
| `source.author_hints_unread` | warning | The author's hints (relatex/hints.json or hint comments) could not be read; no speech hint applies, so math reads with its default intent. |
| `source.engine_compatibility` | whatever | The source was written for pdfLaTeX or XeLaTeX; it was built under LuaLaTeX with a compatibility shim, and the export is checked against that build. |
| `source.settling_errors` | whatever | The first TeX pass, before the aux files existed, reported errors that the later passes did not; the build is judged by its error-free final pass. |

## `split`

| Code | Level | Meaning |
|---|---|---|
| `split.unfaithful` | error | The chapter files cut from the whole page differ from it; they are left out and the book is published as one page. |
| `split.whole` | warning | The book could not be cut into chapter files (a reference that cannot cross files, an element to continue without an id); it is published as one page. |
| `split.chapters` | whatever | The book is published as a contents page and one file per chapter, cut from the whole page and checked faithful to it ([how books are split](../design-faq.md#books)); the whole page stays in html/. |

## `structure`

| Code | Level | Meaning |
|---|---|---|
| `structure.context_unclosed` | warning | An environment's end was never observed; blocks after it may be nested inside it. |
| `structure.heading_in_block` | warning | A heading set inside an open list or block (a `\subsection` in an `itemize`) stays text of it, outside the outline and the contents. |
| `structure.displaced_block` | warning | A block printed inside another section than the one that owns it (a page-1 affiliation note, a later section's rule) belongs to the section where it is printed. |
| `structure.list_items_unrecorded` | warning | A list holds a list or a theorem outside its recorded items, for example when an environment of another name runs the `\item` (`\newenvironment{hint}[1]{\item[#1]}{}`). The material stays in order, beside or inside the items. |
| `structure.proof_inferred` | whatever | Proofs written without an environment, a paragraph opened by a styled Proof heading and a later paragraph of the same section ending in a QED mark, are marked as proofs. |

## `synchronization`

| Code | Level | Meaning |
|---|---|---|
| `synchronization.absent` | alert | The source map (each PDF word bound to its place in the LaTeX source) could not be proven; the export ships without it: no source synchronization. |

## `table`

| Code | Level | Meaning |
|---|---|---|
| `table.unmodeled` | alert | A table's layout could not be modeled; its cells are read as plain text without the grid. |
| `table.tabularray_formula` | alert | A tabularray table (tblr) reads as one formula of positioned text, without its cells, spans and rules: reLaTeX records no cells for tabularray. |
| `table.nested_print_omitted` | alert | A table inside a repeated head or foot of a long table is written once; the message names the text that the later prints leave out. |
| `table.inside_formula` | warning | A table set inside a formula (a tabular in an equation) is read as part of the formula, not as a modeled table. |
| `table.paint_unverified` | warning | A table's painted rules and text could not be bound to the PDF; it renders from its cell grid, so spacing may differ. |
| `table.span_flattened` | warning | A table cell spanning the rows above it (\multirow{-n}) prints in its own row instead. |
| `table.hint_unmatched` | warning | A table hint (relatex/hints.json or a %% relatex tables: comment) names no table of the document: neither a \label in a table float nor the number a table's caption prints; it is not applied. |
| `table.columns_dropped` | warning | A table column that measures a scaled point and holds no cell of its own is not in the grid; spans across it narrow by it. |
| `table.span_shortened` | warning | A \multirow runs into a row that prints its own text in its columns; the cell spans only the rows before it. |
| `table.covered_fill` | warning | A row colour painted under a merged cell is not shown. |

## `tagging`

| Code | Level | Meaning |
|---|---|---|
| `tagging.off` | whatever | The tagging that the document asks LaTeX for was switched off for speed (`--tag-off`, the default of `rlx`). reLaTeX makes its own tagged PDF as always. |

## `text`

| Code | Level | Meaning |
|---|---|---|
| `text.paragraph_incomplete` | error | The end of a paragraph was not observed in the reading; that text is missing from the output. |
| `text.unmapped_glyph` | error | A glyph has no Unicode mapping; its character is lost and prints as U+FFFD. |
| `text.brackets_reversed` | alert | The brackets of a text written from right to left (Hebrew, Arabic) are exported the wrong way round, closing before opening, as TeX paints them, and the text is not marked with its direction. |
| `text.line_numbers` | warning | Numbers lineno prints beside the lines of a box are not shown: the lines are no code of rows set one by one, so which text each number counts is not known. |
| `text.paint_unverified` | warning | The text colours could not be read from the PDF; the text renders in the default colour and its contrast is unchecked, and no source font is linked. |

## `title`

| Code | Level | Meaning |
|---|---|---|
| `title.inferred` | warning | The first large text of the document is taken as its title, because nothing marks one. Declare it with `\title` and `\maketitle`. |
| `title.derived` | whatever | The document declares no title. The page is named after the title in the PDF, the first heading or the file name. Add `\title{…}`, or `pdftitle` in `\hypersetup`. |

## `typst`

| Code | Level | Meaning |
|---|---|---|
| `typst.bibliography_literal` | warning | The Typst style found for the bibliography did not print the paper's entries; the Typst export keeps literal entries, and the message names the style file and the entries that differ. |
| `typst.heads_left_out` | warning | The heads or feet of some of LaTeX's pages change over the document and are not the name of the page's chapter or section as the other heads print it, so the Typst export leaves them out, or LaTeX's heads never show the name of a heading that Typst's would print; the message names the pages and the first text, or the headings. |
| `typst.one_column` | warning | LaTeX set displays of a two-column paper across both columns, too wide to be read when shrunk to one; the Typst export sets the whole paper in one column, and the message gives the widths. |
| `typst.system_font` | warning | The paper prints characters that the fonts inside Typst lack, such as Chinese ones or a pictograph: compiled with --ignore-system-fonts they are empty boxes. The head of main.typ gives the command that uses the fonts of the system; the message names the characters. |
| `typst.bibliography_unstyled` | whatever | No Typst style was found for the bibliography's style along BSTINPUTS or in relatex's library, or its .bib files could not be read; the Typst export keeps literal entries. |
