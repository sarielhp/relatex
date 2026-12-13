# reLaTeX documentation

Every page, once. Links are relative to this file.

## Get started

- [Installing](guide/install.md): the one-line Linux installer.
- [Manual installation](guide/install-manual.md): each step by hand, build from source, and the first conversion.
- [Windows](guide/windows.md): scoop or zip, TeX Live, known limits.
- [`relatex doctor`](guide/doctor.md): check the installation, or one paper.

## For instructors

- [Walkthrough](compliant/walkthrough.md): five steps, one command.
- [Start here](compliant/README.md): what this section covers.
- [What is covered and what is not](compliant/scope.md): the checklist, with official links.
- Quickstarts: [slides](compliant/slides.md), [notes, syllabi and homeworks](compliant/notes-and-homeworks.md) ([template habits](compliant/template-habits.md)), [books](compliant/books.md).
- The four things only you can supply: [language](compliant/language.md), [descriptions of figures](compliant/alt-text.md), [tables](compliant/tables.md), [colour](compliant/colour.md).
- [Sharing with students](compliant/publishing.md).
- Outside reLaTeX: [videos and LMS](compliant/videos-and-lms.md), [Office and PDFs](compliant/office-and-pdfs.md), [classroom tools](compliant/tools-and-classroom.md).
- [Policies and links](compliant/policies.md).

## Convert

- [Converting a paper](guide/converting.md): the command, the main file, formats, exit status.
- [What reLaTeX writes](guide/outputs.md): the entries per format and the product.
- [Reruns and the cache](guide/reruns.md): caching, `--force`, `--resume`, failed conversions.
- [TeX search paths](guide/texinputs.md): `TEXINPUTS`, `BIBINPUTS`, `--hermetic`.
- [Command reference](guide/command-reference.md): other commands, `--report`, help, completion.
- [What you get](guide/features.md): every format and feature.
- [EPUB](guide/epub.md), [Tagged PDF](guide/tagged-pdf.md), [Markdown and Typst](guide/markdown-typst.md), [Books](guide/books.md), [Slides](guide/slides.md).
- [pdfLaTeX and XeLaTeX sources](guide/engines.md).
- [Configuration](guide/configuration.md): settings and environment variables.

## Click-to-source

- [Word-level SyncTeX and rlx](guide/rlx.md): viewers, `rlx` as latexmk, `relatex sync`.
- [SyncTeX with another build tool](guide/synctex-other-build.md): `relatex synctex` for a PDF latexmk or `lualatex` built.
- [Live demo](demo/sync/).

## Accessibility

- [Worked example](guide/accessible-document.md): a small paper, step by step.
- [Accessibility reference](guide/accessibility.md): the workflow: convert, lint, describe, read the claims.
- [Accessibility items](guide/accessibility-items.md): item kinds, table-header hints, colour attestation, the marked copy.
- [Accessibility checks](guide/accessibility-checks.md): the checks, and what reLaTeX does without you.
- [Figure descriptions](guide/figure-descriptions.md): the order of sources, with the pages below.
- [Descriptions in your LaTeX](guide/alt-in-latex.md): `alt=`, `\Description`, `\relatexalt`, `alt.toml`.
- [What makes a good description](guide/alt-good-descriptions.md): writing for a mathematical figure; the drafting prompt.
- [Drafting with a model](guide/alt-drafting.md): the command, the service and its key, upload approval, privacy.
- [Reviewing and accepting](guide/alt-review.md): draft, review, accept, and what the outputs show.
- [Figure descriptions: reference](guide/alt-reference.md): entry keys, commands, settings, diagnostics.

## Problems

- [Troubleshooting](guide/troubleshooting.md): by symptom: failed conversions, a wrong-looking export, Docker, logs.
- [The build stopped](guide/troubleshooting-build.md): common causes and source problems.
- [Diagnostics](guide/diagnostics.md): the levels, reading the report, what to do about the common ones.
- [Diagnostic code reference](guide/diagnostic-codes.md): every code by family.

## FAQ and background

- [FAQ](faq/index.md): questions and answers.
- [Design FAQ](faq/design.md): why it works the way it does, and how it was built.
- [Why LuaLaTeX](why-lualatex.md): the reasoning.

## For tool builders

- [How it works](guide/how-it-works.md): how the output is checked, limits, the cache, bookkeeping files, performance notes.
- [The document model](guide/document-model.md): `document.json`.
- [Tested papers](../tested-papers.txt): the arXiv papers it was tried on.
- [Guide overview](guide/index.md).
- [Source code and releases](https://github.com/sarielhp/relatex).
