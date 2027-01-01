-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Decode authoritative font Unicode values or the engine's Latin ligature input.
-- Node references are inspected only during the call; none are retained.
local M = {}
local math_symbols = require('relatex-math-symbols')
-- Both builds load the decoder in the preamble: from here on the families' fonts are recorded formula by formula.
math_symbols.observe_families()
local text_symbols = require('relatex-text-symbols')
local glyph_names = require('relatex-glyph-names')
local glyph = node.id('glyph')

local function scalar(code)
  return type(code) == 'number' and code % 1 == 0 and code >= 0 and code <= 0x10FFFF
    and not (code >= 0xD800 and code <= 0xDFFF)
end

function M.unicode(value)
  if type(value) == 'number' then return scalar(value) and utf8.char(value) or nil end
  local chars = {}
  if type(value) == 'table' then
    local count = 0
    for index, code in pairs(value) do
      if type(index) ~= 'number' or index % 1 ~= 0 or index < 1 or index > #value or not scalar(code) then return nil end
      count = count + 1
    end
    if count == 0 or count ~= #value then return nil end
    for _, code in ipairs(value) do chars[#chars + 1] = utf8.char(code) end
    return table.concat(chars)
  end
  if type(value) ~= 'string' or #value == 0 or #value % 4 ~= 0 or value:find('[^%x]') then return nil end
  local position = 1
  while position <= #value do
    local code = tonumber(value:sub(position, position + 3), 16)
    position = position + 4
    if code >= 0xD800 and code <= 0xDBFF then
      local low = tonumber(value:sub(position, position + 3), 16)
      if not low or low < 0xDC00 or low > 0xDFFF then return nil end
      code = 0x10000 + (code - 0xD800) * 0x400 + low - 0xDC00
      position = position + 4
    elseif code >= 0xDC00 and code <= 0xDFFF then
      return nil
    end
    chars[#chars + 1] = utf8.char(code)
  end
  return table.concat(chars)
end

-- The TeX font ligatures of punctuation (the lig table of every text font, in any encoding): a run
-- of hyphens is an en or em dash, two grave accents or two apostrophes a double quotation mark.
-- A component keys here only as its own input character, so a single '-' or "'" never maps.
local PUNCTUATION_LIGATURES = {
  ['--'] = utf8.char(0x2013), ['---'] = utf8.char(0x2014), [utf8.char(0x2013) .. '-'] = utf8.char(0x2014),
  ['``'] = utf8.char(0x201C), ["''"] = utf8.char(0x201D),
  -- An OT1 font's typed quotes read as the curly ones (relatex-text-symbols' quote slots).
  [utf8.char(0x2018, 0x2018)] = utf8.char(0x201C), [utf8.char(0x2019, 0x2019)] = utf8.char(0x201D)
}
-- The T1 slots of TeX's punctuation ligatures (``, '', --, ---), whose declared characters a font may paint otherwise.
local DASH_SLOTS = {T1 = {[16] = true, [17] = true, [21] = true, [22] = true}}
local LIGATURE_COMPONENTS = {['-'] = true, ['`'] = true, ["'"] = true, [utf8.char(0x2013)] = true,
  [utf8.char(0x2018)] = true, [utf8.char(0x2019)] = true}

-- A virtual character that sets several base glyphs, each a ligature's punctuation, reads as them: Courier's T1 font
-- sets the --- ligature (slot 22, emdash) as two of its base font's hyphens (pcrr8t.vf: SETCHAR O 55 twice), which
-- the PDF reads "--", not the em dash the encoding declares there.
local function painted_pieces(n)
  local pieces = glyph_names.names and glyph_names.names(n.font, n.char)
  if not pieces then return nil end
  local chars = {}
  for _, base in ipairs(pieces) do
    local text = glyph_names.unicode(base[1], base[2])
    if not (text and LIGATURE_COMPONENTS[text]) then return nil end
    chars[#chars + 1] = text
  end
  return table.concat(chars)
end

local function ligature(n, depth)
  if depth >= 8 or (n.subtype & 2) == 0 or not n.components then return nil end
  local chars, count = {}, 0
  for component in node.traverse(n.components) do
    count = count + 1
    if count > 16 or component.id ~= glyph or component.font ~= n.font then return nil end
    local text = M.character(component, depth + 1)
    -- Letter ligatures preserve their input spelling. Other punctuation substitutions
    -- and encodings need their own Unicode evidence, not this fallback.
    if not text or text == '' or (text:find('[^A-Za-z]') and not LIGATURE_COMPONENTS[text]) then return nil end
    chars[#chars + 1] = text
  end
  if count < 2 then return nil end
  local joined = table.concat(chars)
  if not joined:find('[^A-Za-z]') then return joined end
  -- A punctuation ligature is the glyph its font paints, when the font names it (decision 104): Courier's T1
  -- virtual font sets the -- ligature (slot 21, endash) as its base font's hyphen (pcrr8t.vf: CHARACTER O 25,
  -- SETCHAR O 55; 8r.enc names slot 45 hyphen), which the PDF reads "-" (papers4:0995, books:0007).
  local named = PUNCTUATION_LIGATURES[joined] and text_symbols.named(n)
  if named and named ~= '' then return named end
  return PUNCTUATION_LIGATURES[joined]
end

-- mathabx's fonts (matha, mathb, mathx) name their glyphs by the Cork encoding's names, whatever they paint
-- (matha's + is "grave", its ( "p"): a glyph reads as the character mathabx.dcl declares on its slot
-- (relatex-math-remap's layout), and a slot it declares no character for has none.
local function mathabx(n, f)
  local name = f and type(f.name) == 'string' and f.name:match('^%S*') or ''
  if not name:match('^math[abx]%d+$') then return end
  local layout = require('relatex-math-remap').font_layout(name) or {}
  local code = layout[n.char]
  local evidence = {source = 'mathabx-declaration', font = n.font, char = n.char, tfm = name}
  if code then return utf8.char(code), evidence end
  local sequence = require('relatex-math-remap').font_sequences(name)
  if sequence and sequence[n.char] then return sequence[n.char], evidence end
  return false, evidence
end

-- Math fonts whose Type 1 names are no evidence of what a slot paints. esint10's program names its slots by the Cork
-- encoding's names (\fint, slot '037, is "ffl"): a glyph reads as the character unicode-math gives the command
-- esint.sty declares on its slot (text size, the display size one slot up), a slot without one has none (\dotsint,
-- \sqiint, \landupint ...). prodint names its operators nothing or "oldpidisplay" (\Prodi, slot 82, read "R"): none
-- has a character. yhmath's yhcmex is cmex below "80 and above it sets pieces of yrcmex, whose program calls them by
-- Mac Roman names (ß, Å, ™ for the parts of a tall brace): none has a character. Values are false (none) or a code.
local ESINT = {}
for slot, code in pairs({[0x01] = 0x222B, [0x03] = 0x222C, [0x05] = 0x222D, [0x07] = 0x2A0C, [0x0B] = 0x222E,
  [0x0D] = 0x222F, [0x0F] = 0x2A16, [0x17] = 0x2233, [0x1B] = 0x2232, [0x1F] = 0x2A0F}) do
  ESINT[slot], ESINT[slot + 1] = code, code
end
-- The fonts of the ifsym package have no glyph names: the glyph-name table names their glyphs by slot, a slot it does not list
-- has no character (relatex-symbol-glyphs.txt; slot 40, \Telephone, is no parenthesis).
local IFSYM = {ifsym = true, ifwea = true, ifgeo = true, ifclk = true}
-- Drawing fonts (decision 105, "Drawing pieces", as go/internal/pdffonts/drawing.go names them): picture mode's line
-- and circle pieces and xy-pic's tips, lines, squiggles, dashes and arcs. Their glyphs are parts of a drawing, named
-- d0 ... d127 or not at all: none is a character (books/0007's diagram arrows read "/", "o", "s" by their slots).
local DRAWING = {line10 = true, linew10 = true, lcircle10 = true, lcirclew10 = true}
local XY_FAMILIES = {xyatip = true, xybtip = true, xybsql = true, xycirc = true, xydash = true, xycmat = true,
  xycmbt = true, xyeuat = true, xyeubt = true, xyluat = true, xylubt = true}
local function drawing(name)
  local family, size = name:match('^(xy%a+)(%d+)$')
  return DRAWING[name] or (family and XY_FAMILIES[family] and (size == '10' or size == '11' or size == '12')) or false
end
-- True for a drawing font's TFM name (a font loaded at another size: "xycmat10 at 12.0pt").
function M.drawing_font(name)
  return type(name) == 'string' and drawing(name:match('^%S*')) or false
end
-- True for a picture-mode line or circle font (not xy-pic's tip, dash and squiggle fonts): its glyph is a
-- stroke of a \line or \circle (the cancel package's slash), a drawing with no character and no text.
function M.picture_font(name)
  return type(name) == 'string' and DRAWING[name:match('^%S*')] or false
end

-- True when glyph evidence from M.character(n) names a picture-mode stroke glyph (line10/lcircle10).
function M.is_picture_glyph(evidence)
  return type(evidence) == 'table' and evidence.source == 'drawing-font' and M.picture_font(evidence.tfm)
end

-- The circle fonts have whole circles (slots 96 to 111, 1 to 16 points wide) and disks (112 to 127) beside the quarters and
-- strokes of a drawing: outside a picture such a one is a sign (circle.sty's \Circle, papers2/0469; decision 219).
local function whole_circle(name, slot)
  if name:find('^lcirclew?10') then return slot >= 112 and slot <= 127 and 0x25CF or slot >= 96 and slot <= 111 and 0x25CB end
end

local function declared_layout(name, slot)
  local circle = whole_circle(name, slot)
  if circle then return circle, 'circle-font' end
  if drawing(name) then return false, 'drawing-font' end
  if name:match('^esint%d+$') then return ESINT[slot] or false, 'esint-declaration' end
  local family = name:match('^(if%a%a%a)%a*%d+$')
  if family and IFSYM[family] then
    local sign = glyph_names.unicode(tostring(slot), family .. '10')
    return sign and utf8.codepoint(sign) or false, 'ifsym-slot'
  end
  if name == 'prodint' then return false, 'prodint-font' end
  if name:match('^yhcmex%d+$') and slot >= 0x80 then return false, 'yhmath-extension-piece' end
end

-- MnSymbol's glyphs are named (leftfootline, the tail of \longmapsto) and a name with no character stands for none: its slot is no
-- letter (slot 122 of MnSymbolA10 is no "z", papers3/0765).
local function unnamed_symbol(n, name)
  if not name:match('^MnSymbol%a%d+$') then return end
  local glyph, tfm = glyph_names.name(n.font, n.char)
  if glyph and glyph ~= '.notdef' and not glyph_names.unicode(glyph, tfm) then return false, 'mnsymbol-unnamed-glyph' end
end

local function fixed_font(n, f)
  local name = f and type(f.name) == 'string' and f.name:match('^%S*') or ''
  local code, source = declared_layout(name, n.char)
  if code == nil then code, source = unnamed_symbol(n, name) end
  if code == nil then return mathabx(n, f) end
  local evidence = {source = source, font = n.font, char = n.char, tfm = name}
  if code then return utf8.char(code), evidence end
  return false, evidence
end

function M.character(n, depth)
  -- Only a glyph has a character: math in a link (hyperref's \hyperref around \overline inside $...$) can hand
  -- over a node without a font or a char, which no decoder can read.
  if not n.font or not n.char then return nil end
  local f = glyph_names.face(n.font)
  local info = f and f.characters and f.characters[n.char]
  if info and info.tounicode ~= nil then return M.unicode(info.tounicode), 'font' end
  local symbol, evidence = math_symbols.decode(n)
  if evidence == 'conflict' then return nil, 'math-declaration-conflict' end
  if symbol then return symbol, 'math-symbol', evidence end
  local declared, place = fixed_font(n, f)
  if declared then return declared, 'math-symbol', place end
  if declared == false then return nil, 'symbol-font', place end
  local encoded, declaration, unmapped = text_symbols.decode(n)
  if declaration == 'conflict' then return nil, 'text-declaration-conflict' end
  -- A known symbol font's unlisted glyph has no text: its slot is no character (marvosym's
  -- \Football is no "o", its \NoWash no "Ý").
  if declaration == 'unmapped-symbol' then return nil, 'symbol-font', unmapped end
  -- A dash or quotation slot the encoding declares (T1's \textendash at 21) may hold another glyph in a virtual
  -- font: Courier's pcrr8t sets its base font's hyphen there (CHARACTER O 25: SETCHAR O 55, 8r's hyphen), which the
  -- PDF reads "-" (papers4:0995, books:0007). The glyph its font names there is the character painted.
  if encoded and DASH_SLOTS[declaration.encoding] and DASH_SLOTS[declaration.encoding][n.char] then
    local named = text_symbols.named(n) or painted_pieces(n)
    if named and named ~= '' and named ~= encoded then return named, 'glyph-name' end
  end
  if encoded then return encoded, 'text-symbol', declaration end
  local text = ligature(n, depth or 0)
  if text then return text, 'components' end
  -- A glyph its font's Type 1 names (decision 104); a ligature glyph set alone (\char12) included.
  local named, unread = text_symbols.named(n)
  if named then return named, 'glyph-name' end
  if unread then
    return nil, 'symbol-font', {source='type1-glyph-name', font=n.font, char=n.char,
      name=type(unread) == 'string' and unread or nil}
  end
  if ((n.char >= 32 and n.char < 127) or n.char >= 160) and n.char < 0xE000 then return utf8.char(n.char), 'slot' end
  return nil
end

return M
