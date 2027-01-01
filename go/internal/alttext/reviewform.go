package alttext

import (
	"fmt"
	"html"
	"strings"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/meaningfile"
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
	out.WriteString("<form autocomplete=\"off\">\n")
	fmt.Fprintf(out, "<fieldset class=\"decision\" data-key=\"%s\" data-sha=\"%s\"><legend id=\"%s-name\">Your decision on %s</legend>\n",
		key, html.EscapeString(figure.Identity()), id, key)
	if len(keys) > 1 {
		fmt.Fprintf(out, "<p>This decision applies to all of these figures together. Check each one before accepting or editing. <strong>%s</strong></p>\n",
			html.EscapeString(strings.Join(keys, ", ")))
	}
	for _, also := range keys {
		if also != figure.Key {
			fmt.Fprintf(out, "<input type=\"hidden\" autocomplete=\"off\" class=\"group-key\" value=\"%s\">\n", html.EscapeString(also))
		}
	}
	for _, field := range [][4]string{{"alt", "Description (one sentence, at most 150 characters)", "2", text.Alt},
		{"long", "Short description (at most 40 words; may stay empty)", "3", text.Long},
		{"details", "Details (only when a reader following the text needs more; at most 150 words; may stay empty)", "4", text.Details}} {
		shownText := html.EscapeString(field[3])
		fieldID := id + "-" + field[0]
		fmt.Fprintf(out, `<label id="%[1]s-label" for="%[1]s">%[2]s</label>
<textarea autocomplete="off" dir="auto" id="%[1]s" aria-labelledby="%[1]s-label %[3]s-name" class="%[4]s" rows="%[5]s" data-shown="%[6]s">%[6]s</textarea>
`, fieldID, field[1], id, field[0], field[2], shownText)
	}
	fmt.Fprintf(out, `<p class="error" id="%[1]s-error" hidden></p>
<p><input type="checkbox" autocomplete="off" id="%[1]s-accept" class="accept" aria-labelledby="%[1]s-label %[1]s-name">
<label id="%[1]s-label" for="%[1]s-accept">Accept this description</label></p>
<a href="#save-review">Go to the Save button</a>
</fieldset>
</form>
`, id)
}

// reviewControls are the page's buttons; without scripts they say how to review instead.
func reviewControls(first bool) string {
	target, status := ` id="save-review-end"`, ""
	if first {
		target, status = ` id="save-review"`, ` role="status"`
	}
	return `<div class="controls"><button type="button" class="tick-drafts">Tick every draft</button>
<button type="button" class="save-review"` + target + `>Save the review file</button> <span class="saved"` + status + `></span>
<a class="return" hidden>Back to where you were</a>
<noscript><p>Scripts are off: edit relatex/alt.toml and run relatex alt accept instead.</p></noscript></div>
`
}

// reviewScript ticks a figure when its text is edited, ticks every draft on request, and saves
// the ticked figures as the review file: each one's text now, the text the page showed and the
// figure's SHA-256, in TOML (JSON's string escapes are TOML's). The answer to a math
// question is saved as a verdict on the entries it decides, each with the entry the page showed.
const reviewScript = `(function(){
var q=JSON.stringify;
function decisions(){return Array.prototype.slice.call(document.querySelectorAll('fieldset.decision'));}
function meanings(){return Array.prototype.slice.call(document.querySelectorAll('fieldset.meaning-decision'));}
function verdict(f){return f.querySelector('input[type=radio]:checked').value;}
function undecided(){return meanings().filter(function(f){return f.closest('section.draft') && !verdict(f);});}
function showDecision(f){
  // The heading keeps the state current for a reader who moves by headings.
  var state=f.closest('section').querySelector('.state');
  state.dataset.before=state.dataset.before||state.textContent;
  state.textContent=verdict(f)?'decided here, not saved yet':state.dataset.before;
  var count=document.getElementById('undecided');
  if(count){count.textContent=undecided().length+' undecided.';}
}
function decision(f){
  var answer=verdict(f),entries=Array.prototype.slice.call(f.querySelectorAll('input.shown'));
  var table=function(entry,verdict,concept){
    return ['[` + figdesc.MeaningTable + `.'+q(entry.value)+']','verdict = '+q(verdict)].concat(concept?['concept = '+q(concept)]:[],'shown = '+q(entry.dataset.shown),'');
  };
  if(answer==='` + answerCorrect + `'){return table(entries[0],'` + meaningfile.VerdictCorrect + `',f.querySelector('select').value);}
  if(answer==='` + answerNone + `'){
    return [].concat.apply([],entries.filter(function(e){return e.dataset.status!=='` + meaningfile.StatusRejected + `';}).map(function(e){return table(e,'` + meaningfile.VerdictReject + `');}));
  }
  return table(entries.filter(function(e){return e.value===answer;})[0],'` + meaningfile.VerdictConfirm + `');
}
function covered(f){var keys=[f.dataset.key];f.querySelectorAll('input.group-key').forEach(function(i){keys.push(i.value);});return keys;}
function notify(message){
  document.querySelectorAll('.saved').forEach(function(s){if(s.textContent!==message){s.textContent=message;}});
}
// The same message twice in a row is said twice.
function announce(message){notify('');notify(message);}
function hasText(value) {
  // Match figdesc.HasText without modifying joiners inside words.
  return /[\p{L}\p{N}\p{P}\p{S}]/u.test(value.replace(/[\u115f\u1160\u2800\u3164\uffa0]/g,''));
}
function invisible(value) {
  return /[^\p{White_Space}]/u.test(value) && !hasText(value);
}
function problem(f){
  if(f.matches('.meaning-decision')){
    var concept=f.querySelector('select');
    return verdict(f)==='` + answerCorrect + `' && !concept.value ? [concept,'Choose the right meaning or another answer.'] : undefined;
  }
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
      var wasChecked=accept.checked;
      accept.checked=true;
      if(!f.querySelector('.error').hidden){validate(f);}
      var notice='Description selected for saving.';
      if(!wasChecked){
        // A second form's automatic selection must update the live region too.
        notify('');
        notify(notice);
      }else if(document.querySelector('.saved').textContent!==notice){
        notify('');
      }
    });
  });
});
meanings().forEach(function(f){
  f.querySelectorAll('input[type=radio]').forEach(function(r){
    r.addEventListener('change',function(){clearProblem(f);notify('');showDecision(f);});
  });
  var concept=f.querySelector('select');
  if(!concept){return;}
  concept.addEventListener('change',function(){
    clearProblem(f);
    if(!concept.value){return;}
    f.querySelector('input[value=` + answerCorrect + `]').checked=true;
    showDecision(f);
    announce('Your meaning is selected for saving.');
  });
});
// The browser would put unsaved edits back by position, on whatever figure stands there after the page is
// written again. The page keeps them itself, each with the figure, picture and text it was made for.
var kept='relatex-review '+location.pathname;
function texts(f){return Array.prototype.slice.call(f.querySelectorAll('textarea'));}
function question(f){
  return q([f.dataset.sha,f.closest('section').className,covered(f).map(function(key){return [key,document.getElementById('fig-'+key).dataset.reviewId];}),
    texts(f).map(function(t){return t.defaultValue;})]);
}
window.addEventListener('pagehide',function(){
  var edits=decisions().filter(function(f){
    return f.querySelector('input.accept').checked || texts(f).some(function(t){return t.value!==t.defaultValue;});
  }).map(function(f){
    return {question:question(f),accept:f.querySelector('input.accept').checked,texts:texts(f).map(function(t){return t.value;})};
  });
  try{sessionStorage.setItem(kept,q(edits));}catch(e){} // storage may be off
});
function putBackEdits(){
  var edits=[],count=0;
  try{edits=JSON.parse(sessionStorage.getItem(kept))||[];}catch(e){}
  decisions().forEach(function(f){
    var name=question(f),edit=edits.filter(function(e){return e.question===name;})[0];
    if(!edit){return;}
    texts(f).forEach(function(t,index){t.value=edit.texts[index];});
    f.querySelector('input.accept').checked=edit.accept;
    count++;
  });
  if(count){notify('Your unsaved changes are back for '+count+(count===1?' form.':' forms.'));}
}
// The browser fires pageshow when the page is loaded and when it shows a kept page again, edits and all.
window.addEventListener('pageshow',function(event){
  if(!event.persisted){putBackEdits();}
  meanings().forEach(showDecision);
});
// Enter on an answer must not send the form: the page would load again without the answers.
document.querySelectorAll('form').forEach(function(form){form.addEventListener('submit',function(event){event.preventDefault();});});
document.querySelectorAll('a.next-undecided').forEach(function(a){a.addEventListener('click',function(event){
  var open=undecided(),here=a.closest('section.meaning');
  var next=open.filter(function(f){return here && here.compareDocumentPosition(f)&4 && !here.contains(f);})[0]||open[0];
  if(!next || next.closest('section')===here){
    event.preventDefault();
    announce(next?'This is the only undecided meaning.':'No undecided meaning is left.');
    return;
  }
  a.href='#'+next.closest('section').id;
});});
document.querySelectorAll('a[href$="save-review"],a.to-save').forEach(function(a){a.addEventListener('click',function(){
  var from=a.closest('section');
  document.querySelectorAll('a.return').forEach(function(back){back.href='#'+from.id;back.hidden=false;});
});});
function scrollable(){
  document.querySelectorAll('.formula').forEach(function(d){
    var wide=d.scrollWidth>d.clientWidth;
    [['tabindex','0'],['role','region'],['aria-label',d.dataset.name+', scrolls sideways']].forEach(function(p){
      if(wide){d.setAttribute(p[0],p[1]);}else{d.removeAttribute(p[0]);}
    });
  });
}
scrollable();
window.addEventListener('resize',scrollable);
window.addEventListener('load',scrollable);
document.querySelectorAll('button.tick-drafts').forEach(function(b){b.addEventListener('click',function(){
  var selected=0,skipped=0;
  decisions().forEach(function(f){
    if(!f.closest('section.draft')){return;}
    if(problem(f)){skipped++;return;}
    f.querySelector('input.accept').checked=true;
    selected++;
  });
  announce('Selected '+selected+' draft forms.'+(skipped?' Skipped '+skipped+' incomplete forms.':''));
});});
document.querySelectorAll('button.save-review').forEach(function(b){b.addEventListener('click',function(){
var selected=decisions().filter(function(f){return f.querySelector('input.accept').checked;});
var decided=meanings().filter(verdict);
if(!selected.length && !decided.length){
  announce('Select at least one '+(meanings().length?'description or math meaning':'description')+' to save.');
  return;
}
var first;
selected.concat(decided).forEach(function(f){
  var field=validate(f);
  if(!first){first=field;}
});
if(first){announce('Correct the incomplete '+(decided.length?'decisions':'descriptions')+' before saving.');first.focus();return;}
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
decided.forEach(function(f){
lines=lines.concat(decision(f));});
var saved=[];
if(count){saved.push(count+(count===1?' figure':' figures'));}
if(decided.length){saved.push(decided.length+(decided.length===1?' math meaning':' math meanings'));}
var link=document.createElement('a');
link.href=URL.createObjectURL(new Blob([lines.join('\n')],{type:'application/toml'}));
link.download='` + authordir.AltReviewName + `';document.body.appendChild(link);link.click();link.remove();
setTimeout(function(){URL.revokeObjectURL(link.href);},1000);
var open=undecided().length;
announce('Prepared '+saved.join(' and ')+'. Run relatex alt import with the downloaded ` + authordir.AltReviewName + ` file.'+
  (open?' '+open+(open===1?' math meaning is':' math meanings are')+' undecided.':''));
});});
})();`
