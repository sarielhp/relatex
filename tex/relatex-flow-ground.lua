-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- The ground of a black box: \colorbox{black}{\color{white}...}. Black is every rule's default, so a black rule is an
-- ordinary line, bar, square or strut unless text stands on it. relatex-flow.lua asks here at shipout about a rule in a
-- box of no width (\rlap); the answer reads the page and changes nothing. A slot lua module of tex/relatex-modules.json.
-- Here too: how far a rule reaches out of the box it is painted in.
local L = {}
local glyph, rule, hlist, vlist = node.id('glyph'), node.id('rule'), node.id('hlist'), node.id('vlist')
local disc = node.id('disc')
local LINE = 1 -- the subtype of an hlist that is a line of a paragraph
local BLACK = '#000000'
-- The least height plus depth of a ground (4 pt), that of any other fill (contrast.FillOfSpan).
local MINIMUM = 262144
-- How far a letter may reach over the ground's edge (half a point): a round letter goes a little below the baseline.
local OVERSHOOT = 32768

function L.install(M)
  local F = M.flow
  if not F then return end

  -- Whether a glyph of the list is painted in a colour other than black with its middle between low and high, heights
  -- over the list's baseline (nil inside a vertical list, whose own box was measured). stack is the color stack where the
  -- list starts. A colour without an RGB value (a spot colour) proves nothing.
  local function coloured(head, stack, low, high)
    for n in node.traverse(head) do
      F.color_step(stack, n)
      if n.id == glyph then
        local middle = (n.height - n.depth) / 2 + n.yoffset
        if (F.color_hex(stack[#stack]) or BLACK) ~= BLACK and (not low or low <= middle and middle <= high) then return true end
      elseif n.id == hlist and coloured(n.head, stack, low and low + n.shift, high and high + n.shift)
          or n.id == vlist and coloured(n.head, stack) or n.id == disc and coloured(n.replace, stack, low, high) then
        return true
      end
    end
    return false
  end

  -- Whether a box with a width follows in the list.
  local function box_follows(n)
    n = n.next
    while n and not ((n.id == hlist or n.id == vlist) and n.width > 0) do n = n.next end
    return n ~= nil
  end

  -- The box of no width the rule stands in, the line around it and how far its boxes raise the rule; nil unless all are
  -- horizontal lists. When nothing follows it in a box of no width either (listings), that box is meant, if it starts where
  -- the rule does. stack follows the colours to the end of the box.
  local function overlay_of(n, boxes, stack)
    local child, raised = n, 0
    for i = #boxes, 2, -1 do
      local box, around = boxes[i], boxes[i - 1]
      if box.id ~= hlist or around.id ~= hlist then return nil end
      local after = child.next
      while after do
        F.color_step(stack, after)
        after = after.next
      end
      raised = raised - box.shift
      if box.width == 0 then
        local starts = box == around.head or node.rangedimensions(around, around.head, box) == 0
        if around.width ~= 0 or not starts or box_follows(box) then return box, around, raised end
      end
      child = box
    end
  end

  -- BLACK for a rule painted under the boxes after it in its line when one of them holds coloured text and lies within
  -- the rule on all four sides, else nil. boxes are the boxes around the rule, outermost first, scale the page's
  -- vertical scale. Text that only starts on the rule (a square or a change bar in an \rlap) or stands above it (a
  -- heading over a thick line) does not make it a ground, nor does black text.
  local function ground(n, boxes, scale)
    local stack = F.color_stack()
    if F.color_hex(stack[#stack]) ~= BLACK or (n.height + n.depth) * scale < MINIMUM then return nil end
    local overlay, line, raised = overlay_of(n, boxes, stack)
    local box = overlay and overlay.next
    while box do
      if box.id == glyph or box.id == rule or box.id == disc then return nil end
      F.color_step(stack, box)
      if (box.id == hlist or box.id == vlist) and box.width > 0 then
        local x = node.rangedimensions(line, overlay, box)
        if x < 0 or x + box.width > n.width then return nil end
        local low, high = raised - n.depth + box.shift, raised + n.height + box.shift
        local within = box.height <= high + OVERSHOOT and -box.depth >= low - OVERSHOOT
        if box.id == vlist then low, high = nil, nil end
        if coloured(box.head, stack, low, high) and within then return BLACK end
      end
      box = box.next
    end
  end

  local function offset_in(container, child)
    if container.id == vlist then return node.has_field(child, 'shift') and child.shift or 0 end
    return child == container.head and 0 or node.rangedimensions(container, container.head, child)
  end

  -- Whether letters are set anywhere in the list.
  local function words(head)
    for n in node.traverse(head) do
      if n.id == glyph or n.id == disc or (n.id == hlist or n.id == vlist) and words(n.head) then return true end
    end
    return false
  end

  -- A rule inside a box narrower than itself (\rlap, \llap: a \colorbox or listing background) is painted under what follows; its
  -- margins place it as in that box, nil for any other rule. boxes are the boxes around the rule, outermost first. A rule in a
  -- line of a paragraph with words, which stands in such a box as a whole (a title page in \makebox[0pt][l]), is an ordinary rule of
  -- its line and the ground of nothing (decision 272).
  function F.overlay_margins(n, boxes)
    if n.width <= 0 then return nil end
    local in_line = false
    for i = #boxes, 1, -1 do
      local outer = boxes[i]
      if outer.id == hlist and outer.width < n.width then
        if in_line and words(outer.head) then return nil end
        local x, child = 0, n
        for j = #boxes, i, -1 do
          x = x + offset_in(boxes[j], child)
          child = boxes[j]
        end
        return x, outer.width - x - n.width
      end
      in_line = in_line or outer.id == hlist and outer.subtype == LINE
    end
  end

  -- An error here leaves the rule an ordinary black one and is declared (a hook_unattached diagnostic, each error once).
  function F.black_ground(n, boxes, scale)
    local read, color = pcall(ground, n, boxes, scale)
    if read then return color end
    M.hook_skipped('black-ground', tostring(color):sub(1, 200))
  end
end

return L
