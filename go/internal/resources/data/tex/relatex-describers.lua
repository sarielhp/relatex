-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- The descriptions an author writes as an argument of a macro of their own (relatex-describers.sty, decision 277): the words
-- of the calls that are open, the innermost last. relatex-graphics.lua asks for them as it records what the author says of a
-- graphic.
local ltd = require('relatex')
local M = {}
local open = {}

-- The commands of a macro's name in the order of \ltd@describer@meanings.
local ITSELF, OPTIONAL, ROBUST, ROBUST_OPTIONAL, DOCUMENT = 1, 2, 3, 4, 5

local function parameters(meaning)
  local before = meaning:match('^[^#]-macro:(.-)%->') or ''
  local most = 0
  for number in before:gmatch('#(%d)') do most = math.max(most, tonumber(number)) end
  return most
end

-- Which command takes the macro's arguments, and how many: the one the macro's own meaning leads to. A command of an
-- earlier definition may still stand beside it.
local function taker(name, meanings)
  local at = ITSELF
  if meanings[ROBUST] ~= '' and meanings[ITSELF]:find('\\protect \\' .. name .. '  ', 1, true) then at = ROBUST end
  if parameters(meanings[at]) > 0 then return at, parameters(meanings[at]) end
  local behind = at == ROBUST and ROBUST_OPTIONAL or OPTIONAL
  if meanings[behind] ~= '' and meanings[at]:find('\\\\' .. name .. ' ', 1, true) then return behind, parameters(meanings[behind]) end
  if meanings[DOCUMENT] ~= '' and meanings[ITSELF]:find('\\' .. name .. ' code', 1, true) then
    return DOCUMENT, parameters(meanings[DOCUMENT])
  end
  return at, 0
end

local function unusable(name, argument, count, fields)
  fields.name, fields.argument, fields.parameters = name, argument, count
  ltd.graphics.description_macro(fields)
end

function M.declare(name, argument, text)
  local meanings = {}
  for line in text:gmatch('([^\n]*)\n') do meanings[#meanings + 1] = line end
  local at, count = taker(name, meanings)
  local usable = argument <= count
  token.set_macro('ltd@describer@inner', usable and tostring(at) or '0')
  if not usable then unusable(name, argument, count, {defined = meanings[ITSELF]:find('macro:', 1, true) ~= nil}) end
end

function M.unhookable(name, argument) unusable(name, argument, argument, {defined = true, unhookable = true}) end

function M.begin(words)
  open[#open + 1] = words
  ltd.hook_enter('describers')
end
function M.finish()
  open[#open] = nil
  ltd.hook_leave('describers')
end

-- What the author says of the graphic that is placed now, nil outside such a macro or for an empty argument. A page
-- that is shipped out meanwhile has its own pictures, in the running head.
ltd.graphics.author_words = function()
  local words = open[#open]
  return words and not status.output_active and words:find('%S') and words or nil
end

ltd.describers = M
return M
