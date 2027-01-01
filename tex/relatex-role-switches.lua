-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status 'author-maintained'; its current maintainer is the relatex author.
-- Author blocks set by switches (front-matter area periphery, beside relatex-roles.lua; decision 290). A switch is a command without an
-- argument inside the author block (jmlr2e's and tmlr's \name, \email and \addr, the old ACM classes' \affaddr): what follows it has the
-- role until the next switch, or the end of the block. The authors stand in groups, whose addresses are theirs: the instance of every entry
-- of such a profile is its group. The kernel keeps the stack of entries and calls this module where an entry is installed, entered, left
-- and recorded, and where the title begins and ends.
local S = {}
local roles
local atletter
local group = 1
local turns = 0    -- how often a switch of the author block was used
local seen = {}    -- what the group of authors has so far: name, address, which came first, a wide space after an address
-- The author block of the chosen profile: grouped, its switches (TeX code that marks them), the entry its groups open, whether one of its
-- switches was used, the groups with addresses side by side, and those that an entry which `ends` a switch opened (S.left).
local block = {switches = {}, beside = {}, behind = {}}
local SWITCHED = {authors = true, address = true, email = true}

local function tex_run(text)
  atletter = atletter or luatexbase.registernumber('catcodetable@atletter')
  tex.sprint(atletter, text)
end

local function defined(name) return token.create(name).cmdname ~= 'undefined_cs' end

function S.install(collector)
  roles = collector.roles
  roles.switches = S
end

-- The group of authors an entry belongs to, nil in a profile without switches and for a role that is no author's.
function S.group(entry) return block.grouped and SWITCHED[entry.role] and math.max(group, 1) or nil end

-- The styles define the switches as they set the block, some inside \@maketitle: they are marked each time after the macro `at` ran, which
-- opens a group of authors (\@startauthor, run again by \AND, and the old ACM classes' \alignauthor, which opens a table for it).
local function install_switch(entry, macro, index)
  local mark = string.format('\\ltd@role@switch{%d}{\\%s}', index, macro)
  local after = string.format('\\AddToHook{cmd/%s/after}', entry.at)
  if not defined(entry.at) then entry.undefined = entry.at return end
  table.insert(block.switches, mark)
  if not block.grouped then tex_run(string.format('\\ltd@ifhookable\\%s{+}{%s{\\ltd@role@group}}{}', entry.at, after)) end
  block.grouped = true
  tex_run(string.format('\\ltd@ifhookable\\%s{+}{%s{%s}}{}', entry.at, after, mark))
end

-- An entry `switch` names its command. A `group` entry is a block whose role begins after the macro `at` of each group: a mark before the first
-- \alignauthor would give the empty table it closes a row. It ends with the title block: sig-alternate.cls sets its copyright box behind that,
-- still inside \maketitle. `resume` of the block's own entry names the switch back to the names, `parts` the wide spaces that part two names of
-- one line (\qquad), `back` the commands between two names (\and).
function S.install_entry(entry)
  if entry.how == 'switch' then
    install_switch(entry, entry.macro, entry.index)
  elseif entry.how == 'group' then
    block.entry = entry.index
    if not defined(entry.at) then entry.undefined = entry.at end
    for _, name in ipairs(roles.chosen().prints.macros) do
      tex_run(string.format('\\ltd@ifhookable\\%s{+}{\\AddToHook{cmd/%s/after}{\\ltd@role@groupend}}{}', name, name))
    end
  end
  if entry.undefined then return end
  if entry.resume then install_switch(entry, entry.resume, 0) end
  for _, name in ipairs(entry.parts or {}) do install_switch(entry, name, -1) end
  for _, name in ipairs(entry.back or {}) do install_switch(entry, name, -2) end
end

-- An author block whose value opens no group (\alignauthor commented out, papers6/0478) is one group: its value is bracketed as a slot's.
function S.title_begin()
  if block.grouped then group, seen = 0, {} end
  local entry = block.entry and roles.entries()[block.entry]
  if not entry or entry.undefined then return end
  entry.whole = not (token.get_macro(entry.macro) or ''):find('\\' .. entry.at, 1, true)
  if not entry.whole then return end
  tex_run(string.format('\\ltd@role@wrapslot%s{%d}{\\%s}', roles.ends_row(entry.macro) and 'open' or '', entry.index, entry.macro))
  tex_run(table.concat(block.switches))
end

function S.title_end()
  local entry = block.entry and roles.entries()[block.entry]
  if entry and entry.whole then tex_run(string.format('\\ltd@role@unwrapslot{%d}{\\%s}', entry.index, entry.macro)) end
end

-- The next group of authors begins.
function S.open_group()
  local current = roles.top_entry()
  local index = block.entry or current and current.entry
  if current and current.switch then
    roles.pop_entry()
    current = roles.top_entry()
    index = block.entry or current and current.entry
  end
  group, seen = group + 1, {name = block.entry ~= nil, first = block.entry and 'name'}
  if current and index then roles.pop_entry() end
  if index and (current or block.entry) then roles.enter_entry(index) end
end

-- An address and a name of one group: a name behind an address (or, where the addresses come first, an address behind a name) is the next
-- group's, whose author wrote no \AND.
local function see(what)
  if seen.first and seen.first == what and seen[what == 'name' and 'address' or 'name'] then S.open_group() end
  seen.first, seen[what] = seen.first or what, true
end

-- A switch in the author block itself, not in a note or a box of another role there: the role of the last one ends, and that of entry index
-- begins (0: a name's; -1: only a next name, where no switch is on; -2: no role but the block's, with the next name behind an address). Each
-- turn of a switch is a value of its own: two addresses of an author, and the next name, with its e-mail at the other end of the line before.
function S.switch(index)
  local current = roles.top_entry()
  if not current or not (current.switch or roles.entry_role(current.entry) == 'authors') then return end
  if index == -1 and seen.address then seen.space = true end
  if index == -1 and current.switch then return end
  if current.switch then roles.pop_entry() end
  if index > 0 then
    local address = roles.entry_role(index) == 'address'
    if address then see('address') end
    -- A wide space between two addresses: they stand side by side, and the page tells whose is whose, if anything does.
    if address and seen.space then table.insert(block.beside, group) end
    roles.enter_entry(index)
    roles.top_entry().switch = true
    if address and block.entry then block.used = true end
  elseif index == 0 then
    see('name')
    block.used = true
  elseif index == -2 and seen.first == 'name' and seen.address then
    see('name')
  end
  turns = turns + 1
  roles.mark_call(turns)
end

-- An entry was left. One that `ends` the switch it stands in (the old ACM classes' \email under the \affaddr lines): what follows is the next
-- author, if anything; Go looks at what the group got (rolegroups.go).
function S.left(index)
  if not roles.entries()[index].ends then return end
  local current = roles.top_entry()
  if current and current.switch then roles.pop_entry() end
  local before = group
  if roles.top_entry() then see('name') end
  if group > before then table.insert(block.behind, group) end
end

function S.group_end()
  while roles.entries() and roles.top_entry() do roles.leave_entry() end
end

-- A block that uses no switch tells no roles: one line may be a name or an address. Its title and abstract stay what they are.
function S.finish_entry(entry, record)
  if not block.grouped or not SWITCHED[entry.role] then return end
  if not block.used then
    record.items, record.spans, record.unobserved = nil, nil, record.unobserved or 'no switch used'
  elseif entry.role == 'address' then
    record.beside = #block.beside > 0 and block.beside or nil
    record.behind = #block.behind > 0 and block.behind or nil
  end
end

return S
