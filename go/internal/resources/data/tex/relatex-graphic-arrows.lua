-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- The arrows of an xy-pic diagram a formula holds ({\xymatrix{...}}, papers6/0499), read as the arrow signs they paint.
-- xy-pic sets an arrow as its tail, its labels, its head and then its shaft (xy.tex, \ar). A head is two half tips of the
-- same direction, from an "a" font (xyatip10, xycmat10, xyeuat10 ...: the half to the left of the direction) and a "b" font
-- (xybtip10 ...); xy.tex's \Tip@@ and \Ttip@@ spread the halves for a double and a triple arrow. The slot is the direction:
-- 128 steps round the circle, 47 to the right and 79 up. A tail is a hook (two curls of xybsql10), a bar (one stroke of
-- xydash10) or a tip. Whatever this reading does not know stays without a character, which the converter declares.
local M = {}

local STEPS, RIGHT, EIGHTH = 128, 47, 16
local PIECES = {
  xyatip = 'a', xycmat = 'a', xyeuat = 'a', xyluat = 'a', xybtip = 'b', xycmbt = 'b', xyeubt = 'b', xylubt = 'b',
  xybsql = 'curl', xydash = 'stroke',
}
-- The signs by direction, from the right counterclockwise in eighths of a turn; a missing one has no character.
local function signs(right, northeast, up, northwest, left, southwest, down, southeast)
  return {[0]=right, northeast, up, northwest, left, southwest, down, southeast}
end
local HEADS = {[0] = signs('→', '↗', '↑', '↖', '←', '↙', '↓', '↘'), [8] = signs('⇒', '⇗', '⇑', '⇖', '⇐', '⇙', '⇓', '⇘'),
  [10] = signs('⇛', nil, '⤊', nil, '⇚', nil, '⤋')}
local HALVES = {a = signs('⇀', nil, '↿', nil, '↽', nil, '⇂'), b = signs('⇁', nil, '↾', nil, '↼', nil, '⇃')}
local TWO_HEADED = signs('↠', nil, '↟', nil, '↞', nil, '↡')
local TAILED = signs('↣', nil, nil, nil, '↢')
local BOTH = {[0] = signs('↔', '⤢', '↕', '⤡', '↔', '⤢', '↕', '⤡'), [8] = signs('⇔', nil, '⇕', nil, '⇔', nil, '⇕')}
local FROM = {curl = signs('↪', '⤤', nil, '⤣', '↩', '⤦', nil, '⤥'), stroke = signs('↦', nil, '↥', nil, '↤', nil, '↧')}
-- Two heads at most this far apart are the two of one end (xy.tex sets them \jot, 3pt, apart).
local NEAR = 4 * 65536
-- The kind of piece a font holds ('a', 'b', 'curl', 'stroke'), or nil.
local function piece_kind(n)
  local found = font.getfont(n.font) or (font.getcopy and font.getcopy(n.font))
  local family = found and type(found.name) == 'string' and found.name:match('^(xy%a+)%d+')
  return PIECES[family]
end

local function key_of(n) return node.direct.todirect(n) end

local glyph, rule, glue, whatsit = node.id('glyph'), node.id('rule'), node.id('glue'), node.id('whatsit')
local hlist, vlist = node.id('hlist'), node.id('vlist')
local literal = node.subtype('pdf_literal')

-- The pieces of the box in the order TeX set them, each with its place: {kind, slot, x, y, key}; {kind = 'shaft'} for a
-- rule, a leader or a literal (what draws a shaft), {kind = 'ink'} for any other glyph (a cell or a label).
local function collect(box, position, x0, y0, events)
  local top = box.height
  for n in node.traverse(box.head) do
    local x, baseline
    x, baseline, top = position(box, n, top)
    if n.id == hlist or n.id == vlist then collect(n, position, x0 + x, y0 + baseline, events)
    elseif n.id == glyph then
      local kind = piece_kind(n)
      events[#events + 1] = {kind = kind or 'ink', slot = kind and n.char, x = x0 + x, y = y0 + baseline, key = key_of(n)}
    elseif n.id == rule and n.width > 0 or n.id == glue and n.leader or n.id == whatsit and n.subtype == literal then
      events[#events + 1] = {kind = 'shaft'}
    end
  end
  return events
end

local function eighth(slot) return ((slot - RIGHT + EIGHTH // 2) // EIGHTH) % 8 end

-- The unit that starts at events[index] and how many pieces it has: a tip (both halves), a half tip or a tail.
local function unit(events, index)
  local first, second = events[index], events[index + 1]
  local spread = first.kind == 'a' and second and second.kind == 'b' and (second.slot - first.slot) % STEPS
  if spread and HEADS[spread] then
    return {kind = 'tip', spread = spread, slot = (first.slot + spread // 2) % STEPS, at = second, keys = {first.key, second.key}}, 2
  end
  if first.kind == 'curl' and second and second.kind == 'curl' then
    return {kind = 'curl', at = first, keys = {first.key, second.key}}, 2
  end
  return {kind = first.kind, slot = first.slot, at = first, keys = {first.key}}, 1
end

-- The sign of a tail and its head, or nil where no character is that arrow. TeX sets both before the arrow's shaft, so two
-- pieces with no shaft between them are one arrow's.
local function joined(tail, head)
  if head.kind ~= 'tip' then return nil end
  local direction = eighth(head.slot)
  if FROM[tail.kind] then return head.spread == 0 and FROM[tail.kind][direction] or nil end
  if tail.kind ~= 'tip' or tail.spread ~= head.spread then return nil end
  local turn = (head.slot - tail.slot) % STEPS
  if turn == STEPS // 2 then return BOTH[head.spread] and BOTH[head.spread][direction] end
  if turn ~= 0 or head.spread ~= 0 then return nil end
  local x, y = head.at.x - tail.at.x, head.at.y - tail.at.y
  return (x * x + y * y <= NEAR * NEAR and TWO_HEADED or TAILED)[direction]
end

-- The place of the sign's left edge and baseline from the head's point: the sign ends where the head does.
local function offset(slot, em)
  local direction = eighth(slot)
  local across = ({[0]=1, 0.8, 0, -0.8, -1, -0.8, 0, 0.8})[direction]
  local up = ({[0]=0, 0.8, 1, 0.8, 0, -0.8, -1, -0.8})[direction]
  local width = across == 0 and 0.5 or 1
  return math.floor(em * (-across - width) / 2), math.floor(em * (-0.45 * up - 0.25))
end

local function single(found)
  if found.kind == 'tip' then return HEADS[found.spread][eighth(found.slot)] end
  return HALVES[found.kind] and HALVES[found.kind][eighth(found.slot)]
end

-- What each glyph of the diagram's arrows reads as, by its node: {text, x, y} on the first piece of a sign, false on its
-- other pieces; a glyph it does not hold keeps the reading it had. position(box, n, top) is a node's place in its box
-- (relatex-external-boxes); em is the size of the formula's signs.
function M.read(box, position, em)
  local events, readings = collect(box, position, 0, 0, {}), {}
  local function set(found, text)
    for _, key in ipairs(found.keys) do readings[key] = false end
    local x, y = offset(found.slot, em)
    readings[found.keys[1]] = {text = text, x = x, y = y}
  end
  local tail, index, drawn = nil, 1, false
  while index <= #events do
    local kind = events[index].kind
    if kind == 'shaft' then tail, index = nil, index + 1
    elseif kind == 'ink' then drawn, index = false, index + 1
    -- The strokes right after a head are its shaft (a slanted one, where no driver draws lines).
    elseif drawn and (kind == 'stroke' or kind == 'curl') then
      readings[events[index].key] = false
      tail, index = nil, index + 1
    else
      local found, length = unit(events, index)
      local both, sign = tail and joined(tail, found), single(found)
      if both then
        for _, key in ipairs(tail.keys) do readings[key] = false end
        sign = both
      end
      if sign then set(found, sign) end
      tail, index, drawn = found, index + length, sign ~= nil
    end
  end
  return readings
end

return M
