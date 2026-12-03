-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Printed facts (docs/reviews/collector-2026-11.md, extension printed-0.1): the text TeX prints for a value,
-- read from a scratch box it was typeset in. The box is never shipped. While it is being set (M.active) the
-- collector's own readers stand still, so the stream gains only the record M.read returns.
local M = {active = false}
local core
-- Read when the first number is probed: the observers that test the flag load this file in plain Lua too.
local decoder, glyph, glue, hlist, vlist, disc, rule, whatsit, kern, userkern
local function load_nodes()
  if decoder then return end
  decoder = require('relatex-glyphs')
  glyph, glue, hlist, vlist, disc = node.id('glyph'), node.id('glue'), node.id('hlist'), node.id('vlist'), node.id('disc')
  rule, whatsit, kern = node.id('rule'), node.id('whatsit'), node.id('kern')
  for id, name in pairs(node.subtypes('kern')) do if name == 'userkern' then userkern = id end end
end

function M.install(collector) core = collector end

function M.begin()
  M.active = true
end

-- The glyphs of a list in print order. shift is the box shift of the enclosing boxes: a raised or lowered
-- run is a script. state counts what could not be read as text.
local function walk(head, parts, state, shift)
  for n in node.traverse(head) do
    if n.id == glyph then
      local value = (core.math_bridge and core.math_bridge.printed_character(n)) or decoder.character(n)
      state.font = n.font
      if value then
        parts[#parts + 1] = {text = value, shift = shift + (n.yoffset or 0)}
      else
        state.undecoded = state.undecoded + 1
      end
    elseif n.id == glue then
      if n.width > 0 and (n.subtype == 13 or n.subtype == 0 or n.subtype == 14) then
        parts[#parts + 1] = {text = ' ', shift = shift}
      end
    elseif n.id == kern and require('relatex-flow').kern_gap(n, state.font, userkern) then
      parts[#parts + 1] = {text = ' ', shift = shift}
    elseif n.id == hlist or n.id == vlist then
      walk(n.head, parts, state, shift - (n.shift or 0))
    elseif n.id == disc then
      if n.replace then walk(n.replace, parts, state, shift) end
    elseif n.id == rule then
      if (n.width or 0) ~= 0 and ((n.height or 0) + (n.depth or 0)) ~= 0 then state.rules = state.rules + 1 end
    elseif n.id == whatsit then
      state.whatsits = state.whatsits + 1
    end
  end
end

-- text and scripts are built from one list: a run of spaces is one entry in both, and the ends are trimmed
-- from both.
local function trimmed(parts)
  local first, last = 1, #parts
  while first <= last and parts[first].text:match('^%s+$') do first = first + 1 end
  while last >= first and parts[last].text:match('^%s+$') do last = last - 1 end
  local text, scripts, space = {}, {}, false
  for index = first, last do
    local part = parts[index]
    if part.text:match('^%s+$') then
      if not space then text[#text + 1], scripts[#scripts + 1] = ' ', '-' end
      space = true
    else
      space = false
      text[#text + 1] = part.text
      -- More than a point off the baseline: a superscript or subscript.
      scripts[#scripts + 1] = part.shift > 65536 and '^' or part.shift < -65536 and '_' or '-'
    end
  end
  return table.concat(text), table.concat(scripts)
end

-- The record of the box in register: {text, scripts, tex}, or {unobserved = reason, tex}. A hook that cannot
-- observe says so: never a silent or partial text.
function M.read(register, source)
  M.active = false
  load_nodes()
  local box = tex.box[register]
  if not box then return {unobserved = 'no box', tex = source} end
  local parts, state = {}, {undecoded = 0, rules = 0, whatsits = 0}
  -- An empty value (a label of an unnumbered element) is an observed empty text.
  if box.head then walk(box.head, parts, state, 0) end
  if state.undecoded > 0 then return {unobserved = 'undecoded glyphs', undecoded = state.undecoded, tex = source} end
  local text, scripts = trimmed(parts)
  local record = {text = text, scripts = scripts, tex = source}
  if state.rules > 0 or state.whatsits > 0 then record.ink = {rules = state.rules, whatsits = state.whatsits} end
  return record
end

-- A note hook reads its probe before the note record exists: the record waits here until the note's own
-- hook takes it. A hook whose probe never came says so.
function M.keep(register, source)
  M.stash = M.read(register, source)
end

-- A note body's label is read from \@thefnmark, the value the class stores for the note; a class that prints its own
-- symbol in the body (iopart's \@makefntext sets $\fnsymbol{footnote}$ whatever \@thefnmark holds, papers3/0629) prints
-- what its \@makefnmark prints (nothing, for iopart's \footnote[0]). The kept record gives way to the mark's reading
-- when the two differ; where they agree (every class that prints \@thefnmark) the record is kept as it was.
function M.prefer_mark(register)
  local kept = M.stash
  local mark = M.read(register, kept and kept.tex)
  if kept and kept.text and mark.text and mark.text ~= kept.text then M.stash = mark end
end

-- A hook that knows it cannot observe says why (the citation probes do, for an author-year link).
function M.unobserved(reason, source)
  M.stash = {unobserved = reason, tex = source}
end

function M.take(source)
  local record = M.stash or {unobserved = 'no probe', tex = source}
  M.stash = nil
  return record
end

-- Printed facts of a context (a caption head): printed_fact diagnostics written once, at the end of the run
-- (M.flush), so no record of the stream moves. A context that expects a fact gets its default answer when it
-- opens (expect: "no probe", or why it has none); the first probe that observes it replaces that answer.
local facts, order, probed = {}, {}, {}
local function key_of(role, entity) return role .. ':' .. tostring(entity) end

function M.expect(role, entity, default)
  local key = key_of(role, entity)
  if not facts[key] then order[#order + 1] = key end
  facts[key] = {code = 'printed_fact', role = role, entity = entity, printed = default}
end

function M.observe(role, entity, printed)
  local key = key_of(role, entity)
  if not facts[key] or probed[key] then return end
  probed[key] = true
  facts[key].printed = printed
end

function M.flush(emit)
  for _, key in ipairs(order) do emit('diagnostic', facts[key]) end
  facts, order, probed = {}, {}, {}
end

return M
