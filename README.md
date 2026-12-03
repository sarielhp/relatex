# reLaTeX

**reLaTeX** runs your unchanged LaTeX source through LuaLaTeX (with a compatibility layer for most `pdflatex` documents), records what TeX actually typesets, and exports faithful **accessible HTML, EPUB 3, Tagged PDF (PDF/UA-2), Markdown, Typst, JSON**, and **word-level SyncTeX** (`rlx`). Because every export comes from what TeX typeset, it says what your PDF says.

*Status: `0.2.x` (Linux primary; experimental [Windows](docs/guide/windows.md) & macOS builds).*

## Start here — Course Accessibility

```sh
relatex FILE.tex --accessible
```

- [**Step-by-Step Walkthrough for Instructors**](docs/compliant/walkthrough.md) — plain 5-step workflow, one command, no option lists
- [**Course Accessibility Compliance**](docs/compliant/README.md) — full checklist of what `relatex` covers vs. outside scope (with official UIUC/ADA links)
- **Quickstarts:** [Beamer Slides](docs/compliant/slides.md) · [Notes, Syllabi & Homeworks](docs/compliant/notes-and-homeworks.md) · [Books & Course Notes](docs/compliant/books.md) · [The 4 Author Tasks](docs/compliant/author-tasks.md) · [Publishing](docs/compliant/publishing.md) · [Outside Scope](docs/compliant/outside-relatex.md)

## Install & Reference Manual

- **Setup:** [Installing reLaTeX](docs/guide/install.md) · [pdfLaTeX & XeLaTeX Sources](docs/guide/engines.md) · [Windows](docs/guide/windows.md) · [Troubleshooting](docs/guide/troubleshooting.md)
- **Formats & Tools:** [All Features](docs/guide/features.md) · [Converting](docs/guide/converting.md) · [EPUB 3](docs/guide/epub.md) · [Tagged PDF](docs/guide/tagged-pdf.md) · [Markdown & Typst](docs/guide/markdown-typst.md) · [Books](docs/guide/books.md) · [Slides](docs/guide/slides.md) · [JSON Model](docs/guide/document-model.md)
- **Word-Level SyncTeX:** [`rlx` & SyncTeX](docs/guide/rlx.md) · [Click-to-Source Browser Demo](https://sarielhp.github.io/relatex/demo/sync/)
- **Reference:** [Full Reference Manual](docs/guide/index.md) · [Accessibility Reference](docs/guide/accessibility.md) · [Worked Accessibility Example](docs/guide/accessible-document.md) · [Diagnostics](docs/guide/diagnostics.md) · [Configuration](docs/guide/configuration.md)

## About, Issues & License

- **Background:** [Design FAQ](docs/design-faq.md) ([How reLaTeX was built](docs/design-faq.md#how-built)) · [Why LuaLaTeX](docs/why-lualatex.md) · [Tested arXiv Papers](tested-papers.txt)
- **Feedback:** Report bugs or ask questions via [GitHub Issues](https://github.com/sarielhp/relatex/issues) (one commit per release; developed privately and published here on release).
- **License:** [GPL-3.0+](LICENSE); `tex/` under [LPPL-1.3c](LICENSES/LPPL-1.3c.txt); third-party notices in [REUSE.toml](REUSE.toml) and `LICENSES/`.
