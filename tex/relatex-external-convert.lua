-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- LuaMML normalizes binary noad subtypes while converting. It must never run
-- against the engine's live list: even an otherwise read-only observer would
-- change ordinary math spacing. Keep property annotations on an isolated copy.
local M = {}
local fields = {'head', 'nucleus', 'sub', 'sup', 'num', 'denom', 'degree',
  'display', 'text', 'script', 'scriptscript', 'accent', 'bot_accent', 'left', 'right'}

local function copy_value(value, seen)
  if type(value) ~= 'table' then return value end
  if seen[value] then return seen[value] end
  local result = {}
  seen[value] = result
  for key, child in pairs(value) do result[key] = copy_value(child, seen) end
  return result
end

local function properties(original, copied, seen)
  while original do
    assert(copied and original.id == copied.id, 'Math observer copy differs from native list')
    local value = node.getproperty(original)
    if value then node.setproperty(copied, copy_value(value, seen)) end
    for _, field in ipairs(fields) do
      local child = original[field]
      if child and node.is_node(child) then properties(child, copied[field], seen) end
    end
    original, copied = original.next, copied.next
  end
  assert(not copied, 'Math observer copy has extra nodes')
end

-- TeX attaches the scripts of \overline{K}_a to the over noad itself, which LuaMML does not read:
-- they would vanish from the MathML. On the copy only, the over (or under) noad becomes an
-- ordinary atom that carries the scripts around a copy of itself without them; the node keeps its
-- place in the list, so the copy still frees as one list.
local noad, sub_mlist, over, under, ord, opdisplaylimits, kern
local function noad_kinds()
  if noad then return end
  noad, sub_mlist, kern = node.id('noad'), node.id('sub_mlist'), node.id('kern')
  for subtype, name in pairs(node.subtypes('noad')) do
    if name == 'over' then over = subtype elseif name == 'under' then under = subtype
    elseif name == 'ord' then ord = subtype elseif name == 'opdisplaylimits' then opdisplaylimits = subtype end
  end
end
local wrap_scripts
local function wrap_children(n)
  for _, field in ipairs(fields) do
    local child = n[field]
    if child and node.is_node(child) then
      if child.id == sub_mlist then wrap_scripts(child.list) else wrap_children(child) end
    end
  end
end
function wrap_scripts(list)
  for n in node.traverse(list) do
    if n.id == noad then
      wrap_children(n)
      if (n.subtype == over or n.subtype == under) and (n.sub or n.sup) then
        local inner = node.new(noad, n.subtype)
        inner.nucleus = n.nucleus
        local box = node.new(sub_mlist)
        box.list = inner
        n.nucleus, n.subtype = box, ord
      end
    else
      wrap_children(n)
    end
  end
end
function M.wrap_scripts(list)
  noad_kinds()
  wrap_scripts(list)
end

-- LuaMML writes movablelimits="true" (limits that become scripts outside display style) only
-- when a \displaylimits operator's nucleus core is the operator itself. A zero kern in that
-- nucleus -- \DeclareMathOperator*'s \kern\z@ before the character -- hides the core, and the
-- limit reads as \limits (always above). On the copy only, drop zero kerns from such a nucleus:
-- they set no space LuaMML would write. \limits operators keep movablelimits="false" from
-- LuaMML itself, and \overset is an accent, never an op noad, so neither is touched here.
local function strip_zero_kerns(list)
  local removed = {}
  for n in node.traverse(list) do
    if n.id == kern and n.kern == 0 then removed[#removed + 1] = n end
  end
  for _, n in ipairs(removed) do
    list = node.remove(list, n)
    node.flush_node(n)
  end
  return list
end
local movable_limits
local function movable_children(n)
  for _, field in ipairs(fields) do
    local child = n[field]
    if child and node.is_node(child) then
      if child.id == sub_mlist then movable_limits(child.list) else movable_children(child) end
    end
  end
end
function movable_limits(list)
  for n in node.traverse(list) do
    if n.id == noad and n.subtype == opdisplaylimits and (n.sub or n.sup)
        and n.nucleus and n.nucleus.id == sub_mlist then
      n.nucleus.list = strip_zero_kerns(n.nucleus.list)
    end
    movable_children(n)
  end
end
function M.movable_limits(list)
  noad_kinds()
  movable_limits(list)
end

-- LuaMML takes a delimiter whose small character is slot 0 for the null delimiter (\left.), whatever its family, and
-- writes \nulldelimiterspace. TeX's null delimiter is family 0 and slot 0; MnSymbol sets [ in slot 0 of its
-- large-symbols family (\delcode`[ = family 3, slot 0), so every \left[ lost its bracket (papers6/1573). On the copy
-- only, such a delimiter reads as the character the remap gave its slot (relatex-math-remap), a fence's mo.
local delimiter_id, stretchy_data
local function slot_zero_delimiter(delimiter, code_of)
  if delimiter.small_char ~= 0 or delimiter.small_fam == 0 then return end
  local code = code_of(delimiter.small_fam, 0)
  if not code then return end
  local char = utf8.char(code)
  local mo = {[0] = 'mo', char, ['tex:family'] = delimiter.small_fam, stretchy = not stretchy_data[char] or nil,
    lspace = 0, rspace = 0, [':nodes'] = {delimiter}, [':actual'] = char}
  local props = node.getproperty(delimiter) or {}
  if props.mathml_table ~= nil or props.mathml_core ~= nil then return end
  props.mathml_table, props.mathml_core = mo, mo
  node.setproperty(delimiter, props)
end
local delimiter_fields = {'delim', 'left', 'right'}
local function read_delimiters(list, code_of)
  for n in node.traverse(list) do
    for _, field in ipairs(delimiter_fields) do
      local child = n[field]
      if child and node.is_node(child) and child.id == delimiter_id then slot_zero_delimiter(child, code_of) end
    end
    for _, field in ipairs(fields) do
      local child = n[field]
      if child and node.is_node(child) then
        if child.id == sub_mlist then read_delimiters(child.list, code_of) else read_delimiters(child, code_of) end
      end
    end
  end
end
function M.slot_zero_delimiters(list, code_of)
  noad_kinds()
  delimiter_id = delimiter_id or node.id('delim')
  stretchy_data = stretchy_data or require('luamml-data-stretchy')
  read_delimiters(list, code_of)
end

-- LuaMML reads a text glyph's font with font.getfont, which has no table for a font TeX loaded
-- itself (the picture fonts line10 and lcircle10 of a \vector in a display): while it converts,
-- such a font reads as TeX's own record (font.getcopy), as the table readers do.
-- A drawing font's glyph (xy-pic's arrow pieces, picture mode's line segments: relatex-glyphs) is no character: LuaMML
-- reads its slot ("/" for xycmat10 "2F, books:0007's diagrams) unless the font gives a Unicode value, so while it
-- converts such a font gives U+FFFD, which the converter declares as math.unmapped_glyph.
local faces, drawings = {}, {}
local function drawing_face(id, found)
  if drawings[id] == nil then
    local characters = {}
    for slot in pairs(found.characters or {}) do characters[slot] = {unicode = 0xFFFD} end
    drawings[id] = setmetatable({characters = characters}, {__index = found})
  end
  return drawings[id]
end
local function face(getfont, id)
  local found = getfont(id)
  if not found and font.getcopy then
    if faces[id] == nil then faces[id] = font.getcopy(id) or false end
    found = faces[id] or nil
  end
  if found and require('relatex-glyphs').drawing_font(found.name) then return drawing_face(id, found) end
  return found
end

function M.observe(head, operation)
  local copied = node.copy_list(head)
  -- operation may unlink nodes of its copy (relatex-notes.drop_marks): list.head is what is flushed.
  local list = {head = copied}
  local getfont = font.getfont
  font.getfont = function(id) return face(getfont, id) end
  local ok, result = xpcall(function()
    properties(head, copied, {})
    return operation(copied, list)
  end, debug.traceback)
  font.getfont = getfont
  node.flush_list(list.head)
  if not ok then error(result) end
  return result
end

return M
