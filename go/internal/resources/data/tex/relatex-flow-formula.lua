-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- The boxes of a formula in a paragraph. relatex-flow.lua asks here before it takes the glue or the rows of a box for the
-- end of a word: those of a fraction or of scripts set the formula and stand between no words. A slot lua module of
-- tex/relatex-modules.json.
local L = {}
local glyph, hlist, vlist, math_node = node.id('glyph'), node.id('hlist'), node.id('vlist'), node.id('math')

function L.install(M)
  local F = M.flow
  if not F then return end

  -- Whether the list is a part of a formula: its first glyph is a formula's and no math node opens the formula in it.
  -- Nil when it holds no glyph. A fraction's denominator is one, centred under a wider numerator by glue on both sides:
  -- "$\frac{\min\{2,p\}}{2}$, one" is no "2 ,".
  local function formula_part(list)
    for n in node.traverse(list) do
      if n.id == math_node then return false end
      if n.id == glyph then return F.qed_api.math().identity(n) ~= nil end
      if n.id == hlist or n.id == vlist then
        local inner = formula_part(n.head)
        if inner ~= nil then return inner end
      end
    end
  end
  F.formula_part = formula_part

  -- Whether a row of a formula's box has no glyph: the superscript of "name$^{}_{HK}$" is no line over the subscript.
  function F.empty_formula_row(rows, row)
    return formula_part(row.head) == nil and formula_part(rows) == true
  end

  -- Whether a row of a formula's box is the last with a glyph: the subscript of "$G_{}^{++}$, as" is an empty row, and the
  -- superscript over it ends no word. Scripts that are all empty have no glyph to tell the formula by, but no width either
  -- (hairline: the greatest gap that is none). An empty row over a subscript ends no word either.
  function F.last_formula_row(rows, row, box, hairline)
    if F.empty_formula_row(rows, row) then return true end
    local after = row.next
    while after do
      if (after.id == hlist or after.id == vlist) and formula_part(after.head) ~= nil then return false end
      after = after.next
    end
    local part = formula_part(rows)
    if part == nil then return box ~= nil and box.width <= hairline end
    return part
  end
end

return L
