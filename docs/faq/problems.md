# Problems

[FAQ index](index.md)

<a id="failed"></a>
## 5.1 The conversion failed. What now?

Read the last lines. They name the step that failed, the message, the place in your source where it stopped,
and a folder with the logs. Run `relatex doctor paper.tex` to check for missing TeX packages. Your paper must
build under LuaLaTeX without errors; fix those first. If several `.tex` files could be the main one, name it
with `--main`.

Details: [Troubleshooting](../guide/troubleshooting.md).

<a id="wrong-output"></a>
## 5.2 Something is missing or wrong in the output. How do I report it?

First check the report: reLaTeX lists what it could not reproduce, and the guide explains common cases. If it
is a real bug, open an issue with the smallest LaTeX file that shows it, what you expected, and what you got.
Do not post a document you may not share.

Details: [Troubleshooting](../guide/troubleshooting.md#the-export-looks-wrong) and
[issues](https://github.com/sarielhp/relatex/issues).

<a id="untrusted"></a>
## 5.3 Is it safe to convert a document I didn't write?

Not fully. TeX can run code and read files. On Linux the build runs in a sandbox with no network and sees only
the paper and the TeX installation, but this limits accidents; it does not make hostile input safe. On Windows
only TeX's own file limits apply. Convert sources you trust.

Details: [Windows](../guide/windows.md) and [the design FAQ](design.md#trusted-sources).
