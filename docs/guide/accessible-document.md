# Worked accessibility example (Reference)

> **Looking for the plain instructor guide without all the technical details?** Start with the [Step-by-Step Walkthrough for Instructors](../compliant/walkthrough.md). This page is a detailed worked example on a minimal test paper showing exact file contents, hashes, and outputs.

A reader should be able to find your result, read the table by its headers and understand the figure without seeing its colours. This paper compares two routes. Work in a new folder. The example starts without a figure description, a table rule or a language declaration so you can see where each belongs.

## 1. Build a small paper with LuaLaTeX

Save this drawing as `routes.tex`. Both routes end at the same point. Their line styles already give a reader a second way to tell them apart.

```latex
\documentclass[tikz,border=4pt]{standalone}
\begin{document}
\begin{tikzpicture}
  \draw[blue,thick] (0,0) -- (3,0);
  \draw[red,thick,dashed] (0,0) -- (1.5,1) -- (3,0);
  \fill (0,0) circle (2pt) node[left] {Start};
  \fill (3,0) circle (2pt) node[right] {Finish};
\end{tikzpicture}
\end{document}
```

Save the paper beside it as `paper.tex`.

```latex
\documentclass{article}
\usepackage{graphicx,booktabs}
\title{Two routes to the same finish}
\author{Route study group}
\date{}
\begin{document}
\maketitle
\section{Travel time}
We timed two routes between the same stations.
Figure~\ref{fig:routes} shows the paths.
Table~\ref{tab:times} gives the travel time in minutes.
The detour takes $3$ minutes longer.
\begin{figure}[ht]
  \centering
  \includegraphics{routes.pdf}
  \caption{The blue route is direct. The red route takes a detour.}
  \label{fig:routes}
\end{figure}
\begin{table}[ht]
  \centering
  \caption{Travel time between the stations}
  \label{tab:times}
  \begin{tabular}{lr}
    Route & Minutes \\
    Direct & 5 \\
    Detour & 8 \\
  \end{tabular}
\end{table}
\end{document}
```

The example needs the standalone class, TikZ (PGF), graphicx and booktabs. Build the drawing first. Build the paper twice to resolve its references. Fix any TeX error before continuing.

```sh
lualatex -halt-on-error routes.tex
lualatex -halt-on-error paper.tex
lualatex -halt-on-error paper.tex
```

If the paper has `\cite`, run `bibtex paper` (or `biber paper`) between the two `lualatex` passes: two passes alone leave citations as `[?]`. relatex runs the bibliography for its own conversion, but not for the PDF you build yourself.

For an existing paper, start in its directory. Run `relatex doctor` to check the installation (including the EPS helpers and browser), then `relatex doctor paper.tex` to check the classes, packages and bibliography tools your paper needs. Substitute your main filename throughout. One standalone LuaLaTeX pass checks that the paper compiles. Repeat it as needed to resolve references. If the two builds disagree, compare `command -v lualatex` with the engine path in `relatex doctor`. For explicit EPS inclusions, see the [standalone EPS preparation command](install-manual.md#3-check-the-installation-and-convert-a-paper).

## 2. Convert and read the report

```sh
relatex paper.tex --html --verify-browser
```

Open `html/index.html`, then `html/accessibility.html`. The browser loads the reading page and checks the rendered content against the document, including blocks, formulas, links, notes and figures. It also runs axe-core's WCAG A and AA rules in the light and dark themes. Separate structural checks examine the document and the exported page. For `browser.unverified`, check the browser setup. For `accessibility.unmeasured`, follow the diagnostic reason. The browser measurement or the structural checks may have failed. Correct the reported problem and rerun the measurement. An unmeasured page has no web claim.

Start at **Claims**. This run requested HTML only. The other two rows say why they have no claim. **Open items in the outputs** gives a count and an action. **Items in your source** gives a file and line where available. The table headed **Where the descriptions came from** tells you, for example, whether headers were declared or inferred. Some tables already pass by inference.

**First report for this example**

- Expect an undescribed route figure and a caption that names blue and red.
- The table passes with inferred headers. This short paper falls back to English and leaves the language check open. A confidently detected language can pass in a longer paper.

The measurements are in `accessibility.json` at the root of the full product, normally `$XDG_CACHE_HOME/relatex/p/HASH/product/` (or `~/.cache/relatex/p/HASH/product/` when `XDG_CACHE_HOME` is unset) on Linux, where `HASH` is an 8-character prefix derived from the input's path. The terminal prints the `run.json` path; `jq -r .product run.json` prints the product directory, where `accessibility.json`, `pdf-ua/export.json` and `html/` live. The structural IDs correspond to these labels on the report page; the IDs themselves appear only in `accessibility.json`, not on the page. Where available, the page adds the WCAG criterion in parentheses. An open row describes something to investigate.

The report counts figure placements, so a figure used twice is listed twice. `relatex lint` groups repeated uses by key or stem (`… (also at …)`), and one alt-text entry covers every placement.

| ID | Report text | When it is open |
|---|---|---|
| `language_declared` | Document language declared | The export fell back to a default, has an unknown language or uses a different tag on the page. Declare the right language. |
| `language_parts` | Passages in other languages marked | A marked passage has an unknown language. Use a language your package recognises. |
| `image_alternatives` | Figures described | An informative image lacks a description. Describe it or mark genuine decoration. |
| `image_drafts_reviewed` | Model-drafted descriptions reviewed | A figure still uses an unreviewed draft. Check it against the image. |
| `formula_alternatives` | Formulas with a text alternative | An exported MathML formula lacks its text alternative. |
| `table_headers` | Data tables with header cells | A data table has no recognised headers. Check its structure and mark its labels. |
| `heading_levels` | Heading levels continuous | The page skips a heading level. Check the outline. |
| `document_title` | Descriptive document title | On an accessible conversion, `<title>` is missing, empty, or uses a fallback title (`Reading copy` or `Untitled document`) that does not match the front-matter title (WCAG 2.4.2). Give the document a real `\title{…}` (or inspect `frontmatter.unsupported`). |
| `images_of_text` | No text as a picture | A picture appears to stand in for math, a table or prose. Supply the content as readable text or cells. |
| `landmarks` | Page landmarks | An expected navigation landmark is missing from the page. |
| `named_groups` | Theorems and proofs as named groups | A theorem or proof lacks its accessible group name or role. |
| `focus_visible` | Visible focus | The page lacks an expected style for the keyboard focus indicator. |
| `reduced_motion` | Reduced motion | The page lacks the rule for a reader who requests reduced motion. |
| `forced_colors` | Forced colours | The page lacks the rule for a system that supplies its own colours. |
| `non_text_contrast` | Contrast of rules and graphics | A checked non-text foreground (rule, icon or graphic) lacks the required 3:1 contrast. |
| `use_of_color` | Colour not the only signal | A caption names a colour. Check whether the figure communicates the same distinction without colour. |

The summary line counts errors and warnings (alerts count as warnings); error-level lines also print on the terminal, up to ten, then `and N more in run.json`. Warnings and alerts are counted there and listed in full in `run.json` under `diagnostic_lines`, not printed on the terminal. Common diagnostics listed there with no row in this table include:

- `language.detected` (warning): no language was declared, but the text reads as one; declare it anyway.
- `color.low_contrast` (warning): a source colour was below 4.5:1; the export adjusts its ink (the `ink_adjustments` record) so the page can still pass, but the source colour and the PDF may differ. Fix the source if the PDF must match.
- `frontmatter.unsupported` (alert): the title, authors or abstract could not be typed as front matter and stay as ordinary body text (so HTML or EPUB metadata may fall back to a generic title).
- `frontmatter.email_unbound` (warning): an e-mail printed in the front matter could not be assigned unambiguously to an author.

See [Diagnostic codes](diagnostic-codes.md#frontmatter) for the full list of front-matter diagnostics.

An item labelled **axe-core rule** uses axe's own rule ID. Its count is the larger number of affected elements in either theme. The JSON lists the affected themes. If the action says the problem is relatex's to fix, keep the report and a small source that reproduces it.

Tagged PDF rows show a diagnostic code followed by the message for that file. For `pdfua.undescribed`, describe the named figure. For `pdfua.unverified`, check the veraPDF installation. For `pdfua.invalid` or `pdfua.figure_font`, read the failed rule and figure name before re-exporting. [Tagged PDF diagnostics](diagnostic-codes.md#pdfua) lists the remaining codes, including font repairs and failed fidelity checks.

## 3. Review the patch and declare the language

```sh
relatex lint --accessibility . --main paper.tex --patch access.patch
```

With a single main `.tex` file, you can run `relatex lint --accessibility` from the paper directory. Use `--main` here because both the drawing and the paper are TeX documents. Add `--patch access.patch` when you want a diff.

Lint reads the current source and uses the product in the project cache when available. After a failed conversion, earlier outputs may have moved to `_stale/`. Without a product bundle, lint scans the source alone. If an older product is still present, its measurements describe the earlier conversion. Convert successfully again to check your edits.

The command above prints suggestions with locations and writes a unified diff. Open `access.patch` in an editor. Check that any proposed language and header really fit. The diff can be empty when the remaining items need your own words or review (the command prints `0 edits in 0 files` and writes a 0-byte file; `patch` then does nothing). If you agree with the changes, apply it once from the paper folder (or pass `-d DIR` as `relatex lint` prints when run from elsewhere).

```sh
patch -p1 < access.patch
# or, from another directory (matching the command relatex lint prints):
patch -p1 -d DIR < DIR/access.patch
```

For this paper the declaration is `\documentclass[english]{article}`. Add it yourself if the diff did not. If you already use babel, select the language there. With polyglossia, use `\setdefaultlanguage{english}`. An existing `\DocumentMetadata` can carry `lang=en`. Mark passages in another language too. A confidently detected language can satisfy the export check, but an explicit declaration tells readers how you intend the text to be pronounced.

Lint can patch a concrete source line, such as a language option or a rule under a likely header. It leaves decisions about figures and the truth of captions to you. On Windows, you can make the changes shown in the diff in your editor.

For a paper with many items, add `--review-page review/` to the lint command to write `review/index.html`: every open item with the source around it, its figure and a crop of the PDF page. Add `--annotate annotated/` for a marked copy of the source tree and `REVIEW.md` listing each mark; your original is not changed.

## 4. Write or review the figure description

Choose **one** route for the first description. If you want to try drafting and review, leave the figure undescribed until the draft is ready.

**Write it yourself.** In the paper folder, create a folder named `relatex` if needed. Save the following entry as `alt.toml` inside it.
The key usually drops the exported file's extension. Separate displayed figures that share a stem keep their extensions in the keys. The displayed SVG and its companion PDF describe one figure with one key. For `html/figs/routes.svg`, write:

```toml
[figs.routes]
alt = "The direct path runs straight from Start to Finish. The detour bends above it and rejoins it at Finish."
```

For an EPS example, `\includegraphics{9318fig1.eps}` can reach TeX as `9318fig1-eps-converted-to.pdf` and the HTML as `html/figs/9318fig1-eps.svg`. Its entry is `[figs.9318fig1-eps]`. Use the name from the export or `relatex alt review .`, which writes `alt-review.html` in the current output directory (the paper root when run as shown) and lists each resolved figure name on the page, since names can be shortened or disambiguated.

An entry without a provenance field is yours. You can put the same sentence in the source with `\includegraphics[alt={...}]{routes.pdf}`. The caption identifies the routes. The alternative supplies the shape a listener would otherwise miss.

**Draft it with a model.** In your [global configuration file](configuration.md), set `alt_text.command` to an executable you provide. It receives the figure file as its final argument, reads a prompt on standard input and writes its answer on standard output. This example assumes you installed a command named `describe-figure` on PATH.

```json
{"alt_text": {"command": ["describe-figure"], "uploads": true}}
```

The prompt can include the caption, text around references, language, geometry and labels, including text read by OCR. An uploading command can disclose unpublished results. Use it only if the material may go to its service. To keep the work local, write the text yourself or configure a local command with `uploads` set to `false`. Set the flag to match what the command actually does.

For a local command, run the first line below. For an uploading command, use the second line instead. Approval is recorded in this paper's `relatex/alt.toml`. The draft is stored there with `provenance = "model"`.

```sh
relatex alt draft .
relatex alt draft . --allow-upload
```

**Review the draft.** Start the local review page and open the address it prints. Leave the caption unanswered until you have revised its wording in step 5. If you wrote the description yourself, there is no draft to review. The page shows model drafts and the captions that name colours (the export's `use_of_color` items): accepting a colour caption writes its attestation to `relatex/hints.json`, as the table below says. It says **Nothing to review.** only when there are no model drafts, no AI-judged items and no colour captions left to answer. You can also use the noninteractive lint/hash route below.

```sh
relatex review .
```

Use **Previous card** and **Next card** to move through the queue. Choose **Edit** to focus the first field, then **Save edit** or **Cancel edit**. Escape cancels and returns focus to Edit. To use letter keys outside the editor, turn on **Enable single-letter shortcuts**. J and K move forward and back, A accepts, E edits and R rejects.

A description without a verified match to the exported figure is read-only here. It stays out of the sample and bulk acceptance. Check that you opened the right export with `relatex review . --output DIR`. If the file, page or crop has changed or the original view is unknown, follow the [figure review instructions](alt-review.md#confirming-one-figure) before restarting the local review.

Compare each draft with the actual figure. Check the direction, labels and endpoints. Even without AI verdicts, your drafts appear as cards labelled **not judged**. The buttons save immediately: an accepted figure draft is written to `relatex/alt.toml` (as with `relatex alt accept`), an accepted colour caption writes its attestation to `relatex/hints.json`, an edit saves your own text, and a rejection is recorded in `relatex/judge.toml`.

| Answer | Figure description | Colour caption |
|---|---|---|
| Accept | Keeps the text in `alt.toml` and marks it `reviewed` with the date. | Writes the current caption's attestation to `relatex/hints.json`. |
| Edit | Saves your corrected alternative and optional longer text in `alt.toml` with provenance `author`. | Saves your proposed caption as `author_caption` in `judge.toml`. Copy it into the LaTeX source yourself. |
| Reject | Leaves the draft as `model`. It remains open. Write a replacement or redraft it. | Leaves the caption open. Change the figure or its caption in the source. |

Stop the page with Ctrl-C. A separate offline workflow lets you save decisions and import them later. If you already have AI verdicts, the live page can offer a sample. Items closed by bulk acceptance are labelled `sampled`, meaning AI reviewed them and you checked a sample. [Figure descriptions](alt-review.md) explains both workflows.

## 5. Make the caption and headers work without sight

Read the original caption without looking at the colours. Which route is the detour? Replace it with:

```latex
\caption{The solid blue line is the direct route. The dashed red line is the detour.}
```

A solid or dashed stroke, distinct marker shapes, a printed label or an unambiguous position can each supply a second cue. The cue must actually be in the figure. Two shades of the same colour do not distinguish the paths for everyone. If colour is the only difference, change the drawing first.

A caption that still names colours can remain open after a good edit. Convert again, then review the **current** caption.

```sh
relatex paper.tex --html --verify-browser
relatex review .
```

Accept the caption only after checking both line styles. The attestation uses the float's label (`fig:routes` here) or its printed number and the SHA-256 of the exported caption text.

For the original example, the hashed text is exactly `Figure 1: The blue route is direct. The red route takes a detour.`, including the printed prefix. reLaTeX joins the text and references of each exported caption block, trims its ends, and joins nonempty blocks in reading order with one newline between blocks and none added at the end.

For a noninteractive review, rerun lint after conversion. It prints the exact `colour_captions` entry, both for `relatex/hints.json` and as a source comment such as `%% relatex colour_captions: fig:routes = "<sha>"` that you can put at the top of the main file, before `\documentclass`. Either form closes the export finding for that caption on reconversion. Once a caption is attested and reconverted, source lint no longer lists it as an open item: it marks it `[attested]` and excludes it from the author-action count. Read the export’s `use_of_color` row to confirm the attestation. Editing the caption voids the old attestation. If you change the drawing, check the cue yourself even when the wording stays the same.

In the table, “Route” and “Minutes” label columns. relatex already infers this header for the web page, because a row of words sits above numbers. The tagged PDF uses the model's header scopes too.
The passing table needs no repair. To mark its header explicitly, you can put `\midrule` directly below `Route & Minutes \\` or declare the headers in a source comment:

```latex
%% relatex tables: tab:times = "header_rows=1 header_columns=1"
```

Here the first row names the columns and the first column names each route. Omit a field to leave that direction to the usual inference. A zero explicitly declares no headers in that direction. For a table inside a figure, append its position to the float label, for example `fig:routes#1` for the first table. Use that form only for a float that contains a table.

`\midrule` needs `booktabs`; `\hline` is built in. Lint flags three cases: rows ruled alike, no rule under the first row, and header rows above the first rule. Add `\midrule` or `\hline` under the header row, or a second `\hline` so an existing rule sets the header apart. The rule (or the comment above) applies to HTML, EPUB and the tagged PDF automatically: you do not need `\tagpdfsetup{table/header-rows={1}}` or `\DocumentMetadata{tagging=on}` for relatex to read the header row in any of them.

If a picture labels a row or column, give it a short alternative that makes sense beside each data value. Declare the header with a table hint, a LaTeX header setting or a `longtable` head. An accepted or source description can supply the name. A decorative mark or a pending draft cannot. A head printed on several pages needs one description.

For a header spanning several rows, `header_rows=N` counts all leading header rows. For example, a column-density table with group headings, quantity names and units has three. If molecule names label the rows in column one, declare both directions. A visible rule separating header and data belongs below the units.

```latex
%% relatex tables: chi2_fit = "header_rows=3 header_columns=1"
```

## 6. Build the files you will distribute

```sh
relatex paper.tex --accessible
relatex lint --accessibility . --main paper.tex
```

For verified HTML and an EPUB without requesting tagged PDF, run `relatex paper.tex --html --epub --verify-browser`. Read the HTML and EPUB claim rows after conversion.

- **HTML.** Open `html/accessibility.html`. The web claim requires both axe measurements, structural checks and no open items. “Nothing for the author to supply” from lint alone does not establish the claim.
- **Tagged PDF.** Open `paper-tagged.pdf`. The PDF/UA-2 claim requires structure, reading order and page fidelity checks, a passing veraPDF result and the web claim. Without veraPDF you can still get a tagged file. The report explains a withheld claim. The Claims row's `pdf-ua/paper.pdf` is the same tagged PDF. [Tagged PDF](tagged-pdf.md)
- **EPUB.** Open `paper.epub`. Its metadata can claim EPUB Accessibility 1.1 with WCAG 2.2 Level AA when the web claim holds, it has print page navigation and no figure descriptions remain open drafts.
  Run `unzip -p paper.epub EPUB/package.opf | grep dcterms:conformsTo` for the package's declaration; there is no unpacked `EPUB/` directory beside `paper.epub`. EPUBCheck and DAISY Ace can check the package separately. [EPUB](epub.md)

`paper.epub` and `paper-tagged.pdf` are beside the main `.tex`; the reading page and `accessibility.html` are in `html/`.

“Perfect” is a conversion test grade. The export must retain its layout, undergo at least one independent check and pass every check run for it. For your paper, read the CLI's measured claims for each output. Only someone who understands the paper can tell whether a description states the right result, a header names the right quantity or a dashed line is distinguishable at reading size.

## 7. Listen to the result

- **NVDA on Windows.** Open `html/index.html` in a browser. In browse mode use H to reach “Travel time”, G to hear the figure and T to reach the table. Move between cells with Ctrl+Alt+arrow keys. Can you tell which route took eight minutes and what the number measures?
- **VoiceOver on macOS.** Open the same page in Safari. Turn on VoiceOver with Command-F5. Use the web rotor (VoiceOver modifier+U) to find the heading. Read forward through the formula, figure description and caption. Navigate the table and listen for its headers.
- **Thorium Reader.** Import `paper.epub` and open it with your screen reader running. Use the contents to reach “Travel time”. Follow the figure reference and read the table. Check the print page list in the navigation panel. Reflow the text at a larger size and repeat the reading sequence.
- **PDF.** Open the tagged PDF in a viewer with screen-reader support. Navigate by headings and then read across the table. Check that the figure and its caption occur where you expect in the reading order.

If a reading is wrong, record the file, reader and passage. Fix the source or description, convert again, and repeat that reading.
