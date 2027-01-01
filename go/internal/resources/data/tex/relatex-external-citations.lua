-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Native Natbib execution and retained logical slots; no PDF/node rewriting.
local M = {}
local probe = require('relatex-probe')
local citation_attr = luatexbase.new_attribute('relatex.citation')
local link_attr = luatexbase.new_attribute('relatex.citation.link')
local entry_attr = luatexbase.new_attribute('relatex.bibliography.entry')
local emit, flow
local calls, links, entries, bibliographies = 0, 0, 0, 0
local call_stack, link_stack, bibliography_stack = {}, {}, {}
local unset = -2147483647
local profile = 'natbib-command-hooks'

function M.profile(source)
  assert(not emit and (source == 'natbib-command-hooks' or source == 'latex-command-hooks'
    or source == 'biblatex-command-hooks'), 'Invalid citation observer profile')
  profile = source
end

-- The printed text the hook's probe read (relatex-probe), taken whether or not a record follows so that no
-- probe waits for another hook; nil when the stream carries no printed facts (extension printed-0.1 off).
local function printed(source)
  local seen = probe.take(source)
  if seen.tex == "" then seen.tex = source end
  if _G.ltd and _G.ltd.printed_labels then return seen end
end

-- A printed record for a label the hook cannot probe, or nil when the stream carries none.
local function unprinted(reason, source)
  if _G.ltd and _G.ltd.printed_labels then return {unobserved = reason, tex = source} end
end
M.unprinted, M.printed = unprinted, printed

local function record(code, fields)
  fields.code, fields.source = code, profile
  emit('diagnostic', fields)
end

function M.start(writer, observer) emit, flow = writer, observer end

-- The math list being built nearest the current one (an \hbox in a script is inside its formula), or false;
-- with stop_at_vertical, false across a vertical list (a table cell sets text, papers2/0355).
local function enclosing_formula(stop_at_vertical)
  for level = tex.nest and tex.nest.ptr or -1, 0, -1 do
    local nest = tex.nest[level]
    if nest and math.abs(nest.mode) == 267 then return nest.head end
    if stop_at_vertical and nest and math.abs(nest.mode) == 1 then return false end
  end
  return false
end

-- Calls that print their numbers in a formula of their own: the cite package's superscript \@citess,
-- \mbox{$^{\hbox{8--12}}$}, run for a \cite outside any formula (relatex-external-latex-citations.sty calls
-- M.own_print). That formula prints only the call: it reads as text (relatex-external-math asks
-- M.own_formula), and each number is linked as hyperref links it. The control build's math oracle
-- (relatex-oracle) sets the same formulas aside.
local own_calls = {}

-- A citation inside a probed value is no citation of the paper: the observers push markers that their
-- ends pop (a nested call, a false link) and record nothing.
-- The reference section (biblatex) names the bibliography that a call and a list belong to, counted from one.
function M.begin(keys, section)
  if probe.active then call_stack[#call_stack + 1] = {nested=true}; return end
  calls = calls + 1
  call_stack[#call_stack + 1] = {id=calls, old=tex.getattribute(citation_attr)}
  tex.setattribute(citation_attr, calls)
  record('citation_call', {citation=calls, requested=keys, section=section})
end

-- The open call prints its numbers in a formula of its own (see own_calls); not inside another formula.
function M.own_print()
  local call = call_stack[#call_stack]
  if call and not call.nested and not enclosing_formula() then own_calls[call.id] = true end
end

-- A citation command that calls the citex body directly (natbib's \citenum). Inside an observed
-- call the body belongs to that call: it is not a second one.
function M.begin_direct(keys, sort)
  if probe.active then call_stack[#call_stack + 1] = {nested=true}; return end
  local call = call_stack[#call_stack]
  if call then
    call_stack[#call_stack + 1] = {id=call.id, nested=true}
    return
  end
  M.begin(keys)
  if sort then M.sorted(keys) end
end

function M.sorted(keys)
  if probe.active then return end
  local call = call_stack[#call_stack]
  if call then record('citation_sorted', {citation=call.id, keys=keys}) end
end

function M.link_begin(key, number, seen)
  if probe.active then link_stack[#link_stack + 1] = false; return end
  seen = seen or printed(number or token.get_macro('NAT@num'))
  local call = call_stack[#call_stack]
  if not call then
    link_stack[#link_stack + 1] = false
    record('unsupported_citation_hook_context', {key=key})
    return
  end
  -- The numbers sit in an \hbox of the script, so the nearest enclosing math list names the formula.
  -- A call's own formula (own_calls) is text: every number is linked. Any other formula is one span of
  -- the export, linkable once: only its first number carries a link.
  -- A vertical list between them (a tabular is \hbox{$\vcenter{\halign..}$}) sets text, not that formula's scripts:
  -- a citation in a table cell links each number (papers2/0355).
  local formula = enclosing_formula(true)
  if formula and not own_calls[call.id] then
    if call.math_head == formula then
      link_stack[#link_stack + 1] = false
      return
    end
    call.math_head = formula
  end
  links = links + 1
  link_stack[#link_stack + 1] = {id=links, old=tex.getattribute(link_attr)}
  tex.setattribute(link_attr, links)
  record('citation_link', {citation=call.id, citation_link=links, key=key, number=number or token.get_macro('NAT@num'), printed=seen})
end

-- Whether a formula prints only the numbers of calls that opened it (own_calls) with their commas and dashes:
-- every glyph and math character in it carries such a call's attribute, and it holds no fraction, radical,
-- accent or other structure. Such a formula is text (relatex-external-math). Each check returns whether the
-- node is the call's print and whether it holds a character.
local plain_kinds = {glue = true, kern = true, penalty = true, whatsit = true}
local own_list
local function own_node(n)
  local kind = node.type(n.id)
  if kind == 'glyph' or kind == 'math_char' or kind == 'math_text_char' then
    local call = node.has_attribute(n, citation_attr)
    return call ~= nil and own_calls[call] == true, true
  elseif kind == 'hlist' or kind == 'vlist' or kind == 'sub_box' or kind == 'sub_mlist' then
    local inner = n.head or n.list
    if not inner then return true, false end
    return own_list(inner)
  elseif kind == 'disc' then
    if not n.replace then return true, false end
    return own_list(n.replace)
  elseif kind == 'noad' then
    local found = false
    for _, field in ipairs({'nucleus', 'sub', 'sup'}) do
      local part = n[field]
      if part then
        local own, seen = own_node(part)
        if not own then return false, seen end
        found = found or seen
      end
    end
    return true, found
  end
  return plain_kinds[kind] == true, false
end

own_list = function(head)
  local found = false
  for n in node.traverse(head) do
    local own, seen = own_node(n)
    if not own then return false, found end
    found = found or seen
  end
  return true, found
end

function M.own_formula(head)
  if next(own_calls) == nil then return false end
  local own, found = own_list(head)
  return own and found
end

-- A link whose target cannot be identified: its text prints unlinked, recorded by key.
function M.unidentified_link(key, reason)
  if probe.active then link_stack[#link_stack + 1] = false; return end
  link_stack[#link_stack + 1] = false
  record('unsupported_citation_link', {key=key, reason=reason})
end

function M.link_end()
  local link = table.remove(link_stack)
  assert(link ~= nil, 'Unbalanced citation hyperlink')
  if link then
    tex.setattribute(link_attr, link.old or unset)
    record('citation_link_end', {citation_link=link.id})
  end
end

function M.finish_call()
  local call = assert(table.remove(call_stack), 'Unbalanced citation call')
  if call.nested then return end
  tex.setattribute(citation_attr, call.old or unset)
  record('citation_end', {citation=call.id})
end

function M.bibliography_begin(section)
  bibliographies = bibliographies + 1
  bibliography_stack[#bibliography_stack + 1] = {id=bibliographies, old=tex.getattribute(entry_attr)}
  tex.setattribute(entry_attr, unset)
  record('bibliography_begin', {bibliography=bibliographies, section=section})
end

-- Open an entry scope before the item's label is typeset (biblatex prints the label
-- before the item driver runs).
function M.reserve()
  local bibliography = bibliography_stack[#bibliography_stack]
  if not bibliography then
    record('unsupported_bibliography_container', {key=''})
    return
  end
  if bibliography.entry then record('bibliography_entry_end', {entry=bibliography.entry}) end
  entries = entries + 1
  bibliography.entry = entries
  bibliography.reserved = true
  tex.setattribute(entry_attr, entries)
end

-- A reserved scope whose item printed nothing is dropped.
function M.reserve_end()
  local bibliography = bibliography_stack[#bibliography_stack]
  if bibliography and bibliography.reserved then
    bibliography.reserved = nil
    tex.setattribute(entry_attr, unset)
  end
end

function M.entry(key)
  local bibliography = bibliography_stack[#bibliography_stack]
  if not bibliography then
    -- A class bibliography container (such as a references environment) is not observed:
    -- report it for the reader to reject, and never stop the ordinary build.
    record('unsupported_bibliography_container', {key=key})
    return
  end
  if bibliography.entry and not bibliography.reserved then
    record('bibliography_entry_end', {entry=bibliography.entry})
  end
  if not bibliography.reserved then
    entries = entries + 1
    bibliography.entry = entries
    tex.setattribute(entry_attr, entries)
  end
  bibliography.reserved = nil
  bibliography.key = key
  record('bibliography_entry', {entry=bibliography.entry, bibliography=bibliography.id, key=key})
end

-- natbib before 8.0 has no \NAT@anchor: the first \@biblabel of an observed item anchors it with the
-- number it prints (\NAT@num). The widest-label argument is printed before any item and anchors none.
function M.label_anchor(number)
  local seen = printed(number or '')
  local bibliography = bibliography_stack[#bibliography_stack]
  if bibliography and bibliography.entry and bibliography.key and bibliography.anchored ~= bibliography.entry then
    M.anchor(bibliography.key, number or '', seen)
  end
end

function M.anchor(key, number, seen)
  seen = seen or printed(number)
  local bibliography = bibliography_stack[#bibliography_stack]
  -- An item outside an observed bibliography was already reported by M.entry.
  if not bibliography then return end
  assert(bibliography.entry, 'Bibliography anchor without item')
  bibliography.anchored = bibliography.entry
  record('bibliography_anchor', {entry=bibliography.entry, key=key, number=number, printed=seen})
end

-- A class may print item labels without \@biblabel (jpconf: \list{[\arabic{enumi}]}).
-- After \@bibitem the list counter holds the number LaTeX writes through \bibcite.
function M.fallback_anchor(key, number)
  local bibliography = bibliography_stack[#bibliography_stack]
  if bibliography and bibliography.entry and bibliography.anchored ~= bibliography.entry then
    M.anchor(key, number, unprinted('label not printed by \\@biblabel', number))
  end
end

function M.bibliography_end()
  local bibliography = assert(table.remove(bibliography_stack), 'Unbalanced bibliography')
  if bibliography.entry then record('bibliography_entry_end', {entry=bibliography.entry}) end
  tex.setattribute(entry_attr, bibliography.old or unset)
  record('bibliography_end', {bibliography=bibliography.id})
end

function M.identify(n, item)
  item.citation = node.has_attribute(n, citation_attr)
  item.citation_link = node.has_attribute(n, link_attr)
  item.bibliography_entry = node.has_attribute(n, entry_attr)
end

local function append(runs, owner, slot, id, link)
  local last = runs[#runs]
  if last and last.owner == owner and last.id == id and last.link == link and last.last + 1 == slot then
    last.last = slot
  else
    runs[#runs + 1] = {owner=owner, first=slot, last=slot, id=id, link=link}
  end
end

function M.retained(n, citation_runs, bibliography_runs)
  local citation = node.has_attribute(n, citation_attr)
  local entry = node.has_attribute(n, entry_attr)
  if not citation and not entry then return end
  -- The second half of a split ligature repeats the first half's slot: that slot is already recorded.
  if flow.is_echo(n) then return end
  local owner, slot = flow.scalar_identity(n)
  if not owner then
    record('unsupported_citation_retention', {citation=citation, entry=entry, char=n.char})
    return
  end
  if citation then append(citation_runs, owner, slot, citation, node.has_attribute(n, link_attr)) end
  if entry then append(bibliography_runs, owner, slot, entry) end
end

function M.shipout(page, citation_runs, bibliography_runs)
  for _, run in ipairs(citation_runs) do
    record('citation_retained', {citation=run.id, citation_link=run.link, owner=run.owner,
      first=run.first, last=run.last, page=page})
  end
  for _, run in ipairs(bibliography_runs) do
    record('bibliography_retained', {entry=run.id, owner=run.owner, first=run.first, last=run.last, page=page})
  end
end

function M.finish()
  assert(#call_stack == 0 and #link_stack == 0 and #bibliography_stack == 0, 'Unclosed citation observation')
end

return M
