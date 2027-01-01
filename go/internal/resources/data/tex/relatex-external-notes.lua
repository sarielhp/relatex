-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Ordinary executed mark/body hooks; no native footnote sockets or PDF changes.
local M = {}
local marks, bodies, pending, active = 0, 0, {}, false
local title = 0
-- hyperref's \@footnotetext wraps its copy of the kernel's, \H@@footnotetext, and both are
-- hooked: a copy's call inside an open body is that body.
local depth = 0
-- Marks executed in \maketitle, in order: \thanks sets its marks, then its bodies, in the
-- same order, though a mark and its body may spell the symbol differently
-- (\textasteriskcentered against \char"2217).
local title_marks = {}
local notes
local probe = require('relatex-probe')
-- The printed mark the hook's probe read, or nil when the stream carries none (the probe is off).
local function printed(source)
  local record = probe.take(source)
  if notes.printed() then return record end
end
function M.install(reader)
  notes = reader
  notes.source = 'ordinary-footnote-hooks'
end
-- A mark passed as stored (hyperref's copies) and one expanded by \directlua differ only in
-- spaces after control words: one key for both.
local function key(number) return (number:gsub('%s+', ' ')) end
-- \footnotemark sets a mark for a \footnotetext somewhere after it, \footnote its own mark and right after it the body.
-- Both may have one number: a \footnotemark[1] in a table and the first \footnote of the text.
-- The mark of a \footnote in a minipage has its body there: it waits for none where that body is not observed, for the command that sets
-- it takes no plain argument, or is part of the body of another note.
local detached, waiting, in_minipage, observed = false, {}, false, false
function M.footnotemark() detached = true end
function M.observe_minipages() observed = true end
function M.in_minipage() in_minipage = not detached and (active or not observed) end
-- unlinked: hyperref's copy of the command, which sets the mark of a \footnotemark[n] and links none.
function M.mark_begin(number, unlinked)
  number = key(number)
  local seen = printed(number)
  marks = marks + 1
  if in_minipage then
    in_minipage = false
    notes.mark_begin(marks, number, '', seen, {within_note = active or nil})
    return
  end
  pending[number] = pending[number] or {}
  pending[number][#pending[number] + 1] = marks
  waiting[marks], detached = detached or nil, false
  if title > 0 then title_marks[#title_marks + 1] = {number = number, mark = marks} end
  notes.mark_begin(marks, number, '', seen, {unlinked = unlinked})
end
function M.mark_end() notes.mark_end() end
function M.title_begin() title = title + 1 end
function M.title_end() title = math.max(0, title - 1) end
function M.in_title() return title > 0 end
-- The marks of a number that a body takes, and those it leaves for a \footnotetext. The body of a \footnote takes the
-- mark set just before it; any other takes all.
local function split_marks(number)
  local found = pending[number] or {}
  if found[#found] ~= marks or waiting[marks] then return found, nil end
  local own, left = {}, {}
  for _, mark in ipairs(found) do
    local list = waiting[mark] and left or own
    list[#list + 1] = mark
  end
  return own, #left > 0 and left or nil
end
-- The minipage at whose foot the next body is set, said by the command that sets it.
local feet, foot = 0, nil
local function start_body(number, seen)
  local original = number
  assert(not active, 'Nested ordinary footnote bodies unsupported')
  -- Class title notes (\thanks in amsart, IEEEtran, aa) set a body with no executed mark.
  -- Record it unmarked for the reader to classify; never abort the ordinary build.
  if not pending[number] and title > 0 then number = M.title_mark_number() or number end
  local references, left = split_marks(number)
  bodies, active = bodies + 1, true
  notes.body_enter(original)
  notes.body_bind(bodies, references, title > 0, seen, foot)
  foot = nil
  pending[number] = left
end
-- footnote.sty hands the bodies it has saved to the page's command: what that gets is no body of its own.
local placing = false
function M.placing(on) placing = on end
function M.body_begin(number)
  if placing then return end
  number = key(number)
  start_body(number, printed(number))
end
-- The number of the oldest title mark no body has taken yet.
function M.title_mark_number()
  while #title_marks > 0 do
    local entry = table.remove(title_marks, 1)
    if pending[entry.number] then return entry.number end
  end
end
function M.body_end()
  if placing then return end
  assert(active, 'Unbalanced ordinary footnote body')
  if depth > 0 then depth = depth - 1 return end
  notes.body_end()
  active = false
end
-- A margin note: a body with no mark, numbered by the word marginpar (an unmarked note). Its box is built in \@savemarbox, inside a note body it is part of that body.
function M.margin_begin()
  if active then depth = depth + 1 return end
  bodies, active = bodies + 1, true
  notes.body_enter('marginpar')
  notes.body_bind(bodies, {}, false, notes.printed() and {unobserved = 'margin note', tex = 'marginpar'} or nil)
end
function M.margin_end() M.body_end() end
-- The next body is set at the foot of a minipage. first: whether that minipage has no note yet.
function M.at_foot(first)
  if active then return end
  if first then feet = feet + 1 end
  if not placing then foot = feet end
end
function M.copy_body_begin(number)
  if placing then return end
  number = key(number)
  local seen = printed(number)
  if active then depth = depth + 1 else start_body(number, seen) end
end
-- The body of a \footnote in a minipage. In the body of another note it is words of that body, its number too. hyperref's copy of the
-- command is called by its own one, whose body it is, and by \footnotetext[n]. A body no mark was set for (\footnotetext[1] prints "a" there,
-- \footnotemark[1] in the table above it "1") is no note: it stays text at the foot of its minipage.
local inner, bodies_within, copied = 0, {}, false
local function open_box_body(number, first, within)
  local uncalled = not active and not pending[key(number)]
  bodies_within[#bodies_within + 1] = uncalled and 'uncalled' or within
  M.at_foot(first)
  if uncalled then foot = nil return end
  if within then inner = inner + 1 end
  M.copy_body_begin(number)
end
function M.box_body_begin(number, first)
  copied = true
  open_box_body(number, first, active)
end
function M.box_copy_begin(number, first)
  local own = copied
  copied = false
  open_box_body(number, first, active and not own)
end
function M.box_body_end()
  local was = table.remove(bodies_within)
  copied = false
  if was == 'uncalled' then return end
  if was then inner = inner - 1 end
  M.body_end()
end
-- The environments of footnotehyper: at the end the box they have set goes to a command, which gets no body of its own.
local environments = 0
function M.environment_begin(number)
  environments = environments + 1
  M.copy_body_begin(number)
end
function M.environment_end()
  if placing or environments == 0 then return end
  environments = environments - 1
  M.body_end()
  placing = true
end
-- A \footnotemark in a body prints its sign with the same \@makefnmark as the body's number, but inside a mark.
local function numbering() return active and inner == 0 and not probe.active and not notes.in_mark() end
function M.number_begin() if numbering() then notes.number_begin() end end
function M.number_end() if numbering() then notes.number_end() end end
return M
