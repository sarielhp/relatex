-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- What TeX knows of a drawing (relatex-drawings.sty): the nodes and the paths of every pgf picture, written as one line of JSON
-- for a picture to \jobname.drawings.jsonl. The words of a node are read from its box: letters from the glyphs, formulas from
-- what they were before TeX set them, so that an index is an index. Nothing of the page is changed: the formulas of the document
-- only get an attribute that leads back to their words.
local M = {}
local json = utilities and utilities.json
local id = node.id
local GLYPH, HLIST, VLIST, GLUE, KERN, DISC, RULE = id'glyph', id'hlist', id'vlist', id'glue', id'kern', id'disc', id'rule'
local NOAD, FRACTION, RADICAL, ACCENT, FENCE, STYLE = id'noad', id'fraction', id'radical', id'accent', id'fence', id'style'
local CHOICE = id'choice'
local MATH_CHAR, SUB_BOX, SUB_MLIST, MATH_TEXT, DELIM = id'math_char', id'sub_box', id'sub_mlist', id'math_text_char', id'delim'
local WORDS = luatexbase.new_attribute('rlxd@words')
local has, set, field = node.get_attribute, node.set_attribute, node.getfield

-- The characters of the fonts that are older than Unicode: relatex's table where it is installed, else what the font says.
local decoder
do
  local found, module = pcall(require, 'relatex-glyphs')
  decoder = found and module or nil
end

local function utf16(code)
  if type(code) == 'table' then
    local text = {}
    for at, one in ipairs(code) do text[at] = utf8.char(one) end
    return table.concat(text)
  end
  if type(code) ~= 'string' or #code % 4 ~= 0 then return nil end
  local units, text = {}, {}
  for unit in code:gmatch('%x%x%x%x') do units[#units + 1] = tonumber(unit, 16) end
  local at = 1
  while at <= #units do
    local unit = units[at]
    if unit >= 0xD800 and unit < 0xDC00 and units[at + 1] then
      unit = 0x10000 + (unit - 0xD800) * 0x400 + units[at + 1] - 0xDC00
      at = at + 1
    end
    text[#text + 1] = utf8.char(unit)
    at = at + 1
  end
  return table.concat(text)
end

-- The character a glyph shows, or nil and the name of its font: an unknown sign is told, not guessed.
local function character(font_id, code)
  local data = font.getfont(font_id) or font.fonts[font_id] or {}
  local glyph = data.characters and data.characters[code]
  local text = glyph and utf16(glyph.tounicode)
  if not text and decoder and decoder.character then
    local sign = node.new(GLYPH)
    sign.font, sign.char = font_id, code
    local found, known = pcall(decoder.character, sign)
    node.free(sign)
    if found and type(known) == 'string' and known ~= '' then text = known end
  end
  if not text and (data.type == 'real' or data.type == 'virtual' or data.encodingbytes == 2) and code >= 0x20 and code < 0xE000
    and data.encodingbytes == 2 then
    text = utf8.char(code)
  end
  if text then return text end
  return nil, (data.name or '?') .. ':' .. code
end

local function add(list, piece)
  if piece == nil or piece == '' then return end
  if type(piece) == 'string' and type(list[#list]) == 'string' then list[#list] = list[#list] .. piece
  else list[#list + 1] = piece end
end
local function append(list, more) for _, piece in ipairs(more) do add(list, piece) end end

-- The script and Fraktur letters of the fonts that know them only as letters: M and a script M are two objects.
local alphabets = {{'^cmsy', 0x1D4D0}, {'^eusm', 0x1D4D0}, {'^rsfs', 0x1D4D0}, {'^cmbsy', 0x1D4D0}, {'^eufm', 0x1D56C}, {'^eufb', 0x1D56C}}
local function lettered(text, font_id)
  if not text:match('^%u$') and not text:match('^%l$') then return text end
  local name = (font.getfont(font_id) or {}).name or ''
  for _, alphabet in ipairs(alphabets) do
    if name:match(alphabet[1]) then
      if text:match('%u') then return utf8.char(alphabet[2] + text:byte() - 65) end
      if alphabet[2] == 0x1D56C then return utf8.char(alphabet[2] + 26 + text:byte() - 97) end
    end
  end
  return text
end

local function glyph(list, font_id, code)
  if (font.getfont(font_id) or {name = ''}).name:match('^xy%a+%d') then return end
  local text, unknown = character(font_id, code)
  add(list, text and lettered(text, font_id) or {unknown = unknown})
end

local math_words, box_words, text_words = {}, nil, nil

local function kernel(noad)
  local list = {}
  if not noad then return list end
  local kind = noad.id
  if kind == MATH_CHAR or kind == MATH_TEXT then glyph(list, node.family_font(noad.fam), noad.char)
  elseif kind == SUB_BOX then append(list, text_words(noad.head))
  elseif kind == SUB_MLIST then append(list, math_words.read(noad.head)) end
  return list
end

local function delimiter(list, sign)
  if sign and (sign.small_char or 0) ~= 0 then glyph(list, node.family_font(sign.small_fam), sign.small_char)
  elseif sign and (sign.large_char or 0) ~= 0 then glyph(list, node.family_font(sign.large_fam), sign.large_char) end
end

local function scripts(list, noad)
  local below, above = kernel(noad.sub), kernel(noad.sup)
  if #below > 0 then add(list, {sub = below}) end
  if #above > 0 then add(list, {sup = above}) end
end

local readers = {
  [NOAD] = function(list, noad)
    local inner = kernel(noad.nucleus)
    -- \overline and \underline are noads of their own kind.
    if noad.subtype == 10 then add(list, {under = inner}) elseif noad.subtype == 11 then add(list, {over = inner}) else append(list, inner) end
    scripts(list, noad)
  end,
  [FRACTION] = function(list, noad)
    delimiter(list, noad.left)
    add(list, {top = kernel(noad.num), bottom = kernel(noad.denom)})
    delimiter(list, noad.right)
  end,
  [RADICAL] = function(list, noad)
    add(list, {root = kernel(noad.nucleus), degree = noad.degree and kernel(noad.degree) or nil})
    scripts(list, noad)
  end,
  [ACCENT] = function(list, noad)
    local sign = kernel(noad.accent)
    local below = kernel(noad.bot_accent)
    add(list, {accent = sign, below = #below > 0 and below or nil, on = kernel(noad.nucleus)})
    scripts(list, noad)
  end,
  [FENCE] = function(list, noad) delimiter(list, noad.delim) end,
  -- \text and its kin are set four times, once for each size: the words are the same.
  [CHOICE] = function(list, noad) append(list, math_words.read(noad.text)) end,
}

-- TeX sets a thin space beside an operator with a name: mod End, dim M.
local function operator(noad) return noad.id == NOAD and noad.subtype >= 1 and noad.subtype <= 3 end
local function spaced(list, noad, after)
  if not operator(noad) and not (after and noad.id == NOAD and noad.subtype == 0) then return end
  local last = list[#list]
  if type(last) == 'table' or type(last) == 'string' and last:match('%w$') then add(list, ' ') end
end

function math_words.read(head)
  local list, after = {}, false
  for noad in node.traverse(head) do
    local read = readers[noad.id]
    if read then
      spaced(list, noad, after)
      read(list, noad)
      after = operator(noad)
    elseif noad.id == HLIST or noad.id == VLIST then append(list, text_words(noad.head))
    -- \, and \quad: a space that the author asked for.
    elseif (noad.id == GLUE and noad.width or noad.id == KERN and noad.kern or 0) > 0 and #list > 0 then add(list, ' ') end
  end
  return list
end

local formulas, waiting = {}, nil
local function before(head)
  waiting = math_words.read(head)
  return true
end
local function after(head)
  if waiting then
    formulas[#formulas + 1] = waiting
    for each in node.traverse(head) do set(each, WORDS, #formulas) end
    waiting = nil
  end
  return true
end

-- The rows of an alignment (a matrix, \substack), when a list is one.
local ALIGNED = 4
local function rows_of(head, told)
  local rows = {}
  for each in node.traverse(head) do
    if each.id == HLIST and each.subtype == ALIGNED then
      local cells = {}
      for cell in node.traverse(each.head) do
        local words = (cell.id == HLIST or cell.id == VLIST) and text_words(cell.head, told) or {}
        if #words > 0 then
          if #cells > 0 then add(cells, ' ') end
          append(cells, words)
        end
      end
      if #cells > 0 then rows[#rows + 1] = cells end
    end
  end
  return rows
end

-- Whether TeX broke a word at the end of a line: the place for a hyphen then stands behind it, and it is no part of the word.
-- A hyphen of the word itself has a place of another kind.
local AT_HYPHEN = 3
local function broken(line)
  local last = node.tail(line.head)
  while last and last.id ~= GLYPH and last.id ~= DISC do last = last.prev end
  return last and last.id == DISC and last.subtype == AT_HYPHEN and last.prev and last.prev.id == GLYPH
end

-- The words of a list of set nodes: letters, a space for a wide enough glue, a formula once.
function text_words(head, told)
  local list, joined = {}, false
  told = told or {}
  for each in node.traverse(head) do
    local formula = has(each, WORDS)
    if formula and formulas[formula] then
      if not told[formula] then
        told[formula] = true
        append(list, formulas[formula])
      end
    elseif each.id == GLYPH then glyph(list, each.font, each.char)
    elseif each.id == DISC then append(list, text_words(each.replace, told))
    elseif each.id == GLUE then if node.effective_glue(each) > 65536 and #list > 0 and not joined then add(list, ' ') end
    elseif each.id == HLIST or each.id == VLIST then
      local rows = each.id == VLIST and rows_of(each.head, told) or {}
      local inner = #rows > 1 and {{rows = rows}} or rows[1] or text_words(each.head, told)
      if each.id == VLIST or head.id == HLIST then if #list > 0 and #inner > 0 and not joined then add(list, ' ') end end
      append(list, inner)
      joined = each.id == HLIST and broken(each)
      if joined and type(list[#list]) == 'string' then list[#list] = list[#list]:gsub('%s*%-%s*$', '') end
    end
  end
  return list
end

-- Pictures: an inner one (a cell of a matrix, a picture in a node) belongs to the outermost.
local picture, depth, in_node, in_path, output
local number = 0
function M.picture(line)
  depth = (depth or 0) + 1
  if depth > 1 then return end
  number = number + 1
  in_node, in_path = 0, 0
  picture = {number = number, kind = 'pgf', line = line, file = status.filename, page = tex.count[0], nodes = {}, paths = {}}
end

local function point(text)
  local x, y = text:match('^(%S+) (%S+)$')
  return {tonumber(x), tonumber(y)}
end

-- What is painted so that nobody sees it (opacity=0) only keeps a place.
local function faint(seen) return (tonumber(seen) or 1) < 0.05 or nil end

function M.node(name, shape, at, seen, words_seen)
  if not picture then return end
  in_node = in_node + 1
  if in_node > 1 then return end
  picture.nodes[#picture.nodes + 1] = {name = name ~= '' and name or nil, shape = shape, at = point(at), words = {},
    faint = faint(tonumber(words_seen) or seen)}
end
function M.part(register)
  if not picture or in_node ~= 1 then return end
  local box, current = tex.box[register], picture.nodes[#picture.nodes]
  if not box then return end
  current.size = {box.width / 65781.76, (box.height + box.depth) / 65781.76}
  append(current.words, text_words(box.head))
end
function M.node_done() if picture then in_node = in_node - 1 end end

local function soft(text)
  local parts = {}
  for kind, x, y in text:gmatch('\\pgfsyssoftpath@(%a+)token%s*{(%-?[%d.]+)pt}{(%-?[%d.]+)pt}') do
    parts[#parts + 1] = {kind, tonumber(x), tonumber(y)}
  end
  return parts
end

-- A colour of xcolor, {}{..}{..}{rgb}{1,0,0} or \xcolor@ with the same, as "rgb 1,0,0".
local function ink(text)
  local model, values = (text or ''):match('{(%a+)}%s*{([%d.,]+)}%s*$')
  return model and model .. ' ' .. values or nil
end

-- The colour of the text around, "1 0 0 rg 1 0 0 RG", in the same form.
local MODELS = {g = 'gray', rg = 'rgb', k = 'cmyk'}
local function text_ink(text)
  local values, operator = (text or ''):match('^([%d. ]-) (%l+)')
  return MODELS[operator] and MODELS[operator] .. ' ' .. values:gsub(' ', ',') or nil
end

-- A path is painted with a colour of its own (draw=, fill=) or with that of the text (\color, the option red), whichever was set last.
local function painted(own, around, is_own)
  if is_own == 'own' then return ink(own) end
  return text_ink(around) or ink(own)
end

-- A tip named by a shorthand (>, or a name of the author's) with what the shorthand stands for.
local function spelled(tip, depth)
  if tip == '' then return nil end
  local means = tip:match('\\pgf@ar@means@(.-) ?}')
  local said = means and (depth or 0) < 5 and token.get_macro('pgf@ar@means@' .. means)
  return said and tip .. ' = ' .. (spelled(said, (depth or 0) + 1) or '') or tip
end

-- The driver moves what follows (transform canvas): the places that are recorded are not those on the page.
function M.canvas(aa, ab, ba, bb, x, y)
  if not picture or in_node > 0 or in_path > 0 then return end
  local function far(text, from) return math.abs(tonumber((text:gsub('pt', ''))) - from) end
  picture.shift = math.max(picture.shift or 0, far(x, 0) + far(y, 0))
  if far(aa, 1) + far(bb, 1) + far(ab, 0) + far(ba, 0) > 0.001 or far(x, 0) + far(y, 0) > 8 then picture.canvas = true end
end

-- How far from the middle of a node its border is asked for, in points: never so far that the node's own scale takes it beyond TeX.
function M.reach(aa, ab, ba, bb, x, y)
  local size = math.max(math.abs(aa), math.abs(ab), math.abs(ba), math.abs(bb))
  local shrunk = math.min(1, math.abs(aa * bb - ab * ba) / size)
  local away = math.max(math.abs(tonumber((x:gsub('pt', '')))), math.abs(tonumber((y:gsub('pt', '')))))
  if away > 12000 * shrunk then return '0' end
  return string.format('%.5f', math.max(0.01, 300 * shrunk))
end

function M.path(path, how, first, last, width, dash, inner, stroke, fill, around, own_stroke, own_fill, extra, first_gap, last_gap, seen, tips)
  if not picture then return end
  in_path = in_path + 1
  if in_path > 1 then return end
  if in_node > 0 then
    if extra ~= '' then return end
    local shape = picture.nodes[#picture.nodes]
    shape.inner = tonumber((inner:gsub('pt', '')))
    shape.drawn, shape.stroke, shape.fill = how, how:find('draw') and painted(stroke, around, own_stroke) or nil, how:find('fill') and painted(fill, around, own_fill) or nil
    return
  end
  local parts = soft(path)
  if #parts == 0 then return end
  if tips == '0' then first, last = '', '' end
  picture.paths[#picture.paths + 1] = {parts = parts, how = how, first = spelled(first), last = spelled(last),
    width = tonumber((width:gsub('pt', ''))), dash = dash ~= '' and dash or nil, inner = tonumber((inner:gsub('pt', ''))), after = #picture.nodes,
    stroke = painted(stroke, around, own_stroke), extra = extra ~= '' and extra or nil, faint = faint(seen),
    short = {tonumber((first_gap:gsub('pt', ''))), tonumber((last_gap:gsub('pt', '')))}}
end
-- What is painted above a path may be a mark or a tip in its middle that no path says.
function M.posted()
  if picture and in_node == 0 and #picture.paths > 0 then picture.paths[#picture.paths].marked = true end
end
function M.path_done() if picture then in_path = in_path - 1 end end

-- xy-pic. A dimension as TeX prints it, in points.
local function points(...)
  local list = {}
  for at, one in ipairs({...}) do list[at] = tonumber((one:gsub('pt', ''))) end
  return list
end
local xy, expected, tail
function M.xy_begin(line)
  if picture or xy then return end
  number = number + 1
  xy = {number = number, line = line, file = status.filename, page = tex.count[0], kind = 'xy', entries = {}, arrows = {}, others = {}}
end
function M.xy_arrow(first, stem, last)
  if xy then xy.arrows[#xy.arrows + 1] = {tail = first, stem = stem, head = last, ends = {}, labels = {}} end
end
function M.xy_segment(...)
  local arrow = xy and xy.arrows[#xy.arrows]
  if not arrow then return end
  local at = points(...)
  if #arrow.ends == 0 then arrow.ends[1] = {at[1], at[2]} end
  arrow.ends[2] = {at[3], at[4]}
  arrow.stretches = (arrow.stretches or 0) + 1
end
function M.xy_expect(what) expected = what end
local function last_node() return tex.nest[tex.nest.ptr].tail end
function M.xy_drop() tail = last_node() end
-- Whether anything is printed in a list: a tip of an arrow, a rule. A \hole prints nothing.
local function printed(head)
  for each in node.traverse(head) do
    if each.id == GLYPH or each.id == RULE and each.width ~= 0 and each.height + each.depth ~= 0 then return true end
    if (each.id == HLIST or each.id == VLIST) and printed(each.head) then return true end
  end
  return false
end

-- The box that was just put into the list is what was dropped; the tips of arrows are signs of xy-pic's own fonts and no words.
function M.xy_dropped(...)
  local what = expected
  expected = nil
  if not xy then return end
  local box = last_node()
  while box and box ~= tail and box.id ~= HLIST do box = box.prev end
  local words = box and box ~= tail and text_words(box.head) or {}
  local at = points(...)
  local thing = {at = {at[1], at[2]}, reach = {at[3], at[4], at[5], at[6]}, words = words}
  local sign = #words == 0 and box and box ~= tail and printed(box.head) or nil
  if what == 'entry' then
    thing.sign = sign
    xy.entries[#xy.entries + 1] = thing
  elseif #words == 0 then
    local arrow = xy.arrows[#xy.arrows]
    if sign and what == 'on' and arrow then arrow.signs = (arrow.signs or 0) + 1 end
  elseif what then
    local arrow = xy.arrows[#xy.arrows]
    thing.on = what == 'on' or nil
    if arrow then arrow.labels[#arrow.labels + 1] = thing end
  else xy.others[#xy.others + 1] = thing end
end
-- \save, ** and \drop draw without an arrow, and nothing says where their lines go: a diagram that uses them is marked, also where a
-- macro of the author's does. The commands that xy-pic has for an author are not looked into: they do their work with the same means.
local KNOWN = {}
for name in ('ar xymatrix xy endxy POS txt dir object composite crv hole restore entrymodifiers everyentry labelstyle objectstyle xymatrixcolsep xymatrixrowsep ' ..
  'UseTips SelectTips begin end text mathrm mathbf mathcal mathbb mathfrak operatorname frac'):gmatch('%a+') do KNOWN[name] = true end
local function by_hand(text, depth, seen)
  if text:find('**', 1, true) then return true end
  for name in text:gmatch('\\(%a+)') do
    if name == 'save' or name == 'drop' or name == 'connect' then return true end
    if not KNOWN[name] and not seen[name] and depth < 5 then
      seen[name] = true
      local means = token.get_macro(name)
      if means and by_hand(means, depth + 1, seen) then return true end
    end
  end
  return false
end
local function drawn_by_hand(name, from, to)
  local file = io.open(name, 'rb')
  if not file then return false end
  local number, found, seen = 0, false, {}
  for line in file:lines() do
    number = number + 1
    if number > to then break end
    line = line:gsub('\\\\', '  '):gsub('([^\\])%%.*', '%1')
    if number >= from and by_hand(line, 0, seen) then found = true end
  end
  file:close()
  return found
end

function M.xy_end(line)
  if xy and drawn_by_hand(xy.file, xy.line, line) then xy.byhand = true end
  if not xy or picture then return end
  picture, xy = xy, nil
  M.write()
end

-- The file goes where LaTeX writes its own (-output-directory).
local function beside(name)
  local directory = status.output_directory or os.getenv('TEXMF_OUTPUT_DIRECTORY')
  return directory and directory ~= '' and directory .. '/' .. name or name
end

local asked
function M.centre(at) asked.centre = point(at) end
function M.border(at) asked.border[#asked.border + 1] = point(at) end
function M.ask(index) asked = picture.nodes[index]; asked.border = {} end

function M.finish()
  depth = depth - 1
  if depth > 0 then return end
  for index, each in ipairs(picture.nodes) do
    if each.name then
      tex.sprint(luatexbase.registernumber('catcodetable@atletter'), ('\\rlxd@lua{ask(%d)}\\rlxd@border{%s}'):format(index, each.name))
    end
  end
  tex.sprint(luatexbase.registernumber('catcodetable@atletter'), '\\rlxd@lua{write()}')
end
-- A list with nothing in it is left out: JSON would not know whether it is a list.
local function full(thing)
  for name, value in pairs(thing) do
    if type(value) == 'table' then
      full(value)
      if next(value) == nil and type(name) == 'string' then thing[name] = nil end
    end
  end
  return thing
end
function M.write()
  output = output or assert(io.open(beside(tex.jobname .. '.drawings.jsonl'), 'wb'))
  output:write(json.tostring(full(picture)), '\n')
  output:flush()
  picture = nil
end

luatexbase.add_to_callback('pre_mlist_to_hlist_filter', before, 'relatex-drawings.before')
luatexbase.add_to_callback('post_mlist_to_hlist_filter', after, 'relatex-drawings.after')
return M
