package reviewpage

// pageHTML is the review page: one card at a time with the figure, the draft or caption, the judges'
// verdict and reason, and accept (a), edit (e), reject (r), next (j) and previous (k). The script talks
// only to this server and writes no file itself; every text it shows goes in as text, never markup.
const pageHTML = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>relatex review</title>
<style>
:root{color-scheme:light dark;--fg:#1b1b1b;--bg:#fff;--muted:#4a4a4a;--line:#767676;--accent:#0b5cad;--bad:#a01d1d}
@media (prefers-color-scheme:dark){:root{--fg:#ececec;--bg:#151515;--muted:#bdbdbd;--line:#8a8a8a;--accent:#7db7ff;--bad:#ff8a8a}}
body{margin:0;font:16px/1.5 system-ui,sans-serif;color:var(--fg);background:var(--bg)}
header,main{max-width:68rem;margin:0 auto;padding:0.75rem 1rem}
header{border-bottom:1px solid var(--line)}
.muted{color:var(--muted)}
body{overflow-wrap:anywhere}
*,*::before,*::after{box-sizing:border-box}
h2{font-size:1.15rem;margin:0 0 .5rem}
dd{margin-inline-start:1rem}
.card{border:1px solid var(--line);border-radius:6px;padding:1rem}
.figs img{max-width:100%;max-height:60vh;background:#fff;border:1px solid var(--line);margin:0.25rem 0}
.group{font-weight:600;text-transform:uppercase;font-size:0.85rem}
.escalate,.stale{color:var(--bad)}
textarea{width:100%;min-height:4rem;font:inherit;color:inherit;background:transparent}
button{font:inherit;padding:0.3rem 0.8rem;margin:0.2rem 0.4rem 0.2rem 0}
:focus-visible{outline:3px solid var(--accent);outline-offset:2px}
.error{color:var(--bad)}
dl dt{font-weight:600}dl dd{margin:0 0 0.5rem 0}
</style></head>
<body>
<header><h1>relatex review</h1><p id="status" class="muted" aria-live="polite"></p><div id="bulk"></div>
<label><input id="shortcuts" type="checkbox" aria-describedby="keys"> Enable single-letter shortcuts</label>
<p class="muted" id="keys">A accepts, E edits, R rejects, J moves forward and K moves back. Escape cancels an edit.</p></header>
<main><p id="error" class="error" role="alert"></p><div id="card"></div>
<p class="muted">An accept here is your review; a bulk accept
closes the rest as reviewed by AI, sampled by you.</p></main>
<script>
"use strict";
const token = "{{TOKEN}}";
const groupLabels = {stale: "outdated review", unjudged: "not judged"};
let cards = [], status = null, at = 0, editing = false, pending = false;
const el = (tag, text, cls) => { const e = document.createElement(tag); if (text !== undefined) e.textContent = text; if (cls) e.className = cls; return e; };
async function call(path, body) {
  const options = body === undefined ? {} : {method: "POST", headers: {"Content-Type": "application/json", "X-Relatex-Token": token}, body: JSON.stringify(body)};
  if (pending) return;
  const error = document.getElementById("error");
  error.textContent = "";
  pending = true;
  try {
    const response = await fetch(path, options);
    const text = await response.text();
    if (!response.ok) { error.textContent = text; return; }
    const view = JSON.parse(text); cards = view.cards; status = view.status;
    editing = false;
    render(body !== undefined);
  } catch (failure) {
    error.textContent = "Could not load the review. Check the local server. " + failure.message;
  } finally { pending = false; }
}
function header() {
  const s = status, parts = [s.escalate + " escalations and " + s.revise + " revisions open"];
  if (s.stale) parts.push(s.stale + " outdated reviews");
  if (s.unjudged) parts.push(s.unjudged + " not judged");
  const bulk = document.getElementById("bulk"); bulk.replaceChildren();
  for (const [kind, k] of Object.entries(s.kinds)) {
    if (!k || k.pool === 0) continue;
    parts.push(kind + ": sample " + k.answered + "/" + k.sample + " answered, " + k.failures + " failed, " + k.pool + " judge-accepted");
    if (k.bound) bulk.append(el("p", k.bound, "muted"));
    if (k.withdrawn) bulk.append(el("p", "Too many " + kind + " sample failures: review these one by one; no bulk accept.", "error"));
    if (!editing && k.clean && k.bulk > 0) {
      const b = el("button", "Bulk accept " + k.bulk + " (" + kind + "; reviewed by AI, sampled by you; sample " + s.sample_id + ")");
      b.onclick = () => call("/bulk", {kind}); bulk.append(b);
    }
  }
  document.getElementById("status").textContent = parts.join(" · ");
}
function texts(card, box) {
  const fields = card.kind === "figure" ? [["alt", "Alternative"], ["long", "Short description"], ["details", "Details"]] : [["caption", "Caption"]];
  const dl = el("dl");
  for (const [name, label] of fields) {
    dl.append(el("dt", label));
    const dd = el("dd"); dd.dir = "auto";
    if (editing && !card.answer) {
      const t = el("textarea"); t.dir = "auto"; t.id = "edit-" + name;
      const proposed = card.proposed;
      const wholeProposal = card.kind === "figure" && proposed && "level" in proposed;
      const text = wholeProposal ? proposed[name] : proposed?.[name] || card[name];
      t.value = text || "";
      t.setAttribute("aria-label", label); dd.append(t);
    }
    else { dd.textContent = card[name] || "—"; }
    dl.append(dd);
  }
  box.append(dl);
}
function button(box, label, run, disabled = false) {
  const b = el("button", label);
  b.onclick = run; b.disabled = disabled; box.append(b);
  return b;
}
function move(delta) {
  if (pending || editing || at + delta < 0 || at + delta >= cards.length) return;
  at += delta; render(true);
}
function cancelEdit() {
  if (!editing || pending) return;
  editing = false; document.getElementById("error").textContent = "";
  render(); document.getElementById("edit").focus();
}
function render(focusCard = false) {
  header();
  const box = document.getElementById("card"); box.replaceChildren();
  if (cards.length === 0) { box.append(el("p", "Nothing to review.")); return; }
  at = Math.max(0, Math.min(at, cards.length - 1));
  const card = cards[at], div = el("section", undefined, "card");
  const heading = el("h2", (at + 1) + " of " + cards.length + " · " + card.paper + " · " + card.kind + " " + card.key);
  heading.tabIndex = -1; div.append(heading);
  div.append(el("p", (groupLabels[card.group] || card.group) + (card.answer ? " · answered: " + card.answer : ""), "group " + card.group));
  const figs = el("div", undefined, "figs");
  for (const src of card.images) { const img = el("img"); img.src = src; img.alt = "The figure under review"; figs.append(img); }
  if (card.images.length === 0) figs.append(el("p", card.no_image || "No figure found for this item.", "muted"));
  div.append(figs);
  texts(card, div);
  div.append(el("p", card.verdict ? "Judges: " + card.verdict + " — " + card.reason : card.reason));
  if (card.proposed) for (const [name, value] of Object.entries(card.proposed)) if (value) div.append(el("p", "Proposed " + name + ": " + value, "muted"));
  if (editing) {
    button(div, "Save edit", () => act("edit"));
    button(div, "Cancel edit", cancelEdit);
  } else {
    if (!card.answer && !card.unverified) {
      if (!card.needs_text) button(div, "Accept", () => act("accept"));
      button(div, "Edit", () => act("edit")).id = "edit";
      button(div, "Reject", () => act("reject"));
    }
    const nav = el("nav");
    nav.setAttribute("aria-label", "Review cards");
    button(nav, "Previous card", () => move(-1), at === 0);
    button(nav, "Next card", () => move(1), at === cards.length - 1);
    div.append(nav);
  }
  box.append(div);
  if (editing) document.getElementById(card.kind === "figure" ? "edit-alt" : "edit-caption").focus();
  else if (focusCard) heading.focus();
}
function act(action) {
  const card = cards[at]; if (!card || card.answer || card.unverified || pending || (editing && action !== "edit")) return;
  if (card.needs_text && action === "accept") return;
  if (action === "edit" && !editing) { editing = true; render(); return; }
  const answer = {card: card.id, action};
  if (action === "edit") for (const name of ["alt", "long", "details", "caption"]) { const t = document.getElementById("edit-" + name); if (t) answer[name] = t.value; }
  call("/answer", answer);
}
document.addEventListener("keydown", (event) => {
  if (event.defaultPrevented || event.isComposing || event.repeat || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return;
  if (editing && event.key === "Escape") { event.preventDefault(); cancelEdit(); return; }
  if (editing || !document.getElementById("shortcuts").checked || event.target.matches("textarea,input,[contenteditable]")) return;
  const keys = {a: () => act("accept"), e: () => act("edit"), r: () => act("reject"), j: () => move(1), k: () => move(-1)};
  if (Object.hasOwn(keys, event.key)) { event.preventDefault(); keys[event.key](); }
});
call("/state");
</script></body></html>
`
