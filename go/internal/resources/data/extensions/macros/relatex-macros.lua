-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
--
-- The part of `relatex macros` inside TeX: at every file boundary it looks which control sequences changed their
-- meaning and remembers whether the file read was one of the paper's or one of the TeX tree. At \begin{document} it
-- writes, as JSON, what TeX knows of the names the source reader asked about and of the names the paper's files touched.
-- Environment: RELATEX_MACROS_OUT (the JSON to write), RELATEX_MACROS_NAMES (one name a line), RELATEX_MACROS_SOURCE
-- (the copy of the paper), RELATEX_MACROS_COMMANDS (commands, one a line, whose number of arguments is asked). It is loaded by relatex-macros.sty only.

ltdmacros = ltdmacros or {}
local M = ltdmacros

local create, hashtokens = token.create, tex.hashtokens
local source = os.getenv('RELATEX_MACROS_SOURCE') or ''

local previous = {}  -- name -> meaning key at the last look
local paper = {}     -- name -> { files = {}, hides = bool, replaced = file }
local tree = {}      -- name -> true once the TeX tree (or the format) defined it
local asked = {}     -- names the source reader asked about
local stack = { { file = 'format', own = false } }

local function key(name)
  local t = create(name)
  if not t or t.cmdname == 'undefined_cs' then return nil end
  return t.command * 4294967296 + t.mode
end

local function own_change(name, file)
  local entry = paper[name]
  if not entry then
    entry = { files = {}, hides = tree[name] == true }
    paper[name] = entry
  end
  if entry.files[#entry.files] ~= file then entry.files[#entry.files + 1] = file end
end

local function other_change(name, file)
  tree[name] = true
  if paper[name] then paper[name].replaced = file end
end

-- look attributes every change since the last look to the file being read.
local function look(at)
  local names = hashtokens()
  for i = 1, #names do
    local name = names[i]
    if name ~= '' then
      local k = key(name)
      if k and previous[name] ~= k then
        previous[name] = k
        if at.own then
          own_change(name, at.file)
        elseif not at.late or not asked[name] then
          other_change(name, at.file)
        else
          own_change(name, at.file)
        end
      end
    end
  end
end

local function read_names()
  local path = os.getenv('RELATEX_MACROS_NAMES')
  local handle = path and io.open(path, 'r')
  if not handle then return end
  for line in handle:lines() do asked[line] = true end
  handle:close()
end

-- A file is the paper's when it is found in the copy of the paper: under it, or by a relative name.
local function paper_file(path, name)
  if path ~= '' then name = path .. '/' .. name end
  local found = kpse.find_file(name, 'tex') or name
  if found:sub(1, 2) == './' then return true, found:sub(3) end
  if found:sub(1, 1) ~= '/' then return true, found end
  if source ~= '' and found:sub(1, #source + 1) == source .. '/' then return true, found:sub(#source + 2) end
  return false, found
end

function M.enter(path, name)
  look(stack[#stack])
  local own, file = paper_file(path, name)
  stack[#stack + 1] = { file = file, own = own }
end

function M.leave()
  if #stack < 2 then return end
  look(table.remove(stack))
end

function M.preamble_done()
  look(stack[#stack])
  -- What LaTeX runs at \begin{document} is the tree's, except the definitions the paper delayed to it.
  stack = { { file = 'begindocument', own = false, late = true } }
end

local escapes = { ['"'] = '\\"', ['\\'] = '\\\\', ['\n'] = '\\n', ['\r'] = '\\r', ['\t'] = '\\t' }

local function quote(text)
  return '"' .. text:gsub('[%c"\\]', function(c) return escapes[c] or string.format('\\u%04x', c:byte()) end) .. '"'
end

-- The names a command's body may be kept under: itself, \NAME behind an optional argument, "NAME " of a robust command,
-- "NAME code" of \NewDocumentCommand.
local function variants(name)
  return { name, '\\' .. name, name .. ' ', '\\' .. name .. ' ', name .. ' code', 'etb@tgl@' .. name }
end

local scratch = 'relatex macros meaning' -- a name that no source can write by accident

-- A macro's parameters and code as \meaning prints them, without the words before. token.get_meaning leaves \par out.
local function macro_meaning(name, t)
  if not t.cmdname:find('call', 1, true) or t.cmdname:find('outer', 1, true) then return token.get_meaning(name) end
  local parts = { create('xdef'), create(scratch), create(123, 1), create('meaning'), t, create(125, 2) }
  tex.runtoks(function() token.put_next(parts) end)
  local text = token.get_macro(scratch)
  return (text:gsub('^[\\%a ]-macro:', '', 1))
end

local function describe(name)
  local t = create(name)
  if not t or t.cmdname == 'undefined_cs' then return nil end
  local fields = { '"cmd":' .. quote(t.cmdname) }
  if t.cmdname == 'if_test' then
    fields[#fields + 1] = '"true":' .. tostring(t.mode == create('iftrue').mode)
  end
  local meaning = macro_meaning(name, t)
  if meaning then fields[#fields + 1] = '"meaning":' .. quote(meaning) end
  return '{' .. table.concat(fields, ',') .. '}'
end

local function object(entries)
  table.sort(entries)
  return '{' .. table.concat(entries, ',\n') .. '}'
end

local all_reads

local function dump()
  local meanings, wanted, own, known = {}, {}, {}, {}
  for name in pairs(asked) do
    for _, variant in ipairs(variants(name)) do wanted[variant] = true end
  end
  for name, entry in pairs(paper) do
    wanted[name] = true
    local files = {}
    for i, file in ipairs(entry.files) do files[i] = quote(file) end
    own[#own + 1] = quote(name) .. ':{"files":[' .. table.concat(files, ',') .. '],"hides":' .. tostring(entry.hides) ..
      (entry.replaced and ',"replaced":' .. quote(entry.replaced) or '') .. '}'
  end
  for name in pairs(wanted) do
    local description = describe(name)
    if description then meanings[#meanings + 1] = quote(name) .. ':' .. description end
  end
  local names = hashtokens()
  for i = 1, #names do
    local name = names[i]
    local t = name ~= '' and create(name)
    if t and t.cmdname ~= 'undefined_cs' and name ~= scratch then known[#known + 1] = quote(name) end
  end
  table.sort(known)
  return '{"paper":' .. object(own) .. ',\n"names":' .. object(meanings) .. ',\n"known":[' .. table.concat(known, ',') .. ']' .. all_reads() .. '}\n'
end

-- The arguments in braces that a command of \NewDocumentCommand reads, by its specification: {={label}o} has none. nil for other commands.
local function mandatory(name)
  local t = create(name)
  local meaning = t and t.cmdname:find('call', 1, true) and macro_meaning(name, t)
  local specification = meaning and meaning:match('__cmd_start:%a+ *(%b{})')
  if not specification then return nil end
  local letters, count, at = specification:sub(2, -2):gsub('%b{}', ''):gsub('[%s>=!+]', ''), 0, 1
  while at <= #letters do
    local letter = letters:sub(at, at)
    if letter == 'm' or letter == 'v' then count = count + 1 end
    at = at + (letter:match('[rRdD]') and 3 or letter:match('[tu]') and 2 or 1) -- its delimiters come behind it
  end
  return count
end

-- How many arguments a command reads first, under any of the names its body may be kept under.
local function reads(name)
  local most = mandatory(name)
  if most then return most end
  most = 0
  for _, kept in ipairs({ name, name .. ' ', name .. ' code', '\\' .. name, '\\' .. name .. ' ' }) do
    local t = create(kept)
    local meaning = t and t.cmdname:find('call', 1, true) and macro_meaning(kept, t)
    local parameters = meaning and meaning:match('^(.-)%->')
    local count = 0
    if parameters and parameters:sub(1, 4) == '[#1]' then -- behind an optional argument
      parameters = parameters:sub(5):gsub('#(%d)', function(n) return '#' .. (n - 1) end)
    end
    while parameters and parameters:sub(2 * count + 1, 2 * count + 2) == '#' .. (count + 1) do count = count + 1 end
    most = math.max(most, count)
  end
  return most
end

function all_reads()
  local path = os.getenv('RELATEX_MACROS_COMMANDS')
  local handle = path and io.open(path, 'r')
  if not handle then return '' end
  local entries = {}
  for name in handle:lines() do
    local count = reads(name)
    if count > 0 then entries[#entries + 1] = quote(name) .. ':' .. count end
  end
  handle:close()
  return ',\n"reads":' .. object(entries)
end

function M.finish()
  look(stack[#stack])
  token.set_macro(scratch, '', 'global')
  local handle = assert(io.open(os.getenv('RELATEX_MACROS_OUT'), 'w'))
  handle:write(dump())
  handle:close()
end

read_names()
look(stack[1])
