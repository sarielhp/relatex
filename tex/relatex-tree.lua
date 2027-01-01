-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- PROTOTYPE (branch arch/step-C, plans/architecture-plan-merged-2026-11-24.md step C): the print tree's entity ids.
-- Two attributes, read by the glyph map (box_entity, scope_entity columns):
--   relatex.box_entity: group-scoped (local assignments), the innermost box container: float, caption, table, row,
--     cell, minipage, framed, note body, note mark, display, formula (and math that is no formula), formula line,
--     heading title, item label, picture, listing. A container with an end hook restores the attribute when it ends
--     in the group it began in; otherwise the group's end restores it.
--   relatex.scope_entity: sequential (global assignments): section, list, item, theorem, proof, longtable part.
-- Each container writes one typed record (kind "entity", to the tree file: see write): {id, type, class ("box" or
-- "scope"), parent (the box entity in force when it opened), scope_parent (the scope entity in force), info (type-specific)}. Ids are given in
-- opening order; a record is written when its container opens, except a math list (written when TeX has read it,
-- with the formula it became), a longtable part (its type is known at its end) and a row (with its first cell).
-- relatex.serial: every glyph gets a serial when it is first packed (pre_linebreak_filter, hpack_filter,
-- post_mlist_to_hlist_filter); a copied list (\usebox, a longtable's repeated head) copies the serial, so the
-- glyph map numbers the shipped copies of one serial (copy column). Attributes change no printed node.
local M = {}
local box_attr = luatexbase.new_attribute('relatex.box_entity')
local scope_attr = luatexbase.new_attribute('relatex.scope_entity')
local serial_attr = luatexbase.new_attribute('relatex.serial')
local UNSET = -0x7FFFFFFF
local emit
local total, serial = 0, 0
local box_frames, scope_frames = {}, {}
-- Records made before the writer started (front matter typeset in begin-document hooks).
local waiting = {}
local rows = {}
-- Box parent and type per box entity (adopt, mark_line, math).
local parent_of, kind_of = {}, {}
local page_saved = {}
local GLYPH, HLIST, VLIST, DISC = node.id('glyph'), node.id('hlist'), node.id('vlist'), node.id('disc')
local UNSET_NODE = node.id('unset')

local function current(attr)
  local value = tex.getattribute(attr)
  return (value and value > 0) and value or 0
end

-- The records go to a file of their own beside the stream (RELATEX_STREAM .. '.tree.jsonl', as the glyph map's
-- '.glyphs.jsonl'), numbered by their own consecutive seq: the stream keeps every record and seq it had without the
-- tree, so nothing that reads the stream or keys by a record's seq (provenance inspection keys) moves.
local function write(payload)
  if emit then emit(payload) else waiting[#waiting + 1] = payload end
end

-- The scope each entity opened in (an entity placed at shipout takes its parent's: open_line, placed formulas).
local scope_of = {}
local function record(id, kind, class, parent, scope_parent, info)
  scope_of[id] = scope_parent
  write({id = id, type = kind, class = class, parent = parent, scope_parent = scope_parent,
    info = (info and next(info)) and info or nil})
end

local output
local records, by_id = {}, {}
function M.start()
  local stream = os.getenv('RELATEX_STREAM')
  if not stream then return end
  output = assert(io.open(stream .. '.tree.jsonl', 'w'))
  local sequence = 0
  emit = function(payload)
    sequence = sequence + 1
    payload.seq, payload.kind = sequence, 'entity'
    records[#records + 1] = payload
    if payload.id then by_id[payload.id] = payload end
  end
  for _, payload in ipairs(waiting) do emit(payload) end
  waiting = {}
end

-- Entities that exist only because role marks are on (a front-matter tap, a role scope) take ids from a separate range
-- above every ordinary id, so the ordinary ids, and the records that carry them, are identical with marks on or off.
local MARK_BASE = 1 << 30
local mark_kinds = {front_matter = true, role = true}
local mark_total = 0
local mark_depth = 0

-- While role-mark-only code typesets (the typed-text scratch box), every entity it opens is mark-only.
function M.mark_only(on) mark_depth = math.max(mark_depth + (on and 1 or -1), 0) end

local function new_id(kind, parent)
  local id
  if mark_depth > 0 or mark_kinds[kind] then
    mark_total = mark_total + 1
    id = MARK_BASE + mark_total
  else
    total = total + 1
    id = total
  end
  parent_of[id], kind_of[id] = parent, kind
  return id
end

-- Math lists: the primitive \everymath and \everydisplay (\ltd@tree@mathopen, relatex-external.sty; no package can
-- clear it) give each list its entity as TeX opens it, so whatever opens inside (a picture in a display, an array cell, \text{} with a minipage) has it as parent, and
-- every noad carries it. TeX keeps the math group open through pre_mlist_to_hlist_filter, where the external math
-- callback decides whether the list is a formula (begin_formula binds it, M.open_box) or not (an equation number,
-- a URL's math, a QED mark, layout-only math, a probe's scratch box): the record is written then, as type formula or
-- math. A display math list outside a recorded display (\[...\], $$...$$) opens a display entity around it.
local math_frames = {}
local MATH_MODE
local function math_mode()
  if not MATH_MODE then
    for value, name in pairs(tex.getmodevalues()) do if name == 'math' then MATH_MODE = value end end
  end
  return MATH_MODE
end
-- Formulas recorded without a math-shift entity (a list opened before the opener was installed, or a primitive
-- \everymath a document replaced): info.late, adopt.
local late = {}

function M.math_open()
  local top = tex.nest.top
  if math.abs(top.mode) ~= math_mode() then return end
  local display = top.mode > 0
  if display and kind_of[current(box_attr)] ~= 'display' then
    local outer = new_id('display', current(box_attr))
    record(outer, 'display', 'box', parent_of[outer], current(scope_attr), {source = 'math_shift'})
    tex.setattribute(box_attr, outer)
  end
  local id = new_id('math', current(box_attr))
  math_frames[#math_frames + 1] = {id = id, ptr = tex.nest.ptr, scope = current(scope_attr),
    display = display or nil}
  tex.setattribute(box_attr, id)
end

-- The math frame TeX is converting now (pre_mlist_to_hlist: the list's nest level is already popped), or nil.
-- Frames deeper than it never reached the callback and are dropped.
local function closing_frame()
  local depth = tex.nest.ptr + 1
  while #math_frames > 0 and math_frames[#math_frames].ptr > depth do
    local stale = table.remove(math_frames)
    record(stale.id, 'math', 'box', parent_of[stale.id], stale.scope, {display = stale.display, unread = true})
  end
  local frame = math_frames[#math_frames]
  if frame and frame.ptr == depth then return frame end
end

-- After the external math callback: a list it made no formula is recorded as math.
local function math_close()
  local frame = closing_frame()
  if not frame then return true end
  table.remove(math_frames)
  if not frame.bound then
    record(frame.id, 'math', 'box', parent_of[frame.id], frame.scope, {display = frame.display})
  end
  return true
end

function M.install_math()
  luatexbase.add_to_callback('pre_mlist_to_hlist_filter', math_close, 'relatex.tree.math')
  luatexbase.declare_callback_rule('pre_mlist_to_hlist_filter', 'relatex.external.math', 'before', 'relatex.tree.math')
end

-- A formula the math callback binds to the list it is converting: the list's math entity becomes the formula.
local function bind_formula(info)
  local frame = closing_frame()
  if not frame or frame.bound then return nil end
  frame.bound = true
  kind_of[frame.id] = 'formula'
  if frame.display then info.display = true end
  record(frame.id, 'formula', 'box', parent_of[frame.id], frame.scope, info)
  box_frames[#box_frames + 1] = {id = frame.id, kind = 'formula', prior = tex.getattribute(box_attr) or UNSET,
    level = tex.currentgrouplevel}
  return frame.id
end

-- Box containers: a local assignment, so the attribute ends with the TeX group even without an end hook.
-- PLACED: a formula placed by the collector after the fact (an alignment row read at shipout), never a math list.
function M.open_box(kind, info, parent, placed)
  if kind == 'formula' and not placed then
    local bound = bind_formula(info or {})
    if bound then return bound end
    info = info or {}
    info.late = true
  end
  local chosen = parent or current(box_attr)
  -- A note body TeX typesets for a call inside a formula (\footnote in a display) is an insert
  -- shipped at the page foot, not formula content (decision 200: membership is the nearest note
  -- container): an inline formula in the body is no part of the call's formula, so the note's
  -- parent is the nearest box in force that is no formula or math list (in a display, the display box).
  if kind == 'note' and not parent then
    while chosen and chosen > 0 and (kind_of[chosen] == 'formula' or kind_of[chosen] == 'math') do
      chosen = parent_of[chosen] or 0
    end
  end
  local id = new_id(kind, chosen)
  if kind == 'formula' and not placed then late[id] = true end
  box_frames[#box_frames + 1] = {id = id, kind = kind, prior = tex.getattribute(box_attr) or UNSET,
    level = tex.currentgrouplevel}
  local scope = placed and scope_of[parent_of[id]] or current(scope_attr)
  record(id, kind, 'box', parent_of[id], scope, info)
  tex.setattribute(box_attr, id)
  return id
end

function M.flush()
  while #math_frames > 0 do
    local stale = table.remove(math_frames)
    record(stale.id, 'math', 'box', parent_of[stale.id], stale.scope, {display = stale.display, unread = true})
  end
  if output then
    for _, payload in ipairs(records) do
      output:write(utilities.json.tostring(payload), '\n')
    end
    records = {}
    output:flush()
  end
end

-- A line of a display (a row of align, gather, eqnarray; a line of multline): an entity without attribute
-- of its own under its formula; the glyphs the formula's capture claims on that line carry it (mark_line).
function M.open_line(formula, info)
  local id = new_id('line', formula)
  record(id, 'line', 'box', formula, scope_of[formula] or current(scope_attr), info)
  return id
end

-- Only a node of the line's own formula, a composed cell formula or math, its display or no box moves to the line: a
-- container set in the row (a minipage in \text{}, a picture) keeps its glyphs.
local line_kinds = {formula = true, display = true, math = true}
function M.mark_line(n, id)
  local value = node.has_attribute(n, box_attr)
  local owner = (value and value > 0) and value or 0
  if owner == 0 or line_kinds[kind_of[owner]] then node.set_attribute(n, box_attr, id) end
end

-- The display entity of a structural context (equation_begin), so formulas placed at shipout find it.
local displays = {}
function M.set_display(context, id) displays[context] = id end
function M.display_of(context) return displays[context] end

-- Re-enters a box entity already recorded (the next page's lines of a broken formula): no new record.
function M.reopen_box(id, kind)
  box_frames[#box_frames + 1] = {id = id, kind = kind, prior = tex.getattribute(box_attr) or UNSET,
    level = tex.currentgrouplevel}
  tex.setattribute(box_attr, id)
end

-- Closes the innermost open box of KIND (frames of other kinds above it were group-only and have ended).
-- RESTORE: the value the attribute takes after it (default: the value before the box opened).
function M.close_box(kind, restore)
  for index = #box_frames, 1, -1 do
    local frame = box_frames[index]
    if frame.kind == kind then
      for _ = #box_frames, index, -1 do table.remove(box_frames) end
      if frame.level == tex.currentgrouplevel then tex.setattribute(box_attr, restore or frame.prior) end
      return frame.id
    end
  end
end

-- The innermost ordinary box container: a mark-only entity (a front-matter tap) is skipped, so the stream's records never
-- name it and read the same with marks on or off.
function M.current_box()
  local id = current(box_attr)
  while id > 0 and mark_kinds[kind_of[id]] do id = parent_of[id] or 0 end
  return id
end

-- A heading's title (number and title as the heading prints them): a box entity under its section, keyed by the
-- heading's context, recorded as it opens. A run-in or beamer title is set later (with the next paragraph, by the
-- frame's title template), maybe again (overlays): the same entity is re-entered, never a second one.
local titles = {}
function M.open_title(context, section)
  local known = titles[context]
  if known then
    M.reopen_box(known, 'heading_title')
    return known
  end
  local id = M.open_box('heading_title', {context = context, section = section})
  titles[context] = id
  return id
end
function M.close_title() return M.close_box('heading_title') end

-- A formula recorded without a math-shift entity (late): the math capture hands each of its nodes here, and a node
-- still carrying the formula's parent box joins it.
function M.adopt(n, id)
  local parent = parent_of[id]
  if not parent or not late[id] then return end
  local value = node.has_attribute(n, box_attr)
  if (value and value > 0 and value or 0) == parent then node.set_attribute(n, box_attr, id) end
end

-- An item's label: the first box \@item packs at its own group level (\sbox\@tempboxa{\makelabel{...}}; armed by
-- ltd.item_label_begin), or an inline list's label (enumitem's \enit@boxitem and \enit@noboxitem, which set
-- \mbox{\makelabel{...}}: relatex-external.sty). Only that box is stamped, every glyph in it, nested boxes and formulas
-- included (the glyph map's formula column still names the formula); its box parent is the one in force when \@item
-- began, its scope the one in force when the box is packed (the item's: \@item's hooks open it after arming). A label box without a glyph (a trivlist's empty \item) is no entity. \@item's later boxes
-- (\hbox to\labelwidth, \@labels) re-pack the same glyphs and are not labels.
local function glyphs_of(head)
  local d, found = node.direct, {}
  local function walk(list)
    for n, kind in d.traverse(list) do
      if kind == GLYPH then
        found[#found + 1] = n
      elseif kind == HLIST or kind == VLIST then
        local inner = d.getlist(n)
        if inner then walk(inner) end
      elseif kind == DISC then
        local pre, post, replace = d.getdisc(n)
        if pre then walk(pre) end
        if post then walk(post) end
        if replace then walk(replace) end
      end
    end
  end
  if head then walk(d.todirect(head)) end
  return found
end

-- Only the glyphs made in the scope in force are the label's: a box that holds none of them (a theorem head amsthm
-- packs only when the list's first \item takes it, an outer item's label a theorem's \item packs again) is not the
-- label and leaves the arm armed (false); a box without glyphs still takes it (nil).
function M.label(head, armed)
  local found = glyphs_of(head)
  if #found == 0 then return nil end
  local scope, own = current(scope_attr), {}
  for _, n in ipairs(found) do
    local value = node.direct.get_attribute(n, scope_attr)
    if ((value and value > 0) and value or 0) == scope then own[#own + 1] = n end
  end
  if #own == 0 then return false end
  local id = new_id('label', armed.box)
  record(id, 'label', 'box', armed.box, scope, armed.info)
  for _, n in ipairs(own) do node.direct.set_attribute(n, box_attr, id) end
  return id
end

-- The armed label: {level, box, info}; it fires on the next hbox packed at LEVEL and is dropped when that level
-- ends first.
local pending_label
function M.arm_label(info)
  pending_label = {level = tex.currentgrouplevel, box = current(box_attr), info = info}
end
function M.inline_item() M.arm_label({inline = true}) end

-- Scopes: global assignments, closed explicitly.
function M.open_scope(kind, info, deferred)
  local id = new_id(kind, current(box_attr))
  local frame = {id = id, kind = kind, prior = tex.getattribute(scope_attr) or UNSET, info = info,
    parent = current(box_attr), scope_parent = current(scope_attr)}
  scope_frames[#scope_frames + 1] = frame
  if not deferred then record(id, kind, 'scope', frame.parent, frame.scope_parent, info) end
  frame.deferred = deferred
  tex.setattribute('global', scope_attr, id)
  return id
end

local function pop_scope(index, kind)
  local frame = scope_frames[index]
  for _ = #scope_frames, index, -1 do table.remove(scope_frames) end
  if frame.deferred then record(frame.id, kind or frame.kind, 'scope', frame.parent, frame.scope_parent, frame.info) end
  tex.setattribute('global', scope_attr, frame.prior)
  return frame
end

function M.close_scope(kind, final_kind)
  for index = #scope_frames, 1, -1 do
    if scope_frames[index].kind == kind then return pop_scope(index, final_kind).id end
  end
end

-- A section closes every scope opened since a section of a lower level (a higher one in the outline).
function M.open_section(level, info)
  for index = #scope_frames, 1, -1 do
    local frame = scope_frames[index]
    if frame.kind == 'section' and frame.level < level then break end
    pop_scope(index)
  end
  local id = M.open_scope('section', info)
  scope_frames[#scope_frames].level = level
  return id
end

-- longtable: the rows up to \endfirsthead, \endhead, \endfoot, \endlastfoot form one part each; the rest is
-- the body. A part's type is known at its end, so its record is written then.
local lt_parts = {['LT@firsthead'] = 'longtable_firsthead', ['LT@head'] = 'longtable_head',
  ['LT@foot'] = 'longtable_foot', ['LT@lastfoot'] = 'longtable_lastfoot'}
-- The parts closed so far, as a table's sections are named: what a line of the table belongs to (decision 239).
local lt_roles = {longtable_firsthead = 'first_head', longtable_head = 'repeat_head',
  longtable_foot = 'repeat_foot', longtable_lastfoot = 'last_foot'}
local part_role = {}
function M.table_part(n) return part_role[node.has_attribute(n, scope_attr) or 0] end
function M.longtable_begin() M.open_scope('longtable_part', nil, true) end
function M.longtable_part(register)
  local kind = lt_parts[(register or ''):gsub('^\\', '')]
  if not kind then return end
  local closed = M.close_scope('longtable_part', kind)
  if closed then
    part_role[closed] = lt_roles[kind]
    M.open_scope('longtable_part', nil, true)
  end
end
function M.longtable_end() M.close_scope('longtable_part', 'longtable_body') end

-- A row: a box entity recorded at its first cell. Its glyphs are what the row sets outside its cells' hooks (a
-- column's @{...} text, before or after the cell): they carry the table's entity until the row is packed
-- (hpack_filter, group fin_row), where they move to the row (restamp_row). \noalign material is packed by no row
-- and stays the table's.
local open_rows = {}
function M.open_cell(table_id, row, column, info)
  local table_entity = current(box_attr)
  local key = table_id .. ':' .. row
  local row_id = rows[key]
  if not row_id then
    row_id = new_id('row', table_entity)
    rows[key] = row_id
    record(row_id, 'row', 'box', table_entity, current(scope_attr), {table = table_id, row = row})
  end
  open_rows[table_entity] = row_id
  info = info or {}
  info.row, info.column, info.table = row, column, table_id
  return M.open_box('cell', info, row_id)
end

-- A \noalign box captured at shipout or in a longtable section box (relatex-rich-tables.lua):
-- opens a row and cell under its table entity, stamps its own glyphs, and reparents any inner
-- entity (such as an inline formula) that opened directly under the table entity.
local non_noalign_kinds = {table = true, note = true, note_mark = true, float = true, furniture = true, cell = true, row = true}
function M.is_table_noalign(n)
  local b = node.has_attribute(n, box_attr)
  local steps = 0
  while b and b > 0 do
    local k = kind_of[b]
    if k == 'table' then return true end
    if non_noalign_kinds[k] then return false end
    b = parent_of[b]
    steps = steps + 1
    if steps > total then return false end
  end
  return false
end

function M.noalign_cell(n, table_id, row, info)
  local table_entity = node.has_attribute(n, box_attr)
  local steps = 0
  while table_entity and table_entity > 0 and kind_of[table_entity] ~= 'table' do
    if non_noalign_kinds[kind_of[table_entity]] then return nil end
    table_entity = parent_of[table_entity]
    steps = steps + 1
    if steps > total then return nil end
  end
  if not (table_entity and table_entity > 0) then return nil end
  local scope = node.has_attribute(n, scope_attr)
  scope = (scope and scope > 0) and scope or (scope_of[table_entity] or 0)
  local row_id = new_id('row', table_entity)
  record(row_id, 'row', 'box', table_entity, scope, {table = table_id, row = row})
  info = info or {}
  info.row, info.column, info.table = row, 1, table_id
  local cell_id = new_id('cell', row_id)
  record(cell_id, 'cell', 'box', row_id, scope, info)
  local d = node.direct
  local reparented = {}
  local function adopt_entity(e)
    if not e or e <= 0 or e == table_entity or e == row_id or e == cell_id then return end
    local cur = e
    local depth = 0
    while cur and cur > 0 and cur ~= cell_id and cur ~= row_id and parent_of[cur] ~= table_entity do
      cur = parent_of[cur]
      depth = depth + 1
      if depth > total then return end
    end
    if not cur or cur <= 0 or cur == cell_id or cur == row_id or parent_of[cur] ~= table_entity then return end
    if not non_noalign_kinds[kind_of[cur]] and not reparented[cur] then
      reparented[cur] = true
      parent_of[cur] = cell_id
      local rec = by_id[cur]
      if rec then rec.parent = cell_id end
    end
  end
  local function stamp_box(list)
    for item, kind in d.traverse(list) do
      local b = d.has_attribute(item, box_attr)
      if b == table_entity or not b or b <= 0 then
        if kind == GLYPH then d.set_attribute(item, box_attr, cell_id) end
      elseif kind == GLYPH then
        adopt_entity(b)
      end
      if kind == HLIST or kind == VLIST then
        local inner = d.getlist(item)
        if inner and (not b or b <= 0 or b == table_entity or not non_noalign_kinds[kind_of[b]]) then stamp_box(inner) end
      elseif kind == DISC then
        local pre, post, replace = d.getdisc(item)
        if pre then stamp_box(pre) end
        if post then stamp_box(post) end
        if replace then stamp_box(replace) end
      end
    end
  end
  local dn = d.todirect(n)
  local nb = d.has_attribute(dn, box_attr)
  if nb and nb > 0 and nb ~= table_entity then adopt_entity(nb) end
  local head = d.getlist(dn)
  if head then stamp_box(head) end
  return cell_id
end

local function restamp_row(head)
  local table_entity = current(box_attr)
  local row_id = open_rows[table_entity]
  if not row_id then return end
  open_rows[table_entity] = nil
  local d = node.direct
  local function walk(list)
    for n, id in d.traverse(list) do
      if id == GLYPH then
        if d.has_attribute(n, box_attr) == table_entity then d.set_attribute(n, box_attr, row_id) end
      elseif id == HLIST or id == VLIST or id == UNSET_NODE then
        -- An unset node's list is read by field (getlist answers nil for it).
        local inner = id == UNSET_NODE and d.getfield(n, 'head') or d.getlist(n)
        if inner then walk(inner) end
      elseif id == DISC then
        local pre, post, replace = d.getdisc(n)
        if pre then walk(pre) end
        if post then walk(post) end
        if replace then walk(replace) end
      end
    end
  end
  walk(d.todirect(head))
end

-- The output routine sets running heads and page furniture: they belong to no entity.
-- Their glyphs carry one box entity of type furniture (recorded once, at the first page), so page decoration is
-- declared, not unowned.
local furniture
function M.page_begin()
  page_saved[#page_saved + 1] = {tex.getattribute(box_attr) or UNSET, tex.getattribute(scope_attr) or UNSET}
  if not furniture then
    furniture = new_id('furniture', 0)
    record(furniture, 'furniture', 'box', 0, 0, nil)
  end
  tex.setattribute(box_attr, furniture)
  tex.setattribute(scope_attr, UNSET)
end
function M.page_end()
  local saved = table.remove(page_saved)
  if not saved then return end
  tex.setattribute(box_attr, saved[1])
  tex.setattribute(scope_attr, saved[2])
end

-- Serials: the first packing of a glyph numbers it; copies keep the number. A packed box's inner boxes were stamped
-- when they were packed, so packing walks its own level and discretionaries only (DEEP: a math list's boxes, which
-- mlist_to_hlist packs without the callback); a glyph missed is counted per page as unstamped.
local function stamp(head, groupcode, deep)
  local d = node.direct
  local function walk(list)
    for n, id in d.traverse(list) do
      if id == GLYPH then
        if not d.has_attribute(n, serial_attr) then
          serial = serial + 1
          d.set_attribute(n, serial_attr, serial)
        end
      elseif deep and (id == HLIST or id == VLIST) then
        local inner = d.getlist(n)
        if inner then walk(inner) end
      elseif id == DISC then
        local pre, post, replace = d.getdisc(n)
        if pre then walk(pre) end
        if post then walk(post) end
        if replace then walk(replace) end
      end
    end
  end
  if head then
    walk(d.todirect(head))
    if groupcode == 'fin_row' then restamp_row(head) end
    if pending_label then
      local level = tex.currentgrouplevel
      if level < pending_label.level then
        pending_label = nil
      elseif groupcode == 'hbox' and level == pending_label.level then
        if M.label(head, pending_label) ~= false then pending_label = nil end
      end
    end
  end
  return true
end

function M.install()
  luatexbase.add_to_callback('pre_linebreak_filter', stamp, 'relatex.tree.serial')
  luatexbase.add_to_callback('hpack_filter', stamp, 'relatex.tree.serial')
  luatexbase.add_to_callback('post_mlist_to_hlist_filter', function(head) return stamp(head, nil, true) end,
    'relatex.tree.serial')
end

M.serial_attr = serial_attr
return M
