-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- The spoken names of signs that have no Unicode character (relatex-math-sign-words.txt): MathML shows them as U+FFFD, and the
-- name is the token's intent, a literal a speech engine says.
local M = {}

local words
local function load_words()
  words = {}
  local path = kpse.find_file('relatex-math-sign-words.txt')
  local file = path and io.open(path, 'r')
  assert(file, 'relatex-math-sign-words.txt is missing')
  for line in file:lines() do
    local name, spoken = line:match('^([^#;][^;]*);(.+)$')
    if name then words[name] = spoken end
  end
  file:close()
end

-- The words of a sign by its glyph name, "not" before those of a struck form; nil for an unlisted one.
function M.words(name)
  if not words then load_words() end
  if type(name) ~= 'string' then return nil end
  local struck = name:match('^(.+)_uni0338$')
  local spoken = words[struck or name]
  return spoken and struck and 'not ' .. spoken or spoken
end

local function sign_name(token)
  local nodes = token[':nodes']
  local first = nodes and #nodes == 1 and nodes[1]
  if not (first and first.fam and first.char and tex.getfontoffamily) then return nil end
  local id = tex.getfontoffamily(first.fam, 0)
  if not id or id == 0 then return nil end
  local command = require('relatex-math-remap').mathabx_command(tex.fontname(id), first.char)
  return command and 'mathabx/' .. command or require('relatex-glyph-names').name(id, first.char)
end

-- Give every token of tree that shows an unreadable sign the intent with the sign's name.
function M.name(tree)
  if type(tree) ~= 'table' then return end
  if tree[1] == '\u{FFFD}' and not tree.intent then
    local spoken = M.words(sign_name(tree))
    if spoken then tree.intent = spoken:gsub(' ', '-') end
  end
  for _, child in ipairs(tree) do M.name(child) end
end

return M
