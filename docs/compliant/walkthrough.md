**Walkthrough** · [Start](README.md) · [Publishing](publishing.md) · [What is covered](scope.md) · [Reference Manual](../guide/index.md)

# Step-by-Step Walkthrough for Instructors

Five steps convert any LaTeX course material (slides, syllabus, notes, homework, exam, book). No option tables; details live in the [Reference Manual](../guide/index.md). This summarizes what generally appears to be needed; confirm campus rules in [policies](policies.md).

## Step 0: Once per computer

1. Install reLaTeX: the one-line installer in [Installing reLaTeX](../guide/install.md).
2. Run `relatex doctor`.

> **What doctor should say:** the last line is **`Ready.`**, and `browser` and `verapdf` show `ok`. If not, see [doctor](../guide/doctor.md).

## Step 1: Convert your document

Keep each lecture, homework or book in its own folder. Open a terminal there and run:

```sh
relatex FILE.tex --accessible
```

Replace `FILE.tex` with `slides.tex`, `hw04.tex`, and so on. reLaTeX never edits your `.tex` files. A line like `Conversion succeeded: ... (0 errors, 2 warnings)` is normal. It writes `html/index.html`, `FILE.epub`, `FILE-tagged.pdf` and **`html/accessibility.html`**.

**If it fails:** run `relatex doctor FILE.tex` and see [Troubleshooting](../guide/troubleshooting.md).

## Step 2: Open the report

Open **`html/accessibility.html`** in a browser and read **Claims** at the top:

- **All three claimed:** go to [Step 5](#step-5-share-with-your-students).
- **Open items listed:** go on to Step 3.
- **Tagged PDF not claimed, HTML and EPUB claimed:** read the reason shown next to it, then go to Step 3 if items are open, else Step 5. The three formats are checked independently.

## Step 3: Supply what software cannot guess

The open items are in the report under **Items in your source**. To recheck in the terminal as you edit:

```sh
relatex lint --accessibility .
```

The four usual items:

- **Missing language:** [declare the document language](language.md).
- **Missing figure description:** [add figure alt text](alt-text.md), or mark logos decorative.
- **Unclear table header:** [mark table headers](tables.md).
- **Caption mentions a colour:** [handle colour-only captions](colour.md).

Each other lint finding prints a `fix:` line.

## Step 4: Convert again and check

Run the same conversion command. **Done when** the report lists no open items; then go to Step 5.

## Step 5: Share with your students

See [Publishing to Canvas or a course site](publishing.md). For everything outside LaTeX (videos, Canvas pages, Office files, scans, live class), see [what is covered](scope.md).

Format tips: [slides](slides.md) · [notes and homeworks](notes-and-homeworks.md) · [books](books.md).

## Several files in one folder

If several `.tex` files share a folder, add `-o out-lec01` (any name) to both conversions, open `out-lec01/html/accessibility.html`, and finish one file's steps before the next. Give `relatex lint` `--main FILE.tex` instead; never pass it `-o`.
