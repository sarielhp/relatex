[Walkthrough](walkthrough.md) · **Overview** · [Author Tasks](author-tasks.md) · [Publishing](publishing.md) · [Outside Scope](outside-relatex.md) · [Reference Manual](../guide/index.md)

# Course Accessibility Compliance with reLaTeX

This directory is a short, task-focused guide to making university course materials accessible: what appears to be required across a whole course, which parts `relatex` handles, and which parts are outside its scope.

> **Authority note:** This guide reflects our current understanding of [ADA Title II](https://www.ada.gov/resources/2024-03-08-web-rule/) and [WCAG 2.1](https://www.w3.org/TR/WCAG21/) / [WCAG 2.2](https://www.w3.org/TR/WCAG22/) Level AA. It is **not** official legal or institutional policy—always confirm exact rules with your campus office. At UIUC, see the [UIUC Digital Accessibility Policy](https://access.illinois.edu/ada/digital-accessibility-policy/), [Minimum Digital Accessibility Standards](https://access.illinois.edu/ada/digital-accessibility-policy/minimum-standards/), [CITL: Make Your Course Accessible](https://citl.illinois.edu/make-your-course-accessible), and [Digital Accessibility at Illinois](https://digitalaccessibility.illinois.edu/).

## Start here

- **Just tell me what to do:** [**Step-by-Step Walkthrough**](walkthrough.md) (5 steps, one conversion command, no option dumps)
- **Format quickstarts:** [Beamer slides](slides.md) · [Notes, syllabi, homeworks & exams](notes-and-homeworks.md) · [Books & course notes](books.md)
- **The 4 most common author tasks:** [Overview](author-tasks.md) → [Language](language.md) · [Figure alt text](alt-text.md) · [Table headers](tables.md) · [Colour captions](colour.md)
- **Sharing outputs:** [Publishing to Canvas or a course site](publishing.md)
- **Outside `relatex`:** [Overview](outside-relatex.md) → [Videos & LMS](videos-and-lms.md) · [Office docs & PDFs](office-and-pdfs.md) · [Tools & live class](tools-and-classroom.md)

## Full course checklist: in scope vs. outside `relatex`

| Course area | What generally appears to be needed | Official UIUC page | `relatex`? | Page |
|---|---|---|---|---|
| **Syllabus & policies** | Real headings, language, real tables, contrast, clear links. | [Documents](https://digitalaccessibility.illinois.edu/guides/documents), [Headings](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/headings) | **Yes** (if LaTeX) | [Notes & Homeworks](notes-and-homeworks.md) |
| **Lecture notes & handouts** | Reflowable reading view, heading tree, accessible math, contrast ≥ 4.5:1. | [Make Your Course Accessible](https://citl.illinois.edu/make-your-course-accessible) | **Yes** (if LaTeX) | [Notes & Homeworks](notes-and-homeworks.md) |
| **Lecture slides** | Reading order, one heading per frame, alt text, accessible math. | [CITL Document Guides](https://citl.illinois.edu/document-accessibility-guides) | **Yes** (Beamer only) | [Beamer Slides](slides.md) |
| **Textbook / multi-chapter notes** | Chapter files, table of contents, working links and index. | [Documents](https://digitalaccessibility.illinois.edu/guides/documents) | **Yes** (`\chapter`) | [Books](books.md) |
| **Homeworks, exams & solutions** | Structured problems, accessible math, tables, figure alt text. | [CITL Math Guide](https://citl.illinois.edu/math-accessibility-guide) | **Yes** (if LaTeX) | [Notes & Homeworks](notes-and-homeworks.md) |
| **Math & formulas** | Screen-reader navigable MathML, not equation images. | [CITL Math Guide](https://citl.illinois.edu/math-accessibility-guide) | **Yes** (automatic) | [Walkthrough](walkthrough.md) |
| **Figures, plots & charts** | Concise alt text; colour never the sole signal; good internal figure contrast. | [Alt Text](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/alternative-text-images), [Color](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/use-color) | **Partial** (checks; you write/verify) | [Alt Text](alt-text.md), [Colour](colour.md) |
| **Data tables** | Explicit column/row headers and captions. | [Tables](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/tables) | **Partial** (infers/flags; you clarify) | [Tables](tables.md) |
| **Language & text contrast** | Declared language; 4.5:1 text / 3:1 rule contrast. | [Color](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/use-color), [WCAG](https://digitalaccessibility.illinois.edu/resources/wcag-principles-and-guidelines) | **Yes** (checks & adjusts text/rule ink, not colours inside figures) | [Language](language.md), [Colour](colour.md) |
| **Videos & audio** | Edited closed captions, transcripts, described visuals. | [CITL Captioning](https://citl.illinois.edu/captioning), [Audio/Video](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/audio-and-video) | **No** | [Videos & LMS](videos-and-lms.md) |
| **LMS / course site** | Headings, descriptive links, contrast, keyboard access. | [Canvas Guides](https://citl.illinois.edu/canvas-accessibility-guides), [Websites](https://digitalaccessibility.illinois.edu/guides/websites) | **No** (except hosting outputs) | [Videos & LMS](videos-and-lms.md) |
| **Word / PowerPoint / Docs** | Native styles, reading order, built-in checkers, tagged export. | [CITL Document Guides](https://citl.illinois.edu/document-accessibility-guides) | **No** | [Office & PDFs](office-and-pdfs.md) |
| **Third-party PDFs & scans** | Accessible originals or OCR + tagging; never image-only scans. | [Manage Documents](https://digitalaccessibility.illinois.edu/getting-started/manage-your-documents) | **No** (needs `.tex`) | [Office & PDFs](office-and-pdfs.md) |
| **Platforms, notebooks & live class** | Approved tools / Alternative Access Plans, mic, DRES accommodations. | [AAPs](https://access.illinois.edu/ada/digital-accessibility-policy/procurement/alternative-access-plans/), [DRES](https://dres.illinois.edu/) | **No** | [Tools & Classroom](tools-and-classroom.md) |

**What `relatex FILE.tex --accessible` checks:** automated HTML checks (WCAG 2.2 AA via Chromium + axe-core), tagged PDF/UA-2 validation (via veraPDF), and [EPUB Accessibility 1.1](https://www.w3.org/TR/epub-a11y-11/) metadata derived from the HTML pass (run EPUBCheck and DAISY Ace manually if you want independent EPUB package verification). Automated checks verify structure and required author inputs, not whether an alt description is pedagogically accurate—only the instructor can judge that.

---
**Next:** [Step-by-Step Walkthrough](walkthrough.md) · **Detailed options:** [Reference Manual](../guide/index.md)
