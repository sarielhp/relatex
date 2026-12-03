**Walkthrough** · [Overview](README.md) · [Author Tasks](author-tasks.md) · [Publishing](publishing.md) · [Outside Scope](outside-relatex.md) · [Reference Manual](../guide/index.md)

# Step-by-Step Walkthrough for Instructors

Follow these five steps to convert any LaTeX course material (Beamer slides, syllabus, lecture notes, homework, exam, or textbook). No option tables—everything detailed lives in the [Reference Manual](../guide/index.md).

> **Note:** This summarizes what generally appears to be needed; confirm exact campus rules with your institution ([UIUC Digital Accessibility Policy](https://access.illinois.edu/ada/digital-accessibility-policy/), [CITL: Make Your Course Accessible](https://citl.illinois.edu/make-your-course-accessible)).

## Once per computer

1. Not installed yet? Follow [Installing reLaTeX](../guide/install.md).
2. Run `relatex doctor` and confirm:
   - The last line says **`Ready.`**
   - **`browser`** (Chromium) is `ok` — required for HTML and EPUB accessibility claims
   - **`verapdf`** is `ok` — required for the Tagged PDF claim
3. **Normally use `pdflatex`?** Most standard `pdflatex` files work without changes through `relatex`'s compatibility layer ([details](../guide/engines.md)).

## Step 1: Convert your document

Best layout: keep each lecture, homework, or book in its own folder. Open a terminal there and run:

```sh
relatex FILE.tex --accessible
```

*(Replace `FILE.tex` with `slides.tex`, `hw04.tex`, `notes.tex`, etc. If several `.tex` files share one folder, add `-o out-lec01` on both conversion runs, open `out-lec01/html/accessibility.html`, and finish one file's Steps 1–4 before converting another.)*

`relatex` never edits your `.tex` files. A line like `Conversion succeeded: ... (0 errors, 2 warnings)` is normal—warnings do not block conversion. It writes `html/index.html`, `FILE.epub`, `FILE-tagged.pdf`, and **`html/accessibility.html`**.

**If conversion fails:** run `relatex doctor FILE.tex` to check for missing TeX packages; note that `minted` (shell escape) is unsupported (use `listings`). More help: [Troubleshooting](../guide/troubleshooting.md).

## Step 2: Open the report

Open **`html/accessibility.html`** (or `out-lec01/html/accessibility.html`) in a browser and check **Claims** at the top:
- **All three claimed?** Jump to [Step 5](#step-5-share-with-your-students).
- **Open items listed?** Scroll to **Items in your source** on the same page, or continue to Step 3.
- **HTML and EPUB pass, but Tagged PDF says Not claimed?** Read the reason shown next to Tagged PDF on that page—common causes are `verapdf` not installed or an unembedded figure font. HTML and EPUB are checked independently.

## Step 3: Supply what software cannot guess

The open items already appear in `html/accessibility.html`; to re-check quickly in the terminal as you edit, run:

```sh
relatex lint --accessibility .
```
*(Add `--main FILE.tex` if the folder holds more than one `.tex` file. Do **not** pass `-o out-lec01` to `relatex lint`.)*

The four most common items that block claims are:
- **Missing language** → [Declare document language](language.md) (1 option in `\documentclass`)
- **Missing figure description** → [Add figure alt text](alt-text.md) (or mark logos decorative)
- **Unclear table header** → [Mark table headers](tables.md) (1 rule under the header row)
- **Caption mentions a colour** → [Handle colour-only captions](colour.md)

*(Lint may also flag bare links, bold-only pseudo-headings, complex figures, or ambiguous math operators—each prints an inline `fix:` line explaining what to do.)*

## Step 4: Reconvert and verify

Run the same conversion command (`relatex FILE.tex --accessible`, keeping `-o out-...` if you used it) and confirm `html/accessibility.html` shows the open items closed.

## Step 5: Share with your students

See **[Publishing to Canvas or a Course Site](publishing.md)** for what to upload and where.

For everything in a course outside LaTeX (videos, Canvas pages, Office docs, scans, live class), see **[Outside reLaTeX's Scope](outside-relatex.md)**.

---
**Previous:** [Overview](README.md) · **Next:** [The 4 Author Tasks](author-tasks.md) · **Format tips:** [Slides](slides.md) · [Notes & Homeworks](notes-and-homeworks.md) · [Books](books.md)
