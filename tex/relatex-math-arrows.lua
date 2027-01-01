-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Arrows TeX sets from pieces are one operator of the document: plain's \hookrightarrow is
-- \lhook\joinrel\rightarrow (the hook, slot 0x2C of the letters font, a negative space, the
-- arrow) and amssymb's \dashrightarrow is \dabar@\dabar@ and a head (slots 0x39, 0x39 and 0x4B
-- of the AMS symbol font). LuaMML reads the pieces by their raw slots (a comma, "99" and "K");
-- the sequence becomes the arrow's Unicode character, as the PDF text reads it.
local M = {}

local function char_of(node)
  local nodes = type(node) == 'table' and node[':nodes']
  local first = nodes and nodes[1]
  return first and first.char
end

-- The text of an element: its string children joined (LuaMML keeps a number's digits apart).
local function text_of(node)
  local parts = {}
  for _, child in ipairs(node) do
    if type(child) == 'string' then parts[#parts + 1] = child end
  end
  return table.concat(parts)
end

-- A piece: an element of one of the kinds, in a font family other than the operators (family 0
-- carries no tex:family), spelled as text when given, and typeset from the slot when known.
local function piece(node, kinds, text, slot)
  if type(node) ~= 'table' or not kinds[node[0]] or node['tex:family'] == nil then return false end
  if text and text_of(node) ~= text then return false end
  local actual = char_of(node)
  if slot and text == nil and actual == nil then return false end
  return actual == nil or actual == slot
end

local function space(node) return type(node) == 'table' and node[0] == 'mspace' end
-- breqn sets \iff and \implies through \mathrel in its own group: the arrow glyphs come as mi, not mo (papers6/0544).
local ARROW_MI = {['⇐'] = true, ['⇒'] = true, ['←'] = true, ['→'] = true, ['='] = true}
local function arrow(node, text)
  return type(node) == 'table' and (node[0] == 'mo' or (node[0] == 'mi' and ARROW_MI[text])) and node[1] == text
end

local MO = {mo = true}
local MI = {mi = true, mo = true}
local MN = {mn = true, mi = true, mo = true}

local function backspace(node)
  return space(node) and tostring(node.width or ''):match('^%-') ~= nil
end

local function forwardspace(node)
  return space(node) and node.width ~= nil and tostring(node.width):match('^%-') == nil
end

-- The single mo of a cell of the congruence stack, through the row, cell and style wrappers
-- LuaMML puts between the table and the glyph.
local WRAPPERS = {mrow = true, mstyle = true, mtd = true, mtr = true}
local function sole_mo(node)
  local found
  for _, child in ipairs(node) do
    if type(child) == 'string' then
      if child:match('%S') then return nil end
    elseif type(child) == 'table' then
      local inner
      if child[0] == 'mo' or child[0] == 'mi' then
        inner = child
      elseif WRAPPERS[child[0]] then
        inner = sole_mo(child)
      else
        return nil
      end
      if inner == nil or found ~= nil then return nil end
      found = inner
    else
      return nil
    end
  end
  return found
end

-- \cong is the table of the similar sign above the equals; a real matrix or array stays a table.
-- The table has no relation class of its own: the exact two single-glyph cells are the signature.
local function congruent(node)
  if type(node) ~= 'table' or node[0] ~= 'mtable' or #node ~= 2 then return false end
  local texts = {}
  for row = 1, 2 do
    local mtr = node[row]
    if type(mtr) ~= 'table' or mtr[0] ~= 'mtr' or #mtr ~= 1 then return false end
    local mtd = mtr[1]
    if type(mtd) ~= 'table' or mtd[0] ~= 'mtd' or #mtd ~= 1 then return false end
    local mo = sole_mo(mtd[1])
    if mo == nil then return false end
    texts[row] = text_of(mo)
  end
  return texts[1] == '∼' and texts[2] == '='
end
M.congruent = congruent

-- \doteq is \buildrel\textstyle.\over=: a mover of the equals sign with a dot, which has no relation class of its
-- own either. The exact pair of single-glyph pieces is the signature; it is the one relation U+2250.
local function dotted_equals(node)
  if type(node) ~= 'table' or node[0] ~= 'mover' or #node ~= 2 then return false end
  local base, dot = sole_mo({[0] = 'mrow', node[1]}), sole_mo({[0] = 'mrow', node[2]})
  return base ~= nil and dot ~= nil and text_of(base) == '=' and text_of(dot) == '.'
end

-- esvect's \vv{x} is a two-row table like \overrightarrow: the arrow (a shaft end, a backed-up space and a head of the
-- vect font) over the base. It is the vector accent: the base under a U+2192 accent, as \vec reads. The row opens with a
-- forward space. amsmath's \overrightarrow (its row opens with the shaft leader) stays a table: the PDF paints that shaft as
-- minus signs, which the table spells and a mover with one U+2192 accent does not (papers2/0477: 13 minus signs short).
local function vector_arrow(node, state)
  if type(node) ~= 'table' then return true end
  if node[0] == 'mspace' and state.lead == nil then state.lead = forwardspace(node) end
  if node[0] == 'mo' then
    local text = text_of(node)
    if state.lead == nil then state.lead = false end
    if text == '→' then
      state.heads = state.heads + 1
      return true
    end
    return text == '−'
  end
  if not WRAPPERS[node[0]] and node[0] ~= 'mpadded' and node[0] ~= 'mspace' then return false end
  for _, child in ipairs(node) do
    if type(child) == 'table' and not vector_arrow(child, state) then return false end
  end
  return true
end

local function vector_accent(node)
  if type(node) ~= 'table' or node[0] ~= 'mtable' or #node ~= 2 then return nil end
  local top, bottom = node[1], node[2]
  if type(top) ~= 'table' or top[0] ~= 'mtr' or #top ~= 1 or type(bottom) ~= 'table' or bottom[0] ~= 'mtr' or #bottom ~= 1 then
    return nil
  end
  local state = {heads = 0}
  if not vector_arrow(top[1], state) or state.heads ~= 1 or not state.lead then return nil end
  local base = bottom[1]
  local content = {[0] = 'mrow'}
  for _, child in ipairs(type(base) == 'table' and base or {}) do content[#content + 1] = child end
  return {[0] = 'mover', accent = 'true', content,
    {[0] = 'mo', '→', stretchy = 'true', [':nodes'] = {}}}
end

-- A hook piece: Computer Modern's by its raw slot (0x2C, 0x2D of the letters font), or mathabx's, which
-- reads as the joined arrow's character at its \lhook and \rhook slots (relatex-math-remap).
-- The symbols font has two arrows on those slots, ⇔ and ↖.
local SYMBOLS = {['⇔'] = true, ['↖'] = true}
local function hook(node, slot, mslot, text, code)
  return piece(node, MO, nil, slot) and not SYMBOLS[text_of(node)] or piece(node, MO, text, mslot) or piece(node, MO, text, code)
end

-- amsfonts builds its two dashed arrows of the signs in the slots 9, 9 and K, and L, 9 and 9, of its symbol font A (msam; pxsya and txsya have
-- its slots), whatever a document calls the family (amssym.def's \msafam), or of the font a package puts in its place in the family \symAMSa
-- (cmbright's cmbras, concmath's xccam, sansmathfonts' ssmsam). In any other font they are digits and a letter: a temperature of 99K (code
-- review 25).
local SYMBOLS_A = {msam = true, pxsya = true, txsya = true}
local function dashes(tree)
  local family = tonumber(tree['tex:family'])
  if not family then return false end
  local declared = token.create('symAMSa')
  if declared.cmdname == 'char_given' and declared.mode == family then return true end
  local used = font.getfont(node.family_font(family, 0))
  return SYMBOLS_A[used and tostring(used.name):match('^%a+')] or false
end

local PATTERNS = {
  -- amsmath's \leftrightarrowfill@ (\overleftrightarrow): two heads, each backed up 7mu, and a leader of
  -- \relbar between them that LuaMML does not read; the PDF paints the shaft, one minus as the
  -- document spells an extensible arrow's shaft.
  {4, function(c, i) return arrow(c[i], '←') and backspace(c[i + 1]) and backspace(c[i + 2]) and arrow(c[i + 3], '→') end,
    '←−→'},
  {3, function(c, i) return hook(c[i], 0x2C, 0xE3, '↪', 0x21AA) and backspace(c[i + 1]) and arrow(c[i + 2], '→') end, '↪'},
  {3, function(c, i) return arrow(c[i], '←') and backspace(c[i + 1]) and hook(c[i + 2], 0x2D, 0xE2, '↩', 0x21A9) end, '↩'},
  {2, function(c, i) return piece(c[i], MN, '99', 0x39) and piece(c[i + 1], MI, 'K', 0x4B) and dashes(c[i]) end, '⇢'},
  {2, function(c, i) return piece(c[i], MI, 'L', 0x4C) and piece(c[i + 1], MN, '99', 0x39) and dashes(c[i]) end, '⇠'},
  -- \overbrace is \downbracefill: the brace tips of the extension font (slots 0x7A, 0x7D, 0x7C,
  -- 0x7B, read as ⎰ } | ⎱) around two leaders rules; \underbrace is \upbracefill, the tips
  -- the other way up (0x7C, 0x7B, 0x7A, 0x7D: | ⎱ ⎰ }).
  {4, function(c, i)
    return piece(c[i], MI, '⎰', 0x7A) and piece(c[i + 1], MI, '}', 0x7D) and piece(c[i + 2], MI, '|', 0x7C) and
      piece(c[i + 3], MI, '⎱', 0x7B)
  end, '⏞'},
  {4, function(c, i)
    return piece(c[i], MI, '|', 0x7C) and piece(c[i + 1], MI, '⎱', 0x7B) and piece(c[i + 2], MI, '⎰', 0x7A) and
      piece(c[i + 3], MI, '}', 0x7D)
  end, '⏟'},
  -- \Longrightarrow is \Relbar\joinrel\Rightarrow; \Longleftrightarrow joins two heads and \Longleftarrow a head and \Relbar.
  {4, function(c, i) return arrow(c[i], '=') and backspace(c[i + 1]) and backspace(c[i + 2]) and arrow(c[i + 3], '⇒') end, '⟹'},
  {3, function(c, i) return arrow(c[i], '=') and backspace(c[i + 1]) and arrow(c[i + 2], '⇒') end, '⟹'},
  {4, function(c, i) return arrow(c[i], '⇐') and backspace(c[i + 1]) and backspace(c[i + 2]) and arrow(c[i + 3], '⇒') end, '⟺'},
  {3, function(c, i) return arrow(c[i], '⇐') and backspace(c[i + 1]) and arrow(c[i + 2], '⇒') end, '⟺'},
  {4, function(c, i) return arrow(c[i], '⇐') and backspace(c[i + 1]) and backspace(c[i + 2]) and arrow(c[i + 3], '=') end, '⟸'},
  {3, function(c, i) return arrow(c[i], '⇐') and backspace(c[i + 1]) and arrow(c[i + 2], '=') end, '⟸'},
  {5, function(c, i) return arrow(c[i], '⊥') and backspace(c[i + 1]) and backspace(c[i + 2]) and backspace(c[i + 3]) and arrow(c[i + 4], '⊥') end, '⫫'},
  {4, function(c, i) return arrow(c[i], '⊥') and backspace(c[i + 1]) and backspace(c[i + 2]) and arrow(c[i + 3], '⊥') end, '⫫'},
  {3, function(c, i) return arrow(c[i], '⊥') and backspace(c[i + 1]) and arrow(c[i + 2], '⊥') end, '⫫'},
}

-- The tips of a brace with the negative spaces a font's own definition puts between them (newtxmath's ntxexx sets
-- \braceld\kern-..\bracelu, papers3/0655): the length of the run from index through the last tip, and the brace, or nil.
local BRACE_TIPS = {
  {'⏞', {{'⎰', 0x7A}, {'}', 0x7D}, {'|', 0x7C}, {'⎱', 0x7B}}},
  {'⏟', {{'|', 0x7C}, {'⎱', 0x7B}, {'⎰', 0x7A}, {'}', 0x7D}}},
  -- STIX's left, middle and right ends (uni23DF.l .m .r of an \underbrace, uni23DE.l .m .r of an \overbrace: slots of its large symbols
  -- font LuaMML reads as « ¯ ¬ and © ® ª), whichever slot they sit at (papers2/0414).
  {'⏟', {{'«'}, {'¯'}, {'¬'}}},
  {'⏞', {{'©'}, {'®'}, {'ª'}}},
}

-- The pieces of a brace by their names, where the font's slots read as other signs and several pieces share one element: the four tips
-- of fourier-mex and zeuex10, and mathabx's two ends and middle with fillers (bracexd, bracexu) between them.
local NAMED_TIPS = {
  {'⏞', {'bracehtipdownleft', 'bracehtipupright', 'bracehtipupleft', 'bracehtipdownright'}},
  {'⏟', {'bracehtipupleft', 'bracehtipdownright', 'bracehtipdownleft', 'bracehtipupright'}},
  {'⏞', {'braceld', 'bracemd', 'bracerd'}}, {'⏟', {'bracelu', 'bracemu', 'braceru'}},
}
local FILLERS = {bracexd = true, bracexu = true}

-- The glyph name of a one-glyph element's font, or nil: MnSymbol's pieces have no slot in common with Computer Modern's.
function M.glyph_name(node)
  local nodes = type(node) == 'table' and node[':nodes']
  local first = nodes and #nodes == 1 and nodes[1]
  local ok, names = pcall(require, 'relatex-glyph-names')
  if not (first and first.fam and first.char and ok and tex and tex.getfontoffamily) then return nil end
  local id = tex.getfontoffamily(first.fam, 0)
  if not (id and id > 0) then return nil end
  -- mathabx's glyphs are named by the letters of the Cork encoding: its pieces go by the command declared on the slot.
  local mathabx = (tex.fontname(id) or ''):match('^mathx%d')
  return mathabx and require('relatex-math-remap').mathabx_command('mathx', first.char) or names.name(id, first.char) or nil
end

-- MnSymbol's wide braces: a left end, a middle and a right end by their glyph names (\braceld \bracemd \bracerd of an
-- \overbrace, \bracelu \bracemu \braceru of an \underbrace); the leaders between them are no element (papers6/1008).
local NAMED_BRACES = {
  ucurlyleft = {'⏞', 'ucurlymid', 'ucurlyright'},
  dcurlyleft = {'⏟', 'dcurlymid', 'dcurlyright'},
}

-- MnSymbol's one-piece braces (\downbrace, \upbrace and their wider sizes) read as the brace, a plain symbol of the font: one
-- stretchy operator, as the joined pieces are.
local ONE_PIECE = {['⏞'] = '^ucurly%f[%A]', ['⏟'] = '^dcurly%f[%A]'}

local function named_brace(tree, index)
  local text = type(tree[index]) == 'table' and tree[index][0] == 'mi' and tree[index][1]
  if ONE_PIECE[text] and (M.glyph_name(tree[index]) or ''):match(ONE_PIECE[text]) then return 1, text end
  -- The table's names stand for no character, so only an element read U+FFFD can be a piece.
  if not piece(tree[index], MI, '�', char_of(tree[index])) then return nil end
  local brace = NAMED_BRACES[M.glyph_name(tree[index])]
  if brace and M.glyph_name(tree[index + 1]) == brace[2] and M.glyph_name(tree[index + 2]) == brace[3] then
    return 3, brace[1]
  end
  return nil
end

-- The glyph names of all glyphs of an element, or nil where one has none.
local function glyph_names(node)
  local names = {}
  for _, item in ipairs(type(node) == 'table' and node[':nodes'] or {}) do
    local name = M.glyph_name({[':nodes'] = {item}})
    if not name then return nil end
    names[#names + 1] = name
  end
  return #names > 0 and names or nil
end

-- The length of the run of elements from index whose glyphs are the pieces of a brace by name, and the brace, or nil.
local function named_tips(tree, index)
  for _, named in ipairs(NAMED_TIPS) do
    local brace, tips, at, found = named[1], named[2], index, 0
    while found < #tips and at <= #tree do
      local names = glyph_names(tree[at])
      if not names and not (found > 0 and backspace(tree[at])) then break end
      for _, name in ipairs(names or {}) do
        if not (found > 0 and FILLERS[name]) then found = name == tips[found + 1] and found + 1 or #tips + 1 end
      end
      at = at + 1
    end
    if found == #tips then return at - index, brace end
  end
  return nil
end

local function brace_run(tree, index)
  for _, brace in ipairs(BRACE_TIPS) do
    local at, found = index, 0
    while found < #brace[2] and at <= #tree do
      local tip = brace[2][found + 1]
      if piece(tree[at], MI, tip[1], tip[2] or char_of(tree[at])) then
        found = found + 1
      elseif not (found > 0 and backspace(tree[at])) then
        break
      end
      at = at + 1
    end
    if found == #brace[2] then return at - index, brace[1] end
  end
  return nil
end

-- \longmapsto and mathtools' \xmapsto: the mapsto glyph, an optional mpadded minus rule,
-- one or more negative spaces (\joinrel, twice in \xmapsto) and the arrow head; \mapsto is glyph and head alone.
-- mathabx's minus is a plain relation.
-- The bar is ↦ as cmsy's mapstochar slot reads, or mathabx's bar (matha "DE) reading ↦ at its slot,
-- as the hook pieces above are read (relatex-math-remap), or MnSymbol's \leftfootline, a sign of its own unless an arrow
-- follows it (its \longmapsto is \leftfootline\joinrel\rightarrow, papers3/0765).
local function mapsto_bar(node)
  return arrow(node, '↦') or piece(node, MO, '↦', 0xDE) or (arrow(node, '�') and M.glyph_name(node) == 'leftfootline')
end

-- A piece of the shaft: a minus, or an element that holds no other sign (a painted rule); never a letter between two arrows.
local function wordless(node)
  for _, child in ipairs(node) do
    if type(child) == 'table' and not wordless(child) or type(child) == 'string' and child:find('%S') and child ~= '−' then return false end
  end
  return true
end

local function longmapsto_run(tree, index)
  if not mapsto_bar(tree[index]) then return nil end
  local at = index + 1
  if at <= #tree and type(tree[at]) == 'table' and (tree[at][0] ~= 'mo' and wordless(tree[at]) or arrow(tree[at], '−')) and tree[at][0] ~= 'mspace' then
    at = at + 1
  end
  local backs = 0
  while at <= #tree and backspace(tree[at]) do
    backs = backs + 1
    at = at + 1
  end
  if at <= #tree and arrow(tree[at], '→') then
    if backs > 0 then return at - index + 1, '⟼' end
    if at == index + 1 then return 2, '↦' end
  end
  return nil
end

-- The arrows from a bar and the double ones: stmaryrd, txfonts and mathabx paint the bar as a glyph of its own (\mapsfromchar,
-- \Mapsfromchar, \Mapstochar), which reads as the whole arrow, beside the arrow or its pieces: the short arrow and the long one.
local BARRED = {
  ['↤'] = {left = '←', shaft = '−', short = '↤', long = '⟻'},
  ['⤆'] = {left = '⇐', shaft = '=', short = '⤆', long = '⟽'},
  ['⤇'] = {right = '⇒', shaft = '=', short = '⤇', long = '⟾'},
}

local function shaft(node, text)
  if arrow(node, text) then return true end
  return type(node) == 'table' and node[0] ~= 'mo' and node[0] ~= 'mspace' and #node == 1 and shaft(node[1], text)
end

-- The pieces between index and the end of the arrow: its shaft, if any, and negative spaces.
local function past_shaft(tree, at, text)
  local long = false
  while at <= #tree and (backspace(tree[at]) or shaft(tree[at], text)) do
    long = long or not backspace(tree[at])
    at = at + 1
  end
  return at, long
end

local function barred_run(tree, index)
  for bar, own in pairs(BARRED) do
    if arrow(tree[index], own.right and bar or own.left) then
      local at, long = past_shaft(tree, index + 1, own.shaft)
      if at <= #tree and arrow(tree[at], own.right or bar) then return at - index + 1, long and own.long or own.short end
    end
  end
  return nil
end

local function composed(tree, index, length, text)
  local braces = {['⏞'] = true, ['⏟'] = true}
  local result = {[0] = 'mo', text, stretchy = braces[text] and 'true' or 'false', [':nodes'] = {}}
  for offset = 0, length - 1 do
    local node = tree[index + offset]
    if node[0] == 'mo' then
      result.lspace = result.lspace or node.lspace
      if node.rspace ~= nil then result.rspace = node.rspace end
    end
    result['tex:family'] = result['tex:family'] or node['tex:family']
    result[':style'] = result[':style'] or node[':style']
    for _, item in ipairs(node[':nodes'] or {}) do result[':nodes'][#result[':nodes'] + 1] = item end
  end
  return result
end

-- Replace a congruence table (or a dotted equals) by its character; the positive mspaces around it become its lspace and rspace.
local function compose_congruence(tree, index, text)
  local left = forwardspace(tree[index - 1]) and tree[index - 1].width
  local right = forwardspace(tree[index + 1]) and tree[index + 1].width
  local result = composed(tree, index, 1, text)
  result.lspace = left or result.lspace
  result.rspace = right or result.rspace
  if left then table.remove(tree, index - 1); index = index - 1 end
  if right then table.remove(tree, index + 1) end
  tree[index] = result
  return index
end

-- An arrow of a font of its own set as an ordinary symbol (\mathord\rightarrow, the head of mathabx's \overrightarrow) comes as a
-- letter; it is the operator that Computer Modern's is.
local function arrow_operator(node)
  if type(node) == 'table' and node[0] == 'mi' and #node == 1 and node[1] ~= '=' and ARROW_MI[node[1]] then
    node[0], node.mathvariant, node.lspace, node.rspace, node.stretchy = 'mo', nil, node.lspace or 0, node.rspace or 0, 'false'
  end
end

-- Replace each piece sequence among the children of every element by its arrow, in place.
function M.compose(tree)
  if type(tree) ~= 'table' then return tree end
  for _, child in ipairs(tree) do arrow_operator(child) end
  local index = 1
  while index <= #tree do
    local matched = false
    if congruent(tree[index]) then
      index = compose_congruence(tree, index, '≅')
      matched = true
    elseif dotted_equals(tree[index]) then
      index = compose_congruence(tree, index, '≐')
      matched = true
    end
local vector = not matched and vector_accent(tree[index])
if vector then
  tree[index] = vector
  matched = true
end
    local run, brace = nil, nil
    if not matched then run, brace = brace_run(tree, index) end
    if not run and not matched then run, brace = named_tips(tree, index) end
    if not run and not matched then run, brace = named_brace(tree, index) end
    if not run and not matched then run, brace = longmapsto_run(tree, index) end
    if not run and not matched then run, brace = barred_run(tree, index) end
    if run then
      local brace_node = composed(tree, index, run, brace)
      for _ = 2, run do table.remove(tree, index + 1) end
      tree[index] = brace_node
      matched = true
    end
    if not matched then
      for _, pattern in ipairs(PATTERNS) do
        local length, test, text = pattern[1], pattern[2], pattern[3]
        if index + length - 1 <= #tree and test(tree, index) then
          local arrow_node = composed(tree, index, length, text)
          for _ = 2, length do table.remove(tree, index + 1) end
          tree[index] = arrow_node
          matched = true
          break
        end
      end
    end
    if not matched then M.compose(tree[index]) end
    index = index + 1
  end
  return tree
end

return M
