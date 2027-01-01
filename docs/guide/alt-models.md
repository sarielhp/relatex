# Which model drafts good figure descriptions?

reLaTeX has no model of its own: [you choose the one](alt-drafting.md) that drafts. This page has the results of a trial we ran on
2026-12-27, to help you choose. Models change quickly, so read it as a snapshot.

**In short:** Gemini Neon, GPT Astra and Claude Sonnet are essentially tied, and none of them misled the reader. The best of the smaller
models we tried describe about five of six figures well, and mislead in about one of ten. **Review every draft**, whatever the model.

## The trial

Forty figures from published papers (plots, diagrams, photographs) were described by each model with the same instruction: a short
text, a longer one, and nothing that is not true of the picture. Each description was then compared with the picture by a grader who did
not know which model wrote it.

- **Good**: true, and it tells what the figure shows. One harmless slip is allowed.
- **Thin**: true, but it leaves out something the reader needs.
- **Misleading**: a wrong statement about something that matters, such as which curve is higher.
- **False statements**: all wrong details in the forty descriptions, harmless ones included.

| Model | Good | Thin | Misleading | False statements |
|---|---:|---:|---:|---:|
| Gemini 4 Neon (high effort) | 40 | 0 | 0 | 2 |
| GPT 6.3 Astra (high effort) | 39 | 1 | 0 | 2 |
| Claude Sonnet 5.6 | 37–40 | 0–3 | 0 | 0–1 |
| Gemini Helium (high effort) | 34–36 | 1–2 | 2–5 | 15–27 |
| DeepSeek V4.1 Flash (1214) | 35 | 0 | 5 | 22 |
| DeepSeek V4.1 | 33 | 4 | 3 | 19 |
| Nemochonk Nano 95B | 31 | 7 | 2 | 21 |
| Mistral 5 Nano | 31 | 6 | 3 | 18 |
| Inkling 2 Mini | 24 | 6 | 10 | 36 |

Sonnet and Helium were graded twice, by different graders; both results are given. The first three rows are too close to rank.

Eight more models were stopped after the first twelve figures, because each of them misled in three or more:

| Model (12 figures) | Good | Thin | Misleading | False statements |
|---|---:|---:|---:|---:|
| Qwen3.8 Flash | 6 | 1 | 5 | 14 |
| Muse Glimmer 1.5 30B | 5 | 2 | 5 | 7 |
| Qwen3.8 27B | 5 | 1 | 6 | 20 |
| Qwen4 35B | 4 | 5 | 3 | 16 |
| Ornith 1.5 35B | 4 | 5 | 3 | 11 |
| Gemma 4 31B | 3 | 4 | 5 | 18 |
| Nemotron 3.5 Super VL | 2 | 4 | 6 | 17 |
| GLM 5.4 | 2 | 0 | 10 | 24 |

## Choosing one

- **Length.** Neon wrote the longest descriptions, about 1,500 characters for a figure; Astra and Sonnet about 700, and the smaller
  models about 900 to 1,150. Someone has to listen to all of it.
- **Speed.** Astra took 4.5 minutes for the forty figures. Neon took about 15, as it checked its own answers. Of the smaller models, Mistral 5
  Nano and Nemochonk Nano answered in 3 to 4 seconds a figure, the two DeepSeek models in 12 to 13.
- **Privacy.** A model on your own machine or your institution's server keeps unpublished figures there. Models in the second half of
  the first table may be offered that way; check the license and where your service runs. reLaTeX sends a figure
  out only [after you approve it](alt-drafting.md) for the paper.
- **What they get wrong.** Mostly counts (bars, dots), the order of curves and where they cross, and the direction of arrows. Check these
  first when you [review a draft](alt-review.md).

## What the trial does not show

- **The setups differ.** The first four models ran as agents that could enlarge parts of a picture and look again. The others got each
  picture once. Some of the gap comes from that.
- **The graders were Claude models**, and Sonnet is one too. No person graded the forty figures.
- **Forty figures are few.** A difference of two or three between two models means nothing.
- The trial used the [drafting prompt](alt-good-descriptions.md#what-the-drafting-prompt-asks-of-the-model), with the caption but without the text around the figure, not `relatex alt draft` itself.
