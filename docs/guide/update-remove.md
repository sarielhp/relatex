# Update and remove

## Which version do I have?

```sh
relatex --version
```

The newest is at the top of the [list of releases](https://github.com/sarielhp/relatex/releases), and [What is new](../whats-new.md) says what changed.

## Update

Run the installer again. It sees what is there, downloads the newest release, checks it and replaces the programs:

```sh
curl -fsSL https://sarielhp.github.io/relatex/install.sh | sh
```

On Windows, `scoop update relatex` if you installed it with scoop; otherwise unpack the new ZIP file over the old folder ([Windows](windows.md)).
If you built it from source, `git pull` and `make` again ([by hand](install-manual.md)).

Results you have already made are not touched. Convert a document again to get what a new version does better.
Your settings and your figure descriptions are kept.

## Remove

reLaTeX keeps its files in a few places. Look at what is in them before you delete them.

| Place | What is there |
|---|---|
| `~/.local/bin/relatex`, `~/.local/bin/rlx`, `~/.local/bin/try_arxiv` (and `relatex-ui` if it is there) | the programs |
| `~/.cache/relatex/` | work that can be made again: finished steps and logs of each document. It can be several gigabytes. |
| `~/.config/relatex/` | your settings |
| `~/.texlive/` | TeX Live, only if the installer put it there. Keep it if you use it for your own LaTeX work. |
| a folder `relatex/` beside a paper | your figure descriptions (`alt.toml`) and the paper's settings. This is your own work: keep it. |

On Windows the cache is `%LOCALAPPDATA%\relatex` and the settings are in `%APPDATA%\relatex`.

If you installed tab completion or the manual page, take them out first: `relatex completion uninstall`.

## The cache is too big

Deleting `~/.cache/relatex/p/` is safe while no conversion runs. The next conversion of each document then starts from the beginning.
