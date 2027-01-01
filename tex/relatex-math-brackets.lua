-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- mathtools' \underbracket and \overbracket: a table of two rows, the formula and a row of three rules, the ends of the bracket and
-- the line stretched between them. TeX prints no sign there: the row is read as the bracket it draws, one stretchy sign under or
-- over the formula, as a brace of several pieces is.
local M = {}
local hlist, vlist, glue, rule = node.id('hlist'), node.id('vlist'), node.id('glue'), node.id('rule')

-- What a box prints: its nodes but the spaces, and nil when it holds more than limit.
local function printed(box, limit)
  local found = {}
  for n in node.traverse(box.head) do
    if n.id ~= glue or n.leader then found[#found + 1] = n end
    if #found > limit then return nil end
  end
  return found
end

-- The sign a row of three rules draws: the line at the foot of its ends is that of a bracket under a formula, at their head of one over it.
local function sign_of(row)
  local parts = printed(row, 3)
  while parts and #parts == 1 and parts[1].id == hlist do parts = printed(parts[1], 3) end
  if not parts or #parts ~= 3 then return nil end
  local left, line, right = parts[1], parts[2], parts[3]
  if left.id ~= rule or right.id ~= rule or line.id ~= glue or line.leader.id ~= rule then return nil end
  if left.width ~= right.width or left.height ~= right.height or left.depth ~= right.depth then return nil end
  line = line.leader
  -- The other side of an end is left open (as high or deep as the line). An end that stands out on both sides of the line is that of
  -- a dimension line.
  if left.height > 0 and left.depth <= 0 and line.depth > 0 and line.height <= 0 then return '⎵', {line, left, right} end
  if left.depth > 0 and left.height <= 0 and line.height > 0 and line.depth <= 0 then return '⎴', {line, left, right} end
  return nil
end

-- The row of the formula, the bracket of the other one and its rules, the long line first; nil for any other box.
function M.read(box)
  local rows = box.id == vlist and {} or nil
  for n in node.traverse(rows and box.head) do
    if n.id == hlist then rows[#rows + 1] = n elseif n.id == rule or n.id == vlist then return nil end
  end
  if not rows or #rows ~= 2 then return nil end
  local sign, rules = sign_of(rows[2])
  if sign == '⎵' then return rows[1], sign, rules end
  sign, rules = sign_of(rows[1])
  if sign == '⎴' then return rows[2], sign, rules end
  return nil
end

return M
