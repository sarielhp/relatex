# The project

[FAQ index](index.md)

<a id="how-built"></a>
## 6.1 How was reLaTeX built?

By AI coding agents: Anthropic's Claude models, with smaller models on bounded jobs. The code, tests and
documentation were written by agents; the author designed the project, set the rules the agents work under,
decided the open questions and reviewed the results. The rules are what make it work. Every change passes the
same gates, every change to the conversion is checked on real papers against their PDFs by checks written
separately from the converter, and checks are never loosened to make a paper pass.

Details: [the design FAQ](design.md#how-built).

<a id="limits"></a>
## 6.2 What doesn't it do?

It needs a document that builds under LuaLaTeX without errors. It does not reproduce the PDF's page layout,
certify accessibility, or make untrusted input safe. Some constructs are converted with a reported loss.

Details: [what is not supported](design.md#not-supported) and [Why LuaLaTeX](../why-lualatex.md).

<a id="contact"></a>
## 6.3 Where do I ask questions or report bugs?

On [GitHub issues](https://github.com/sarielhp/relatex/issues). For a bug, include the smallest LaTeX file that
shows it and the message reLaTeX printed.

Details: [Troubleshooting](../guide/troubleshooting.md).
