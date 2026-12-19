package alttext

import (
	"fmt"
	"html"
	"strings"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/figdesc"
)

// ReviewFile is the name the review page saves the author's decisions under (a download), read
// back by relatex alt import. It is not the sidecar: its [review] table makes the sidecar reader
// refuse it, so a review file saved over relatex/alt.toml by mistake describes nothing.
const ReviewFile = authordir.AltReview

// editable: the sidecar can describe the figure. A description from the LaTeX source wins over
// any entry, and a decorative figure has nothing to describe. A figure's \relatexalt is edited in the
// LaTeX source, or replaced by an entry written with relatex alt set (decision 125, amendment 2).
func editable(figure *figdesc.Figure, state Status) bool {
	// Import cannot bind a stale description to the current view.
	return state.imageURL != "" && state.Class != "stale" && !figure.UsesSourceText(state.Entry) && (state.Entry == nil || !state.Entry.Decorative)
}

// writeDecision writes a figure's review controls: the description, the short description and its
// details (decision 125) as editable fields (each remembering the text shown), and the accept
// checkbox. Keys are every name the picture is included under: one decision writes one for each
// (import takes it per key).
func writeDecision(out *strings.Builder, figure *figdesc.Figure, text Description, keys []string) {
	key := html.EscapeString(figure.Key)
	id := fmt.Sprintf("d%d", out.Len())
	fmt.Fprintf(out, "<fieldset class=\"decision\" data-key=\"%s\" data-sha=\"%s\"><legend id=\"%s-name\">Your decision on %s</legend>\n",
		key, html.EscapeString(figure.Identity()), id, key)
	if len(keys) > 1 {
		fmt.Fprintf(out, "<p>This decision applies to all of these figures together. Check each one before accepting or editing. <strong>%s</strong></p>\n",
			html.EscapeString(strings.Join(keys, ", ")))
	}
	for _, also := range keys {
		if also != figure.Key {
			fmt.Fprintf(out, "<input type=\"hidden\" class=\"group-key\" value=\"%s\">\n", html.EscapeString(also))
		}
	}
	for _, field := range [][4]string{{"alt", "Description (one sentence, at most 150 characters)", "2", text.Alt},
		{"long", "Short description (at most 40 words; may stay empty)", "3", text.Long},
		{"details", "Details (only when a reader following the text needs more; at most 150 words; may stay empty)", "4", text.Details}} {
		shownText := html.EscapeString(field[3])
		fieldID := id + "-" + field[0]
		fmt.Fprintf(out, `<label id="%[1]s-label" for="%[1]s">%[2]s</label>
<textarea dir="auto" id="%[1]s" aria-labelledby="%[1]s-label %[3]s-name" class="%[4]s" rows="%[5]s" data-shown="%[6]s">%[6]s</textarea>
`, fieldID, field[1], id, field[0], field[2], shownText)
	}
	fmt.Fprintf(out, `<p class="error" id="%[1]s-error" hidden></p>
<p><input type="checkbox" id="%[1]s-accept" class="accept" aria-labelledby="%[1]s-label %[1]s-name">
<label id="%[1]s-label" for="%[1]s-accept">Accept this description</label></p>
<a href="#save-review">Go to the Save button</a>
</fieldset>
`, id)
}

// reviewControls are the page's buttons; without scripts they say how to review instead.
func reviewControls(first bool) string {
	var target, status string
	if first {
		target, status = ` id="save-review"`, ` role="status"`
	}
	return `<div class="controls"><button type="button" class="tick-drafts">Tick every draft</button>
<button type="button" class="save-review"` + target + `>Save the review file</button> <span class="saved"` + status + `></span>
<noscript><p>Scripts are off: edit relatex/alt.toml and run relatex alt accept instead.</p></noscript></div>
`
}

// reviewScript ticks a figure when its text is edited, ticks every draft on request, and saves
// the ticked figures as the review file: each one's text now, the text the page showed and the
// figure's SHA-256, in TOML (JSON's string escapes are TOML's).
const reviewScript = `(function(){
var q=JSON.stringify;
function decisions(){return Array.prototype.slice.call(document.querySelectorAll('fieldset.decision'));}
function covered(f){var keys=[f.dataset.key];f.querySelectorAll('input.group-key').forEach(function(i){keys.push(i.value);});return keys;}
function notify(message){
  document.querySelectorAll('.saved').forEach(function(s){if(s.textContent!==message){s.textContent=message;}});
}
function hasText(value) {
  // Match figdesc.HasText without modifying joiners inside words.
  return /[\p{L}\p{N}\p{P}\p{S}]/u.test(value.replace(/[\u115f\u1160\u2800\u3164\uffa0]/g,''));
}
function invisible(value) {
  return /[^\p{White_Space}]/u.test(value) && !hasText(value);
}
function problem(f){
  var alt=f.querySelector('.alt'),short=f.querySelector('.long'),details=f.querySelector('.details');
  if(invisible(alt.value)){return [alt,'Replace invisible characters with alternative text or uncheck Accept this description.'];}
  if(!hasText(alt.value)){return [alt,'Write a description or uncheck Accept this description.'];}
  if(invisible(short.value) || invisible(details.value)){
    return [invisible(short.value)?short:details,'Enter visible text, clear this field, or uncheck Accept this description.'];
  }
  if(!hasText(short.value) && hasText(details.value)){
    return [short,'Add a short description before supplying details or uncheck Accept this description.'];
  }
}
function clearProblem(f){
  f.querySelector('.error').hidden=true;
  f.querySelectorAll('[aria-invalid]').forEach(function(t){
    t.removeAttribute('aria-invalid');
    t.removeAttribute('aria-describedby');
  });
}
function validate(f){
  clearProblem(f);
  var issue=problem(f);
  if(!issue){return;}
  var field=issue[0],error=f.querySelector('.error');
  error.textContent=issue[1];
  field.after(error);
  error.hidden=false;
  field.setAttribute('aria-invalid','true');
  field.setAttribute('aria-describedby',error.id);
  return field;
}
decisions().forEach(function(f){
  var accept=f.querySelector('input.accept');
  accept.addEventListener('change',function(){clearProblem(f);notify('');});
  f.querySelectorAll('textarea').forEach(function(t){
    t.addEventListener('input',function(){
      accept.checked=true;
      if(!f.querySelector('.error').hidden){validate(f);}
      notify('');
    });
  });
});
document.querySelectorAll('button.tick-drafts').forEach(function(b){b.addEventListener('click',function(){
  var selected=0,skipped=0;
  decisions().forEach(function(f){
    if(!f.closest('section.draft')){return;}
    if(problem(f)){skipped++;return;}
    f.querySelector('input.accept').checked=true;
    selected++;
  });
  notify('Selected '+selected+' draft forms.'+(skipped?' Skipped '+skipped+' incomplete forms.':''));
});});
document.querySelectorAll('button.save-review').forEach(function(b){b.addEventListener('click',function(){
var selected=decisions().filter(function(f){return f.querySelector('input.accept').checked;});
if(!selected.length){notify('Select at least one description to save.');return;}
var first;
selected.forEach(function(f){
  var field=validate(f);
  if(!first){first=field;}
});
if(first){notify('Correct the incomplete descriptions before saving.');first.focus();return;}
var lines=['# Figure decisions saved from ` + ReviewName + `. This is not ` + figdesc.FileName + `:',
'# take it in with: relatex alt import FILE (in the paper directory)','[` + figdesc.ReviewTable + `]',
'saved = '+q(new Date().toISOString().slice(0,10)),''];
var count=0;
selected.forEach(function(f){
var alt=f.querySelector('textarea.alt'),long=f.querySelector('textarea.long'),details=f.querySelector('textarea.details');
covered(f).forEach(function(key){lines.push('[figs.'+q(key)+']','alt = '+q(alt.value),'long = '+q(long.value),'details = '+q(details.value),
'shown = '+q(alt.dataset.shown),'shown_long = '+q(long.dataset.shown),'shown_details = '+q(details.dataset.shown),'sha256 = '+q(f.dataset.sha));
var review=document.getElementById('fig-'+key).dataset.reviewId;
if(review){lines.push('review_id = '+q(review));}
lines.push('');count++;});});
var link=document.createElement('a');
link.href=URL.createObjectURL(new Blob([lines.join('\n')],{type:'application/toml'}));
link.download='` + authordir.AltReviewName + `';document.body.appendChild(link);link.click();link.remove();
setTimeout(function(){URL.revokeObjectURL(link.href);},1000);
notify('Prepared '+count+(count===1?' figure.':' figures.')+' Run relatex alt import with the downloaded ` + authordir.AltReviewName + ` file.');
});});
})();`
