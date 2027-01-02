# What leaves your computer

**Nothing, unless you ask for it.** A conversion runs on your own computer. It uploads no document, no figure and no statistics, and it does not
look for updates. The pages it writes load nothing from the web either: fonts, pictures and the small script for the previews lie beside them.

These are the cases where something does go over the network:

| What you do | What goes where |
|---|---|
| You run the installer | It downloads reLaTeX from GitHub, and TeX Live from a CTAN mirror if you agree. |
| You set up a model and run [`relatex alt draft`](alt-drafting.md) | The figure, its caption and the text around it go to the service you chose. reLaTeX refuses until you allow it for that paper. With a model on your own computer nothing leaves it. `relatex alt draft --drawings` describes diagrams without a model and sends nothing. |
| You ask a model to [rank or judge descriptions](alt-review.md#which-figures-need-attention-first), or to draft the meaning of formula parts | The same: only with a model you configured, and only what the page on that command says. |
| You set a browser on another computer in the [settings](configuration.md) | The finished page is opened by that browser. |
| You run `try_arxiv` | It downloads the source of the paper you name from arXiv. |
| You click a link in a finished page | Your browser opens it, as with any page. |

## Your source files

reLaTeX reads your source and never changes it. TeX runs in a sandbox: on Linux it can write only in its own work folder and has no network.
The results, and the folder `relatex/` with your descriptions, are the only things written beside your document.

## What is in the results

Before you publish a page, know what it carries:

- the text of the document, with the authors' names and e-mail addresses as printed;
- your figures, also the original PDF files of the drawings;
- your macros, in Markdown, as far as the formulas need them;
- the name of the main file, in the report.

Comments in your LaTeX source are not in the page. They would be in a [click-to-source demo](command-reference.md), which shows the source itself.

## Who makes it

reLaTeX is free software; the [source](https://github.com/sarielhp/relatex) is open. It was written by AI coding agents under the direction of its author
([how it was built](../faq/project.md#how-built)). That concerns how the program was made. The program itself does not use a model unless you set one up.
