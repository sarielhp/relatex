# Step-by-Step Walkthrough for Instructors

[All pages for instructors](README.md)

Five steps convert any LaTeX course material (slides, syllabus, notes, homework, exam, book). No option tables; details live in the [Reference Manual](../guide/index.md). This summarizes what generally appears to be needed; confirm campus rules in [policies](policies.md).

## Step 0: Once per computer

1. Install reLaTeX: the one-line installer in [Installing reLaTeX](../guide/install.md).
2. Run `relatex doctor`.

> **What doctor should say:** the last line is **`Ready.`**, and `browser` and `verapdf` show `ok`. The installer does not bring these two: [doctor](../guide/doctor.md) says how to get them. Without a browser nothing is claimed, and without veraPDF the PDF is not.

## Step 1: Convert your document

Keep each lecture, homework or book in its own folder. Open a terminal there (Windows: open the folder in the Explorer, right-click an empty place and choose
**Open in Terminal**) and run:

```sh
relatex FILE.tex --accessible
```

Replace `FILE.tex` with `slides.tex`, `hw04.tex`, and so on. reLaTeX never edits your `.tex` files. A line like `Conversion succeeded: ... (0 errors, 2 warnings)` is normal. It writes `html/index.html`, `FILE.epub`, `FILE-tagged.pdf` and **`html/accessibility.html`**.

**If it fails:** run `relatex doctor FILE.tex` and see [Troubleshooting](../guide/troubleshooting.md).

## Step 2: Open the report

Open **`html/accessibility.html`** in a browser and read **Claims** at the top:

- **All three claimed:** go to [Step 5](#step-5-share-with-your-students).
- **Open items listed:** go on to Step 3.
- **Tagged PDF not claimed, HTML and EPUB claimed:** read the reason shown next to it, then go to Step 3 if items are open, else Step 5. Each format has checks of its own, but the EPUB and the PDF can be claimed only when the web page is.

## Step 3: Supply what software cannot guess

The open items are in the report under **Items in your source**, each with its line, and **Open items in the outputs**. How long this takes depends on the figures: a handout without any needs a minute for its language and
title, and every figure needs a sentence from you. To recheck in the terminal as you edit:

```sh
relatex lint --accessibility .
```

The usual items:

- **Missing language:** [declare the document language](language.md).
- **Missing figure description:** [add figure alt text](alt-text.md), or mark logos decorative.
- **Unclear table header:** [mark table headers](tables.md).
- **Caption mentions a colour:** [handle colour-only captions](colour.md).
- **No document title:** the report asks for a *descriptive document title*. Give the document a `\title{…}` and print it with `\maketitle`.

Each other lint finding prints a `fix:` line.

## Step 4: Convert again and check

Run the same conversion command. **Done when** the report lists no open items.

Two optional checks before you share, since no program can promise that the page says what your PDF says:

- `relatex verify .` compares the web page with the PDF (words, pictures, links and formulas) and lists what differs. It needs a browser.
- Listen to a page or two: [Listen to the result](../guide/accessible-document.md#7-listen-to-the-result).

Then go to Step 5.

## Step 5: Share with your students

See [Publishing to Canvas or a course site](publishing.md). For everything outside LaTeX (videos, Canvas pages, Office files, scans, live class), see [what is covered](scope.md).

Format tips: [slides](slides.md) · [notes and homeworks](notes-and-homeworks.md) · [books](books.md).

## Steps 1 to 4 in a browser window

If you prefer a window to a terminal, `relatex-ui` comes with reLaTeX and leads through the same steps:

```sh
relatex-ui --accessibility FILE.tex
```

It opens a page in your browser, converts the document, and shows each open item and each figure with a box for its
description. It runs on your computer only. It sends pictures to a model that drafts descriptions only if you configured one that
uploads and add `--allow-upload`. Press **Quit** on the page, or Ctrl-C in the terminal, to stop it.

## Several files in one folder

If several `.tex` files share a folder, add `-o out-lec01` (any name) to both conversions, open `out-lec01/html/accessibility.html`, and finish one file's steps before the next. Give `relatex lint` `--main FILE.tex` instead; never pass it `-o`.

A whole course at once: [many files](../guide/many-files.md) has a loop for Linux and one for Windows.
