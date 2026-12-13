[Walkthrough](walkthrough.md) · [Start](README.md) · **What is covered** · [Publishing](publishing.md) · [Policies](policies.md) · [Reference Manual](../guide/index.md)

# What Is Covered and What Is Not

reLaTeX helps with **LaTeX-authored documents** only. A compliant course also includes videos, LMS pages, non-LaTeX documents, third-party PDFs, interactive tools and live class. Official guidance and the status of these rules: [policies and links](policies.md).

## The four things only you can supply

reLaTeX handles headings, MathML, reading order, links and contrast automatically. Four items depend on your intent and block accessibility claims; the report lists them under **Items in your source**:

1. [Document language](language.md): one option in `\documentclass`.
2. [Figure descriptions](alt-text.md): short plain text per informative figure, or mark logos decorative.
3. [Table headers](tables.md): a rule under the header row.
4. [Colour-only captions](colour.md): add a non-colour cue.

Lint may also report bare links, bold-only pseudo-headings, complex figures or ambiguous math; each comes with a `fix:` line. After closing the items, convert again and reread the report.

## Course checklist

| Course area | What is needed | Official UIUC page | reLaTeX? | Page |
|---|---|---|---|---|
| **Syllabus and policies** | Real headings, language, real tables, contrast, clear links. | [Documents](https://digitalaccessibility.illinois.edu/guides/documents), [Headings](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/headings) | **Yes** (if LaTeX) | [Notes and homeworks](notes-and-homeworks.md) |
| **Lecture notes and handouts** | Reflowable view, heading tree, accessible math, contrast. | [Make Your Course Accessible](https://citl.illinois.edu/make-your-course-accessible) | **Yes** (if LaTeX) | [Notes and homeworks](notes-and-homeworks.md) |
| **Lecture slides** | Reading order, one heading per frame, alt text, accessible math. | [CITL Document Guides](https://citl.illinois.edu/document-accessibility-guides) | **Yes** (Beamer only) | [Slides](slides.md) |
| **Textbook / multi-chapter notes** | Chapter files, contents, working links and index. | [Documents](https://digitalaccessibility.illinois.edu/guides/documents) | **Yes** (`\chapter`) | [Books](books.md) |
| **Homeworks, exams, solutions** | Structured problems, accessible math, tables, alt text. | [CITL Math Guide](https://citl.illinois.edu/math-accessibility-guide) | **Yes** (if LaTeX) | [Notes and homeworks](notes-and-homeworks.md) |
| **Math** | Navigable MathML, not equation images. | [CITL Math Guide](https://citl.illinois.edu/math-accessibility-guide) | **Yes** (automatic) | [Walkthrough](walkthrough.md) |
| **Figures, plots, charts** | Concise alt text; colour never the only signal. | [Alt Text](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/alternative-text-images), [Color](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/use-color) | **Partial** (checks; you write) | [Alt text](alt-text.md), [Colour](colour.md) |
| **Data tables** | Explicit column/row headers and captions. | [Tables](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/tables) | **Partial** (flags; you clarify) | [Tables](tables.md) |
| **Language and text contrast** | Declared language; readable contrast. | [Color](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/use-color) | **Yes** (text and rules, not colours inside figures) | [Language](language.md), [Colour](colour.md) |
| **Videos and audio** | Edited captions, transcripts, described visuals. | [CITL Captioning](https://citl.illinois.edu/captioning) | **No** | [Videos and LMS](videos-and-lms.md) |
| **LMS / course site** | Headings, descriptive links, contrast, keyboard access. | [Canvas Guides](https://citl.illinois.edu/canvas-accessibility-guides) | **No** (except hosting outputs) | [Videos and LMS](videos-and-lms.md) |
| **Word / PowerPoint / Docs** | Native styles, reading order, built-in checkers. | [CITL Document Guides](https://citl.illinois.edu/document-accessibility-guides) | **No** | [Office and PDFs](office-and-pdfs.md) |
| **Third-party PDFs and scans** | Accessible originals or OCR and tagging. | [Manage Documents](https://digitalaccessibility.illinois.edu/getting-started/manage-your-documents) | **No** (needs `.tex`) | [Office and PDFs](office-and-pdfs.md) |
| **Platforms, notebooks, live class** | Approved tools, alternative access plans, accommodations. | [AAPs](https://access.illinois.edu/ada/digital-accessibility-policy/procurement/alternative-access-plans/) | **No** | [Tools and classroom](tools-and-classroom.md) |
