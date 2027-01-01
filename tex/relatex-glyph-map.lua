-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Decision 066: every shipped glyph with its page position, Unicode text and source line.
-- An observer at the kernel's shipout hook: it reads the finished page (with its shipout/foreground and
-- background pictures) and changes no node.
--
-- One JSON line per page (with the CPU seconds its capture took), columnar per glyph (all lengths in sp, page top-left origin, y down):
--   text, font, char (slot), dx and dy (baseline origin after graphicx transforms, as
--   differences from the previous glyph), ex (font expansion, millionths), tag, before, after
--   (source lines, below), atag (the after line's file tag), formula (the relatex.math.formula attribute, 0 outside math),
--   owner and slot (the relatex.flow.owner and relatex.flow.slot attributes, the flow item the glyph was
--   typeset from, 0 when none: decision 105's tagged PDF binds glyphs to the reading by them),
--   picture (the graphic context the glyph was set in: the relatex.graphic.unsupported attribute's
--   number of the tikzpicture, pgfpicture, LaTeX picture, xy-pic or QR code the export keeps as a
--   figure, 0 for the document's text, decision 162), flags;
--   metrics["font:char"] = {width, height, depth} before expansion;
--   matrices[i] = {a, b, c, d} for glyph i drawn under a graphicx transform;
--   images, the boxes of included graphics and pictures; pictures, those TeX typeset itself; rasters,
--   those of included PNG or JPEG images (decision 162); drawings, those without a letter, each with the numbers of the
--   images before it and before its end (decision 218); leaders, the boxes of repeated box leaders'
--   copies, which TeX paints without shipping their glyphs (amsmath's arrow shafts, \hdotsfor).
-- flags: 1 a word boundary follows, 2 hyphen added by a discretionary break, 4 last glyph of
-- a typeset line, 8 inside a literal-drawn box (pgf/TikZ) or covered Beamer material: position not
-- known from TeX. 16, 32 and 64 mark the last glyph of a broken line of a paragraph by its skips (below): both
-- skips fil (centred), the left alone (flush right), neither.
--
-- Glyphs carry no SyncTeX data, but interword spaces and user glue record the line on which
-- TeX made them. A glyph gets two of those lines, which bracket the line it was read on:
-- before, of the last such glue before it (else of its box), and after, of the first one
-- after it in the same typeset line (0 when none). The space ending a source line records
-- the next line, so after can exceed the word's own line by one. Font kerns and line-break
-- glue carry the paragraph's last line and are ignored.
local d = node.direct
local glyphs = require('relatex-glyphs')
local virtual_offset = require('relatex-virtual-font').offset
local glyph_names = require('relatex-glyph-names')
local leaders = require('relatex-leaders')
local M = {}

local GLYPH, HLIST, VLIST, RULE, GLUE, KERN, WHATSIT, DISC, MATH =
  node.id('glyph'), node.id('hlist'), node.id('vlist'), node.id('rule'), node.id('glue'),
  node.id('kern'), node.id('whatsit'), node.id('disc'), node.id('math')
local MARGIN_KERN = node.id('margin_kern')
local DIR = node.id('dir')
-- LuaTeX's select discretionary: the second disc of the pair a ligature over two hyphenation
-- points makes (relatex-flow.lua). Unbroken, it ships nothing: the first disc's replacement
-- carries the whole ligature and this disc's replacement is the pre-break material of a break
-- at it (papers6/1404: "ffi" then an ff and hyphen it never printed).
local select_disc
for id, name in pairs(node.subtypes('disc')) do if name == 'second' then select_disc = id end end
local names = node.whatsits()
-- userskip, spaceskip, xspaceskip: glue made from the author's input
local SOURCE_GLUE = {[0] = true, [13] = true, [14] = true}
local BOUNDARY, HYPHEN, LINE_END, UNKNOWN = 1, 2, 4, 8
-- A broken line's skips (flags 16, 32, 64 on its last glyph), what TeX knew about its alignment: both of
-- \leftskip and \rightskip stretch with fil glue (\centering, center), only \leftskip does (\raggedleft,
-- flushright), or neither (a justified or \raggedright paragraph, its last line short). A box that is no
-- broken line (\centerline's, a table's row) records none.
local CENTER_SKIP, RIGHT_SKIP, PLAIN_SKIP = 16, 32, 64
local LEFT_SKIP, RIGHT_SKIP_SUBTYPE = 8, 9
-- An included graphic is a rule node of the image subtype, or of the box subtype when it is clipped (a form).
local GRAPHIC = {}
for id, name in pairs(node.subtypes('rule')) do if name == 'image' or name == 'box' then GRAPHIC[id] = true end end

local page_number = 0
-- The first record of the pass truncates the file (its page need not be 1 when page 1 was discarded).
local first_record = true
local formula_attr, graphic_attr, owner_attr, slot_attr, state_attr, link_attr, cover_id, scale_x_attr, scale_y_attr
local discretionary_attr, last_inserted_hyphen
-- Print tree prototype (relatex-tree.lua): the box and scope entity of each glyph, and its copy ordinal: how many
-- glyphs of the same serial shipped before it, over the whole pass (0 for the first; a glyph without a serial: 0,
-- counted per page as unstamped).
local box_attr, scope_attr, serial_attr
local role_entry_attr
local serial_seen, unstamped = {}, 0
-- Covered Beamer material's depth at the walk's place, in shipping order over the whole page (see literal_box).
local covered = 0
local columns, fonts, metrics, matrices, pending, font_seen, images, pictures, drawings, rasters, leader_regions
-- Whether the walk is inside a box of a drawing (graphic_box).
local in_graphic = false
-- The glyphs whose node the engine made a ligature of (it says so by their components).
local ligature = {}
-- Unicode text per font and character slot; ligatures are decoded each time.
local texts = {}
-- Per page: metrics[font][char] = {width, height, depth}, written as "font:char" keys.
-- The last source glue seen, kept across pages: a page that opens mid-paragraph continues the
-- line the previous page ended on.
local previous_line = {0, 0}
local matrix, stack, page_height
-- No transform is active (the common case): positions need no matrix product.
local plain = true

local function reset()
  columns = {text = {}, font = {}, char = {}, x = {}, y = {}, ex = {}, tag = {}, before = {}, after = {}, atag = {},
             formula = {}, owner = {}, slot = {}, picture = {}, flags = {}, box_entity = {}, scope_entity = {}, copy = {}}
  unstamped = 0
  fonts, metrics, matrices, pending, font_seen, images, pictures, drawings, rasters, leader_regions = {}, {}, {}, {}, {}, {}, {}, {}, {}, {}
  ligature = {}
  matrix, stack, plain = {1, 0, 0, 1, 0, 0}, {}, true
  covered = 0
  in_graphic = false
end

local function compose(m, n) -- m after n, PDF orientation (y up)
  return {m[1]*n[1] + m[3]*n[2], m[2]*n[1] + m[4]*n[2], m[1]*n[3] + m[3]*n[4], m[2]*n[3] + m[4]*n[4],
          m[1]*n[5] + m[3]*n[6] + m[5], m[2]*n[5] + m[4]*n[6] + m[6]}
end

local function identity()
  return matrix[1] == 1 and matrix[2] == 0 and matrix[3] == 0 and matrix[4] == 1
end

-- The glyphs since the last source glue take this glue's line as their after line.
local function settle(tag, line)
  for _, index in ipairs(pending) do columns.after[index], columns.atag[index] = line, tag end
  pending = {}
end

local function mark(flag)
  local last = #columns.flags
  if last > 0 and columns.flags[last] & flag == 0 then columns.flags[last] = columns.flags[last] + flag end
end

-- Font expansion (microtype) widens glyphs and font kerns by their expansion factor, in
-- millionths; the backend places them at the expanded advance.
local function expanded(n, amount)
  local factor = d.getexpansion(n) or 0
  return factor == 0 and amount or math.floor(amount * (1 + factor / 1000000) + 0.5)
end

local function emit(n, h, v, flags)
  -- OpenType math and node-mode font features displace a glyph from its pen position; the
  -- backend draws it at the displaced point (y offset upward).
  local xoffset, yoffset = d.getoffsets(n)
  local font_id, char = d.getfont(n), d.getchar(n)
  local vx, vy = virtual_offset(font_id, char)
  local x, y = h + (xoffset or 0) + vx, page_height - v + (yoffset or 0) - vy
  local px, py = x, y
  if not plain then
    px = matrix[1]*x + matrix[3]*y + matrix[5]
    py = matrix[2]*x + matrix[4]*y + matrix[6]
  end
  local index = #columns.text + 1
  if not font_seen[font_id] then
    font_seen[font_id] = true
    -- A font TeX loaded itself (the format's cmex10) is named by TeX's own record of it.
    local f = glyph_names.face(font_id) or {}
    fonts[tostring(font_id)] = {name = f.fullname or f.psname or f.name or '', size = f.size or 0}
  end
  local font_texts = texts[font_id]
  if not font_texts then font_texts = {}; texts[font_id] = font_texts end
  local text = font_texts[char]
  if not text then
    text = glyphs.character(d.tonode(n)) or ''
    if d.getsubtype(n) & 2 == 0 then font_texts[char] = text end
  end
  local font_metrics = metrics[font_id]
  if not font_metrics then font_metrics = {}; metrics[font_id] = font_metrics end
  if not font_metrics[char] then font_metrics[char] = {d.getwidth(n), d.getheight(n), d.getdepth(n)} end
  columns.text[index], columns.font[index], columns.char[index] = text, font_id, char
  columns.x[index], columns.y[index] = math.floor(px + 0.5), math.floor(page_height - py + 0.5)
  columns.ex[index] = d.getexpansion(n) or 0
  columns.tag[index], columns.before[index], columns.after[index] = previous_line[1], previous_line[2], 0
  columns.atag[index] = 0
  columns.formula[index] = formula_attr and d.has_attribute(n, formula_attr) or 0
  if covered == 0 and role_entry_attr and d.has_attribute(n, role_entry_attr)
      and ltd and ltd.roles and ltd.roles.note_shipout_glyph then
    ltd.roles.note_shipout_glyph(n, x, y, px, py, page_height, not plain and matrix or nil,
      expanded(n, d.getwidth(n)), columns.formula[index])
  end
  local owner = owner_attr and d.has_attribute(n, owner_attr) or 0
  -- A pre-break hyphen with no logical slot was added where TeX broke the word.
  last_inserted_hyphen = (text == '-' or text == '‐') and owner == 0 and discretionary_attr
    and d.has_attribute(n, discretionary_attr) == 2
  if owner > 0 then
    columns.owner[index], columns.slot[index] = owner, math.max(d.has_attribute(n, slot_attr) or 0, 0)
  else
    columns.owner[index], columns.slot[index] = 0, 0
  end
  -- Read, never set: the attribute the graphic limits gave the glyph when it was made (and took
  -- away again from a picture judged no figure), so the column changes no page (decision 162).
  local picture = graphic_attr and d.has_attribute(n, graphic_attr) or 0
  columns.picture[index] = picture > 0 and picture or 0
  local box_entity = box_attr and d.has_attribute(n, box_attr) or 0
  local scope_entity = scope_attr and d.has_attribute(n, scope_attr) or 0
  columns.box_entity[index] = box_entity > 0 and box_entity or 0
  columns.scope_entity[index] = scope_entity > 0 and scope_entity or 0
  local serial = serial_attr and d.has_attribute(n, serial_attr)
  if serial then
    local seen = serial_seen[serial] or 0
    columns.copy[index], serial_seen[serial] = seen, seen + 1
  else
    columns.copy[index], unstamped = 0, unstamped + 1
  end
  columns.flags[index] = flags
  if not plain and not identity() then matrices[tostring(index)] = {matrix[1], matrix[2], matrix[3], matrix[4]} end
  if d.getfield(n, 'components') then ligature[index] = true end
  pending[#pending + 1] = index
end

-- Whether a list holds a literal that leaves its text's position unknown: any literal but those TeX
-- marks as moving no text (relatex.graphic.state, tex/relatex-beamer.sty). LuaTeX 1.24 reads a
-- token-backed literal's data back as its field name, so a literal's operators cannot be read; the
-- mark is set where TeX knows the literal's role (a11y-827, decision 171): 1 on the literals of pgf's
-- colour macros (colour operators only), 4 on the two 2000 bp translations that bracket Beamer's
-- covered material (\pause, \uncover), 5 on the placement literals of Beamer's shrunk frame (only the
-- text's scale, read from the scale markers), 6 on accsupp's
-- literals around a marked span (relatex-mod-accsupp.sty). Without them one colour change in a frame's list left every
-- glyph of the frame unknown (slides 0027: 10250 of 16646). The glyphs between the translations
-- stay unknown: the cover markers beside them (relatex.lua cover_mark) are counted over the page in
-- shipping order, as relatex.lua counts them, since \pause opens a cover in one line and the frame's
-- end closes it in another list. A literal in a picture (the graphic attribute) or a tcolorbox
-- frame's (linkcolour) is never trusted.
local function trusted_literal(n)
  local state = state_attr and d.has_attribute(n, state_attr)
  return (state == 1 or state == 4 or state == 5 or state == 6) and not (graphic_attr and d.has_attribute(n, graphic_attr))
    and not (link_attr and d.has_attribute(n, link_attr))
end

local function literal_box(list)
  for n, id, sub in d.traverse(list) do
    if id == WHATSIT and names[sub] == 'pdf_literal' and not trusted_literal(n) then return true end
  end
  return false
end

-- A cover marker's shift (+1 opens covered material, -1 closes it), else 0.
local function cover_shift(n, sub)
  if not cover_id or names[sub] ~= 'user_defined' or d.getfield(n, 'user_id') ~= cover_id then return 0 end
  return d.getfield(n, 'value') or 0
end

local function covers(n, sub)
  local shift = cover_shift(n, sub)
  if shift ~= 0 then covered = math.max(covered + shift, 0) end
end

-- Scale markers for Beamer shrunk frames (factor in millionths, applied around the current point).
local function alloc_whatsit(name) return luatexbase.new_whatsit and luatexbase.new_whatsit(name) or nil end
local scale_begin_id = alloc_whatsit('relatex.glyph_map.scale_begin')
local scale_end_id = alloc_whatsit('relatex.glyph_map.scale_end')
local NUMBER_TYPE = 100

function M.scale_begin(factor)
  if not scale_begin_id then return end
  local mark = node.new(WHATSIT, 'user_defined')
  mark.user_id, mark.type, mark.value = scale_begin_id, NUMBER_TYPE, math.floor(factor * 1000000 + 0.5)
  node.write(mark)
end

function M.scale_end()
  if not scale_end_id then return end
  local mark = node.new(WHATSIT, 'user_defined')
  mark.user_id, mark.type, mark.value = scale_end_id, NUMBER_TYPE, 0
  node.write(mark)
end

local function whatsit(n, sub, h, v)
  local name = names[sub]
  if name == 'pdf_save' then stack[#stack + 1] = matrix
  elseif name == 'pdf_restore' then
    matrix = table.remove(stack) or {1, 0, 0, 1, 0, 0}
    plain = identity() and matrix[5] == 0 and matrix[6] == 0
  elseif name == 'pdf_setmatrix' then
    local a, b, c, e = tostring(d.getdata(n)):match('^%s*(%S+)%s+(%S+)%s+(%S+)%s+(%S+)%s*$')
    a, b, c, e = tonumber(a), tonumber(b), tonumber(c), tonumber(e)
    if a and b and c and e then
      -- graphicx applies the matrix around the current point.
      local x, y = h, page_height - v
      matrix = compose(matrix, {a, b, c, e, x - a*x - c*y, y - b*x - e*y})
      plain = identity() and matrix[5] == 0 and matrix[6] == 0
    end
  elseif name == 'user_defined' then
    local marker = d.getfield(n, 'user_id')
    if scale_begin_id and marker == scale_begin_id then
      local f, x, y = (d.getfield(n, 'value') or 0) / 1000000, h, page_height - v
      stack[#stack + 1] = matrix
      matrix = compose(matrix, {f, 0, 0, f, x - f*x, y - f*y})
      plain = identity() and matrix[5] == 0 and matrix[6] == 0
    elseif scale_end_id and marker == scale_end_id then
      matrix = table.remove(stack) or {1, 0, 0, 1, 0, 0}
      plain = identity() and matrix[5] == 0 and matrix[6] == 0
    end
  end
end

-- An included graphic's box on the page (sp, from the top): the text inside it belongs to the
-- graphic, not to the document's reading. A drawing without a letter is listed apart, with the number of the images before it;
-- close_graphic adds that of the images before its end.
local function image(n, h, v, picture, unlettered)
  local width, height, depth = d.getwidth(n), d.getheight(n), d.getdepth(n)
  local sx = scale_x_attr and d.has_attribute(n, scale_x_attr)
  local sy = scale_y_attr and d.has_attribute(n, scale_y_attr)
  if sx and sx > 0 then width = width * (sx / 1000000) end
  if sy and sy > 0 then height, depth = height * (sy / 1000000), depth * (sy / 1000000) end
  local corners = {{h, page_height - v - depth}, {h + width, page_height - v - depth},
                   {h, page_height - v + height}, {h + width, page_height - v + height}}
  local x0, y0, x1, y1
  for _, corner in ipairs(corners) do
    local x, y = corner[1], corner[2]
    if not plain then
      x, y = matrix[1]*corner[1] + matrix[3]*corner[2] + matrix[5], matrix[2]*corner[1] + matrix[4]*corner[2] + matrix[6]
    end
    x0, x1 = math.min(x0 or x, x), math.max(x1 or x, x)
    y0, y1 = math.min(y0 or y, y), math.max(y1 or y, y)
  end
  local box = string.format('[%d,%d,%d,%d]', math.floor(x0 + 0.5), math.floor(page_height - y1 + 0.5),
    math.floor(x1 + 0.5), math.floor(page_height - y0 + 0.5))
  if unlettered then
    drawings[#drawings + 1] = box:gsub('%]$', ',' .. #images)
    return
  end
  images[#images + 1] = box
  -- A picture (typeset by TeX itself) is also listed apart: the glyphs inside it are the figure's own.
  if picture then pictures[#pictures + 1] = box
  -- A raster image (an included PNG or JPEG) paints no text: it is listed apart too (decision 162).
  elseif ltd and ltd.graphics and ltd.graphics.raster and ltd.graphics.raster(d.tonode(n)) then
    rasters[#rasters + 1] = box
  end
end

-- Whether a list, or a box in it, holds a glyph: a box without one sets no text.
local function holds_glyph(list)
  for n, id, sub in d.traverse(list) do
    if id == GLYPH then return true end
    if (id == HLIST or id == VLIST) and holds_glyph(d.getlist(n)) then return true end
    if id == DISC and sub ~= select_disc and holds_glyph(d.getfield(n, 'replace')) then return true end
  end
  return false
end

-- A box set inside an unsupported graphic (a LaTeX picture such as \diagbox's, a TikZ picture)
-- is that graphic's: the export keeps the figure, so the text in it is not the document's. A box
-- without a glyph (PGF's shading canvas, a 100 bp square centred on the picture's origin, which
-- spreads over the caption below a shaded frame) sets no text and claims none; it is a drawing, listed apart when no other box of a graphic
-- is around it.
local function graphic_box(box, h, baseline)
  local context = graphic_attr and d.has_attribute(box, graphic_attr)
  if not context or context <= 0 then return nil end
  -- The box of an indentation carries the attribute too.
  if not d.getlist(box) then return nil end
  if holds_glyph(d.getlist(box)) then image(box, h, baseline, true)
  elseif not in_graphic and d.getwidth(box) > 0 then
    image(box, h, baseline, true, true)
    in_graphic = true
    return #drawings
  end
  in_graphic = true
end

-- The list of a box was read: around is what in_graphic was before it, drawing the number of the drawing it is, if any.
local function close_graphic(around, drawing)
  in_graphic = around
  if drawing then drawings[drawing] = drawings[drawing] .. ',' .. #images .. ']' end
end

local hlist, vlist

local function source_glue(n)
  local tag, line = d.get_synctex_fields(n)
  if tag and tag > 0 and line and line > 0 and SOURCE_GLUE[d.getsubtype(n)] then return tag, line end
end

-- The size of the font of the glyph last read: a gap much narrower than a space is no word boundary.
local last_em = 0
local MIN_SPACE_EM = 0.1

-- The painted extent of one copy of an hlist leader, from the copy's left edge and baseline (y down
-- the page): left, top, right, bottom, and its text. TeX paints repeated box leaders without shipping
-- their glyphs, and a box leader's own dimensions may not cover them: amsmath's arrow shaft is a
-- smashed box (\smash, height and depth 0) whose negative kerns reach the minus past its edges
-- (\rightarrowfill@). So the glyphs, kerns and rules inside it are measured as the walk below
local RUNNING_DIMEN = -1073741824
local function rule_dim(value, fallback)
  return value == RUNNING_DIMEN and fallback or value
end

-- measures them.
local function leader_extent(leader)
  local left, top, right, bottom, text, formula = nil, nil, nil, nil, {}, 0
  local function note(x0, y0, x1, y1)
    left = math.min(left or x0, x0); right = math.max(right or x1, x1)
    top = math.min(top or y0, y0); bottom = math.max(bottom or y1, y1)
  end
  local measure_hlist, measure_vlist
  function measure_hlist(list, h, v, box)
    for n, id, sub in d.traverse(list) do
      if id == GLYPH then
        local width, height, depth = d.getwidth(n), d.getheight(n), d.getdepth(n)
        note(h, v - height, h + width, v + depth)
        text[#text + 1] = glyphs.character(d.tonode(n)) or ''
        formula = math.max(formula, formula_attr and d.has_attribute(n, formula_attr) or 0)
        h = h + expanded(n, width)
      elseif id == HLIST then
        measure_hlist(d.getlist(n), h, v + d.getshift(n), n)
        h = h + d.getwidth(n)
      elseif id == VLIST then
        measure_vlist(n, h, v + d.getshift(n) - d.getheight(n))
        h = h + d.getwidth(n)
      elseif id == GLUE then h = h + d.effective_glue(n, box)
      elseif id == KERN then h = h + expanded(n, d.getkern(n))
      elseif id == MARGIN_KERN then h = h + d.getwidth(n)
      elseif id == RULE then
        local width = rule_dim(d.getwidth(n), d.getwidth(box))
        local height = rule_dim(d.getheight(n), d.getheight(box))
        local depth = rule_dim(d.getdepth(n), d.getdepth(box))
        if width > 0 and height + depth > 0 then note(h, v - height, h + width, v + depth) end
        h = h + width
      elseif id == MATH then h = h + (d.getkern(n) or 0)
      elseif id == DISC and sub ~= select_disc then h = measure_hlist(d.getfield(n, 'replace'), h, v, box)
      end
    end
    return h
  end
  function measure_vlist(box, h, top_v)
    local v = top_v
    for n, id in d.traverse(d.getlist(box)) do
      if id == HLIST or id == VLIST then
        v = v + d.getheight(n)
        if id == HLIST then measure_hlist(d.getlist(n), h + d.getshift(n), v, n)
        else measure_vlist(n, h + d.getshift(n), v - d.getheight(n)) end
        v = v + d.getdepth(n)
      elseif id == GLUE then v = v + d.effective_glue(n, box)
      elseif id == KERN then v = v + d.getkern(n)
      elseif id == RULE then
        local width = rule_dim(d.getwidth(n), d.getwidth(box))
        local height = rule_dim(d.getheight(n), d.getheight(box))
        local depth = rule_dim(d.getdepth(n), d.getdepth(box))
        if width > 0 and height + depth > 0 then note(h, v, h + width, v + height + depth) end
        v = v + height + depth
      end
    end
  end
  measure_hlist(d.getlist(leader), 0, 0, leader)
  if not left then return nil end
  return left, top, right, bottom, table.concat(text), formula
end

local function walk_list(list, h, v, unknown, box, origin)
  local around, turned = unknown, 0
  for n, id, sub in d.traverse(list) do
    if id == GLYPH then
      emit(n, h, v, (unknown or covered > 0) and UNKNOWN or 0)
      last_em = (font.getfont(d.getfont(n)) or {}).size or last_em
      h = h + expanded(n, d.getwidth(n))
    elseif id == HLIST then
      -- A box inside a line (a listing's character box, \mbox, \raisebox) is part of the running
      -- text: it neither ends a word nor a line.
      hlist(n, h, v + d.getshift(n), unknown)
      h = h + d.getwidth(n)
    elseif id == VLIST then
      mark(BOUNDARY)
      vlist(n, h, v + d.getshift(n) - d.getheight(n), unknown)
      h = h + d.getwidth(n)
    elseif id == GLUE then
      local tag, line = source_glue(n)
      if tag then settle(tag, line); previous_line = {tag, line} end
      local effective = d.effective_glue(n, box)
      local hairline = effective ~= 0 and effective < MIN_SPACE_EM * last_em
      if (d.getwidth(n) ~= 0 or tag) and not hairline then mark(BOUNDARY) end
      -- A box leader set once (acmart's affiliation comma) paints its box's glyphs there (relatex-leaders).
      local leader = d.getleader(n)
      local at = leader and leaders.single_copy(d.tonode(n), box and d.tonode(box))
      if at then
        local shifted = v + d.getshift(leader)
        if d.getid(leader) == HLIST then hlist(leader, h + at, shifted, unknown)
        else vlist(leader, h + at, shifted - d.getheight(leader), unknown) end
      elseif leader and d.getid(leader) == HLIST then
        -- A repeated hlist leader paints copies TeX ships no glyphs for. Always record each copy's
        -- painted box as a leader region so any unowned leader copy (arrow shafts, TOC dots) is
        -- declared; when the leader carries a formula attribute other than a collapsed arrow shaft
        -- (\hdotsfor), also emit its glyphs so a document formula owns every printed period.
        local left, top, right, bottom, text, formula = leader_extent(leader)
        if left then
          local baseline, relative = v + d.getshift(leader), h - origin
          local copies = leaders.positions(d.tonode(n), relative, effective)
          for _, copy in ipairs(copies) do
            leader_regions[#leader_regions + 1] = string.format('[%d,%d,%d,%d]',
              math.floor(origin + copy + left + 0.5), math.floor(baseline + top + 0.5),
              math.floor(origin + copy + right + 0.5), math.floor(baseline + bottom + 0.5))
          end
          if formula > 0 and text ~= '−' and text ~= '=' then
            for _, copy in ipairs(copies) do hlist(leader, origin + copy, baseline, unknown) end
          end
        end
      end
      h = h + effective
    elseif id == KERN then h = h + expanded(n, d.getkern(n))
    -- microtype's protrusion: the margin kerns that hang a line's first and last glyph out.
    elseif id == MARGIN_KERN then h = h + d.getwidth(n)
    elseif id == RULE then
      mark(BOUNDARY)
      if GRAPHIC[sub] then image(n, h, v) end
      h = h + d.getwidth(n)
    elseif id == DIR then
      local dir = d.getfield(n, 'dir')
      if dir == '+TRT' then turned = turned + 1 elseif dir == '-TRT' then turned = math.max(0, turned - 1) end
      unknown = around or turned > 0
    elseif id == MATH then h = h + (d.getkern(n) or 0)
    elseif id == WHATSIT then
      covers(n, sub)
      whatsit(n, sub, h, v)
    elseif id == DISC and sub ~= select_disc then
      -- An unbroken discretionary shows its replacement; at a break LuaTeX has already
      -- moved the pre- and post-break material into the lines. The select disc of a
      -- ligature's pair shows nothing unbroken (above): the first disc's replacement,
      -- walked just before it, already printed the whole ligature.
      h = walk_list(d.getfield(n, 'replace'), h, v, unknown, box, origin)
    end
  end
  return h
end

-- Whether glue stretches with fil glue (any infinite order).
local function infinite(glue)
  return d.getfield(glue, 'stretch_order') > 0 and d.getfield(glue, 'stretch') ~= 0
end

-- The skip flag of a broken line, or nil for any other box.
local function skip_class(box)
  if d.getsubtype(box) ~= 1 then return nil end
  local left, right
  for n, id, sub in d.traverse(d.getlist(box)) do
    if id == GLUE and sub == LEFT_SKIP then left = n end
    if id == GLUE and sub == RIGHT_SKIP_SUBTYPE then right = n end
  end
  local fil_left, fil_right = left and infinite(left), right and infinite(right)
  if fil_left and fil_right then return CENTER_SKIP end
  if fil_left then return RIGHT_SKIP end
  return PLAIN_SKIP
end

function hlist(box, h, v, unknown, line_box)
  local around, drawing = in_graphic, graphic_box(box, h, v)
  -- The walk goes from left to right; what is set from right to left stands elsewhere, and is said to (decision 264).
  unknown = unknown or literal_box(d.getlist(box)) or d.getfield(box, 'dir') == 'TRT'
  local before = #columns.text
  walk_list(d.getlist(box), h, v, unknown, box, h)
  close_graphic(around, drawing)
  if #columns.text > before then
    -- Glyphs after the last source glue of the box take the box's line, made when the box was
    -- finished, as their after line; glyphs that never saw one before them (the page's first)
    -- take it as their before line too.
    local tag, line = d.get_synctex_fields(box)
    if tag and tag > 0 and line and line > 0 then
      for _, index in ipairs(pending) do
        if columns.before[index] == 0 then columns.tag[index], columns.before[index] = tag, line end
        if line >= columns.before[index] then columns.after[index], columns.atag[index] = line, tag end
      end
    end
    pending = {}
    -- Only a typeset line's own box ends its last word and the line.
    if line_box then
      mark(LINE_END)
      if last_inserted_hyphen then mark(HYPHEN) end
      mark(BOUNDARY)
      local class = skip_class(box)
      if class then mark(class) end
    end
  end
end

function vlist(box, h, top, unknown)
  unknown = unknown or d.getfield(box, 'dir') == 'TRT'
  local around, drawing = in_graphic, graphic_box(box, h, top + d.getheight(box))
  unknown = unknown or literal_box(d.getlist(box))
  local v = top
  for n, id, sub in d.traverse(d.getlist(box)) do
    if id == HLIST or id == VLIST then
      v = v + d.getheight(n)
      if id == HLIST then hlist(n, h + d.getshift(n), v, unknown, true)
      else vlist(n, h + d.getshift(n), v - d.getheight(n), unknown) end
      v = v + d.getdepth(n)
    elseif id == GLUE then v = v + d.effective_glue(n, box)
    elseif id == KERN then v = v + d.getkern(n)
    elseif id == RULE then
      -- A rule in a vertical list hangs from the current position: its baseline is its height below it.
      if GRAPHIC[sub] then image(n, h, v + d.getheight(n)) end
      v = v + d.getheight(n) + d.getdepth(n)
    elseif id == WHATSIT then
      covers(n, sub)
      whatsit(n, sub, h, v)
    end
  end
  close_graphic(around, drawing)
end

-- A ligature's node can be a copy the flow and math captures never annotated: a discretionary
-- break's replacement keeps the source word's characters but a fresh node (the glyph after a
-- hyphen break), and a box captured with its own attributes yields another copy than the text
-- the formula capture saw. Its neighbours in the same word are the same reading, so let them
-- answer for it; a word boundary follows a glyph it is set on. Words never mix owners, so a
-- neighbour's owner is the ligature's.
local function ligature_owner(count)
  for index = 1, count do
    if ligature[index] and columns.owner[index] == 0 and columns.formula[index] == 0 then
      local donor
      for other = index + 1, count do
        if columns.flags[other - 1] & BOUNDARY ~= 0 then break end
        -- A formula on the way is another reading: never look past it for a text owner.
        if columns.formula[other] ~= 0 then break elseif columns.owner[other] > 0 then donor = other; break end
      end
      if not donor then
        for other = index - 1, 1, -1 do
          if columns.flags[other] & BOUNDARY ~= 0 then break end
          if columns.formula[other] ~= 0 then break elseif columns.owner[other] > 0 then donor = other; break end
        end
      end
      -- A donor is text (formula 0), so the ligature's formula stays 0.
      if donor then columns.owner[index], columns.slot[index] = columns.owner[donor], columns.slot[donor] end
    end
  end
  -- The other copy: inside \text the ligature is set in a box the formula capture read as its
  -- unligatured characters. A \text{fifi} box sets two in a row: cross the run to the formula on
  -- each side, read from the pass's start so one copy's new formula does not hide the next's.
  local formula_before = {}
  for index = 1, count do formula_before[index] = columns.formula[index] end
  for index = 1, count do
    if ligature[index] and formula_before[index] == 0 then
      local function side(step)
        local other = index + step
        while other >= 1 and other <= count and columns.flags[step > 0 and other - 1 or other] & BOUNDARY == 0 do
          if not (ligature[other] and formula_before[other] == 0 and columns.owner[other] == 0) then return other end
          other = other + step
        end
      end
      local left, right = side(-1), side(1)
      if left and right and formula_before[left] > 0 and formula_before[left] == formula_before[right]
          and columns.owner[left] == columns.owner[right] then
        columns.formula[index] = formula_before[left]
      end
    end
  end
end

-- The page record without its closing brace. Numeric columns are written directly; x and y
-- as differences from the previous glyph, which repeat and compress far better than positions.
local ESCAPES = {['"'] = '\\"', ['\\'] = '\\\\', ['\n'] = '\\n', ['\r'] = '\\r', ['\t'] = '\\t'}
local function json_string(text)
  if not text:find('[%c"\\]') then return '"' .. text .. '"' end
  local escaped = text:gsub('[%c"\\]', function(char) return ESCAPES[char] or string.format('\\u%04x', char:byte()) end)
  return '"' .. escaped .. '"'
end

local function record()
  ligature_owner(#columns.text)
  local function ints(values) return '[' .. table.concat(values, ',') .. ']' end
  local function deltas(values)
    local result, previous = {}, 0
    for index, value in ipairs(values) do result[index] = value - previous; previous = value end
    return ints(result)
  end
  local json = utilities.json.tostring
  local function strings(values)
    local result = {}
    for index, value in ipairs(values) do result[index] = json_string(value) end
    return '[' .. table.concat(result, ',') .. ']'
  end
  local sizes = {}
  for font_id, chars in pairs(metrics) do
    for char, size in pairs(chars) do
      sizes[#sizes + 1] = string.format('"%d:%d":[%d,%d,%d]', font_id, char, size[1], size[2], size[3])
    end
  end
  local parts = {string.format('{"page":%d,"width":%d,"height":%d', page_number, tex.pagewidth, page_height),
    '"fonts":' .. json(fonts), '"metrics":{' .. table.concat(sizes, ',') .. '}', '"matrices":' .. json(matrices),
    '"glyphs":{"text":' .. strings(columns.text), '"font":' .. ints(columns.font), '"char":' .. ints(columns.char),
    '"dx":' .. deltas(columns.x), '"dy":' .. deltas(columns.y), '"ex":' .. ints(columns.ex),
    '"tag":' .. ints(columns.tag), '"before":' .. ints(columns.before), '"after":' .. ints(columns.after), '"atag":' .. ints(columns.atag),
    '"formula":' .. ints(columns.formula), '"owner":' .. ints(columns.owner), '"slot":' .. ints(columns.slot),
    '"picture":' .. ints(columns.picture)}
  -- The print tree's columns, only when the tree is loaded (RELATEX_TREE=0 writes the map without them).
  if box_attr then
    parts[#parts + 1] = '"box_entity":' .. ints(columns.box_entity) .. ',"scope_entity":' ..
      ints(columns.scope_entity) .. ',"copy":' .. ints(columns.copy)
  end
  parts[#parts + 1] = '"flags":' .. ints(columns.flags) .. '}'
  parts[#parts + 1] = '"images":[' .. table.concat(images, ',') .. ']'
  parts[#parts + 1] = '"pictures":[' .. table.concat(pictures, ',') .. ']'
  parts[#parts + 1] = '"drawings":[' .. table.concat(drawings, ',') .. ']'
  parts[#parts + 1] = '"rasters":[' .. table.concat(rasters, ',') .. ']'
  parts[#parts + 1] = '"leaders":[' .. table.concat(leader_regions, ',') .. ']'
  if box_attr then parts[#parts + 1] = '"unstamped":' .. unstamped end
  return table.concat(parts, ',')
end

-- Only the final pass's glyph map is kept, and a conversion's final pass is never its first,
-- unless the build starts from converged files (RELATEX_SEEDED): the first pass of an unseeded
-- build is not captured.
local function captured_pass()
  return os.getenv('RELATEX_PASS') ~= '1' or os.getenv('RELATEX_SEEDED') == '1'
end

-- A page is counted at shipout/before, where the stream (relatex.lua M.shipout) counts it too, and read at the
-- kernel's shipout hook (relatex-external.sty), once the foreground and background pictures are in its box: a
-- page the hooks discard keeps its number and writes no record.
function M.begin_page()
  if captured_pass() then page_number = page_number + 1 end
end

function M.capture(box, path)
  if not captured_pass() then return end
  local started = os.clock()
  formula_attr = formula_attr or (luatexbase.attributes and luatexbase.attributes['relatex.math.formula'])
  graphic_attr = graphic_attr or (luatexbase.attributes and luatexbase.attributes['relatex.graphic.unsupported'])
  owner_attr = owner_attr or (luatexbase.attributes and luatexbase.attributes['relatex.flow.owner'])
  discretionary_attr = discretionary_attr or (luatexbase.attributes and luatexbase.attributes['relatex.discretionary'])
  slot_attr = slot_attr or (luatexbase.attributes and luatexbase.attributes['relatex.flow.slot'])
  state_attr = state_attr or (luatexbase.attributes and luatexbase.attributes['relatex.graphic.state'])
  link_attr = link_attr or (luatexbase.attributes and luatexbase.attributes['relatex.graphic.linkcolour'])
  cover_id = cover_id or (package.loaded['relatex'] or {}).cover_id
  scale_x_attr = scale_x_attr or (luatexbase.attributes and luatexbase.attributes['relatex.graphic.scale_x'])
  scale_y_attr = scale_y_attr or (luatexbase.attributes and luatexbase.attributes['relatex.graphic.scale_y'])
  box_attr = box_attr or (luatexbase.attributes and luatexbase.attributes['relatex.box_entity'])
  scope_attr = scope_attr or (luatexbase.attributes and luatexbase.attributes['relatex.scope_entity'])
  serial_attr = serial_attr or (luatexbase.attributes and luatexbase.attributes['relatex.serial'])
  role_entry_attr = role_entry_attr or (luatexbase.attributes and luatexbase.attributes['relatex.role_entry'])
  reset()
  page_height = tex.pageheight
  local b = d.todirect(box)
  -- The shipped box sits at the PDF origin (1in by default) plus \hoffset and \voffset.
  local h0, v0 = pdf.getorigin()
  h0, v0 = h0 + tex.hoffset, v0 + tex.voffset
  if d.getid(b) == VLIST then vlist(b, h0, v0) else hlist(b, h0, v0 + d.getheight(b)) end
  local file = assert(io.open(path, first_record and 'wb' or 'ab'))
  first_record = false
  file:write(record(), string.format(',"cpu":%.6f}', os.clock() - started), '\n')
  file:close()
  if ltd and ltd.roles and ltd.roles.end_shipout_page then ltd.roles.end_shipout_page(page_number) end
end

return M
