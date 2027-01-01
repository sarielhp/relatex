-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- The glyph names of a TFM font's Type 1 file, as TeX Live ships them, and the character a name
-- stands for. A glyph's name is read through the font's line in pdftex.map: its encoding file
-- when the line re-encodes the font, else the AFM of its Type 1 file (marvosym.afm: slot 111 is
-- "Football"), else the AFM named after the TFM, else the Type 1 program's own built-in encoding
-- (tipa10.pfb has no AFM). A virtual font's slot that sets one glyph of a base font has that glyph's
-- name. A name stands for a character by the one glyph-name table (relatex-glyph-names.tsv, below: the reviewed symbol names of
-- relatex-symbol-glyphs.txt, whose "none" names stand for none and tfm:FONT/NAME entries hold for that font only), the Adobe
-- Glyph List (glyphlist.txt), TeX's extension of it (texglyphlist.txt: latticetop, circleS,
-- dotlessj), the kernel's tables for pdfTeX (glyphtounicode.tex, glyphtounicode-cmex.tex: mapsto,
-- summationtext, the extensible pieces), a uniXXXX or uXXXX[XX] name, or the Glyph List's rules for a suffix (aogonek.sc,
-- hyphen.alt; not .superior or .inferior, which change the character) and a ligature (f_i).
-- A private-use value is no reading (the Glyph List's dotlessj F6BE).
local M = {}

local fonts, map = {}, nil

local function read(path)
  local handle = path and io.open(path, 'rb')
  if not handle then return nil end
  local text = handle:read('a')
  handle:close()
  return text
end

-- A printable character: no control (C0, DEL, C1), surrogate, private-use or out-of-range code.
local function printable(code)
  return code and code >= 0x20 and not (code >= 0x7F and code < 0xA0)
    and not (code >= 0xD800 and code <= 0xDFFF) and not (code >= 0xE000 and code <= 0xF8FF)
    and code < 0xF0000 and code <= 0x10FFFF
end

local function encoding_names(path)
  local text = read(path)
  local body = text and text:gsub('%%[^\n]*', ''):match('%[(.-)%]')
  if not body then return nil end
  local names, slot = {}, 0
  for name in body:gmatch('/([^%s/%[%]]+)') do
    names[slot] = name
    slot = slot + 1
  end
  return names
end

local function afm_names(path)
  local text = read(path)
  if not text then return nil end
  local names = {}
  for slot, name in text:gmatch('\nC (%d+) ;[^\n]-N ([^%s;]+)') do names[tonumber(slot)] = name end
  return names
end

-- The built-in encoding of a Type 1 program (pfb or pfa): its clear text's "dup SLOT /NAME put".
local function program_names(path)
  local text = read(path)
  if not text then return nil end
  local clear = text:sub(1, (text:find('eexec', 1, true) or #text))
  if clear:find('/Encoding StandardEncoding', 1, true) then return nil end
  local names, found = {}, false
  for slot, name in clear:gmatch('dup (%d+) */([^%s/]+) put') do
    names[tonumber(slot)] = name
    found = true
  end
  return found and names or nil
end

-- The font's pdftex.map line (LuaTeX's default map), read once and only for a font that needs it.
local function map_line(tfm)
  if map == nil then map = read(kpse.find_file('pdftex.map', 'map')) or false end
  if not map then return nil end
  return ('\n' .. map):match('\n' .. tfm:gsub('%p', '%%%0') .. '%s[^\n]*')
end

local function tfm_names(tfm)
  local line = map_line(tfm)
  if line then
    local encoding = line:match('<%[?([^%s<%[]+%.enc)')
    if encoding then return encoding_names(kpse.find_file(encoding, 'enc files')) or {} end
    local file = line:match('<<?([^%s<]+)%.pf[ab]')
    local names = file and afm_names(kpse.find_file(file .. '.afm', 'afm'))
    if names then return names end
    names = afm_names(kpse.find_file(tfm .. '.afm', 'afm'))
    if names then return names end
    local program = line:match('<<?([^%s<]+%.pf[ab])')
    return program and program_names(kpse.find_file(program, 'type1 fonts')) or {}
  end
  -- A virtual font (LuaTeX loads only its metrics; the backend reads the .vf): its packets.
  local vf = kpse.find_file(tfm, 'vf') and font.read_vf and font.read_vf(tfm, 655360)
  if vf and vf.characters then return {virtual = vf} end
  return afm_names(kpse.find_file(tfm .. '.afm', 'afm')) or {}
end

-- The base glyphs a virtual font's character sets, in order: { {base TFM name, slot}, ... }, or nil when it paints
-- anything else (a rule, an image, a special).
local function base_glyphs(vf, slot)
  local info = vf.characters[slot]
  local commands = info and info.commands
  if not commands or not vf.fonts then return nil end
  local current, found = 1, {}
  for _, command in ipairs(commands) do
    local kind = command[1]
    if kind == 'font' then
      current = command[2]
    elseif kind == 'char' or kind == 'slot' then
      local place = kind == 'slot' and {command[2], command[3]} or {current, command[2]}
      local base = vf.fonts[place[1]]
      if not (base and base.name) then return nil end
      found[#found + 1] = {base.name, place[2]}
    elseif kind == 'rule' or kind == 'image' or kind == 'node' or kind == 'special' then
      return nil
    end
  end
  return found
end

-- The one base glyph a virtual font's character sets: the base font's TFM name and slot, or nil.
local function base_glyph(vf, slot)
  local found = base_glyphs(vf, slot)
  return found and #found == 1 and found[1] or nil
end

local function names_in(tfm)
  local names = fonts[tfm]
  if not names then
    names = tfm_names(tfm)
    fonts[tfm] = names
  end
  return names
end

local function name_in(tfm, slot, depth)
  local names = names_in(tfm)
  if not names.virtual then return names[slot], tfm end
  local base = depth < 4 and base_glyph(names.virtual, slot)
  if not base then return nil end
  local name, base_tfm = name_in(base[1], base[2], depth + 1)
  return name, base_tfm, true
end

-- The name of the glyph at slot of font id, or nil; the TFM name of the font that holds the glyph
-- (a virtual font's base font) and, third, true when it was reached through a virtual font.
-- A font TeX loaded itself (cmex10, dumped into the LaTeX format as \textfont3: papers/0116's ∑ and ∫) has no Lua
-- table in font.getfont; TeX's own record of it (font.getcopy) holds its TFM name, as the table readers use it.
local faces = {}
function M.face(id)
  local found = font.getfont(id)
  if found or not font.getcopy then return found end
  if faces[id] == nil then faces[id] = font.getcopy(id) or false end
  return faces[id] or nil
end

function M.name(id, slot)
  local f = M.face(id)
  local tfm = f and f.name
  if type(tfm) ~= 'string' or tfm == '' then return nil end
  return name_in(tfm, slot, 0)
end

-- The base font (TFM name) and slot of the one glyph a virtual font's character at slot of font id sets (followed through
-- nested virtual fonts), or nil for a font that is not virtual or a character that paints anything else.
function M.base(id, slot)
  local f = M.face(id)
  local tfm = f and f.name
  if type(tfm) ~= 'string' or tfm == '' then return nil end
  local depth, virtual = 0, false
  while depth < 4 do
    local names = names_in(tfm)
    if not names.virtual then return virtual and tfm or nil, virtual and slot or nil end
    local base = base_glyph(names.virtual, slot)
    if not base then return nil end
    tfm, slot, depth, virtual = base[1], base[2], depth + 1, true
  end
  return nil
end

-- The glyph names, in order, of a virtual font's character that sets several base glyphs (fourier's futr8t builds
-- its ff ligature, slot 27, from two f of the Utopia base font: "MAP SETCHAR C f SETCHAR C f"), each with the TFM
-- name of the font holding it: { {name, tfm}, ... }, or nil for one glyph, an unnamed one, or another kind of font.
function M.names(id, slot)
  local f = M.face(id)
  local tfm = f and f.name
  if type(tfm) ~= 'string' or tfm == '' then return nil end
  local names = names_in(tfm)
  local found = names.virtual and base_glyphs(names.virtual, slot)
  if not found or #found < 2 then return nil end
  local result = {}
  for _, base in ipairs(found) do
    local name, base_tfm = name_in(base[1], base[2], 1)
    if not name then return nil end
    result[#result + 1] = {name, base_tfm}
  end
  return result
end

-- The one glyph-name table, tex/relatex-glyph-names.tsv (written by tools/generate_glyph_names from the reviewed names and
-- TeX Live's lists; go/internal/glyphnames and lib/relatex/glyph_name_table.rb read the same file). A row is
-- NAME, READING, TOUNICODE, FLAGS: a code-point list, "none" (a reviewed name that paints none) or "-"; R reviewed, K the
-- kernel's tables give a printable value, S a name for one TFM font (tfm:FONT/NAME), F a font alias (ignored here).
local rows, scoped

local function characters(codes)
  local chars = {}
  for hex in codes:gmatch('%x+') do chars[#chars + 1] = utf8.char(tonumber(hex, 16)) end
  return table.concat(chars)
end

local function load_table()
  rows, scoped = {}, {}
  local text = read(kpse.find_file('relatex-glyph-names.tsv'))
  assert(text, 'relatex-glyph-names.tsv is missing')
  for line in text:gmatch('[^\n]+') do
    local name, reading, tounicode, flags = line:match('^([^#\t][^\t]*)\t([^\t]*)\t([^\t]*)\t([^\t]*)$')
    if name and flags:find('S', 1, true) then
      scoped[name] = reading ~= 'none' and characters(reading)
    elseif name and not flags:find('F', 1, true) then
      local value
      if reading == 'none' then value = false elseif reading ~= '-' then value = characters(reading) end
      rows[name] = {reading = value, tounicode = tounicode ~= '-' and characters(tounicode) or nil,
        reviewed = flags:find('R', 1, true) ~= nil, kernel = flags:find('K', 1, true) ~= nil}
    end
  end
end

local plain
-- A suffix that changes the character (a superior figure is no plain one).
local SEMANTIC = {superior = true, sups = true, inferior = true, sinf = true, numerator = true, numr = true,
  denominator = true, dnom = true}

-- A figure's superior and inferior forms (one.superior, two.inferior) are its super- and subscript.
local DIGITS = {zero = 0, one = 1, two = 2, three = 3, four = 4, five = 5, six = 6, seven = 7, eight = 8, nine = 9}
local SUPERIOR = {[0] = 0x2070, 0xB9, 0xB2, 0xB3, 0x2074, 0x2075, 0x2076, 0x2077, 0x2078, 0x2079}

local function composed(name)
  local base, suffix = name:match('^([^.]+)%.([^.]+)')
  local digit = base and DIGITS[base]
  if digit and (suffix == 'superior' or suffix == 'sups') then return utf8.char(SUPERIOR[digit]) end
  if digit and (suffix == 'inferior' or suffix == 'sinf') then return utf8.char(0x2080 + digit) end
  if suffix and SEMANTIC[suffix] then return nil end
  base = base or name
  if not base:find('_', 1, true) then return base ~= name and plain(base) or nil end
  local parts = {}
  for part in base:gmatch('[^_]+') do
    local text = plain(part)
    if not text then return nil end
    parts[#parts + 1] = text
  end
  return table.concat(parts)
end

-- uniXXXX (one or more groups of four hex digits: a ligature's characters) and uXXXX[XX], each printable.
local function code_name(name)
  local hex = name:match('^uni(%x+)$')
  if hex and #hex % 4 == 0 then
    local chars = {}
    for group in hex:gmatch('%x%x%x%x') do
      local code = tonumber(group, 16)
      if not printable(code) then return nil end
      chars[#chars + 1] = utf8.char(code)
    end
    return table.concat(chars)
  end
  hex = name:match('^u(%x%x%x%x%x?%x?)$')
  local code = hex and tonumber(hex, 16)
  return printable(code) and utf8.char(code) or nil
end

plain = function(name)
  local row = rows[name]
  if row then return row.reading or nil end
  return code_name(name)
end

-- The character a glyph name stands for (in font tfm, when given), or nil; false when the reviewed
-- names say it paints none.
function M.unicode(name, tfm)
  if type(name) ~= 'string' then return nil end
  if rows == nil then load_table() end
  local qualified = tfm and scoped['tfm:' .. tfm .. '/' .. name]
  if qualified ~= nil then return qualified end
  local row = rows[name]
  if row and row.reviewed then return row.reading end
  return plain(name) or composed(name)
end

-- The reviewed character of a name that holds for one font or package alone, or nil.
function M.scoped(name, scope)
  if rows == nil then load_table() end
  return scoped['tfm:' .. scope .. '/' .. name] or nil
end

-- The characters a tagged PDF's ToUnicode map gives glyph NAME of font TFM: the reviewed names
-- first; true where the kernel's glyphtounicode tables, which the backend spells the ordinary PDF
-- with, give a printable value (fi as "fi", not the Adobe Glyph List's U+FB01; cmex's parenleftbig
-- with its variation selector), so that entry stands; else the collector's reading (M.unicode), or
-- nil. A glyph the reviewed names call none keeps a published table's character (cwm: U+200C) or
-- has none.
function M.tounicode(name, tfm)
  if type(name) ~= 'string' then return nil end
  if rows == nil then load_table() end
  local row = rows[name]
  local value = tfm and scoped['tfm:' .. tfm .. '/' .. name]
  if value == nil and row and row.reviewed then value = row.reading end
  if value then return value end
  if row and row.kernel then return true end
  if value == false then return row and row.tounicode end
  return M.unicode(name, tfm) or nil
end

return M
