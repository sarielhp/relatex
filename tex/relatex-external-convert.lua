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

-- What is known of the signs painted under a matrix, by their elements (relatex-external-boxes.lua): a copy of a tree takes it along.
M.repainted = setmetatable({}, {__mode = 'k'})
function M.carry(value, result)
  local known = M.repainted[value]
  if not known then return end
  M.repainted[result] = {}
  for key, part in pairs(known) do M.repainted[result][key] = part end
end

local function copy_value(value, seen)
  if type(value) ~= 'table' then return value end
  if seen[value] then return seen[value] end
  local result = {}
  seen[value] = result
  M.carry(value, result)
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

-- TeX sets a binary sign without an atom to join before it, the minus of $-t$, as an ordinary atom, with no space after it. LuaMML
-- does the same (cleanup_mathbin) after a relation, another sign, a bracket or \log, but misses the sign that opens a list and one after
-- \left, \middle or an operator with limits, and takes \left for a closing delimiter, with the space of one after it. On the copy only,
-- such a sign becomes a closing atom: it stays an operator in LuaMML's tree, and what follows has the space it has after an ordinary
-- atom. (What precedes has not, but in these places LuaMML writes no space there.) \left gets the class of an opening delimiter.
-- Slot "6E of the symbols is left alone: its class tells \setminus from \backslash.
-- What stands before an atom: MISSED, nothing a sign could join, unseen by LuaMML; SEEN, the same, seen; JOINED, an atom it joins to.
local MISSED, SEEN, JOINED = 1, 2, 3
local classes, after_kind, others, left_fence, right_fence, fence
local function atom_kinds()
  if classes then return end
  classes, after_kind, others = {}, {}, {}
  for subtype, name in pairs(node.subtypes('noad')) do classes[name], after_kind[subtype] = subtype, SEEN end
  for _, name in ipairs({'ord', 'close', 'inner', 'under', 'over', 'vcenter'}) do
    if classes[name] then after_kind[classes[name]] = JOINED end
  end
  after_kind[classes.opdisplaylimits] = MISSED
  for _, name in ipairs({'accent', 'radical', 'fraction'}) do others[node.id(name)] = true end
  for subtype, name in pairs(node.subtypes('fence') or {}) do
    if name == 'left' then left_fence = subtype elseif name == 'right' then right_fence = subtype end
  end
  fence = node.id('fence')
end
local lone_signs
local function sign_children(n)
  for _, field in ipairs(fields) do
    local child = n[field]
    if child and node.is_node(child) then
      if child.id == sub_mlist then lone_signs(child.list, MISSED) else sign_children(child) end
    end
  end
end
-- before is what stands before the list; what stands before the next atom after it is returned.
function lone_signs(list, before)
  for n in node.traverse(list) do
    if n.id == noad and n.subtype == classes.bin then
      if before == MISSED and not (n.nucleus and n.nucleus.char == 0x6E) then n.subtype = classes.close end
      before = before == JOINED and SEEN or JOINED
    elseif n.id == noad then before = after_kind[n.subtype] or JOINED
    elseif n.id == fence then
      before = n.subtype == right_fence and JOINED or MISSED
      if n.subtype == left_fence and n.class and n.class < 0 then n.class = classes.open end
    elseif others[n.id] then before = JOINED
    end
    sign_children(n)
  end
  return before
end
function M.lone_signs(list)
  noad_kinds()
  atom_kinds()
  lone_signs(list, MISSED)
end

-- LuaMML writes movablelimits only on an operator of one character. A name (\min, \operatorname*{ess}) with \limits is
-- marked the same way: its limits stay above and below in text style too, where those of a plain \min move beside it.
-- LuaMML writes the letters of a name as a row, or as one mi in fonts it reads as text (stix, acmart's). A name may be made of names
-- (\mathop{\arg\max}).
local LIMITS = {munder = true, mover = true, munderover = true}
local function is_word(token)
  if token[0] ~= 'mi' or token.mathvariant ~= 'normal' then return false end
  for _, child in ipairs(token) do if type(child) ~= 'string' then return false end end
  return utf8.len(table.concat(token)) > 1
end
local is_name
function is_name(row)
  if is_word(row) then return true end
  for _, child in ipairs(row) do
    if type(child) ~= 'table' or child[0] ~= 'mspace' and (child[0] ~= 'mi' or child.mathvariant ~= 'normal') and not is_name(child) then return false end
  end
  return row[0] == 'mrow' and #row > 0
end
-- Whether a writer joins a base into a name and moves its limits: words of letters, thin spaces between them. A hyphen or a digit parts it.
local function is_plain_name(tree)
  if tree[0] == 'mspace' then return tree.width == nil or tree.width == '0.167em' or tree.width == 0 end
  if tree[0] == 'mi' then
    for _, text in ipairs(tree) do
      if type(text) ~= 'string' or text:find('[%z\1-@%[-`{-\127]') then return false end
    end
    return true
  end
  if tree[0] ~= 'mrow' then return false end
  for _, child in ipairs(tree) do if type(child) == 'table' and not is_plain_name(child) then return false end end
  return true
end
-- The sign a base is built around, \sum of {\sum}': a browser moves the limits where it is marked. A letter there is none.
local AROUND = {msub = true, msup = true, msubsup = true, munder = true, mover = true, munderover = true}
local function moves_by_sign(tree)
  if tree[0] == 'mo' then
    local text = tree[1]
    local code = type(text) == 'string' and utf8.len(text) == 1 and utf8.codepoint(text) or 0
    return tree.movablelimits == true and code >= 0x2200 and code < 0x2C00
  end
  if AROUND[tree[0]] then return type(tree[1]) == 'table' and moves_by_sign(tree[1]) end
  if tree[0] ~= 'mrow' and tree[0] ~= 'mstyle' then return false end
  local sole
  for _, child in ipairs(tree) do
    if type(child) == 'table' and child[0] ~= 'mspace' then
      if sole then return false end
      sole = child
    end
  end
  return sole and moves_by_sign(sole) or false
end
local function moves_itself(tree)
  return tree[0] == 'mo' and tree.movablelimits ~= false or tree[0] == 'mi' and #tree == 1 and type(tree[1]) == 'string' and utf8.len(tree[1]) == 1 or is_plain_name(tree) or moves_by_sign(tree)
end
local BESIDE = {munder = 'msub', mover = 'msup', munderover = 'msubsup'}
-- \displaylimits outside a display is \nolimits: the limits of \varliminf or \mathop{A+B} in a sentence stand beside it (papers/0204).
-- The formulas of a table were observed by themselves, each in its own style.
function M.fixed_limits(tree, display)
  local base = LIMITS[tree[0]] and tree[1]
  if type(base) == 'table' and base['tex:class'] == 'oplimits' and is_name(base) then base.movablelimits = false end
  if type(base) == 'table' and base['tex:class'] == 'opdisplaylimits' and not display and not moves_itself(base) then
    tree[0] = BESIDE[tree[0]]
  end
  if tree[0] == 'mtable' then return end
  if tree[0] == 'mstyle' and tree.displaystyle ~= nil then display = tostring(tree.displaystyle) == 'true' end
  local scripts = AROUND[tree[0]] or tree[0] == 'mroot'
  for index, child in ipairs(tree) do
    if type(child) == 'table' then M.fixed_limits(child, display and tree[0] ~= 'mfrac' and not (scripts and index > 1)) end
  end
end

-- A glue of no width that grew in its box (\hbox to 4cm{left\hfill right}) parts two words where it is set as wide as a
-- space of the font of the letter before it, less what that space may shrink; TeX rounds, hence the hundredth.
local ROUNDING = 0.99
function M.set_gap(n, box, id)
  local found = n.width <= 0 and not n.leader and id and font.getparameters(id)
  local narrowest = found and (found.space or 0) - (found.space_shrink or 0) or 0
  return narrowest > 0 and node.effective_glue(n, box) >= narrowest * ROUNDING
end

-- LuaMML and relatex's own reader of lines (relatex-external-math) take a glue of a box for a space by its natural
-- width. On the copy only, a glue that parts two words gets the width it is set to; one inside a formula of the box
-- parts no words.
local glyph, glue, hlist, vlist, sub_box, math_node
local function box_kinds()
  glyph, glue, hlist, vlist = node.id('glyph'), node.id('glue'), node.id('hlist'), node.id('vlist')
  sub_box, math_node = node.id('sub_box'), node.id('math')
end
local grown_spaces
local function widen(box, line)
  local n = box.head
  while n do
    if n.id == math_node and n.subtype == 0 then
      line.font, line.gaps = nil, {}
      n = node.end_of_math(n)
      if not n then return end
    elseif n.id == glyph then
      for _, gap in ipairs(line.gaps) do gap.glue.width = gap.width end
      line.font, line.gaps = n.font, {}
    elseif n.id == glue and box.id == hlist and M.set_gap(n, box, line.font) then
      line.gaps[#line.gaps + 1] = {glue = n, width = node.effective_glue(n, box)}
    elseif n.id == hlist or n.id == vlist then
      widen(n, n.id == hlist and box.id == hlist and line or {gaps = {}})
    end
    n = n.next
  end
end
function grown_spaces(list)
  for n in node.traverse(list) do
    for _, field in ipairs(fields) do
      local child = n[field]
      if child and node.is_node(child) then
        if child.id == sub_box and child.head then widen({id = vlist, head = child.head}, {gaps = {}})
        elseif child.id == sub_mlist then grown_spaces(child.list)
        elseif child.id ~= hlist and child.id ~= vlist then grown_spaces(child) end
      end
    end
  end
end
function M.grown_spaces(list)
  noad_kinds()
  box_kinds()
  grown_spaces(list)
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
