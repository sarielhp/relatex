-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Bind selected NFSS declarations to actual font IDs; copied boxes keep IDs.
local M = {}
local bindings, writer, missing = {}, nil, {}
local function trim(text) return (text:gsub('^%s+', ''):gsub('%s+$', '')) end
-- Live font parameters (\fontdimen values): font.getfont(id).parameters keeps the TFM's initial
-- values even after an .fd file or package adjusts \fontdimen2-4,7 (inconsolata.sty on zi4 fonts).
local function live_parameters(id, f)
  return (font.getparameters and font.getparameters(id)) or (f and f.parameters)
end
local function non_empty(value)
  return type(value) == 'string' and value ~= '' and value or nil
end
local function declaration(id, style)
  writer('font', {type = 'declared', source = 'nfss-selectfont', font = id, style = style})
  local f = font.getfont(id)
  if not f then return end
  local filename = non_empty(f.filename)
  local raw = live_parameters(id, f)
  if not filename and not (raw and type(raw.quad) == 'number' and raw.quad > 0) then return end
  local parameters = {}
  for _, key in ipairs({'space', 'space_stretch', 'space_shrink', 'quad'}) do
    if raw and type(raw[key]) == 'number' then parameters[key] = raw[key] end
  end
  -- A nonzero \spaceskip replaces the font's interword glue (elsart sets 0.3em plus .17em minus .12em for two columns):
  -- the glue in force is what the word-boundary check bounds a word space by (papers2/0297). A glue of an infinite
  -- order is no bounded space and is left out.
  local skip = tex.spaceskip
  if skip and (skip.width ~= 0 or skip.stretch ~= 0 or skip.shrink ~= 0) and (skip.stretch_order or 0) == 0 and (skip.shrink_order or 0) == 0 then
    parameters.space, parameters.space_stretch, parameters.space_shrink = skip.width, skip.stretch, skip.shrink
  end
  writer('font', {type='source', source='luatex-font-table', font=id,
    font_name=style.font_name, filename=filename, format=non_empty(f.format), psname=non_empty(f.psname),
    size_sp=f.size, units_per_em=type(f.units_per_em) == 'number' and f.units_per_em or nil, parameters=parameters})
end
-- The font's own interword glue, when TeX set it after a bound font's glyph: the \spaceskip in force when a font is
-- first selected need not be the glue of its later text (ragged2e's \RaggedRight fixes the space in a class, the paper's
-- \justifying gives the font's own glue back: papers3/0523), so the word-boundary check bounds a space by the font's
-- own glue too once TeX used it. Only a glue that is the font's own (space factor 1000) is told: a space typed where the
-- font changes is the next font's glue (slides/0027: a bold word's space before an italic one), and a \spaceskip
-- names no font. Once per font.
local glues, fonts = {}, {}
local function own_glue(parameters, n)
  local function near(value, wanted) return type(wanted) == 'number' and math.abs(value - wanted) <= 1 end
  return near(n.width, parameters.space) and near(n.stretch, parameters.space_stretch) and near(n.shrink, parameters.space_shrink)
end
function M.space_glue(id, n)
  if not writer or not id or not bindings[id] or glues[id] then return end
  if (n.stretch_order or 0) ~= 0 or (n.shrink_order or 0) ~= 0 then return end
  local f = fonts[id]
  if f == nil then
    f = font.getfont(id) or false
    local raw = f and live_parameters(id, f)
    if f and (not raw or type(raw.quad) ~= 'number' or raw.quad <= 0) then f = false end
    fonts[id] = f
  end
  local raw = f and live_parameters(id, f)
  if not raw or not own_glue(raw, n) then return end
  glues[id] = true
  writer('font', {type='source', source='luatex-space-glue', font=id,
    font_name=bindings[id].font_name, filename=non_empty(f.filename), format=non_empty(f.format), psname=non_empty(f.psname),
    size_sp=f.size, units_per_em=type(f.units_per_em) == 'number' and f.units_per_em or nil,
    parameters={space=n.width, space_stretch=n.stretch, space_shrink=n.shrink, quad=raw.quad}})
end
function M.start(emit)
  writer = emit
  for id, style in pairs(bindings) do declaration(id, style) end
end
function M.observe(encoding, family, series, shape, roman, sans, mono)
  -- A font a probe's scratch box selects is bound, and reported, when the paper first uses it: a probe changes no record.
  local probe = package.loaded['relatex-probe']
  if probe and probe.active then return end
  -- \fontseries{m<newline>} reaches NFSS as "m " (trailing space); the font is the same.
  encoding, series, shape = trim(encoding), trim(series), trim(shape)
  local id = font.current()
  local f = font.getfont(id)
  local name = f and (f.fullname or f.psname or f.name)
  if not name or not f.size or f.size <= 0 then return end
  local generic = family == mono and 'monospace' or family == sans and 'sans-serif'
    or family == roman and 'serif' or 'unknown'
  local style = {source = 'nfss-font-id', font_id = id, font_name = name, size_sp = f.size,
    encoding = encoding, family = family, series = series, shape = shape, generic = generic}
  if bindings[id] then
    -- Name each differing field with its first and later value, so a reader can tell NFSS
    -- substitution aliases (same rendering) from genuinely ambiguous styles.
    local fields = {}
    for key, value in pairs(style) do
      if bindings[id][key] ~= value then fields[key] = {bindings[id][key], value} end
    end
    if next(fields) and writer then
      writer('font', {type = 'conflict', font = id, fields = fields})
    end
    return
  end
  bindings[id] = style
  if writer then declaration(id, style) end
end
-- The fonts NFSS loaded before this module did (a preamble \footnotetext: pos.sty's \note, papers4/1001), whose
-- \selectfont no hook saw: NFSS's own record binds each, the font identifier \ENC/family/series/shape/size that
-- its \font defined. An id two shapes name (a substitution's \let) stays unbound, as does one already bound.
function M.observe_loaded(roman, sans, mono)
  local found = {}
  for _, name in ipairs(tex.hashtokens()) do
    local encoding, family, series, shape = name:match('^([^/]+)/([^/]+)/([^/]*)/([^/]+)/[%d%.]+$')
    local t = encoding and token.create(name)
    if t and t.cmdname == 'set_font' and not bindings[t.mode] then
      local key = table.concat({encoding, family, series, shape}, '/')
      local seen = found[t.mode]
      if seen == nil then
        found[t.mode] = {key = key, encoding = encoding, family = family, series = trim(series), shape = shape}
      elseif seen and seen.key ~= key then
        found[t.mode] = false
      end
    end
  end
  local ids = {}
  for id in pairs(found) do ids[#ids + 1] = id end
  table.sort(ids)
  for _, id in ipairs(ids) do
    local shape = found[id]
    local f = shape and font.getfont(id)
    local name = f and (f.fullname or f.psname or f.name)
    if name and f.size and f.size > 0 then
      local generic = shape.family == mono and 'monospace' or shape.family == sans and 'sans-serif'
        or shape.family == roman and 'serif' or 'unknown'
      bindings[id] = {source = 'nfss-font-id', font_id = id, font_name = name, size_sp = f.size, encoding = shape.encoding,
        family = shape.family, series = shape.series, shape = shape.shape, generic = generic}
      if writer then declaration(id, bindings[id]) end
    end
  end
end
-- A direct TeX font is reported again in each flow owner that prints it (a section heading set in
-- the \uno of an earlier abstract heading), so the reader can bind every such owner.
function M.new_owner() missing = {} end
function M.identity(n)
  if bindings[n.font] then return n.font end
  if not missing[n.font] then
    local f = font.getfont(n.font)
    writer('font', {type = 'unobserved', font = n.font, first_char = n.char,
      first_text = require('relatex-glyphs').character(n),
      font_name = f and (f.fullname or f.psname or f.name), size_sp = f and f.size})
    missing[n.font] = true
  end
end
-- Whether a font is a declared text font.
function M.identity_of(id) return bindings[id] ~= nil end
-- The face of a text font as the words of a formula name it (data-relatex-face, decision 227): generic family, series, shape. nil where
-- the page needs no word of it: an unknown font, and Computer or Latin Modern's upright medium serif, or an unnamed family's, the
-- face the mathematics of the page has already.
function M.face(id)
  local style = bindings[id]
  if not style then return nil end
  if style.series == 'm' and style.shape == 'n' and (style.generic == 'serif' or style.generic == 'unknown') then
    local family = style.family
    if style.generic == 'unknown' or family:match('^cm') or family:match('^lm') or family:match('^LatinModern') then return nil end
  end
  return table.concat({style.generic, style.series ~= '' and style.series or '-', style.shape ~= '' and style.shape or '-'}, ' ')
end
-- Whether a declared text font is monospaced (\tt, \texttt).
function M.is_monospaced(id) return bindings[id] ~= nil and bindings[id].generic == 'monospace' end
-- The declared text font whose interword space sets a glue (sets(id)): an upright medium serif
-- first (the \normalfont of the text around), then the lowest id; nil when none does.
function M.space_font(sets)
  local ids = {}
  for id in pairs(bindings) do if sets(id) then ids[#ids + 1] = id end end
  table.sort(ids)
  for _, id in ipairs(ids) do
    local style = bindings[id]
    if style.generic == 'serif' and style.series == 'm' and style.shape == 'n' then return id end
  end
  return ids[1]
end
return M
