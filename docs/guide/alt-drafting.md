# Drafting figure descriptions with a model

A model can draft the descriptions for you to review; reLaTeX has no model of its own and runs a command you
choose. Nothing leaves your machine until you set that command up and approve it for a paper. After setup,
[Reviewing and accepting](alt-review.md) shows how to draft and check the results. [Which model?](alt-models.md) compares seventeen of them.

## Setting up a drafting command

reLaTeX delegates figure drafting to an external command. It runs a **command you choose** once per
figure: a script that calls a vision model (Claude, a self-hosted model, anything) and prints the
description. You set it in your *global* configuration, `~/.config/relatex/config.jsonc`:

```jsonc
{
  "alt_text": {
    "command": ["~/bin/describe-figure"],   // the program, then any arguments
    "uploads": true,                        // it sends figures to another machine
    "model": "my-vision-model",             // the name the drafts record
    "timeout_seconds": 120                  // per figure
  }
}
```

A paper's own `relatex/config.jsonc` may not set `alt_text`: a paper you received from someone else
must not be able to run a program on your machine, or declare a command local.

### The service's settings and its key

A command that talks to an OpenAI-style chat endpoint (such as a LiteLLM proxy) can take its
settings from reLaTeX's configuration instead of its own:

```jsonc
  "alt_text": {
    "command": ["describe-figure"],
    "uploads": true,
    "endpoint": "https://example.org/v1/chat/completions",
    "models": ["vision-model", "backup-model"],
    "key_file": "~/.config/describe-figure/api-key"
  }
```

reLaTeX hands them to the command as `RELATEX_DESCRIBER_ENDPOINT`, `RELATEX_DESCRIBER_MODELS`
(comma-separated) and `RELATEX_DESCRIBER_KEY_FILE` (the path, `~` expanded); a setting left out
sets no variable. `model`, the name drafts record, defaults to the first of `models`, then to the command's file name; a command that
writes the answering model to `RELATEX_DESCRIBER_MODEL_FILE` has that name recorded, including
when it used a fallback.

**Without a command of your own.** Leave `command` out and set `endpoint`, `models` and `key_file`: reLaTeX then calls the service
itself (`relatex alt describe`). It reads the key from that file, or from `LITELLM_KEY`, and sends it to this service only.

The command controls retries and fallback. For example, an adapter can retry an empty or cut-off
answer with a larger token budget and lower reasoning effort before trying the next model.

The key lives in its own file, not in the configuration, so the configuration can be copied,
shared or committed with your dotfiles without giving the key away. `relatex alt draft` refuses
to run when the key file is missing or its permissions are too broad. On Unix, use owner-only access,
for example `chmod 600 ~/.config/describe-figure/api-key`. On Windows, reLaTeX checks the file's
access control list. reLaTeX passes the path. The command reads the key itself and should avoid
printing it.

### What the command receives

For each figure, reLaTeX runs the command with:

- **the figure as its last argument**: a PNG or JPEG as you included it; a PDF figure rendered to
  PNG at up to 200 dpi and up to 2,000 pixels on the long side. `pdftocairo` uses its page and
  supported crop box. If rendering fails the command gets the PDF. An SVG is passed as it is.
- **the prompt on its standard input**: instructions for a good description (below), the
  figure's caption, up to three citing blocks (`Figure~\ref{…}`, with windows capped at 1,200
  characters and the number of the reference marked, `→1←`), or the paragraph before an uncaptioned figure,
  which picture of its figure this is, when that is known (the subcaption printed with it and its place
  among the figure's pictures; for a view of an Ipe file, the view, its layers and labels),
  the document's language, and for a vector PDF figure its geometry ("Geometry of the figure": groups,
  paths, marks and labels read from its embedded Ipe source or a trace of the PDF, the output of
  `relatex alt geometry NAME`; for a PNG or JPEG figure, or a PDF that is one bitmap, the text OCR
  read in it, horizontal and, from passes on the picture turned a quarter each way, vertical: set bottom
  to top or top to bottom);
- **the same parts in the environment**, for a command that builds its own prompt:

  | Variable | Value |
  |---|---|
  | `RELATEX_FIGURE` | the figure file (also the last argument) |
  | `RELATEX_FIGURE_TYPE` | its MIME type: `image/png`, `image/jpeg`, `application/pdf`, `image/svg+xml` |
  | `RELATEX_FIGURE_NAME` | the figure's name in `relatex/alt.toml` |
  | `RELATEX_CAPTION` | the caption, with formulas as `$TeX$` |
  | `RELATEX_CONTEXT` | the text around the references, joined with empty lines |
  | `RELATEX_FIGURE_GEOMETRY` | a file with the figure's geometry (text form), empty for a raster figure |
  | `RELATEX_LANGUAGE` | the document's language tag (`en`, `de`, …) |
  | `RELATEX_PROMPT_VERSION` | `relatex-alt-13` |
  | `RELATEX_DESCRIBER_MODEL_FILE` | a file (not yet there) where the command may write the name of the model that answered, on one line; the draft records it as `model` |

The command runs in a temporary directory with your environment, including any API key variables.
The first paragraph on standard output is the alternative. reLaTeX collapses white space.
The remaining paragraphs before `Details:` together form `long`.
The paragraph starting `Details:` and all later paragraphs form `details`. If those follow the
alternative directly, they become `long`. If the command fails, prints nothing or times out,
reLaTeX reports the figure and the last line of standard error. It continues with other figures.

### A sample: Claude through curl

This script sends the figure and the prompt to the Claude API and prints the answer. It needs
`curl`, `jq` and `base64`. Set `ANTHROPIC_API_KEY`, `ANTHROPIC_MODEL` to an image-capable
model your account supports, and `ANTHROPIC_API_VERSION` to the API version you use. Save it as
`~/bin/describe-figure` and make it executable (`chmod +x`).

```sh
#!/bin/sh
# describe-figure: print a text alternative for one figure, drafted by Claude.
# relatex runs it as: describe-figure FIGURE, with the prompt on standard input.
set -eu
figure=$1
case "$RELATEX_FIGURE_TYPE" in
  image/png|image/jpeg) ;;
  *) echo "describe-figure: cannot send $RELATEX_FIGURE_TYPE" >&2; exit 2 ;;
esac
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cat > "$work/prompt.txt"
base64 < "$figure" | tr -d '\n' > "$work/image.b64"
jq -n --rawfile prompt "$work/prompt.txt" --rawfile image "$work/image.b64" \
      --arg type "$RELATEX_FIGURE_TYPE" --arg model "$ANTHROPIC_MODEL" '{
  model: $model,
  max_tokens: 1024,
  output_config: {effort: "low"},
  messages: [{role: "user", content: [
    {type: "image", source: {type: "base64", media_type: $type, data: $image}},
    {type: "text", text: $prompt}
  ]}]
}' > "$work/request.json"
curl -sS --fail-with-body https://api.anthropic.com/v1/messages \
  -H "x-api-key: $ANTHROPIC_API_KEY" \
  -H "anthropic-version: $ANTHROPIC_API_VERSION" \
  -H "content-type: application/json" \
  --data-binary @"$work/request.json" > "$work/response.json" ||
  { cat "$work/response.json" >&2; exit 1; }
if [ "$(jq -r .stop_reason "$work/response.json")" = refusal ]; then
  echo "describe-figure: the model declined this figure" >&2; exit 1
fi
jq -r '[.content[] | select(.type == "text") | .text] | join("\n\n")' "$work/response.json"
```

Notes on the sample:

- Choose an image-capable model based on the figures and your service's pricing. Set
  `alt_text.model` to the same name so the drafts record it.
- `effort: "low"` requests less reasoning. Adjust or remove `output_config` if the selected model
  expects different options.
- The answer may hold several content blocks; the script prints only the text ones and keeps paragraph breaks.
- The figure is sent to Anthropic: keep `"uploads": true` (see [Privacy](#privacy)).

### A local model

Any program that prints a description works: a script calling a model on your own machine or
your department's server (an OpenAI-compatible endpoint, `llama.cpp`, Ollama). If the figures
never leave machines you trust, set `"uploads": false`, and reLaTeX will not ask for approval.

## Diagrams without a model

`relatex alt draft --drawings` describes diagrams without a model: commutative diagrams (`tikz-cd`,
`xy-pic`) and TikZ pictures whose named nodes are joined by arrows or lines. reLaTeX runs LaTeX
on a copy of the paper as you last converted it, with a small module of its own, which reports each object, arrow and label of
these pictures. From this report it writes sentences:

> A diagram of 3 objects, joined by 2 arrows and 2 lines: a; b; γ.

The longer text names every arrow, with its label, its ends, and its colour or line where these tell
arrows apart. Each text is a draft for your review, like a model's; its `model` is `relatex (no AI)`.
Read it on the review page, correct it where needed (the text says what is drawn, not why), and
accept it before you convert again. Nothing is sent anywhere, and no command or approval is needed.

Only a picture that is understood completely gets a draft. Every other figure is listed as
`not described` with the reason: an image file, a plot, a picture drawn from plain coordinates, a
node that holds another picture, several pictures in one figure. After an edit, convert the paper
again first: the descriptions are of the converted paper. The module runs only with this command;
conversions do not load it.

To combine both ways, set `alt_text.drawings_first` to `true` in your configuration: `relatex alt
draft` then describes the diagrams itself and sends only the other figures to your command.

## Approval: sending figures off your machine

Sending a figure to a model service publishes it to that service: an unpublished result, a
co-author's drawing, or data under an agreement may not be yours alone to send. So while
`alt_text.uploads` is `true` (the default), `relatex alt draft` refuses until you approve it for
the paper:

```text
relatex: error: The drafting command sends figures off this machine (alt_text.uploads is true), each with
its caption, the text around its references and, for a vector figure, its geometry and label text. Approve it once for this paper with relatex alt draft --allow-upload (recorded in relatex/alt.toml),
or set alt_text.uploads to false for a local command
```

`relatex alt draft --allow-upload` records your approval at the top of `relatex/alt.toml`, with
the date and the command's name, and drafts:

```toml
[approval]
# You approved sending this paper's figures to the drafting command's service.
upload = true
approved = "2026-10-30"
command = "describe-figure"
```

From then on `relatex alt draft` sends this paper's figures without asking. The approval belongs
to the paper (another paper asks again); to withdraw it, delete the `[approval]` table or set
`upload = false`.

## Privacy

- **Nothing leaves your machine by default.** There is no drafting command until you configure
  one, and an uploading command needs your approval per paper.
- **What the command receives.** The figure, its caption, nearby citing text and the document's
  language. It can also receive panel information, vector geometry and OCR text. Drafting can
  resend a figure when you request `--redraft`.
- **Where it goes** is decided by your command alone. With the sample above, to Anthropic under
  your API account's terms; with a self-hosted model, nowhere outside your network.
- **Your key.** A command of your own reads its key itself; reLaTeX never sees it. When reLaTeX calls the service for you, it reads
  the key from the file you named, sends it to that service, and neither stores nor logs it.
- **Unpublished work.** Before approving, consider whether the figures are yours to send:
  co-authors' material, data under a use agreement, a submission under double-blind review.
  When in doubt, use a local model or write the descriptions yourself.
- **The file itself** can contain unpublished descriptions, figure identities, drafting and review
  metadata, and your upload approval. Check its contents before sharing it.
