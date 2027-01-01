# Glossary

The words these pages use, in plain terms.

**Alt text, description:** a few sentences that say what a figure shows, for people who do not see it. A screen reader speaks them.

**Attempt:** one run of a conversion, with its logs, kept in the cache. The run report names it.

**axe-core:** a free program that tests web pages for common accessibility faults. reLaTeX runs it on the finished page.

**Beamer:** the LaTeX class for slides.

**Cache:** the folder `~/.cache/relatex/`, where finished steps are kept so that the next conversion is faster.

**Claim:** a statement in the report, and inside the files, that an output meets a standard. reLaTeX writes it only when every check passed.
It is the result of automatic checks, not a certificate.

**Diagnostic:** a message about something reLaTeX could not do fully, with a code such as `figure.missing`, a level and a place.

**EPUB:** the format of e-books. A web page with its pictures, packed in one file.

**LuaLaTeX:** the LaTeX program reLaTeX uses. It builds the same documents as pdfLaTeX, with very few exceptions.

**MathCAT:** the free program that turns formulas into speech and braille. NVDA and JAWS use it.

**MathML:** the way to write a formula in a web page as a formula, not as a picture. Browsers draw it and screen readers speak it.

**Model:** an artificial-intelligence service that can draft a description of a figure. reLaTeX has none of its own.

**Ordinary PDF:** the PDF that LaTeX makes from your document without reLaTeX. It is what the results are compared with.

**PDF/UA-2:** the standard for accessible PDF files. “UA” stands for universal accessibility.

**Product:** everything one conversion made, kept in the cache. What you asked for is copied beside your document.

**Report:** `accessibility.html`, for people, about accessibility; or `run.json`, for programs, about the whole conversion.

**Screen reader:** a program that speaks what is on the screen or shows it in braille: NVDA and JAWS on Windows, VoiceOver on Apple devices,
Orca on Linux, TalkBack on Android.

**Sidecar, `alt.toml`:** the file `relatex/alt.toml` beside your document, which holds descriptions of figures when you do not want them in the LaTeX source.

**SyncTeX:** the connection between a place in the PDF and a place in the source. Editors use it to jump from one to the other.

**Tagged PDF:** a PDF that also holds its structure: what is a heading, a table, a formula, and in which order to read.

**Typst:** a newer program for writing documents, with its own language. reLaTeX can write it.

**veraPDF:** the free program that checks a PDF against PDF/UA.

**WCAG 2.2 Level AA:** the rules for accessible web pages that most laws and universities ask for.
