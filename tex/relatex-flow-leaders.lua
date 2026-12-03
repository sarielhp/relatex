-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- A flow rule as an area module: relatex-flow.lua tests the word-space rules
-- registered in M.word_space_rules; this one, from the flow file, reads soul's leaders as word spaces. Always loaded
-- (tex/relatex-modules.json, slot lua): the rule is gated by the node shape, which a class copying soul's code makes too.
local L = {}
local glue, rule = node.id('glue'), node.id('rule')

-- soul's \hl, \ul and \st set each interword space as rule leaders over the font's own interword
-- glue (the highlight or line painted across the gap): that gap is a word space ("Asymmetric
-- encryption", slides/0018). A rule fill (\hrulefill: no width) or a fixed drawn line (no stretch
-- or shrink, or one far from the font's space) is no word.
local function leader_word_space(n, state)
  if n.id ~= glue or not n.leader or n.leader.id ~= rule or not state.font then return false end
  if n.stretch_order ~= 0 or n.shrink_order ~= 0 or (n.stretch == 0 and n.shrink == 0) then return false end
  local parameters = font.getfont(state.font)
  local space = parameters and parameters.parameters.space or 0
  return space > 0 and n.width >= space / 2 and n.width <= space * 2
end

function L.install(M)
  if M.flow then M.flow.word_space_rules[#M.flow.word_space_rules + 1] = leader_word_space end
end

return L
