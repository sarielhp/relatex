-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- A picture in a box of its own size in a line of text (relatex-flow.lua): the package graphbox sets every picture as a
-- paragraph in a \parbox as wide as the picture. That paragraph is no paragraph of the document: the picture stands in
-- the line, as \includegraphics alone sets it. In a section the context says so; before the first one there is none
-- (decision 279).
local L = {}

local glyph, rule, hlist, vlist = node.id('glyph'), node.id('rule'), node.id('hlist'), node.id('vlist')

-- How far two widths of one picture differ through rounding, a tenth of a point.
local near = 6554

-- The one mark a list prints, looked for in the boxes it holds, and whether a box around it is as wide as asked: a scaled
-- picture is drawn in boxes of no width and of its own size. false when the list prints more than one mark.
local function only_mark(head, width, found, fits)
  for n in node.traverse(head) do
    if n.id == glyph or n.id == rule and n.width ~= 0 and n.height + n.depth > 0 then
      if found then return false end
      found, fits = n, math.abs(n.width - width) <= near
    elseif n.id == hlist or n.id == vlist then
      local before = found
      found, fits = only_mark(n.head, width, found, fits)
      if found == false then return false end
      if found ~= before and math.abs(n.width - width) <= near then fits = true end
    end
  end
  return found, fits
end

-- The one line a vertical box holds; nil when it holds more than that.
local line_subtype = 1
for id, name in pairs(node.subtypes('hlist')) do if name == 'line' then line_subtype = id end end
local function only_line(box)
  local line
  for n in node.traverse(box.head) do
    if n.id == hlist or n.id == vlist then
      if line or n.id ~= hlist or n.subtype ~= line_subtype then return nil end
      line = n
    end
  end
  return line
end

-- The picture a vertical box holds in one line and nothing else, when the box is as wide as it; nil otherwise. graphics
-- names the picture a node is. Asked for the boxes of the line only: a picture in a small page of words stays there.
local function alone(box, graphics)
  if box.id ~= vlist or not graphics then return nil end
  local line = only_line(box)
  if not line then return nil end
  local mark, fits = only_mark(line.head, box.width, nil, false)
  return mark and fits and mark.id == rule and graphics.identity(mark) and mark or nil
end

function L.install(M)
  if M.flow then M.flow.lone_picture = alone end
end

return L
