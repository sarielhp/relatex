-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Observe executed box metrics and child formula identity without rewriting
-- TeX lists. All cached trees contain scalar MathML, never native node pointers.
local M = {}
local glyphs = require('relatex-glyphs')
local leaders = require('relatex-leaders')
local brackets = require('relatex-math-brackets')
local colors = require('relatex-math-colors')
local observation = require('relatex-external-convert')
local properties = node.get_properties_table()
local hlist, vlist, glyph, rule = node.id('hlist'), node.id('vlist'), node.id('glyph'), node.id('rule')
local kern, glue, math_node, penalty = node.id('kern'), node.id('glue'), node.id('math'), node.id('penalty')
local whatsit = node.id('whatsit')
local sub_box, sub_mlist, disc = node.id('sub_box'), node.id('sub_mlist'), node.id('disc')
local noad, accent, radical, fraction = node.id('noad'), node.id('accent'), node.id('radical'), node.id('fraction')
local choice, style_node = node.id('choice'), node.id('style')
-- The face of the letters of a word, when the page must be told (relatex-text-styles.face).
local FACE = 'data-relatex-face'
local branches = {'display', 'text', 'script', 'scriptscript'}
local function length(value) return string.format('%.6fpt', value / 65781.76) end
local function points(text) return tonumber(text:match('^[%d.-]+')) * 65781.76 end
local RUNNING = -1073741824
local function dimension(value, fallback)
  return value == RUNNING and fallback or value
end
-- Whether a part of a formula looks another way in display style: a fraction, limits, a big operator (U+220F to 2211,
-- 222B to 2233, 22C0 to 22C3, 2A00 to 2A11). A part whose own style is written keeps that one.
local STYLED = {mfrac = true, munder = true, munderover = true}
local function big_operator(text)
  local code = type(text) == 'string' and utf8.len(text) == 1 and utf8.codepoint(text)
  return code and (code >= 0x220F and code <= 0x2211 or code >= 0x222B and code <= 0x2233 or code >= 0x22C0 and code <= 0x22C3
    or code >= 0x2A00 and code <= 0x2A11)
end
local function styled(tree)
  if tree.displaystyle then return false end
  if STYLED[tree[0]] or tree[0] == 'mo' and (tree.movablelimits or big_operator(tree[1])) then return true end
  for _, child in ipairs(tree) do if type(child) == 'table' and styled(child) then return true end end
  return false
end

-- The formula as a part of the one around it. TeX set it in text style unless it was a display, also inside a display,
-- whose style its fractions and limits would take.
local function stripped(tree)
  if tree[0] ~= 'math' then return tree end
  local text = tree.display ~= 'block' and styled(tree)
  tree[0], tree.xmlns, tree.display = 'mrow', nil, nil
  if not text then return tree end
  local style = {[0]='mstyle', displaystyle='false', table.unpack(tree)}
  for index = #tree, 1, -1 do tree[index] = nil end
  tree[1] = style
  return tree
end
local function placed(tree, x, y)
  return {[0]='mpadded', width='0pt', height='0pt', depth='0pt',
    lspace=length(x), voffset=length(y), tree}
end

-- A formula tree belongs at the baseline of its complete converted list, not
-- at the first radical glyph or script found inside that list. Require exact
-- fragment coverage and native dimensions before adopting the whole formula.
local function formula_coverage(head, bridge, state)
  for n in node.traverse(head) do
    if n.id == hlist or n.id == vlist then formula_coverage(n.head, bridge, state)
    elseif bridge.is_ink(n) then
      local item = bridge.identity(n)
      if not item or (state.fragment and item.fragment ~= state.fragment) or state.positions[item.position] then
        state.invalid = true
      else
        state.fragment = item.fragment
        state.positions[item.position] = true
        state.count = state.count + 1
      end
    end
  end
end

local leader_copies, tree_text

-- Whether the tree of a formula inside the box holds this rule already: \mbox{$g=\hbox to 2cm{\hrulefill}$} takes the tree of its
-- formula, in whose reading the rule was drawn.
local function drawn_inside(n, state)
  local props = properties[n] or {}
  if state.inside and props.relatex_drawn then return true end
  props.relatex_drawn = true
  properties[n] = props
  return false
end

-- A side TeX leaves open is that of the box: an \hrule and the line of \underline are as wide as their box. A rule wholly over the
-- baseline (\rule[0.5ex]{1cm}{0.4pt}) or under it (\uline) has its own thickness and is LIFTed to its place.
local LIFT = ':lift'
local function painted_rule(n, box, across, state)
  local height, depth, width = dimension(n.height, box.height), dimension(n.depth, box.depth), dimension(across, box.width)
  if width <= 0 or height + depth <= 0 or drawn_inside(n, state) then return false end
  local lift = depth < 0 and -depth or math.min(height, 0)
  return {[0]='mspace', width=length(width), height=length(height - lift), depth=length(depth + lift), mathbackground='#000000',
    mathcolor=colors.rule(n, height + depth), [LIFT]=lift}
end

-- A shaft leader too short for one copy (\xleftrightarrow[]{}: the two heads overlap) paints nothing, so
-- the arrow the formula composed from its heads (relatex-math-arrows: ←−→) loses its shaft (papers4/1066).
local function unspell(tree, shaft)
  for index, child in ipairs(tree) do
    if type(child) == 'table' then unspell(child, shaft)
    elseif tree[0] == 'mo' and child ~= shaft and child:find(shaft, 1, true) then
      tree[index] = child:gsub(shaft, '', 1)
    end
  end
end

-- graphicx's \reflectbox (\scalebox{-1}[1]) paints a box from right to left: save, a matrix that turns the page around the place where
-- it stands, the box, restore. A sign whose mirrored form is a sign of its own is that sign: \reflectbox{$\in$} is ∋ (papers4/1034).
local MIRRORED = {}
local PAIRS = '∈∋∉∌⊂⊃⊄⊅⊆⊇⊈⊉⊊⊋⊏⊐⊑⊒<>≮≯≤≥≰≱⩽⩾≪≫≺≻⪯⪰≼≽≲≳⊢⊣⊨⫤⊲⊳⊴⊵'
  .. '◁▷()[]{}⟨⟩→←⟶⟵⇒⇐↛↚⇏⇍⟹⟸↦↤↪↩↠↞⇀↼⇁↽↗↖↘↙¬⌐⋉⋊⋋⋌'
local ONE = '(' .. utf8.charpattern .. ')'
for left, right in PAIRS:gmatch(ONE .. ONE) do
  MIRRORED[left], MIRRORED[right] = right, left
end
for sign in ('□◇■◆△▽▲▼▴▾∧∨∩∪⊓⊔⋀⋁⋂⋃⊥⟂⊤⫫⫪↑↓⇑⇓↔⇔↕⇕'):gmatch(utf8.charpattern) do MIRRORED[sign] = sign end

-- graphicx's \rotatebox does the same with the matrix of a turn. The signs that a turn makes into another sign, each ring one full turn
-- against the clock: \rotatebox{45}{$\Box$} is ◇ (papers6/0261: "possible", where □ is "necessary").
local TURNED = {}
for ring in ('→↗↑↖←↙↓↘ ⇒⇗⇑⇖⇐⇙⇓⇘ ↔⤢↕⤡↔⤢↕⤡ □◇□◇□◇□◇ ■◆■◆■◆■◆ ⊢⊥⊣⊤ ⊨⫫⫤⫪ ⇔⇕⇔⇕ △◁▽▷ ▲◀▼▶ ▴◂▾▸ ⟶⟵ ⟹⟸ ↦↤ ∈∋ ⊂⊃ ⊏⊐ <> ≪≫ ≺≻ ⊲⊳ ⟨⟩ () [] {} '
  .. '∧∨ ∩∪ ⊓⊔ ⋀⋁ ⋂⋃'):gmatch('%S+') do
  local signs = {}
  for sign in ring:gmatch(utf8.charpattern) do signs[#signs + 1] = sign end
  for place, sign in ipairs(signs) do TURNED[sign] = TURNED[sign] or {ring = signs, place = place} end
end
TURNED['⟂'] = TURNED['⊥']

local save, restore, setmatrix = node.subtype('pdf_save'), node.subtype('pdf_restore'), node.subtype('pdf_setmatrix')
-- The matrix {a, b, c, d} under which what follows n in its box is painted, nil when it is painted plain; was is the answer for the
-- node before it.
local function matrix_after(n, was)
  if n.id ~= whatsit then return was end
  if n.subtype == setmatrix then
    local a, b, c, d = (n.data or ''):match('^%s*(%S+)%s+(%S+)%s+(%S+)%s+(%S+)%s*$')
    a, b, c, d = tonumber(a), tonumber(b), tonumber(c), tonumber(d)
    return a and b and c and d and not (a == 1 and b == 0 and c == 0 and d == 1) and {a, b, c, d} or nil
  end
  return n.subtype ~= restore and n.subtype ~= save and was or nil
end

-- 1 for a matrix that only turns, -1 for one that mirrors (and turns), nil for one that does something else.
local function motion(matrix)
  local a, b, c, d = table.unpack(matrix)
  local flip = a * d - b * c < 0 and -1 or 1
  if math.abs(a - flip * d) < 0.001 and math.abs(b + flip * c) < 0.001 and math.abs(a * a + b * b - 1) < 0.001 then return flip end
end

-- What a sign painted under a motion looks like: mirrored, turned, or first mirrored and then turned; nil when that is no sign of its own.
-- A mirrored sign that is tilted besides looks most like the mirrored one, up to a quarter.
local function looks(sign, matrix, flip)
  local a, b = matrix[1], matrix[2]
  if flip < 0 then sign, a, b = MIRRORED[sign], -a, -b end
  local angle = math.deg(math.atan(b, a)) % 360
  if sign == nil or angle < 0.1 or angle > 359.9 then return sign end
  local found = TURNED[sign]
  local steps = found and angle * #found.ring / 360
  local whole = steps and math.floor(steps + 0.5)
  if whole and math.abs(steps - whole) < 0.01 then return found.ring[(found.place - 1 + whole) % #found.ring + 1] end
  if flip < 0 and (angle < 89.9 or angle > 270.1) then return sign end
end

-- The matrix of a page turned by inner and then by outer.
local function product(outer, inner)
  local a, b, c, d = table.unpack(outer)
  return {a * inner[1] + c * inner[2], b * inner[1] + d * inner[2], a * inner[3] + c * inner[4], b * inner[3] + d * inner[4]}
end

-- The only text in a tree, as the element that has it and its place there; false when there are several.
local function only_text(tree, found)
  for index, child in ipairs(tree) do
    if type(child) == 'table' then found = only_text(child, found)
    elseif child:find('%S') then found = found == nil and {tree, index} end
    if found == false then return false end
  end
  return found
end

-- The size of the formula's symbols (its symbols family's font), the em of the signs set for a diagram's arrows; that of the scripts
-- for a TeX style from 4 on.
local function symbol_size(style)
  local id = tex.getfontoffamily and tex.getfontoffamily(2, math.max((style or 0) // 2 - 1, 0))
  local found = id and font.getfont(id)
  return found and found.size or 655360
end
-- What is known of a sign painted under a matrix, by its element: the sign and the box it had first, and all matrices around it so far.
-- Of a piece that goes on with a word behind a wide space (box_pieces): goes_on.
local repainted = observation.repainted

-- A text painted under a matrix is one piece again: only that keeps its place.
local function rejoin(list, first)
  for index = #list, first, -1 do
    local piece = list[index]
    if type(piece) == 'table' then
      rejoin(piece, 1)
      local before = index > first and (repainted[piece] or {}).goes_on and list[index - 1]
      if before and type(before[1]) == 'table' and type(before[1][1]) == 'string' then
        before[1][1] = before[1][1] .. piece[1][1]
        before[1].mathcolor = colors.joined(before[1].mathcolor, piece[1].mathcolor)
        before['data-relatex-space'] = piece['data-relatex-space']
        table.remove(list, index)
      end
    end
  end
end

-- The size of the box a sign is painted from: its own, or that of the node at its place; nil when neither has one (a discretionary).
local function painted_size(piece, n)
  local box = type(piece[1]) == 'table' and piece[1] or {}
  if box.width and box.height and box.depth then return points(box.width), points(box.height), points(box.depth) end
  -- graphicx sets the box it turns in one of no width.
  if n.id == hlist or n.id == vlist then return n.head and node.dimensions(n.head) or n.width, n.height, n.depth end
  if n.id == glyph then return n.width, n.height, n.depth end
end

-- The empty base of a sign that is an accent over nothing, \vec{\phantom C}.
local function empty_base(tree, sign)
  for _, child in ipairs(tree) do
    if type(child) == 'table' then
      local base = child[0] == 'mover' and child[2] == sign and child[1]
      if base and base[0] == 'mspace' and base.height then return base end
      base = empty_base(child, sign)
      if base then return base end
    end
  end
end

-- The box a sign is painted in, for a piece not seen before: the sign itself first, then a formula around the turned one, in which the sign
-- stands where the first turn left it. An accent stands above the middle of its box, which is as high as the accent.
local function enter(known, piece, n, base)
  local width, height, depth = painted_size(piece, n)
  if not width then return false end
  if not known.width then
    known.width, known.high, known.aside = width, height + depth, 0
    known.base = base and points(base.height) or 0
    known.above = base and (known.base + depth) / 2 or 0
    known.lift, known.sunk = known.above, 0
  else
    known.around = true
  end
  known.piece, known.across, known.middle, known.leant = piece, width, (height - depth) / 2, known.aside
  known.settled = known.sunk
  return true
end

-- The placed piece of a box painted under a matrix, when it is one sign: the sign it looks like (one that looks like no other stays),
-- and, where the place is known around which the page is turned (at: x, y, and the painted node), its box around the middle it is painted at.
local function repaint(piece, matrix, at)
  rejoin(piece, 1)
  local found = only_text(piece)
  if not (found and motion(matrix)) then return end
  local known = repainted[found[1]] or {sign = found[1][found[2]], matrix = {1, 0, 0, 1}}
  repainted[found[1]] = known
  known.matrix = product(matrix, known.matrix)
  local sign = looks(known.sign, known.matrix, motion(known.matrix))
  found[1][found[2]] = sign or known.sign
  if not (at and piece.lspace) then return end
  local base = empty_base(piece, found[1])
  if known.piece ~= piece and not enter(known, piece, at.node, base) then return end
  local x = points(piece.lspace) - at.x + known.across / 2 - (known.aside - known.leant)
  local y = points(piece.voffset) - at.y + known.middle - (known.sunk - known.settled)
  local a, b, c, d = table.unpack(matrix)
  -- A sign turned by a quarter is as wide as the first was high (an arrow at least half an em, the room it has in the fonts).
  if not known.around then
    known.across = sign and math.abs(known.matrix[2]) > 0.99 and math.max(known.high, symbol_size() / 2) or known.width
  end
  -- An accent goes up and down with the height of its empty base; only below the line the piece goes down with it.
  known.aside, known.above = a * known.aside + c * known.above, b * known.aside + d * known.above
  local height = known.base + known.above - known.lift
  if base then base.height = length(math.floor(math.max(height, 0) + 0.5)) end
  known.sunk = math.min(height, 0)
  piece.lspace = length(math.floor(at.x + a * x + c * y - known.across / 2 + known.aside - known.leant + 0.5))
  piece.voffset = length(math.floor(at.y + b * x + d * y - known.middle + known.sunk - known.settled + 0.5))
end

-- The matrix under which a box paints the formula in it, {1, 0, 0, 1} when plain (twice mirrored is plain again); nil without a formula.
-- A matrix inside the formula is in the formula's own tree.
local function matrix_inside(box)
  local matrix
  for n in node.traverse(box.head) do
    matrix = matrix_after(n, matrix)
    local inside
    if n.id == math_node then inside = {1, 0, 0, 1} elseif n.id == hlist or n.id == vlist then inside = matrix_inside(n) end
    if inside and matrix then
      return product(matrix, inside)
    end
    if inside then return inside end
  end
end

-- All matrices under which a box paints its first sign, those inside a formula too; nil without a sign.
local function matrix_of_ink(box)
  local matrix
  for n in node.traverse(box.head) do
    matrix = matrix_after(n, matrix)
    local inside
    if n.id == glyph or n.id == rule then inside = {1, 0, 0, 1} elseif n.id == hlist or n.id == vlist then inside = matrix_of_ink(n) end
    if inside then return matrix and product(matrix, inside) or inside end
  end
end

-- Whether the sign of a tree was repainted for all matrices in the box already: the tree is that of a formula around the turned one,
-- \text{if $\rotatebox{45}{$\Box$}$}, and has the same ink and size.
local function turned_already(tree, box)
  local found = only_text(tree)
  local known, all = found and repainted[found[1]], matrix_of_ink(box)
  if not (known and known.matrix and all) then return false end
  for index = 1, 4 do if math.abs(known.matrix[index] - all[index]) > 0.001 then return false end end
  return true
end

-- Whether letters of a tree stand outside the styles it sets itself.
local function bare_letters(tree)
  if tree[0] == 'mstyle' and tree.scriptlevel ~= nil then return false end
  for _, child in ipairs(tree) do
    if type(child) == 'string' and child:find('%S') or type(child) == 'table' and bare_letters(child) then return true end
  end
  return false
end

-- A formula set in a box in other fonts than the formula around it (\mbox{\footnotesize$A_c$}, the parts of \sfrac) has their size:
-- the page gives it that of its place. A formula in a box begins in text style, also where the box stands in a script, and what is in
-- it may have set a style of its own (\boldsymbol in a subscript, the slash of \not there): so its size is told from that of the text, at
-- level 0. A formula of the text's size whose letters are all in styles of its own says their size itself (also the line of a \cancel).
local function sized(tree, metrics, state)
  if not (metrics and metrics.size) or math.abs(metrics.size / symbol_size(state.style) - 1) < 0.04 then return tree end
  local percent = 100 * metrics.size / symbol_size(0)
  if math.abs(percent - 100) >= 1 then tree = {[0]='mstyle', mathsize=('%.0f%%'):format(percent), tree} end
  return ((state.style or 0) < 4 or not bare_letters(tree)) and tree or {[0]='mstyle', scriptlevel='0', tree}
end

local function copied(tree)
  if type(tree) ~= 'table' then return tree end
  local copy = {}
  for name, value in pairs(tree) do copy[name] = name == ':nodes' and value or copied(value) end
  return copy
end

local function whole_formula(box, bridge, arrays, state)
  if box.id ~= hlist or not bridge.fragment_metrics then return end
  local coverage = {positions={}, count=0}
  formula_coverage(box.head, bridge, coverage)
  if coverage.invalid or not coverage.fragment then return end
  local metrics = bridge.fragment_metrics(coverage.fragment)
  if not metrics or coverage.count ~= metrics.nodes then return end
  for index=1,metrics.nodes do if not coverage.positions[index] then return end end
  if math.abs(box.width - metrics.width) > 1 or math.abs(box.height - metrics.height) > 1
      or math.abs(box.depth - metrics.depth) > 1 then return end
  local tree = arrays.tree(metrics.formula)
  if not tree then return end
  -- A box with every node of a formula is a print of its own, also the second of one saved box (\usebox twice, decision 264).
  if state.seen[metrics.formula] then tree = copied(tree) end
  state.seen[metrics.formula], state.adopted[metrics.formula] = true, true
  local result = {[0]='mpadded', width=length(box.width), height=length(box.height), depth=length(box.depth),
    placed(sized(stripped(tree), metrics, state), 0, 0)}
  local matrix = matrix_inside(box)
  -- The box has the size of the formula still: it is turned around its own middle.
  if matrix and not (matrix[1] == 1 and matrix[4] == 1) and not turned_already(result[1], box) then
    repaint(result[1], matrix, {x = box.width / 2, y = (box.height - box.depth) / 2, node = box})
  end
  -- The formula's own reading leaves out its leaders (the shaft of \leftrightarrowfill@); a shaft the
  -- formula already spells (its composed arrow) is not spelled again.
  local spelled = table.concat(tree_text(tree, {}))
  for n in node.traverse(box.head) do
    if n.id == glue and n.leader then
      local copies, _, unpainted = leader_copies(n, box, node.rangedimensions(box, box.head, n), bridge, arrays,
        state, nil, nil, spelled)
      if unpainted then unspell(tree, unpainted) end
      for _, copy in ipairs(copies or {}) do result[#result + 1] = copy end
    end
  end
  return result
end

-- A picture without an inspectable source is read as a rendered figure, not as math. A
-- formula inside a picture (a diagram's cell) carries that picture's attribute itself; only a
-- different, contained picture is one.
local function graphic_box(n)
  local flow = (package.loaded['relatex'] or {}).flow
  return flow and flow.contained_graphic(n)
end
local function graphic_kind(id)
  local limits = package.loaded['relatex-graphic-limits']
  return limits and limits.kind and limits.kind(id)
end
M.graphic_box = graphic_box

local box_tree, position
-- Read an xy-pic or unexported diagram box as material inside its picture, as its cell
-- formulas were set, restoring relatex.graphic.unsupported even on error.
local function graphic_tree(box, graphic, bridge, arrays, state)
  local attr = type(graphic) == 'number' and luatexbase.attributes['relatex.graphic.unsupported']
  local saved = attr and tex.getattribute(attr)
  if attr then tex.setattribute(attr, graphic) end
  local outer = state.arrows
  if graphic_kind(graphic) == 'xy' and not outer then state.arrows = require('relatex-graphic-arrows').read(box, position, symbol_size()) end
  local ok, result, reason = pcall(box_tree, box, bridge, arrays, state)
  state.arrows = outer
  if attr then tex.setattribute(attr, saved) end
  if not ok then error(result, 0) end
  return result, reason
end

-- A whole circle or disk of LaTeX's circle fonts (glyphs.circle). The font draws it around its place, the sign of the page stands behind
-- its place, on the axis. It is as wide as the circle; the ring of a math font is 0.72 of its size wide, with a side of 0.03.
-- A browser sets a script smaller by itself.
local function whole_circle(n, text, style)
  local size = n.width / 0.72
  return placed({[0]='mi', text, mathvariant='normal', mathsize=('%.0f%%'):format(100 * size / symbol_size(style)), mathcolor=colors.piece(n)},
    -size * 0.39, -size * 0.25)
end

local function piece(n, bridge, arrays, state, box)
  local identity = bridge.identity(n)
  if identity then
    local tree = arrays.tree(identity.formula)
    if not tree then return nil, 'missing child formula tree' end
    if state.seen[identity.formula] then return false end
    state.seen[identity.formula], state.adopted[identity.formula] = true, true
    return sized(stripped(tree), bridge.fragment_metrics and bridge.fragment_metrics(identity.fragment), state)
  end
  local graphic = graphic_box(n)
  if graphic then
    if graphic_kind(graphic) ~= 'xy' then return false end
    return graphic_tree(n, graphic, bridge, arrays, state)
  end
  if n.id == hlist or n.id == vlist then return box_tree(n, bridge, arrays, state) end
  if n.id == glyph then
    local arrow = state.arrows and state.arrows[node.direct.todirect(n)]
    if arrow == false then return false end
    if arrow then
      return placed({[0]='mo', arrow.text, stretchy='false', lspace='0', rspace='0', mathcolor=colors.piece(n)}, arrow.x, arrow.y)
    end
    local text, basis, evidence = glyphs.character(n)
    -- A picture-mode line or circle font's glyph strokes a \line or \circle (the cancel package's slash): the
    -- drawing is no character, so it adds no U+FFFD to the box's text (the box keeps its dimensions).
    if not text and glyphs.is_picture_glyph(evidence) then return false end
    if type(evidence) == 'table' and evidence.source == 'circle-font' then return whole_circle(n, text, state.style) end
    -- A known symbol font's glyph without a character (marvosym's \NoWash, slot 221) is U+FFFD, which the converter
    -- declares; failing the box let LuaMML write the slot's Latin-1 letter instead ("Ý", slides:0027).
    if not text and basis == 'symbol-font' then return {[0]='mtext', mathcolor=colors.piece(n), '\u{FFFD}'} end
    if not text or text:find('[%z\1-\8\11\12\14-\31\127]') then return nil, 'unmapped native box glyph' end
    -- A typewriter text (\text{\tt Foo}) keeps its font as \mathtt does: set in the proportional text face of the
    -- page it is not as wide as the formula's fixed width and the space after it is lost (the thesis' figures 9.9-9.12).
    local styles = require('relatex-text-styles')
    if styles.is_monospaced(n.font) then text = require('relatex-external-alphabets').encode(text, 'monospace') end
    return {[0]='mtext', mathcolor=colors.piece(n), [FACE]=styles.face(n.font), text}
  end
  if n.id == rule then
    -- An included graphic is the figure the page shows beside the formula, not a painted rule.
    if bridge.GRAPHIC and bridge.GRAPHIC[n.subtype] then return false end
    return painted_rule(n, box, n.width, state)
  end
  -- A whatsit (a \label's bookkeeping) prints nothing; nor do the paragraph start, direction and boundary
  -- nodes of a paragraph box (\parbox{...} in a display, papers3/0853).
  if n.id == kern or n.id == glue or n.id == math_node or n.id == penalty or n.id == whatsit
      or n.id == node.id('local_par') or n.id == node.id('dir') or n.id == node.id('boundary') then return false end
  -- A discretionary left unbroken sets its replacement (the letters of a word the paragraph could hyphenate).
  if n.id == disc then
    local result = {[0]='mrow'}
    for item in node.traverse(n.replace) do
      local tree, reason = piece(item, bridge, arrays, state, box)
      if tree == nil then return nil, reason end
      if tree then result[#result + 1] = tree end
    end
    return #result > 0 and result
  end
  return nil, 'unsupported native node inside mathematical box: ' .. node.type(n.id)
end

-- A box leader in a row (amsmath's \hdotsfor: a math period repeated by \xleaders) paints its box
-- once per copy TeX fits in the glue, at the places tex.web's hlist_out gives them.
tree_text = function(tree, result)
  for _, child in ipairs(tree) do
    if type(child) == 'string' then result[#result + 1] = child
    elseif type(child) == 'table' then tree_text(child, result) end
  end
  return result
end

-- An arrow's shaft (amsmath's \rightarrowfill@ repeats \relbar by \cleaders) is spelled once, as an
-- extensible arrow is: by the fill's own piece when it has one (\relbar before the head), else by
-- one copy (\leftrightarrowfill@ has two heads and only the leader between them).
local SHAFTS = {['−'] = true, ['='] = true}

-- The characters of the glyphs from n on (its later siblings and what they hold).
local function glyph_text(n, result, bridge)
  while n do
    if n.id == glyph then result[#result + 1] = bridge.printed_character(n) or glyphs.character(n) or ''
    elseif n.id == hlist or n.id == vlist then glyph_text(n.head, result, bridge) end
    n = n.next
  end
  return result
end

-- A rule stretched over the glue is a line (\hrulefill, \cline, ulem's \uline). Between two signs it is a part of them, as between the tips
-- of a brace. One as high as its row, or thick, is the ground of a coloured cell, which must not cover its words.
local THICKEST = 3 * 65536
local function stretched_line(n)
  local leader = n.leader
  if leader.id ~= rule or leader.height == RUNNING or leader.depth == RUNNING or leader.height + leader.depth > THICKEST then return false end
  local function sign(step)
    local at = n[step]
    while at and (at.id == kern or at.id == penalty or at.id == whatsit) do at = at[step] end
    return at and at.id == glyph
  end
  return not (sign('prev') and sign('next'))
end


-- spelled is the text of the formula holding the leader, when its tree is read whole; a shaft too short
-- for one copy returns that shaft third.
leader_copies = function(n, box, x, bridge, arrays, state, dx, dy, spelled)
  dx, dy = dx or 0, dy or 0
  local leader = n.leader
  if stretched_line(n) then
    local line = painted_rule(leader, box, node.effective_glue(n, box), state)
    return line and {placed(line, dx + x, dy + line[LIFT])} or {}
  end
  if leader.id ~= hlist and leader.id ~= vlist or leader.width <= 0 then return {} end
  local own = {seen = setmetatable({}, {__index = state.seen}), adopted = {}}
  local tree, reason = piece(leader, bridge, arrays, own, box)
  if tree == nil then return nil, reason end
  if not tree then return {} end
  local shaft = table.concat(tree_text(tree, {}))
  if SHAFTS[shaft] then
    -- The box's own glyphs, before and after the leader (a piece read elsewhere still paints here).
    if node.effective_glue(n, box) + 10 < leader.width then return {}, nil, shaft end
    local around = table.concat(glyph_text(box.head, {}, bridge)) .. (spelled or '')
    if around:find(shaft, 1, true) then return {} end
    for id in pairs(own.adopted) do state.seen[id], state.adopted[id] = true, true end
    return {placed(tree, dx + x, dy - (leader.shift or 0))}
  end
  for id in pairs(own.adopted) do state.seen[id], state.adopted[id] = true, true end
  local copies = {}
  for _, at in ipairs(leaders.positions(n, x, node.effective_glue(n, box))) do
    copies[#copies + 1] = placed(arrays.scalar_tree(tree), dx + at, dy - (leader.shift or 0))
  end
  return copies
end

-- Where n sits in box: its left edge and its baseline above the box baseline. y is the running
-- top of a vertical list.
position = function(box, n, y)
  local x, baseline = 0, 0
  if box.id == hlist then
    x = node.rangedimensions(box, box.head, n)
    if n.id == hlist or n.id == vlist then baseline = -(n.shift or 0) end
  elseif n.id == hlist or n.id == vlist then
    y = y - n.height
    x, baseline = n.shift or 0, y
    y = y - n.depth
  elseif n.id == kern then y = y - n.kern
  elseif n.id == glue then y = y - n.width
  elseif n.id == rule then
    local height, depth = dimension(n.height, box.height), dimension(n.depth, box.depth)
    y = y - height; baseline = y; y = y - depth
  end
  return x, baseline, y
end

-- A box inside a box adds its pieces to the outer box at its own offset instead of nesting: its
-- dimensions sit inside a zero-size placement and change nothing, and nesting costs three MathML
-- levels a box (the HoTT book's proof trees, boxes of boxes, passed the depth limit of 64).
local function inlined(n, bridge)
  return (n.id == hlist or n.id == vlist) and not bridge.identity(n) and not graphic_box(n)
end

local box_pieces
local function inline_box(n, bridge, arrays, state, result, x, y)
  local whole = whole_formula(n, bridge, arrays, state)
  if whole then result[#result + 1] = placed(whole, x, y); return true end
  local before = #result
  local done, reason = box_pieces(n, bridge, arrays, state, result, x, y)
  if not done then return nil, reason end
  if #result == before then
    result[#result + 1] = placed({[0]='mspace', width=length(n.width), height=length(n.height), depth=length(n.depth)}, x, y)
  end
  return true
end

-- Text set in a box inside a formula (\text{if and only if}, \mbox{for all}) reads as words: the letters
-- of a line run join one mtext placed at its first letter, and the interword glue between them is a
-- space, as is an \hfill that grew to the width of one. Font kerns, penalties and the like continue a word; any other
-- piece ends it, and so does a letter of another face, whose word keeps the space before it at its end. So does a space of an em or more, as
-- that of \text{, \quad for }: what follows it has a place of its own.
local function word_gap(n, box, face)
  if n.id == kern then return n.subtype == 1 and n.kern > 0 end
  return n.id == glue and not n.leader and (n.width > 0 or observation.set_gap(n, box, face))
end

-- The space a node sets before anything stretches it.
local function set_space(n, box)
  if n.id == glue and not n.leader then return math.min(n.width, node.effective_glue(n, box)) end
  return n.id == kern and n.subtype == 1 and n.kern or 0
end

-- The em of a font; one of signs may state none (MnSymbol): its size is the em.
local function em_of(id)
  local data = id and font.getfont(id)
  local em = data and data.parameters and data.parameters.quad or 0
  return em > 0 and em or data and data.size or 0
end

-- The font of the last letter of a piece of text, a glyph or what an unbroken discretionary sets.
local function last_font(n)
  if n.id == glyph then return n.font end
  local last = n.replace and node.tail(n.replace)
  while last and last.id ~= glyph do last = last.prev end
  return last and last.font
end

-- An unbroken hyphenation point prints nothing inside a word: a discretionary with no replacement, or with one of font kerns only
-- ("ev-ery" in a \parbox, papers3/0853, decision 227). One that sets letters (an ffi ligature) is read as a piece.
local function hyphen_point(n)
  local item = n.replace
  while item and item.id == kern and item.subtype == 0 do item = item.next end
  return not item
end

local function word_neutral(n)
  return n.id == kern or n.id == penalty or n.id == whatsit or n.id == glue and not n.leader
    or n.id == disc and hyphen_point(n)
end

-- The letters a discretionary sets unbroken (an ff ligature's), as one text piece.
local function letters(tree)
  if not tree or tree[0] ~= 'mrow' then return tree end
  local text, color, face = {}, tree[1] and tree[1].mathcolor, tree[1] and tree[1][FACE]
  for _, child in ipairs(tree) do
    if child[0] ~= 'mtext' or child[FACE] ~= face then return tree end
    text[#text + 1] = child[1]
    color = colors.joined(color, child.mathcolor)
  end
  return {[0]='mtext', mathcolor=color, [FACE]=face, table.concat(text)}
end

local function text_letter(tree, n, bridge)
  return (n.id == glyph and not bridge.identity(n) or n.id == disc) and tree and tree[0] == 'mtext'
end

-- Whether a sign of the list, up to the end of its formula, has the tree of a formula.
local function has_tree(head, bridge, within)
  for n in node.traverse(head) do
    if n.id == math_node and not within then return false end
    if bridge.identity(n) or (n.id == hlist or n.id == vlist) and has_tree(n.head, bridge, true) then return true end
  end
  return false
end

-- TeX sets a formula of a line between two math nodes, on the line's baseline. Each formula open at a node knows
-- the one around it; one that ends on another line has no size here.
local function open_formula(n, state, dy, bridge)
  local last = n.next
  state.inside = state.inside or has_tree(n.next, bridge)
  while last and last.id ~= math_node do last = last.next end
  local open = {baseline = dy, outer = state.open, head = n.next}
  if last then open.width, open.height, open.depth = node.dimensions(n.next, last) end
  state.open = open
end

-- How far to the left of its place a formula prints its first sign: \llap{$-$} hangs out of a box of no width. The tree begins with the sign.
-- mathtools sets an empty box before it.
local function lapped(n)
  local out = 0
  while n and (n.id == glue or n.id == kern or n.id == penalty or n.id == whatsit or n.id == hlist and not n.head) do n = n.next end
  while n and n.id == hlist do
    local first = n.head
    while first and (first.id == glue or first.id == kern) do
      out = out + math.min(first.id == glue and node.effective_glue(first, n) or first.kern, 0)
      first = first.next
    end
    n = first
  end
  return out
end

local function same_size(open, metrics)
  return open.width and math.abs(open.width - metrics.width) <= 1 and math.abs(open.height - metrics.height) <= 1
    and math.abs(open.depth - metrics.depth) <= 1
end

-- \vcenter moves a box to the middle of the signs around it by giving it another height, and the formula's tree has the box
-- with its first one: how much higher TeX set the box that begins the formula.
local function centring(open, tree)
  while tree and tree[0] ~= 'mpadded' do tree = type(tree[1]) == 'table' and tree[1] end
  local first = open.head
  while first and first.id ~= hlist and first.id ~= vlist and first.id ~= glyph and first.id ~= rule do first = first.next end
  if not (tree and tree.height and tree.depth and not tree.voffset and first and first.id == vlist) then return 0 end
  local height, depth = points(tree.height), points(tree.depth)
  return math.abs(height + depth - first.height - first.depth) <= 2 and first.height - height or 0
end

-- The baseline of the formula whose first ink is n. That ink may stand in a script, a numerator or a row of the formula, so
-- its own place is not the formula's; the open formula with the size TeX recorded for it is, else one broken over lines. The first returned
-- value is where that formula begins, nil for a broken one: the ink may stand in the middle of it, under a brace (papers/0187, decision 289).
local function formula_place(n, tree, bridge, state)
  local identity = bridge.identity(n)
  local metrics = identity and bridge.fragment_metrics and bridge.fragment_metrics(identity.fragment)
  local found, broken
  local open = metrics and state.open
  while open do
    if same_size(open, metrics) then found = open elseif not open.width then broken = open end
    open = open.outer
  end
  local left = found and found.left
  found = found or broken
  return left, found and found.baseline + centring(found, tree)
end

-- The space TeX printed after a piece: the page's letters may be wider than the paper's and would fill it. room has the last piece of a
-- line that shows something and the glue and kerns after it. A rule needs none: it is as wide on the page as in print.
local function blank(piece) return piece[1][0] == 'mspace' and not piece[1].mathbackground end

local function settle_room(room)
  if room.piece and room.sum > 0 and room.em > 0 then
    local inner = tonumber((room.piece['data-relatex-space'] or '0em'):match('^[%d.]+'))
    room.piece['data-relatex-space'] = ('%.3fem'):format(inner + room.sum / room.em)
  end
  room.sum = 0
end

-- The em of the letter before n in its line, else of the one after it.
local function em_beside(n)
  local before, after = n.prev, n.next
  while before and before.id ~= glyph do before = before.prev end
  while not before and after and after.id ~= glyph do after = after.next end
  return em_of((before or after) and (before or after).font)
end

-- Whether a box holds a sign, at any depth: a fraction or a root, and not a strut.
local function holds_sign(box)
  for n in node.traverse(box.head) do
    if n.id == glyph or (n.id == hlist or n.id == vlist) and holds_sign(n) then return true end
  end
  return false
end

-- n was read and added the pieces of result after the first count ones. A sign that added none is one of a formula read whole or a letter
-- of the word before it: a space before it stands inside that piece, and so does the space at the end of a formula read whole ($x\quad$).
local function follow_room(room, n, box, result, count, bridge)
  if n.id == math_node then
    if n.subtype == 0 then room.whole, room.before = false, room.sum elseif room.whole then room.sum = 0 end
  elseif n.id == glue and not n.leader then
    room.sum, room.em = room.sum + math.min(n.width, node.effective_glue(n, box)), em_beside(n)
  elseif n.id == kern then
    if n.subtype == 1 then room.sum, room.em = room.sum + n.kern, em_beside(n) end
  elseif #result > count then
    local last = #result
    while last > count and blank(result[last]) do last = last - 1 end
    if last == count then
      if (n.id == hlist or n.id == vlist) and holds_sign(n) then room.sum = 0 end
      return
    end
    -- The space at the start of a formula read whole stands in its tree.
    local whole = bridge.identity(n) ~= nil or (n.id == hlist or n.id == vlist) and has_tree(n.head, bridge, true)
    if room.before and whole then room.sum = room.before end
    room.before = nil
    settle_room(room)
    room.whole = bridge.identity(n) ~= nil
    room.piece = result[last][1][0] ~= 'mspace' and result[last] or nil
  elseif n.id == glyph or n.id == hlist or n.id == vlist or n.id == rule or n.id == disc and n.replace then
    room.sum = 0
  end
end

-- The pieces of box, placed at (dx, dy) in the box being converted.
box_pieces = function(box, bridge, arrays, state, result, dx, dy)
  local y, first = box.height, #result + 1
  local word, gap, face
  local wide = 0
  local outer, inside = state.open, state.inside
  local room = {sum = 0, em = 0}
  local matrix
  for n in node.traverse(box.head) do
    local x, baseline
    matrix = matrix_after(n, matrix)
    local count = #result
    x, baseline, y = position(box, n, y)
    if n.id == math_node and box.id == hlist then
      state.open, state.inside = outer, inside
      if n.subtype == 0 then open_formula(n, state, dy, bridge) end
    elseif state.open and state.open.head == n then
      -- Behind the math-on node, whose width is \mathsurround.
      state.open.left = dx + x + lapped(n)
    end
    local done, reason = true, nil
    if box.id == hlist and word and word_neutral(n) then
      gap = gap or word_gap(n, box, face)
      wide = wide + set_space(n, box)
    elseif n.id == glue and n.leader and box.id == hlist then
      local copies, unpainted
      local spelled = table.concat(tree_text({table.unpack(result, first)}, {}))
      copies, reason, unpainted = leader_copies(n, box, x, bridge, arrays, state, dx, dy, spelled)
      for index = first, unpainted and #result or 0 do unspell(result[index], unpainted) end
      done = copies ~= nil
      for _, copy in ipairs(copies or {}) do result[#result + 1] = copy end
      word = nil
    elseif inlined(n, bridge) then
      word = nil
      done, reason = inline_box(n, bridge, arrays, state, result, dx + x, dy + baseline)
    else
      local tree
      tree, reason = piece(n, bridge, arrays, state, box)
      done = tree ~= nil
      if n.id == disc then tree = letters(tree) end
      local next_letter = word and box.id == hlist and text_letter(tree, n, bridge)
      if next_letter and tree[FACE] == word[FACE] and wide < em_of(face) then
        word[1] = word[1] .. (gap and ' ' or '') .. tree[1]
        word.mathcolor = colors.joined(word.mathcolor, tree.mathcolor)
      elseif tree then
        if next_letter and gap then word[1] = word[1] .. ' ' end
        local left, line = formula_place(n, tree, bridge, state)
        result[#result + 1] = placed(tree, left or dx + x, (line or dy + baseline) + (tree[LIFT] or 0))
        if next_letter and tree[FACE] == word[FACE] then repainted[result[#result]] = {goes_on = true} end
        word = box.id == hlist and text_letter(tree, n, bridge) and tree or nil
      else
        word = nil
      end
      gap, face, wide = false, word and last_font(n), 0
    end
    if not done then return nil, reason end
    if matrix then rejoin(result, count + 1) end
    if matrix and #result == count + 1 then repaint(result[#result], matrix, {x = dx + x, y = dy + baseline, node = n}) end
    if box.id == hlist then follow_room(room, n, box, result, count, bridge) end
  end
  settle_room(room)
  state.open, state.inside = outer, inside
  return true
end

box_tree = function(box, bridge, arrays, state)
  local whole = whole_formula(box, bridge, arrays, state)
  if whole then return whole end
  local row, bracket, rules = brackets.read(box)
  if row then
    local base, reason = box_tree(row, bridge, arrays, state)
    -- The tree of a formula inside the box has the bracket already.
    if not base or state.inside then return base, reason end
    for _, n in ipairs(rules) do drawn_inside(n, state) end
    local sign = {[0]='mo', bracket, lspace='0', rspace='0', stretchy='true', mathcolor=colors.piece(rules[1]), [':nodes']={}}
    return {[0]=bracket == '⎵' and 'munder' or 'mover', base, sign}
  end
  local result = {[0]='mrow'}
  -- The pieces are placed from this box's own origin; the formulas open around it are placed from another one.
  local outer = state.open
  state.open = nil
  local done, reason = box_pieces(box, bridge, arrays, state, result, 0, 0)
  state.open = outer
  if not done then return nil, reason end
  if #result == 0 then
    return {[0]='mspace', width=length(box.width), height=length(box.height), depth=length(box.depth)}
  end
  return {[0]='mpadded', width=length(box.width), height=length(box.height), depth=length(box.depth), result}
end

-- TeX moves the box of a \vcenter into the middle of the signs around it: half its size stands above the axis. The box keeps
-- its pieces, each as much lower, and has the height and depth it gets. A box that prints no sign holds lines, as those of
-- \cancel, which are read by the size they are drawn with.
local vcenter
for key, name in pairs(node.subtypes(noad)) do if name == 'vcenter' then vcenter = key end end
local function centre(tree, box, style)
  local axis = tex.getmath and tex.getmath('axis', branches[style // 2 + 1])
  if not axis or #tree_text(tree, {}) == 0 then return end
  local size = box.height + box.depth
  local height = axis + size // 2
  local pieces = tree[0] == 'mpadded' and (tree[1][0] == 'mrow' and tree[1] or tree) or {}
  for _, piece in ipairs(pieces) do piece.voffset = length(points(piece.voffset) + height - box.height) end
  tree.height, tree.depth = length(height), length(size - height)
end

local walk
local function kernel(value, bridge, arrays, adopted, failures, style, owner)
  if not value then return end
  if value.id == sub_mlist then walk(value.head, bridge, arrays, adopted, failures, style); return end
  if value.id ~= sub_box or not value.head then return end
  local props = properties[value] or {}
  if props.mathml_table ~= nil then return end
  local box, state, tree, reason = value.head, {seen={}, adopted={}, style=style}, nil, nil
  local graphic = graphic_box(box)
  if graphic and graphic_kind(graphic) == 'tikz' then
    -- An exported TikZ/PGF picture inside a formula is a figure only, never its MathML's text.
    tree = {[0]='mspace', width=length(box.width), height=length(box.height), depth=length(box.depth)}
  elseif graphic then
    -- xy-pic and unexported diagrams keep their box reading, through this box tree: their
    -- drawing glyphs print nothing in it (a picture glyph is no piece), where leaving the
    -- box to the converter spelled every arrow piece U+FFFD (books/0007 page 285).
    tree = graphic_tree(box, graphic, bridge, arrays, state)
    -- A box tree that cannot read the diagram keeps the converter's reading, as it was before.
    if not tree then return end
  else
    tree, reason = box_tree(box, bridge, arrays, state)
    if not tree then failures[reason] = true; return end
  end
  if owner and owner.id == noad and owner.subtype == vcenter then centre(tree, box, style) end
  local shift = box.shift or 0
  if shift ~= 0 then
    tree = {[0]='mpadded', width=length(box.width), height=length(math.max(0, box.height - shift)),
      depth=length(math.max(0, box.depth + shift)), voffset=length(-shift), tree}
  end
  props.mathml_table = tree
  properties[value] = props
  for id in pairs(state.adopted) do adopted[id] = true end
end

walk = function(head, bridge, arrays, adopted, failures, style)
  if not head then return end
  for n in node.traverse(head) do
    if n.id == style_node then style = n.subtype
    elseif n.id == choice then walk(n[branches[style // 2 + 1]], bridge, arrays, adopted, failures, style)
    elseif n.id == noad or n.id == accent or n.id == radical then
      kernel(n.nucleus, bridge, arrays, adopted, failures, style, n)
      kernel(n.sub, bridge, arrays, adopted, failures, style // 4 * 2 + 5)
      kernel(n.sup, bridge, arrays, adopted, failures, style // 4 * 2 + 4 + style % 2)
      -- A root's index (\Uroot, unicode-math's \sqrt[n]) set in a box of its own formula
      -- (amsmath's \uproot: \hbox{$\scriptscriptstyle n$}) is part of the radical.
      if n.id == radical then kernel(n.degree, bridge, arrays, adopted, failures, 6 + style % 2) end
    elseif n.id == fraction then
      kernel(n.num, bridge, arrays, adopted, failures, style + 2 - style // 6 * 2)
      kernel(n.denom, bridge, arrays, adopted, failures, style // 2 * 2 + 3 - style // 6 * 2)
    end
  end
end

function M.prepare(head, bridge, arrays, style)
  local adopted, failures, ids, reasons = {}, {}, {}, {}
  walk(head, bridge, arrays, adopted, failures, style or 2)
  for id in pairs(adopted) do ids[#ids + 1] = id end
  for reason in pairs(failures) do reasons[#reasons + 1] = reason end
  table.sort(ids); table.sort(reasons)
  return ids, reasons
end

function M.fraction_rules(tree)
  if type(tree) ~= 'table' then return end
  if tree[0] == 'mfrac' then
    local nodes = tree[':nodes']
    local native = nodes and nodes[1]
    -- TeX's default-rule sentinel is not a physical dimension. All explicit
    -- dimensions fit below 2^30 scaled points, including a zero-width rule.
    if native and native.id == fraction and native.width >= 0 and native.width < 1073741824 then
      tree.linethickness = length(native.width)
    end
  end
  for _, child in ipairs(tree) do M.fraction_rules(child) end
end

return M
