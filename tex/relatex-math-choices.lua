-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- TeX puts the chosen branch of a \mathchoice in its place before it sets the spaces of a formula: the first and the last sign of the
-- branch have those of their class. LuaMML converts the branch by itself and sees no sign across its edges: the space of the binary sign
-- in "p \lor \Ring q" went behind the ring, and one after a relation was lost (papers2/0469, decision 220). On the copy LuaMML reads,
-- the branch takes the place of the choice, as in TeX.
local M = {}
local branches = {'display', 'text', 'script', 'scriptscript'}
local ids
local function kinds()
  ids = ids or {choice = node.id('choice'), style = node.id('style'), fraction = node.id('fraction'), list = node.id('sub_mlist')}
  return ids
end

local take
local function field(owner, name, style)
  local box = owner[name]
  if box and node.is_node(box) and box.id == ids.list and box.head then box.head = take(box.head, style) end
end

local FIELDS = {nucleus = true, sub = true, sup = true, degree = true}
local function children(n, style)
  if n.id == ids.fraction then
    field(n, 'num', style + 2 - style // 6 * 2)
    field(n, 'denom', style // 2 * 2 + 3 - style // 6 * 2)
    return
  end
  for name in pairs(FIELDS) do
    if node.has_field(n, name) then
      field(n, name, name == 'nucleus' and style or name == 'degree' and 6 or style // 4 * 2 + 4 + style % 2)
    end
  end
end

-- Puts first ... its last node, or nothing, in the place of n; returns what stands there now and the head of the list.
local function replace(head, n, first)
  local before, after = n.prev, n.next
  if n == head then before = nil end
  n.next, n.prev = nil, nil
  node.free(n)
  if first then
    local last = node.tail(first)
    last.next = after
    if after then after.prev = last end
    first.prev = before
  elseif after then after.prev = before
  end
  local now = first or after
  if not before then return now, now end
  before.next = now
  return now, head
end

function take(head, style)
  local n = head
  while n do
    if n.id == ids.choice then
      local name = branches[style // 2 + 1]
      local chosen = n[name]
      n[name] = nil
      n, head = replace(head, n, chosen)
    else
      if n.id == ids.style then style = n.subtype else children(n, style) end
      n = n.next
    end
  end
  return head
end

-- The list with every choice replaced by its branch; style is the numeric style the list is set in.
function M.take(head, style)
  kinds()
  return take(head, style)
end

return M
