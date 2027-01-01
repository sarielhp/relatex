# reLaTeX guide

This guide covers the commands, outputs and settings of reLaTeX for everyone who runs it.
If you teach a course and want a plain step-by-step path, start with the
[walkthrough for instructors](../compliant/walkthrough.md) instead.

## The five common tasks

1. **Install it and check the setup.** [Installing](install.md), then [`relatex doctor`](doctor.md) and [your first conversion](first-conversion.md).
2. **Convert a paper.** [Converting a paper](converting.md): the command, the main file, the formats; then [what it writes](outputs.md), [reruns and the cache](reruns.md), [TeX search paths](texinputs.md) and the [command reference](command-reference.md).
3. **Make the result accessible.** [A worked accessible document](accessible-document.md), then
   [Accessibility](accessibility.md) for the workflow ([items](accessibility-items.md), [checks](accessibility-checks.md)), and [Figure descriptions](figure-descriptions.md).
4. **Click from the PDF to your source.** [Word-level SyncTeX and rlx](rlx.md), or [SyncTeX with another build tool](synctex-other-build.md).
5. **Fix a failed conversion.** [Troubleshooting](troubleshooting.md) (by symptom; [the build stopped](troubleshooting-build.md)), then [Diagnostics](diagnostics.md) and the [code reference](diagnostic-codes.md).

## Other pages

- A window instead of a terminal: [`relatex-ui`](../compliant/walkthrough.md#steps-1-to-4-in-a-browser-window).
- What reLaTeX writes: [features](features.md) (every format and feature), [EPUB](epub.md),
  [Tagged PDF](tagged-pdf.md), [Markdown and Typst](markdown-typst.md), [Books](books.md), [Slides](slides.md).
- Settings: [Configuration](configuration.md). Sources for other engines: [pdfLaTeX and XeLaTeX](engines.md).
- Platforms: [Windows](windows.md). [Update and remove](update-remove.md). [Many files, Makefiles and CI](many-files.md).
- For the people who get the result: [reading it](reading.md), and [when formulas are silent](reading-formulas.md).
- [What leaves your computer](privacy.md), and a [glossary](glossary.md).
- For tool builders: [How it works](how-it-works.md) and [the document model](document-model.md).
