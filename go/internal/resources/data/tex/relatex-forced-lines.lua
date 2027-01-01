-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- The lines an author ends with \ or \newline (books/0004's verse, papers6/0316's framed prompts, the
-- cases of a proposition in papers6/1043). TeX sets \hfil\break there; what is printed first after it opens the next line, and its
-- flow item is recorded at shipout (slot_fact, forced_line). The text's flow keeps its space, no node is added or changed
-- but for the attribute relatex.line on what opens the line, the line's number. A \break or \linebreak has no fill before it
-- and is no line of the text's own; a break nothing follows in its paragraph, or a picture or rule follows, opens no line of words. The
-- frame or the ground of a box of text (\fbox, \colorbox) is no such rule: the line opens with it.
-- A caption's lines and those \maketitle sets (relatex-external-notes.lua counts it) stay joined, whatever box they are in.
-- Always loaded (tex/relatex-modules.json, slot lua).
local L = {}
local glyph, glue, penalty, rule = node.id('glyph'), node.id('glue'), node.id('penalty'), node.id('rule')
local hlist, vlist, disc = node.id('hlist'), node.id('vlist'), node.id('disc')
local lines = 0
local pictures = {}
for id, name in pairs(node.subtypes('rule')) do pictures[id] = name == 'image' or name == 'box' end

-- Collects in line what a list prints up to its first glyph, and says what the line opens with: 'text' (the glyph, or a box
-- that sets rules before it), 'picture', 'rules' (nothing else, or one that stands in no box); nil when the list prints nothing.
local function opening(head, line, boxed)
  local first
  for n in node.traverse(head) do
    local kind
    if n.id == glyph or n.id == rule and n.width ~= 0 then
      line[#line + 1] = n
      kind = n.id == glyph and 'text' or pictures[n.subtype] and 'picture' or 'rules'
    else
      local inner = (n.id == hlist or n.id == vlist) and n.head or n.id == disc and n.replace
      kind = inner and opening(inner, line, true) or nil
    end
    -- A box of no width (\rlap, the ground of a \colorbox) lies under what follows it.
    local under = boxed or n.id == hlist and n.width == 0
    if kind == 'text' or kind == 'picture' or kind == 'rules' and not under then return kind end
    first = first or kind
  end
  return first
end

local function forced(n)
  local after = n.next
  return n.id == glue and n.width == 0 and n.stretch_order > 0 and after ~= nil and after.id == penalty and after.penalty <= -10000
end

function L.install(M)
  local F = M.flow
  if not F then return end
  local K = F.qed_api
  local owner_attr, slot_attr = K.owner_attr, K.slot_attr
  local line_attr = luatexbase.new_attribute('relatex.line')

  local function joined()
    local notes = rawget(_G, 'ltd_external_notes')
    return M.in_caption() or notes ~= nil and notes.in_title()
  end

  luatexbase.add_to_callback('pre_linebreak_filter', function(head)
    if joined() then return true end
    for n in node.traverse_id(glue, head) do
      if forced(n) then
        local line = {}
        if opening(n.next, line) == 'text' then
          lines = lines + 1
          for _, printed in ipairs(line) do node.set_attribute(printed, line_attr, lines) end
        end
      end
    end
    return true
  end, 'relatex.forced_lines')

  -- The line whose opening is being shipped. A saved box used again carries the same number, after other text or in
  -- another paragraph: each copy opens its own line.
  local audit, open, open_owner = F.audit_text_language
  function F.audit_text_language(n, page)
    audit(n, page)
    if n.id ~= glyph and n.id ~= rule then return end
    local owner, slot = node.has_attribute(n, owner_attr), node.has_attribute(n, slot_attr)
    if not owner or not slot then return end
    local line = node.has_attribute(n, line_attr)
    if not line then open = nil
    elseif line ~= open or owner ~= open_owner then
      open, open_owner = line, owner
      K.emit()('slot_fact', {type = 'forced_line', page = page, owner = owner, slot = slot})
    end
  end
end

return L
