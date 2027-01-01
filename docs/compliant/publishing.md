# Publishing Accessible Outputs to Students

[All pages for instructors](README.md)

`relatex FILE.tex --accessible` produces three student-facing outputs (inside `./`, or inside `DIR/` if you passed `-o DIR`):

| Output | Path | Best for |
|---|---|---|
| **Web reading page** | `html/` folder (`html/index.html`, any chapter/front/appendix/index pages, `figs/`, `fonts/`, `preview.js`) | Screen readers, MathML navigation, mobile screens, high zoom. (`preview.js` adds hover previews; the page works without JavaScript.) |
| **E-book (EPUB 3)** | `FILE.epub` | Reading offline in an e-book program (Thorium, Apple Books). |
| **Tagged PDF** | `FILE-tagged.pdf` | Students who prefer PDF (replaces your untagged PDF). |

Give students the page [Reading the result](../guide/reading.md) with them. It says which program opens which file, which keys lead through it with a
screen reader, and what to do when formulas are silent.

## On a course website (GitHub Pages, department server, static HTML)

1. Upload the **entire `html/` directory** together—`index.html`, any split book pages (`front.html`, `contents.html`, `chapter-*.html`, `appendix-*.html`, `book-index.html`), `figs/`, `fonts/`, and `preview.js` reference one another by relative paths.
2. Link students to `html/index.html` with a clear label (for example, *"Lecture 3 Slides (Accessible HTML)"*).
3. Post `FILE.epub` and `FILE-tagged.pdf` beside it as downloads.
4. Note on `html/accessibility.html`: it lives inside `html/`. Once all claims pass, keeping it gives students a conformance summary; remove it before uploading if you prefer not to publish source filenames or line numbers from open items.

## On Canvas (or Moodle / Blackboard)

Canvas's built-in file preview restricts JavaScript and multi-file relative links, so handle the outputs differently:

1. **Upload `FILE.epub` and `FILE-tagged.pdf` directly** to Canvas Files / Modules with descriptive labels (*"Lecture 3 Slides (EPUB)"*, *"Lecture 3 Slides (Tagged PDF)"*).
2. **For the HTML reading page (recommended):** host the `html/` folder on your course website and add an **External URL** link in Canvas pointing to `html/index.html`.
3. **No external website?** Zip `html/` and expand it in Canvas Files only if your campus Canvas setup allows serving HTML pages; otherwise post both the EPUB and tagged PDF.

> **Official UIUC guidance:** [CITL Canvas Accessibility Guides](https://citl.illinois.edu/canvas-accessibility-guides) · [Websites Guide](https://digitalaccessibility.illinois.edu/guides/websites).

---
**Previous:** the [four author tasks](scope.md#the-four-things-only-you-can-supply) · **Next:** [What is covered](scope.md)
