# When formulas are silent

Formulas on a page made by reLaTeX are real formulas (MathML), not pictures. Every current screen reader can speak them, but some need a
setting or a newer version. Go through these in order.

## 1. Try a formula that is known to work

Open the [example page](../example/files/html/index.html) and read its first paragraph. It should sound like “One of n coins is heavier than the others.
We show that the ceiling of log base 3 of n weighings …”. The exact words depend on your reader.

- It speaks here, but not in your document: the document may hold a picture of a formula, or was not made by reLaTeX. Tell its author.
- It is silent here too: go on.

## 2. Your reader and browser

| Reader | What it needs |
|---|---|
| NVDA 2026.1 or newer | Nothing. It brings its own math voice. |
| NVDA 2025 and older | The add-on **MathCAT**, from the add-on store in the NVDA menu. |
| JAWS 2026 | Nothing. |
| JAWS 2025 and older | It reads formulas in Chrome, Edge and Firefox. If not, update it. |
| VoiceOver on a Mac, iPhone or iPad | Nothing, in Safari. Other browsers on a Mac pass less of the formula on. |
| Orca on Linux | It speaks formulas in Firefox, in a simpler way than the others. |
| TalkBack on Android | We have not tested it. If it is silent, use a computer. |

Use a browser from the last year. Old ones drop parts of a formula.

## 3. In an EPUB

Not every e-book program passes formulas on to the screen reader. Thorium Reader on Windows does. If yours is silent, open
the web page instead: it is the same text.

## 4. In a PDF

Formulas in a tagged PDF made by reLaTeX hold their MathML, as PDF/UA-2 asks. Few PDF programs hand it to the reader yet. Firefox and Foxit
do; others read a plain sentence in its place, or the single letters. If formulas matter to you, take the web page or the EPUB.

## 5. It speaks, but badly

- **Too fast, or in the wrong braille code:** these are settings of the reader. In NVDA: Preferences, Settings, Math.
- **A symbol has a wrong name:** the same sign can mean different things, and the document has to say which. Tell the author which formula it is;
  reLaTeX lets them [give a meaning to their own macros](accessibility-checks.md#what-relatex-does-without-you).
