-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- The colour of each part of a formula. \color, \textcolor and \mathcolor put page color stack whatsits into the math
-- list, and a colour set around the formula is in \current@color when its list opens. M.mark follows them in the order
-- TeX paints the list and gives each coloured node a private attribute, which TeX copies to the typeset glyph: nothing
-- on the page changes. M.paint reads the attribute back from LuaMML's tokens, M.wire writes the coloured MathML beside
-- the plain one, and M.shipped compares every shipped glyph of a formula with the colour TeX paints it in.
local M = {}
local BLACK, MIXED = '#000000', 'mixed'
local color_attr = luatexbase.new_attribute('relatex.math.color')
local kinds = {}
for _, name in ipairs({'glyph', 'rule', 'hlist', 'vlist', 'disc', 'glue', 'whatsit', 'noad', 'accent', 'radical', 'fraction',
  'fence', 'choice', 'sub_box', 'sub_mlist'}) do kinds[name] = node.id(name) end
-- An \overline and an \underline draw their own rule.
local over, under
for subtype, name in pairs(node.subtypes('noad')) do
  if name == 'over' then over = subtype elseif name == 'under' then under = subtype end
end

-- The colours met so far, numbered for the attribute.
local numbers, names = {}, {}
-- What the formula being converted needs: nil (black), 'uniform' or 'mixed'; seen once any formula was coloured.
local state, uniform, seen = nil, nil, false
-- The formulas whose saved tree holds its colours; a tree adopted from any other formula is black.
local colored = {}
-- An error here loses the colours of the formula at hand, never the document: it is written in black and its colours are
-- recorded as unread (M.wire).
local broken = false
local function guarded(read)
  return function(...)
    if pcall(read, ...) then return end
    state, broken = nil, true
  end
end

local function flow() return require('relatex').flow end

-- A color stack entry as #rrggbb; 'other' for one that sets no gray, RGB or CMYK fill (a spot colour).
local hexes = {}
local function hex_of(data)
  if not data or data == '' then return BLACK end
  hexes[data] = hexes[data] or flow().color_hex(data) or 'other'
  return hexes[data]
end

local function number_of(hex)
  if not numbers[hex] then
    names[#names + 1] = hex
    numbers[hex] = #names
  end
  return numbers[hex]
end

local function color_of(n)
  local number = node.has_attribute(n, color_attr)
  return number and names[number] or BLACK
end

-- The color stack after a whatsit, and the colour of the ground a cell of an array is painted with.
function M.step(stack, n) flow().color_step(stack, n) end
function M.ground(data)
  seen = true
  return hex_of(data)
end

-- The walk of one math list in paint order: walk.stack is the color stack, walk.first the colour of the first ink and
-- walk.many whether another one follows.
local list
local function ink(n, walk, hidden)
  local hex = hex_of(walk.stack[#walk.stack])
  if hex ~= BLACK then node.set_attribute(n, color_attr, number_of(hex))
  elseif node.has_attribute(n, color_attr) then node.unset_attribute(n, color_attr) end
  if hidden then return end
  walk.first = walk.first or hex
  if walk.first ~= hex then walk.many = true end
end

local function kernel(n, walk)
  if not n then return end
  ink(n, walk, n.id == kinds.sub_box or n.id == kinds.sub_mlist)
  if n.id == kinds.sub_box or n.id == kinds.sub_mlist then list(n.head, walk) end
end

-- TeX paints the superscript before the subscript, an accent and a radical sign before what they stand on, and a
-- fraction's rule between its parts.
local visit = {
  [kinds.noad] = function(n, walk)
    if n.subtype ~= under then ink(n, walk, n.subtype ~= over) end
    kernel(n.nucleus, walk)
    if n.subtype == under then ink(n, walk) end
    kernel(n.sup, walk)
    kernel(n.sub, walk)
  end,
  [kinds.accent] = function(n, walk)
    ink(n, walk, true)
    kernel(n.accent, walk)
    kernel(n.nucleus, walk)
    kernel(n.bot_accent, walk)
    kernel(n.sup, walk)
    kernel(n.sub, walk)
  end,
  [kinds.radical] = function(n, walk)
    kernel(n.degree, walk)
    ink(n, walk)
    kernel(n.left, walk)
    kernel(n.nucleus, walk)
    kernel(n.sup, walk)
    kernel(n.sub, walk)
  end,
  [kinds.fraction] = function(n, walk)
    kernel(n.left, walk)
    kernel(n.num, walk)
    ink(n, walk, n.width == 0)
    kernel(n.denom, walk)
    kernel(n.right, walk)
  end,
  [kinds.fence] = function(n, walk) kernel(n.delim, walk) end,
  [kinds.choice] = function(n, walk)
    -- One branch is painted; each is balanced on its own.
    for _, branch in ipairs({'display', 'text', 'script', 'scriptscript'}) do
      local own = {stack = {table.unpack(walk.stack)}, first = walk.first, many = walk.many}
      list(n[branch], own)
      walk.first, walk.many = own.first, own.many
    end
  end,
  [kinds.glyph] = function(n, walk) ink(n, walk) end,
  [kinds.rule] = function(n, walk) ink(n, walk, n.width == 0) end,
  [kinds.hlist] = function(n, walk) list(n.head, walk) end,
  [kinds.vlist] = function(n, walk) list(n.head, walk) end,
  [kinds.disc] = function(n, walk) list(n.replace, walk) end,
  [kinds.glue] = function(n, walk)
    if n.leader and n.leader.id == kinds.rule then ink(n.leader, walk)
    elseif n.leader then list(n.leader.head, walk) end
  end,
}

list = function(head, walk)
  if not head then return end
  for n, id in node.traverse(head) do
    if id == kinds.whatsit then flow().color_step(walk.stack, n)
    elseif visit[id] then visit[id](n, walk) end
  end
end

-- The colour data in force now, nil when the document has no color package. xcolor may keep it as
-- \xcolor@{}{data}{model}{values}.
function M.current()
  local data = token.get_macro('current@color')
  local wrapped = data and data:match('^\\xcolor@%s*%b{}%s*(%b{})')
  return wrapped and wrapped:sub(2, -2) or data
end

-- Reads the colours of the math list TeX is about to typeset; base is the colour data its opening saw.
M.mark = guarded(function(head, base)
  state, uniform, broken = nil, nil, false
  local current = M.current()
  if not current then return end
  local walk = {stack = {base or current}}
  list(head, walk)
  if walk.many then state = 'mixed'
  elseif walk.first and walk.first ~= BLACK then state, uniform = 'uniform', walk.first end
  seen = seen or state ~= nil
end)

-- The printed numbers of a display's rows stand beside its formulas: their colour, read from the typeset lines, goes to
-- the label cells of the display's tree. current is the colour data in force around the display.
M.labels = guarded(function(tree, heads, current)
  if not current then return end
  local formula, found = luatexbase.attributes['relatex.math.formula'], nil
  local function number(from)
    for n in node.traverse(from) do
      if n.id == kinds.glyph and not node.has_attribute(n, formula) then found = M.joined(found or color_of(n), color_of(n))
      elseif n.id == kinds.hlist or n.id == kinds.vlist then number(n.head) end
    end
  end
  for _, head in ipairs(heads) do
    list(head, {stack = {current}})
    number(head)
  end
  if not found or found == BLACK then return end
  seen = true
  local function label(element)
    if element.intent == ':equation-label' then element.mathcolor = found end
    for _, child in ipairs(element) do if type(child) == 'table' then label(child) end end
  end
  label(tree)
end)

-- The colour of a typeset node read into a mixed formula's box, else nil: the formula has one colour.
function M.piece(n)
  return state == 'mixed' and color_of(n) or nil
end

-- The colour of a rule in a mixed formula's box. An area (\colorbox's ground, with the text on it) is no line in a
-- text colour: its colour is lost, not shown behind text that must be read on it.
local AREA = 4 * 65536
function M.rule(n, height)
  if state == 'mixed' and color_of(n) ~= BLACK and n.width > AREA and height > AREA then return MIXED end
  return M.piece(n)
end

-- The colour of two pieces read as one word.
function M.joined(first, second)
  if first == second then return first end
  return MIXED
end

-- LuaMML gives the rule of an \overline or \underline no node: the colour is left on what the rule stands over.
M.rules = guarded(function(head)
  if state ~= 'mixed' then return end
  local function visit_list(from)
    for n in node.traverse(from) do
      if n.id == kinds.noad and (n.subtype == over or n.subtype == under) and n.nucleus then
        local props = node.getproperty(n.nucleus) or {}
        local bar = color_of(n)
        if props.mathml_table then props.mathml_table[':bar'] = bar
        else
          props.mathml_filter = function(result, core)
            if result then result[':bar'] = bar end
            return result, core
          end
        end
        node.setproperty(n.nucleus, props)
      end
      for _, field in ipairs({'nucleus', 'sub', 'sup', 'num', 'denom', 'degree', 'display', 'text', 'script', 'scriptscript'}) do
        local child = node.has_field(n, field) and n[field]
        if child and child.id == kinds.sub_mlist then visit_list(child.head)
        elseif child and node.is_node(child) and (n.id == kinds.choice) then visit_list(child) end
      end
    end
  end
  visit_list(head)
end)

local function token_color(nodes)
  local found
  for _, n in ipairs(nodes) do
    local hex = color_of(n)
    found = found or hex
    if found ~= hex then return MIXED end
  end
  return found
end

local TOKENS = {mi = true, mo = true, mn = true, mtext = true, ms = true}
-- Elements that draw ink of their own: the fraction's rule and the radical.
local DRAWN = {msqrt = true, mroot = true, mfrac = true}

local function blank(element)
  if element[0] == 'mspace' then return not element.mathbackground end
  if not TOKENS[element[0]] then return true end
  for _, child in ipairs(element) do
    if type(child) ~= 'string' or child:gsub('\u{A0}', ''):find('%S') then return false end
  end
  return true
end

local function drawn(element)
  return DRAWN[element[0]] and not (element[0] == 'mfrac' and tostring(element.linethickness or ''):match('^0[%.0]*%a*$'))
end

-- Gives the tokens of LuaMML's tree the colours of the nodes they were read from. A visible token of a mixed formula
-- read from no node is as unknown as one of several colours, unless it stands in an adopted tree, which knows its own.
M.paint = guarded(function(tree)
  if state == 'uniform' then tree.mathcolor = uniform end
  if state ~= 'mixed' then return end
  local function visit_tree(element, known)
    local nodes = element[':nodes']
    if nodes and #nodes > 0 and not element.mathcolor then element.mathcolor = token_color(nodes) end
    local base, bar = element[1], element[2]
    if (element[0] == 'mover' or element[0] == 'munder') and type(base) == 'table' and base[':bar'] and type(bar) == 'table' then
      bar.mathcolor = bar.mathcolor or base[':bar']
    end
    if not known and (drawn(element) or not blank(element)) then element.mathcolor = element.mathcolor or MIXED end
    known = known or not DRAWN[element[0]] and element.mathcolor ~= nil
    for _, child in ipairs(element) do if type(child) == 'table' then visit_tree(child, known) end end
  end
  visit_tree(tree, false)
end)

-- The tree of a formula is kept (relatex-external-arrays) for the formulas that adopt it.
function M.saved(id, tree)
  if not seen then return end
  local function holds(element)
    if element.mathcolor then return true end
    for _, child in ipairs(element) do if type(child) == 'table' and holds(child) then return true end end
    return false
  end
  colored[id] = holds(tree) or nil
end

-- An adopted tree without colours is black, whatever surrounds it.
function M.adopted(id, tree)
  if seen and not colored[id] then tree.mathcolor = BLACK end
  return tree
end

local function plain(element)
  local copy = {}
  for key, value in pairs(element) do
    if key ~= 'mathcolor' and key ~= 'ground' then copy[key] = type(value) == 'table' and type(key) == 'number' and plain(value) or value end
  end
  return copy
end

-- The one colour of an element's ink: nil without ink, false when it has several. A part whose colour is not known, or
-- that has several, is shown in the text's own colour, and result.lost says so.
local function survey(element, around, result)
  local found
  local function add(hex)
    if hex == nil then return end
    if found == nil then found = hex elseif found ~= hex then found = false end
  end
  local own = element.mathcolor or around or BLACK
  if drawn(element) or not blank(element) then
    if own == MIXED or own == 'other' then own, result.lost = BLACK, true end
    result.own[element] = own
    add(own)
  end
  if not DRAWN[element[0]] then around = element.mathcolor or around end
  for _, child in ipairs(element) do if type(child) == 'table' then add(survey(child, around, result)) end end
  result.common[element] = found
  return found
end

-- The coloured copy: the colour stands on the outermost element whose ink has it alone.
local function colour(element, inherited, result)
  local copy = {}
  for key, value in pairs(element) do if key ~= 'mathcolor' and key ~= 'ground' then copy[key] = value end end
  if element.ground == 'other' then result.lost = true
  elseif element.ground then copy.mathbackground, result.any = element.ground, true end
  local hex = result.common[element] or result.own[element]
  if hex and hex ~= inherited then
    copy.mathcolor, inherited, result.any = hex, hex, true
  end
  for index, child in ipairs(copy) do
    if type(child) == 'table' then copy[index] = colour(child, inherited, result) end
  end
  return copy
end

local function wire(tree)
  local result = {own = {}, common = {}}
  survey(tree, nil, result)
  local coloured = colour(tree, BLACK, result)
  return plain(tree), result.any and coloured or nil, result.lost
end

-- The formula's plain tree, its coloured tree (nil when it is black) and whether some colour of it is lost.
function M.wire(tree)
  local failed = broken
  broken = false
  if failed then return plain(tree), nil, true end
  if not seen then return tree end
  local read, black, coloured, lost = pcall(wire, tree)
  if not read then return plain(tree), nil, true end
  return black, coloured, lost
end

-- The colour a shipped node is painted in and the one its formula was read with; nil without a color package.
local function compared(n)
  local reader = M.current() and flow()
  if not reader then return end
  local stack = reader.color_stack()
  return hex_of(stack[#stack]), color_of(n)
end

-- A shipped glyph or rule of formula id: its colour on the page against the one the formula was read with.
local reported = {}
function M.shipped(n, id, emit)
  local read, painted, expected = pcall(compared, n)
  if not read then painted, expected = 'other', 'other' end
  if painted == expected and painted ~= 'other' then return end
  local key = id .. painted .. expected
  if reported[key] then return end
  reported[key] = true
  emit('formula', {type = 'color_unread', formula = id, painted = painted, expected = expected})
end

return M
