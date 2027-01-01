-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- The Lua part of relatex-area-code.sty: the code contexts of the environments that set the author's lines as typed, and
-- the spaces and blank lines of those lines.
local C = {}

local glyph_id, glue_id = node.id('glyph'), node.id('glue')
local hlist_id, vlist_id, rule_id, disc_id = node.id('hlist'), node.id('vlist'), node.id('rule'), node.id('disc')
local owner_attribute = luatexbase.attributes['relatex.flow.owner']
local slot_attribute = luatexbase.attributes['relatex.flow.slot']
local decoration_attribute = luatexbase.attributes['relatex.page_decoration']
-- 1 on what \FancyVerbFormatLine sets: a line's code, beside its number and its frame.
local code_attribute = luatexbase.new_attribute('relatex.code')

local spaces_of = {}
local function space_of(id)
  if not spaces_of[id] then
    local f = font.getfont(id)
    local parameters = (font.getparameters and font.getparameters(id)) or (f and f.parameters)
    spaces_of[id] = parameters and parameters.space or 0
  end
  return spaces_of[id]
end

-- The spaces before each flow item of a line: { {slot, count}, ... }, the owner of its items, the slot its code starts at, and
-- whether it prints. TeX obeys the author's spaces: each is a glue of the font's space (also where \textbf sets the last one
-- again as a skip): of the letter behind it, of the one before it, or, beside a formula, of the font the code is set in.
-- The glue of a list's label is no space. A box without width that holds no code is a line's number: with BOXES the attribute
-- tells the code, else the number stands before it.
local function read_line(head, code_font, boxes)
  local found, pending, last, owner, start, prints = {}, {}, nil, nil, nil, false
  local function typed(id)
    local count = 0
    for _, width in ipairs(pending) do
      if width == space_of(id) or (last and width == space_of(last)) or width == space_of(code_font) then count = count + 1 end
    end
    return count
  end
  local function walk(list, flat)
    for n in node.traverse(list) do
      if n.id == glue_id then
        if n.width > 0 then pending[#pending + 1] = n.width end
      elseif n.id == glyph_id then
        local count, slot = typed(n.font), node.has_attribute(n, slot_attribute)
        local number = flat and not (boxes and node.has_attribute(n, code_attribute))
        prints, owner = true, owner or node.has_attribute(n, owner_attribute)
        if slot and node.has_attribute(n, owner_attribute) == owner then
          if not number then start = start or slot end
          if count > 0 and not number then found[#found + 1] = {slot, count} end
        end
        pending, last = {}, n.font
      elseif n.id == disc_id then walk(n.replace, flat) -- a hyphen before a letter: TeX may break the line there
      elseif n.id == rule_id then prints = prints or n.width > 0
      elseif (n.id == hlist_id or n.id == vlist_id) and n.head then
        local empty = n.width == 0 and (boxes or not start)
        walk(n.head, flat or empty)
        if empty then pending = {} end
      end
    end
  end
  walk(head, false)
  return found, owner, start or 1, prints
end

function C.install(M)
  -- One code context is open at a time, and either end closes it: the end of its environment, or numbers beside its lines.
  local open, entity, blank, code_font, around = false, nil, nil, nil, nil
  local box_attribute
  -- A package that sets each line in a box: the group level of the box being set, and the number its line has in the source.
  local boxes, box_level, line_number, printed_line = false, nil, nil, nil

  function M.code_begin()
    box_attribute = box_attribute or luatexbase.attributes['relatex.box_entity'] -- made when the first box is recorded
    open, around = true, tex.getattribute(box_attribute)
    M.enter('code')
    entity, blank, code_font = M.kernel_api.context_id(), nil, font.current()
    boxes, box_level, printed_line = false, nil, nil
  end

  function M.code_end()
    if not open then return end
    open = false
    M.leave('code')
  end

  -- Numbers stand beside the lines from here on, in a group inside the listing's: what this group sets is outside the listing.
  -- (fvextra breaks a long line with lineno's numbers, which print its break signs: those lines stay code.)
  function M.code_numbered()
    if not open or boxes then return end
    M.code_end()
    tex.setattribute(box_attribute, around)
  end

  -- Code whose lines stand in boxes, beside numbers and frames: its columns are the width of a letter, in a face where i, m and
  -- the space are of one width.
  function M.code_boxes(narrow, wide)
    if not open then return end
    boxes = true
    local width = space_of(code_font)
    if not M.kernel_api.active() or narrow ~= wide or narrow ~= width or width <= 0 then return end
    M.kernel_api.emit('listing', {type = 'columns', entity = M.tree.current_box(), width_sp = width})
  end

  -- Called inside the box of a line, before its code and behind it: NUMBER is the line's in the source, blank lines included.
  function M.code_line(number)
    if not open then return end
    box_level, line_number = tex.currentgrouplevel, number
    tex.setattribute(code_attribute, 1)
  end

  function M.code_line_end()
    tex.setattribute(code_attribute, -0x7FFFFFFF)
  end

  local function record(head)
    if (tex.getattribute(decoration_attribute) or 0) > 0 then return end -- the head or foot of a page the code goes over
    local spaces, owner, start, prints = read_line(head, code_font, boxes)
    if boxes then
      blank = printed_line and line_number - printed_line - 1
      if prints then printed_line = line_number end
    end
    if owner then
      M.kernel_api.emit('listing', {type = 'line', owner = owner, start = start, spaces = #spaces > 0 and spaces or nil, blank = blank or 0})
      blank = 0
    elseif not prints and blank then blank = blank + 1 end
  end

  -- Each line is a paragraph, or the box it stands in is read as one: its record names its spaces and how many blank lines stand
  -- between it and the line before.
  local capture = M.flow.capture
  function M.flow.capture(head, group, context, role, ...)
    local boxed = open and boxes and box_level == tex.currentgrouplevel + 1
    if boxed then group, box_level = 'paragraph', nil end
    -- The hyphen TeX breaks a typed line at is no break mark of the listings package, which code_break reads (slides/0013).
    local code_break = M.flow.code_break
    if open and context == entity then M.flow.code_break = nil end
    capture(head, group, context, role, ...)
    M.flow.code_break = code_break
    if not open or group ~= 'paragraph' or context ~= entity or boxes ~= boxed or not M.kernel_api.active() then return end
    record(head)
  end
end

return C
