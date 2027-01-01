-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Marks set under a letter by hand (relatex-flow.lua): \d, \b, \c, \k and \textcommabelow put the letter and a full stop, a
-- macron, a cedilla, an ogonek or a comma in two rows over one another where the font has no such letter. The mark's row
-- then reads as the combining sign of its letter: "Phạm", not "Pha.m" (decision 285).
local L = {}

local DOT, MACRON, COMMA, CEDILLA = utf8.char(0x323), utf8.char(0x331), utf8.char(0x326), utf8.char(0x327)
-- Unicode names these letters with a cedilla, though the sign under them is a comma.
local COMMA_LETTERS = {G = true, k = true, K = true, l = true, L = true, n = true, N = true, r = true, R = true}

-- Whether a text ends in a letter, which may have an accent of its own already.
local function ends_in_letter(text)
  local last = utf8.offset(text, -1)
  if not last then return false end
  local code = utf8.codepoint(text, last)
  return code >= 0x300 and code <= 0x36F or unicode.utf8.find(text:sub(last), '%a') ~= nil
end

-- The combining sign of the one glyph of a mark's row, whose own reading is text, under the letter before it; nil for a sign
-- that is no mark. drawn is what the glyph is when \accent sets it (relatex-text-symbols.accent), lower whether it
-- is set lower than its letter: a cedilla hangs by its own shape, but a full stop may stand over a letter (a hand-made ṡ).
local function mark_under(text, drawn, letter, lower)
  if not letter or not ends_in_letter(letter) then return nil end
  if drawn == CEDILLA or drawn == utf8.char(0x328) then return drawn end
  if not lower then return nil end
  if text == '.' then return DOT end
  if drawn == utf8.char(0x304) then return MACRON end
  return text == ',' and (COMMA_LETTERS[letter:sub(-1)] and CEDILLA or COMMA) or nil
end

function L.install(M)
  if M.flow then M.flow.mark_under = mark_under end
end

return L
