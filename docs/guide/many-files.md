# Many files, Makefiles and CI

reLaTeX converts one document at a time. A few lines of shell do the rest.

## A folder of homeworks

Every document gets an output folder of its own, and a file that fails does not stop the others:

```sh
mkdir -p out
for f in hw*.tex; do
  name=$(basename "$f" .tex)
  if relatex "$f" --accessible -o "out/$name" > "out/$name.log" 2>&1
  then echo "done    $f"
  else echo "FAILED  $f  (see out/$name.log)"
  fi
done
```

If each document has its own folder (`hw01/hw01.tex`), loop over the folders: `for f in */*.tex`.

Run them one after the other, as here. Each conversion starts several LaTeX runs of its own, so two at once are rarely faster, and
many at once can fill the memory.

### On Windows, in PowerShell

```powershell
New-Item -ItemType Directory -Force out | Out-Null
foreach ($f in Get-ChildItem hw*.tex) {
  relatex $f.Name --accessible -o "out/$($f.BaseName)" *> "out/$($f.BaseName).log"
  if ($LASTEXITCODE -eq 0) { "done    $($f.Name)" } else { "FAILED  $($f.Name)" }
}
```

## Which ones still need work?

`accessibility.json` says it for programs, but it lies in the cache; the report beside each page says it for people.
This lists the documents whose web page is not claimed yet:

```sh
grep -L 'Claimed: WCAG' out/*/html/accessibility.html
```

To see every open item of all sources at once, without converting:

```sh
for f in hw*.tex; do echo "== $f"; relatex lint --accessibility . --main "$f"; done
```

## What a script can rely on

| What | Meaning |
|---|---|
| Exit status 0 | the files were written. There can still be warnings and open accessibility items. |
| Exit status 1 | the conversion failed. The first error is on the terminal. |
| Exit status 2 | a wrong option or no input. |
| `--report` | prints the whole report as JSON instead of one line, and then ends with 3 when parts of the result are unverified ([command reference](command-reference.md#reports-for-programs-and-exit-status)). |

A document that has not changed is not built again, so running the loop twice is cheap.

## In a Makefile

```make
TEX  = $(wildcard hw*.tex)
HTML = $(TEX:%.tex=out/%/html/index.html)

all: $(HTML)

out/%/html/index.html: %.tex
	relatex $< --accessible -o out/$*
```

`make` looks at the `.tex` file only. After a change in a figure or an included file, run `make -B`, or name those files behind the colon.

## On a server (continuous integration)

A conversion needs TeX Live, the tools `relatex doctor` lists, and on Linux bubblewrap, which needs a kernel that lets ordinary
users make namespaces. A plain Docker container forbids that; see [Docker](troubleshooting.md#inside-docker-tex-sandbox-is-unavailable).

What works well:

1. Install once, with `curl -fsSL https://sarielhp.github.io/relatex/install.sh | sh -s -- --yes`. TeX Live is several gigabytes, so keep
   the machine or its image; do not install it in every run.
2. Keep `~/.cache/relatex` between the runs. Unchanged documents then cost almost nothing.
3. Check `relatex doctor` first, so that a missing tool is reported as what it is.
4. Publish `out/*/html`, the EPUB and the tagged PDF as the result of the run, and keep the logs.

Use `--accessible` where a browser is installed. Without one, `--html --epub` writes the same pages, only without the measurement and
without a claim.
