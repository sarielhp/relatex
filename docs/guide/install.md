# Installing relatex

This page is for Linux. On Windows go to [reLaTeX on Windows](windows.md), on a Mac to [macOS](install-manual.md#macos).

One line installs everything:

```sh
curl -fsSL https://sarielhp.github.io/relatex/install.sh | sh
```

It asks before it changes anything. Read the [installer script](https://sarielhp.github.io/relatex/install.sh) first if you like; it is short.

## What the installer does

- **Checks your system.** It needs Linux on x86-64 or AArch64, `tar`, `sha256sum`, and `curl` or `wget`. On Windows or macOS it points you to the right page instead.
- **Installs the system tools** (bubblewrap, MuPDF, Poppler, qpdf) with your package manager, in one `sudo` call, after you agree. Debian, Ubuntu, Linux Mint, Fedora and Arch are supported; on other distributions it lists what you need.
- **Provides TeX Live.** The packaged TeX Live (on Debian and Ubuntu `texlive-full`; several GB) is used when it is new enough: Debian 13 or later, Ubuntu 25.10 or later, Arch, and Fedora with TeX Live 2025 or later. On an older system it offers to install upstream TeX Live in `~/.texlive` instead: no sudo, about 8 GB of disk and 30 to 60 minutes. The default answer is no. If you decline, it prints the command to run later.
- **Installs relatex.** It downloads the latest release, checks its SHA-256 sum, and puts `relatex`, `relatex-ui`, `rlx` and `try_arxiv` in `~/.local/bin`.
- **Checks the result** with `relatex doctor` and prints the next steps.

For accessible outputs you need two more programs, which the installer does not bring: a browser (Chromium or Chrome), which measures
the page, and veraPDF, which checks the tagged PDF. [`relatex doctor`](doctor.md) says how to get them. Without them reLaTeX writes the same
files but claims nothing for them.

## Options

Pass them after `sh -s --`, for example `curl -fsSL https://sarielhp.github.io/relatex/install.sh | sh -s -- --yes`.

| Option | Effect |
|---|---|
| `--yes` | Accept every default answer. |
| `--no-tex` | Skip TeX Live. |
| `--tex-only` | Only install upstream TeX Live into `~/.texlive`. |
| `--prefix DIR` | Install the programs into `DIR` instead of `~/.local/bin`. |
| `--help` | Show the options. |

Run the script again at any time: finished steps are skipped, and an interrupted upstream TeX Live install restarts from the beginning.

## Check and convert

```sh
relatex doctor
relatex FILE.tex --accessible
```

[`relatex doctor`](doctor.md) explains each line of its report. No document at hand? [Your first conversion](first-conversion.md) uses an example.

## Other ways

[Manual installation](install-manual.md) covers each step by hand, building from source, the EPS and engine notes, and macOS. For Windows, see [Windows installation and paths](windows.md). In Docker, read the [note in troubleshooting](troubleshooting.md#inside-docker-tex-sandbox-is-unavailable).
