# reLaTeX

![License: GPL-3.0+](https://img.shields.io/badge/license-GPL--3.0%2B-blue)

reLaTeX turns your unchanged LaTeX source into accessible web pages and other formats, by recording what TeX actually typesets.

## What you get

- An accessible HTML page with real math (MathML), and an EPUB 3 book.
- A tagged PDF made from your own PDF, checked against PDF/UA-2.
- Markdown, Typst and a JSON model of the document.
- Click-to-source: a click on a word in the PDF finds that word in your LaTeX, and back.
- A report of what is still open for you to fix, such as a missing figure description.

After conversion, run `relatex alt rank --html` to find the figures that need attention.
See [reviewing figure descriptions](docs/guide/alt-review.md#which-figures-need-attention-first).

**[Documentation and examples](https://sarielhp.github.io/relatex/)** · [a converted paper](https://sarielhp.github.io/relatex/example/) ·
[click-to-source demo](https://sarielhp.github.io/relatex/demo/sync/) · [what is new](https://sarielhp.github.io/relatex/whats-new.html)

## Try it

On Linux, one line installs everything (see [installing](docs/guide/install.md) for what it does):

```sh
curl -fsSL https://sarielhp.github.io/relatex/install.sh | sh
```

Then check the setup and convert a paper:

```sh
relatex doctor
relatex FILE.tex --accessible
```

The second command writes the HTML page (`html/`), an EPUB, the tagged PDF and
`html/accessibility.html`, a report of what each output reaches and what is open.

## Who is it for

- **Instructors** making course material accessible: the [walkthrough](docs/compliant/walkthrough.md).
- **Authors** converting a paper: [your first conversion](docs/guide/first-conversion.md).
- **Readers** of a converted page: [reading the result](docs/guide/reading.md), also with a screen reader.
- **Editor users** who want click-to-source: [rlx and SyncTeX](docs/guide/rlx.md).

## If it fails

See [troubleshooting](docs/guide/troubleshooting.md). More: [all documentation](docs/index.md),
the [FAQ](docs/faq/index.md), and [GitHub issues](https://github.com/sarielhp/relatex/issues).

## License

GPL-3.0+; the files in `tex/` and `extensions/` are LPPL-1.3c. Details are in `REUSE.toml` and `LICENSES/`.
