-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- A beamer frame is a top-level section (decision 083). beamer typesets a frame's body before
-- its title box, so \frametitle opens the section and the title box, set later, carries the
-- section's entity as a run-in heading's deferred title does.
local M = {}
local pending

function M.frame_title(ltd)
  pending = nil
  ltd.heading('section-@startsection', false, false, true)
  local id, kind = ltd.current_context()
  -- A frame title inside a block (a frame set in a theorem's context) stays its text.
  if kind ~= 'section' then return end
  M.frame_page(id)
  ltd.section_end()
  pending = id
end

-- Decision 128, d: a title set while a picture is open (a theme's TikZ node) is drawn, not a
-- heading; the frame says so with a diagnostic.
local emit

-- The frame a title heads and its page (decision 128, 3): frame page {entity, frame, page}. frame is beamer's count of
-- frame environments (\beamer@zoomframecount, advanced once as a frame begins; the framenumber counter steps on each
-- page of a broken frame), page its continuation count (\beamer@autobreakcount: 0 for a frame that does not break, 1, 2,
-- ... for the pages of a frame with allowframebreaks, each of which sets the title anew).
local function count(name)
  local ok, value = pcall(function() return tex.count[name] end)
  return ok and value or nil
end
function M.frame_begin()
  if not emit then return end
  emit('frame', {type = 'begin',
    frame = count('beamer@zoomframecount'), page = count('beamer@autobreakcount'),
    section_page = false})
end
function M.section_page()
  if not emit then return end
  emit('frame', {type = 'begin',
    frame = count('beamer@zoomframecount'), page = count('beamer@autobreakcount'),
    section_page = true})
end
function M.frame_page(id)
  if not emit then return end
  emit('frame', {type = 'page', entity = id,
    frame = count('beamer@zoomframecount'), page = count('beamer@autobreakcount')})
end
local pictures, titling, drawn = 0, false, false

function M.start(writer) emit = writer end

function M.picture(step) pictures = math.max(pictures + step, 0) end

function M.title_set()
  if titling and pictures > 0 then drawn = true end
end

function M.title_begin(ltd)
  titling, drawn = true, false
  if pending then ltd.runin_begin(pending) end
end

function M.title_end(ltd)
  titling = false
  if drawn and emit then
    emit('diagnostic', {code = 'frame_title_in_picture', source = 'beamer-frametitle-template'})
  end
  drawn = false
  if not pending then return end
  ltd.runin_end()
  pending = nil
end

-- Blocks (decision 083, amendment 1). A block opens a theorem context with no counter whose
-- semantics name its beamer family (block, alerted, example) and whether it has a title; its end
-- template closes it. The block a theorem or proof sets through its own begin template belongs
-- to that structure.
local blocks, owned = {}, false

-- A beamer block: an unnumbered theorem-like structure of its environment, whose first paragraph is its title (unless
-- `untitled`: an empty title box sets no paragraph); `beamer_block` names the template family (block, alerted,
-- example). From relatex.lua: the record goes through the kernel API (ltd.kernel_api).
local function block_context(ltd, environment, family, titled)
  local K = ltd.kernel_api
  ltd.theorem_counter('', false)
  local entity = K.context_id()
  K.emit('theorem', {type='context',source='beamer-block-templates',entity=entity,
    parent=K.parents[entity],environment=environment,counter='',numbered=false,beamer_block=family,
    untitled=not titled or nil})
end

function M.template_begin(ltd, family, environment, titled)
  if family == 'owner' then owned = true; return end
  if family == 'end' then return end
  local entered = not owned
  owned = false
  blocks[#blocks + 1] = entered
  if not entered then return end
  ltd.enter('theorem')
  block_context(ltd, environment, family, titled)
end

function M.template_end(ltd, family)
  if family == 'owner' then owned = false; return end
  if family ~= 'end' then return end
  if table.remove(blocks) then ltd.leave('theorem') end
end

-- Item markers (decision 127). A marker template that sets no glyph and paints one rule draws
-- its marker: a plain rule is a square (the square template, the rectangles inner theme), a box or
-- image rule (the ball's shading, a form XObject: the rounded inner theme of Madrid and Frankfurt) a
-- disc. The rule carries the shape for the flow reader; any other drawing
-- stays as it is. A rule's height or depth may run to its box (the square's \vrule has no depth).
local marker_attr = luatexbase.new_attribute('relatex.item_marker')
local rule_id, glyph_id = node.id('rule'), node.id('glyph')
local hlist_id, vlist_id = node.id('hlist'), node.id('vlist')
local NORMAL_RULE = 0

local function marker_ink(head, found)
  for n in node.traverse(head) do
    if n.id == glyph_id then found.glyph = true
    elseif n.id == rule_id and n.width > 0 then found.rules[#found.rules + 1] = n
    elseif (n.id == hlist_id or n.id == vlist_id) and n.head then marker_ink(n.head, found) end
  end
  return found
end

function M.item_marker(register)
  local box = tex.box[register]
  if not box or not box.head then return end
  local found = marker_ink(box.head, {rules = {}})
  if found.glyph or #found.rules ~= 1 then return end
  local rule = found.rules[1]
  node.set_attribute(rule, marker_attr, rule.subtype == NORMAL_RULE and 1 or 2)
end

-- Enumerate markers (decision 127 / Madrid ball): track PGF scope transforms so the glyph map
-- sizes the shaded ball form XObject at its scaled extent without changing PDF output.
local scale_x_attr = luatexbase.new_attribute('relatex.graphic.scale_x')
local scale_y_attr = luatexbase.new_attribute('relatex.graphic.scale_y')
local scale_stack = {}

local function set_scale(sx, sy)
  tex.setattribute(scale_x_attr, sx and sx > 0 and sx ~= 1000000 and sx or -0x7FFFFFFF)
  tex.setattribute(scale_y_attr, sy and sy > 0 and sy ~= 1000000 and sy or -0x7FFFFFFF)
end

function M.enum_begin()
  scale_stack = {}
  set_scale(nil, nil)
end

local function propagate_scale(head, sx, sy)
  local hlist = node.id('hlist')
  local vlist = node.id('vlist')
  local rule = node.id('rule')
  for n in node.traverse(head) do
    local nx = node.has_attribute(n, scale_x_attr)
    local ny = node.has_attribute(n, scale_y_attr)
    local eff_x = (nx and nx > 0) and nx or sx
    local eff_y = (ny and ny > 0) and ny or sy
    if n.id == rule and eff_x and eff_y then
      node.set_attribute(n, scale_x_attr, eff_x)
      node.set_attribute(n, scale_y_attr, eff_y)
    elseif n.id == hlist or n.id == vlist then
      propagate_scale(n.head, eff_x, eff_y)
    end
  end
end

function M.enum_end(register)
  if register and tex.box[register] then
    propagate_scale(tex.box[register].head, nil, nil)
  end
  scale_stack = {}
  set_scale(nil, nil)
end

function M.scope_push()
  scale_stack[#scale_stack + 1] = {tex.getattribute(scale_x_attr), tex.getattribute(scale_y_attr)}
end

function M.scope_pop()
  local saved = table.remove(scale_stack)
  if saved then set_scale(saved[1], saved[2]) else set_scale(nil, nil) end
end

function M.transform(a, b, c, d)
  if not (b == 0 and c == 0) then return end
  local cur_x = tex.getattribute(scale_x_attr)
  local cur_y = tex.getattribute(scale_y_attr)
  local sx = (cur_x and cur_x > 0 and cur_x / 1000000 or 1) * a
  local sy = (cur_y and cur_y > 0 and cur_y / 1000000 or 1) * d
  set_scale(math.floor(sx * 1000000 + 0.5), math.floor(sy * 1000000 + 0.5))
end

return M
