-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- The flow records one space for every gap between two words, a \quad too: "5. \quad for each" lost its indent (papers6/0933,
-- decision 226). The gap before an item that is an em or more wide by the author's own glue and kerns is recorded with its width, in
-- sp, at the owner and slot of the item behind it. A fill (\hfil, no width of its own) is none, nor is the indent of a paragraph,
-- a cell or a line, nor the room between two boxes that were read before (the panels of a figure). TeX's list is read, not touched.
local M = {}
local LEAST = 0.9 -- of an em
local ROUNDING = 2 -- sp
local hlist, whatsit, kern = node.id('hlist'), node.id('whatsit'), node.id('kern')
local save, literal = node.subtype('pdf_save'), node.subtype('pdf_literal')

-- add widens the gap before the next item. What a vertical list adds (the \kern\fboxsep over the words of xcolor's \fbox) is no width.
function M.add(state, amount)
  if (state.gap_width or 0) == 0 then state.gap_height = 0 end
  state.gap_width = (state.gap_width or 0) + amount
  if state.in_vlist then state.gap_height = (state.gap_height or 0) + amount end
end

-- The graphics package sets a scaled, turned or included thing in a box of no width, beside a kern, in one box around both: the kern is the
-- room of the thing itself and no space ("\includegraphics{...}, two"; decision 235). Its mark is what the box of no width holds: the
-- literals that place the thing, or, for a thing as it is, one more box of no width; the kern is then as wide as the box around.
-- pgf sets a drawing the same way, with a skip for the part of it at the left of its origin (decision 236).
local function parts(box)
  local first, count = nil, 0
  for part in node.traverse(box.head) do
    first, count = first or part, count + 1
  end
  return first, count
end

local function empty(part) return part and part.id == hlist and part.width == 0 and part.head ~= nil end

-- pgf's room: a skip and the drawing, in a box whose width pgf set (that of an author's \hbox{\hspace{2em}\rlap{...}} is the skip itself, and
-- \makebox[6em][r] has a fill).
-- Inside it a word has its place by a skip in a box of no width: for the first word that is room of the drawing too, behind another word a gap.
local function drawing_room(n, box, count, state)
  if n.id == kern or n.stretch ~= 0 or n ~= parts(box) then return false end
  if count == 2 and math.abs(n.width - box.width) > ROUNDING then
    state.drawing_from = #state.items
    return true
  end
  return count == 3 and box.width == 0 and state.drawing_from == #state.items
end

-- n is a kern or a skip in the list of box.
function M.own_room(n, box, state)
  if not box or box.id ~= hlist or not box.head then return false end
  local placed, plain, drawn, count = false, false, false, 0
  for part in node.traverse(box.head) do
    count = count + 1
    if count > 3 then return false end
    if empty(part) then
      local first, inner = parts(part)
      placed = placed or first ~= nil and first.id == whatsit and first.subtype == save
      drawn = drawn or first ~= nil and first.id == whatsit and first.subtype == literal
      plain = plain or inner == 1 and empty(first)
    end
  end
  if drawn and drawing_room(n, box, count, state) then return true end
  return placed or plain and n.id == kern and math.abs(math.abs(n.kern) - box.width) <= ROUNDING
end

-- A rule is no word: the kerns around the rules of xcolor's \fbox go back over its words.
-- box is the owner that read the item's box before, nil for a word of the list itself or a formula.
function M.record(emit, state, item, owner, box, hairline)
  local boxed = state.wide_space_box
  state.wide_space_box = box
  if box and boxed and box ~= boxed then return end
  local parameters = state.font and font.getfont(state.font)
  local quad = parameters and parameters.parameters.quad or 0
  local width, last, slot = (state.gap_width or 0) - (state.gap_height or 0), state.space_glue, #state.items + 1
  local before = state.items[slot - 1]
  if not before or before.type == 'unsupported' or item.type == 'unsupported' then return end
  if state.starts[slot] or state.breaks and state.breaks[slot - 1] or before.table_cell ~= item.table_cell then return end
  if item.space ~= ' ' or quad <= 0 or width < LEAST * quad or last and (last.width or 0) <= hairline then return end
  emit('slot_fact', {type = 'wide_space', owner = owner, slot = slot,
    width = math.floor(width + 0.5), quad = math.floor(quad + 0.5)})
end

return M
