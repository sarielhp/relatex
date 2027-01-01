# Your first conversion

Ten minutes, with a small paper that is known to work. When it works, use your own.

## 1. Check the installation

```sh
relatex doctor
```

The last line should be `Ready.` If it is not, [`relatex doctor`](doctor.md) explains each line and how to install what is missing.
Not installed yet? [Linux](install.md), [Windows](windows.md), [by hand](install-manual.md).

## 2. Get the example

Make an empty folder and save [weighing.tex](../example/files/weighing.tex) in it. In a terminal:

```sh
mkdir coins
cd coins
curl -O https://sarielhp.github.io/relatex/example/files/weighing.tex
```

It is a page and a half with a figure, a table, a theorem with its proof, an algorithm, footnotes and references.

## 3. Convert it

```sh
relatex weighing.tex --accessible
```

This takes about half a minute; the very first time longer. At the end it prints one line that begins `Conversion succeeded:`.
A count of warnings in that line is normal. The folder now holds:

| File | What it is |
|---|---|
| `html/index.html` | the web page |
| `html/accessibility.html` | the report: what each output reaches, and what is still open |
| `weighing.epub` | the e-book |
| `weighing-tagged.pdf` | your PDF with the structure screen readers need |

Your `.tex` file is not changed.

## 4. Look at the result

Open `html/index.html` in a browser. Make the window narrow: the text reflows. Click a reference, then the arrow ↩ that leads back.
Then open `html/accessibility.html`. For this paper all three outputs are **Claimed** and nothing is open, because its source
already names its language and describes its figure.

The finished files are also [on this site](../example/index.md), to compare yours with.

## 5. See what an open item looks like

In `weighing.tex`, delete the three lines of the figure's description, from `alt={A tree of` to `each coin.},`. Convert again. The report now says that a figure has no description, names
its line in your source, and the web page is no longer claimed. That is what most papers look like the first time.
[Figure descriptions](figure-descriptions.md) shows the ways to write one.

## 6. Your own document

Go to the folder of your document and run the same command with its main file. Then:

- It stopped with an error: [The build stopped](troubleshooting-build.md). First make sure `lualatex yourfile.tex` runs without errors.
- It worked and the report lists items: for course material follow the [walkthrough](../compliant/walkthrough.md), for a paper the
  [worked example](accessible-document.md).
- You only want a web page, or only Typst: [name the format](converting.md), such as `relatex paper.tex --html`.
- You have thirty files: [many files](many-files.md).
