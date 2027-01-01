# An example, in every format

One short article, and everything reLaTeX makes from it. The article was written for this page. It has a figure, a table, a theorem with its
proof, numbered equations, an algorithm, footnotes and references.

```sh
relatex weighing.tex --accessible --typst --markdown
```

| Format | Open | What it is |
|---|---|---|
| The source | [weighing.tex](files/weighing.tex) | ordinary LaTeX, nothing in it is special to reLaTeX |
| The PDF of LaTeX | [weighing.pdf](files/weighing.pdf) | what every result is compared with |
| **Web page** | [html/index.html](files/html/index.html) | text that fits the window, real formulas, links both ways |
| **Accessibility report** | [html/accessibility.html](files/html/accessibility.html) | what each output reaches, and what is open |
| **EPUB** | [weighing.epub](files/weighing.epub) | for an e-book reader |
| **Tagged PDF** | [weighing-tagged.pdf](files/weighing-tagged.pdf) | the same pages, with the structure for screen readers |
| **Markdown** | [document.md](https://github.com/sarielhp/relatex/blob/main/docs/example/files/markdown/document.md) | formulas as TeX, for notes and wikis |
| **Typst** | [main.typ](files/typst/main.typ) | to go on writing in Typst |

## Side by side

<div class="pair">
<figure><img src="shots/pdf.png" alt="The first page of the PDF: the title Finding a Heavy Coin, the author, the abstract, section 1 with a tree diagram and a table, and the theorem of section 2." width="700" height="906"><figcaption>The PDF</figcaption></figure>
<figure><img src="shots/web.png" alt="The web page in a window: the same title, abstract, diagram and table, in the same order, without page breaks." width="700" height="906"><figcaption>The web page</figcaption></figure>
<figure><img src="shots/phone.png" alt="The web page on a telephone: the same text in a narrow column, with the diagram fitted to its width." width="390" height="844"><figcaption>The same web page on a telephone</figcaption></figure>
<figure><img src="shots/dark.png" alt="The theorem and its proof on the web page in dark colours." width="700" height="906"><figcaption>In the dark theme</figcaption></figure>
</div>

## What to look for

- **The formulas** are text. Select one, enlarge the page, or let a screen reader read it: “ceiling of log base 3 of n”.
- **The theorem and its proof** are marked as such. A screen reader says where each begins and ends.
- **The figure** has a description, written in the source with `alt={…}`. The page shows the drawing; a screen reader speaks the description.
- **The table** has a header row that was recognised from the rules the author drew.
- **The references** lead to their entries, and the arrow ↩ leads back.
- **The line breaks** differ from the PDF. They must: the text fits your window. The words, numbers and formulas do not differ.

## Try it yourself

[Your first conversion](../guide/first-conversion.md) makes exactly these files on your computer.
To see how a click on a word finds its place in the source, open the [click-to-source demo](../demo/sync/index.html).
