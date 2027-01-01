-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Modern array execution hooks provide cells/spans; native nodes prove placement.
local M = {}
-- font.getfont has no table for many classic TFM fonts (mathbbol, cancel, picture-mode line
-- fonts, Omega encodings); getcopy reads TeX's own record. Never assert: a missing face only
-- leaves that glyph's face unknown.
local faces = {}
local function face_of(id)
  local face = faces[id]
  if face == nil then
    face = font.getfont(id) or (font.getcopy and font.getcopy(id)) or false
    faces[id] = face
  end
  return face or nil
end
local decoder = require('relatex-glyphs')
local virtual_font = require('relatex-virtual-font')
local cell_attr = luatexbase.new_attribute('relatex.table.cell')
local table_attr, contexts, emit
local cells, serial, stack = {}, 0, {}
local last_cells, sections_seen, noalign_cells, preamble_emitted = {}, {}, {}, {}
-- The cell boxes of the rows matched on the page being captured, each to its rich cell.
local cell_boxes = {}
-- The boxes of a tabularray row's vertical rules (drawn over the row after its cells), on the page being captured:
-- table decorations, as the rules between its rows are, not paint of the row.
local rule_boxes = {}
local core_stack = {}
local page_stack = {}
local effective_glue
-- 2pt: a painted rectangle thicker than this in both directions is an area fill, not a rule.
local fill_thickness = 131072
local hlist, vlist, glyph, rule, disc = node.id('hlist'), node.id('vlist'), node.id('glyph'), node.id('rule'), node.id('disc')
local math_node = node.id('math')
local alignment, cell
for key, name in pairs(node.subtypes(hlist)) do
  if name == 'alignment' then alignment = key elseif name == 'cell' then cell = key end
end
function M.configure(attribute, catalog) table_attr, contexts = attribute, catalog end
function M.start(writer) emit = writer end
-- The array package numbers the cells its tbl/cell/begin hook reports with two
-- global counters saved for an enclosing table in a single local slot when a table
-- begins and restored when it ends. A tabular nested in a cell overwrites that slot
-- (and its endarray's trailing \cr rows run it again, deferred to the enclosing
-- cell's packing), so the enclosing table's following cells arrive at corrupted
-- coordinates: papers6/1470's cell after the first nested tabular reads row 8,
-- column 1 where row 2, column 2 was set, and its body rows are then refused as
-- unmatched. From the first nested table on, this collector numbers that table's
-- cells itself, from the cells it declared before the nesting (M.begin_cell): the
-- expected next coordinates advance by each declared cell's span and wrap at the
-- preamble's column count when it is known exactly (see preamble_columns).
-- A following cell whose arguments agree with the expectation is adopted as
-- given. A new row (the array package's tbl/row/init event, M.row_init, at the
-- row's \cr) starts at column 1 of the row after the last declared cell
-- whenever it arrives after the counters were corrupted: a row ends where TeX
-- says it does, even a short row ending in a nested cell in any column (the
-- row's last expected column in papers6/1470's five-of-six body rows is not
-- the only short-row end there is). A nested table's own deferred row events
-- run under its own context, never here, and mid-row a beginning row is not
-- consulted.
-- Counting a preamble exactly: only the array package's own column letters and
-- forms are counted here; anything else (a \newcolumntype letter, a macro, an
-- optional argument) bails to nil rather than guessing, and the caller falls
-- back to array's own column count or to the widest span declared so far.
local function braced_at(s, i)
  if s:sub(i, i) ~= '{' then return nil end
  local depth, j = 0, i
  while j <= #s do
    local ch = s:sub(j, j)
    if ch == '\\' then j = j + 2
    elseif ch == '{' then depth, j = depth + 1, j + 1
    elseif ch == '}' then
      depth = depth - 1
      if depth == 0 then return s:sub(i + 1, j - 1), j + 1 end
      j = j + 1
    else j = j + 1 end
  end
  return nil
end
local function skip_spaces(s, i)
  while i <= #s and s:sub(i, i):match('%s') do i = i + 1 end
  return i
end
local column_braced_args = {p = 1, m = 1, b = 1, w = 2, W = 2}
local plain_columns = {l = true, c = true, r = true, X = true}
local parse_sequence
local function parse_one_column(s, i)
  while true do
    i = skip_spaces(s, i)
    local ch = s:sub(i, i)
    if ch == '@' or ch == '!' or ch == '>' or ch == '<' then
      local _, next_i = braced_at(s, skip_spaces(s, i + 1))
      if not next_i then return nil end
      i = next_i
    else break end
  end
  local ch = s:sub(i, i)
  if plain_columns[ch] then return 1, i + 1 end
  local arguments = column_braced_args[ch]
  if not arguments then return nil end
  for _ = 1, arguments do
    local _, next_i = braced_at(s, skip_spaces(s, i + 1))
    if not next_i then return nil end
    i = next_i
  end
  return 1, i
end
local function parse_repetition(s, i)
  i = skip_spaces(s, i + 1)
  local ch, count = s:sub(i, i), nil
  if ch == '{' then
    local number, next_i = braced_at(s, i)
    count = number and tonumber(number:match('^%s*(%d+)%s*$'))
    if not count then return nil end
    i = next_i
  elseif ch:match('%d') then
    local digits = s:sub(i):match('^%d+')
    count, i = tonumber(digits), i + #digits
  else return nil end
  i = skip_spaces(s, i)
  if i > #s then return nil end
  local columns, next_i
  if s:sub(i, i) == '{' then
    local spec
    spec, next_i = braced_at(s, i)
    if not spec then return nil end
    columns = parse_sequence(spec)
  else columns, next_i = parse_one_column(s, i) end
  if not columns then return nil end
  return count * columns, next_i
end
local function parse_element(s, i)
  local ch = s:sub(i, i)
  if ch == '|' or ch == ':' or ch == ';' then return 0, i + 1 end
  if ch == '*' then return parse_repetition(s, i) end
  return parse_one_column(s, i)
end
parse_sequence = function(s)
  local total, i = 0, 1
  while i <= #s do
    i = skip_spaces(s, i)
    if i <= #s then
      local columns, next_i = parse_element(s, i)
      if not columns then return nil end
      total, i = total + columns, next_i
    end
  end
  return total > 0 and total or nil
end
local function preamble_columns(preamble)
  if type(preamble) ~= 'string' or preamble == '' then return nil end
  return parse_sequence(preamble)
end
local function safe_table_dimen(name)
  local ok, v = pcall(function() return tex.dimen[name] end)
  if ok and type(v) == 'number' then return math.floor(v) end
  return nil
end
local function snapshot_rule_meta(context)
  if not context or context.rule_meta then return end
  local heavy = safe_table_dimen('heavyrulewidth')
  local light = safe_table_dimen('lightrulewidth')
  local cmid = safe_table_dimen('cmidrulewidth')
  local booktabs = nil
  if heavy ~= nil or light ~= nil or cmid ~= nil then
    booktabs = {heavy_rule_width_sp = heavy, light_rule_width_sp = light, cmidrule_width_sp = cmid}
  end
  context.rule_meta = {
    rule_width_sp = safe_table_dimen('arrayrulewidth'),
    double_rule_sep_sp = safe_table_dimen('doublerulesep'),
    booktabs_rules = booktabs
  }
end
local parse_vrules_into
local function parse_vrules_one(s, i, vrules)
  while true do
    i = skip_spaces(s, i)
    local ch = s:sub(i, i)
    if ch == '|' then
      vrules[#vrules] = vrules[#vrules] + 1
      i = i + 1
    elseif ch == ':' or ch == ';' then
      i = i + 1
    elseif ch == '@' or ch == '!' or ch == '>' or ch == '<' then
      local _, next_i = braced_at(s, skip_spaces(s, i + 1))
      if not next_i then return nil end
      i = next_i
    else break end
  end
  if i > #s then return i end
  local ch = s:sub(i, i)
  if plain_columns[ch] then
    vrules[#vrules + 1] = 0
    return i + 1
  end
  local arguments = column_braced_args[ch]
  if not arguments then return nil end
  for _ = 1, arguments do
    local _, next_i = braced_at(s, skip_spaces(s, i + 1))
    if not next_i then return nil end
    i = next_i
  end
  vrules[#vrules + 1] = 0
  return i
end
local function parse_vrules_rep(s, i, vrules)
  i = skip_spaces(s, i + 1)
  local ch, count = s:sub(i, i), nil
  if ch == '{' then
    local number, next_i = braced_at(s, i)
    count = number and tonumber(number:match('^%s*(%d+)%s*$'))
    if not count then return nil end
    i = next_i
  elseif ch:match('%d') then
    local digits = s:sub(i):match('^%d+')
    count, i = tonumber(digits), i + #digits
  else return nil end
  i = skip_spaces(s, i)
  if i > #s then return nil end
  if s:sub(i, i) == '{' then
    local spec, next_i = braced_at(s, i)
    if not spec then return nil end
    for _ = 1, count do
      if not parse_vrules_into(spec, vrules) then return nil end
    end
    return next_i
  end
  local next_i = nil
  for _ = 1, count do
    local after = parse_vrules_one(s, i, vrules)
    if not after then return nil end
    next_i = after
  end
  return next_i or i
end
parse_vrules_into = function(s, vrules)
  local i = 1
  while i <= #s do
    i = skip_spaces(s, i)
    if i > #s then break end
    local ch = s:sub(i, i)
    if ch == '*' then
      i = parse_vrules_rep(s, i, vrules)
    else
      i = parse_vrules_one(s, i, vrules)
    end
    if not i then return false end
  end
  return true
end
local function parse_preamble_vrules(preamble)
  if type(preamble) ~= 'string' or preamble == '' then return nil end
  local vrules = {0}
  if not parse_vrules_into(preamble, vrules) or #vrules < 2 then return nil end
  return vrules
end
local function mark_enclosing_cells_nested(table_id)
  local function mark(serial_id)
    local declaration = cells[serial_id]
    if declaration and declaration.table ~= table_id then
      local enclosing = contexts[declaration.table]
      if enclosing then enclosing.own_dirty = true end
    end
  end
  mark(tex.getattribute(cell_attr))
  for _, serial_id in ipairs(stack) do mark(serial_id) end
end
function M.row_init()
  if not (table_attr and contexts) then return end
  if M.in_cell() then return end
  local context = contexts[tex.getattribute(table_attr)]
  if context then context.own_row_events = true end
  if not (context and context.own_seeded and context.last_row) then return end
  if context.own_fresh_row then
    context.own_fresh_row = context.own_fresh_row + 1
  else
    context.own_fresh_row = context.last_row + 1
  end
end
-- tbl/row/init is registered in relatex-rich-tables.sty, like every other hook.
-- Array's own column count for the table now being seeded: the global its
-- \@array sets from its built preamble before the first cell. It is trusted
-- only on the modern (tbl/cell/begin) path, never for a core-counted table
-- (M.core_begin sets own_core), where that global is another table's stale
-- count or an outer table's.
local function array_columns()
  if not (token and token.get_macro) then return nil end
  local value = token.get_macro('g__tbl_table_cols_tl')
  local n = value and tonumber(value:match('%d+'))
  return n and n > 0 and n or nil
end
local function seed_own_columns(context)
  local columns = preamble_columns(context.preamble)
  if not columns and not context.own_core then columns = array_columns() end
  if not columns then
    columns = (context.core_columns or 0) > 0 and context.core_columns or nil
    context.own_fallback = true
  end
  context.own_columns = columns
end
-- The coordinates this collector declares for its next cell, and the expected
-- coordinates after it. A corrupted table (own_dirty) takes a fresh row
-- whenever tbl/row/init sent one, and otherwise its expected coordinates; a
-- clean table's arguments stand. The column count wraps a row only when it is
-- known, or in fallback (widest span declared) on the core path, which has no
-- tbl/row/init: a modern fallback table's rows end by that event instead.
local function own_coordinates(context, row, column, colspan)
  if not context.own_seeded then
    context.own_seeded = true
    seed_own_columns(context)
  end
  local fresh_row = context.own_fresh_row
  context.own_fresh_row = nil
  if fresh_row and context.own_dirty then
    row, column = fresh_row, 1
  elseif context.own_dirty and context.own_row
      and not ((row == context.own_row and column == context.own_column)
        or (not context.own_row_events and row == context.own_row + 1 and column == 1)) then
    row, column = context.own_row, context.own_column
  end
  local extent = column + colspan - 1
  if extent > (context.own_columns or 0) and (not context.own_dirty or context.own_fallback) then
    context.own_columns = extent
  end
  context.last_row = row
  local next_row, next_column = row, column + colspan
  if context.own_columns and next_column > context.own_columns
      and (context.own_core or not context.own_fallback) then
    next_row, next_column = row + 1, 1
  end
  context.own_row, context.own_column = next_row, next_column
  return row, column
end
function M.begin_cell(row, column, kind, colspan, padding)
  local id = tex.getattribute(table_attr)
  local context = contexts[id]
  if not context or not context.modern then return end
  snapshot_rule_meta(context)
  mark_enclosing_cells_nested(id)
  if not (context.tblr or context.young) then row, column = own_coordinates(context, row, column, colspan) end
  if context.raw_row ~= row then
    context.raw_row = row
    local assigned = math.max(row, (context.max_row or 0) + 1)
    context.mapped_row = assigned
    context.max_row = assigned
  end
  row = context.mapped_row
  serial = serial + 1
  local declaration = {id = serial, table = id, row = row, column = column, kind = kind,
    colspan = colspan, rowspan = 1, vertical_align = 'top', padding_sp = padding}
  cells[serial] = declaration
  stack[#stack + 1] = tex.getattribute(cell_attr) or -2147483647
  tex.setattribute(cell_attr, serial)
  local tree = package.loaded['relatex-tree']
  if tree then tree.open_cell(id, row, column, {cell = serial, colspan = colspan ~= 1 and colspan or nil}) end
  -- Tag an existing strut in an otherwise empty cell. This changes no ink/metrics.
  local first = tex.nest.top.head and tex.nest.top.head.next
  if first then node.set_attribute(first, cell_attr, serial) end
  -- A paragraph cell's hook runs inside its still empty box; the cell's own list holds what the
  -- column set before it (the row strut, a | rule, the \tabcolsep glue). An empty paragraph cell
  -- starts its paragraph only at \@finalstrut, after the end hook, so nothing in the box carries
  -- the identity: the first node of the cell's list does, a strut or not (paper 1182: an empty
  -- cell of a later column under a \multirow, holding only its | border).
  -- A lead that carries the enclosing table's cell (the inherited attribute of a table nested in
  -- a cell: lplfitch's \fitchprf, whose empty p{0pt} column holds only its | bar) is this cell's.
  if (kind == 'p' or kind == 'm' or kind == 'b') and not first then
    local parent = tex.nest[tex.nest.ptr - 1]
    local lead = parent and parent.head and parent.head.next
    local marked = lead and cells[node.has_attribute(lead, cell_attr)]
    if lead and (not marked or marked.table ~= id) then node.set_attribute(lead, cell_attr, serial) end
  end
end
-- A tabularray cell of the final build (relatex-rich-tables.sty): its horizontal alignment (l, c, r; j, a justified
-- paragraph, reads l), its spans, and, for a cell spanning rows, where its content sits in them (tabularray's
-- t, m, b). Its padding is its column's left sep.
local tblr_kinds, tblr_middle = {l = 'l', c = 'c', r = 'r', j = 'l'}, {t = 'top', m = 'middle', b = 'bottom'}
function M.begin_tblr_cell(row, column, halign, colspan, rowspan, middle, padding)
  local context = contexts[tex.getattribute(table_attr)]
  if not (context and context.tblr) then return end
  M.begin_cell(row, column, tblr_kinds[halign] or 'l', colspan, padding)
  local declaration = cells[serial]
  declaration.rowspan = rowspan
  if rowspan > 1 then declaration.vertical_align = tblr_middle[middle] or 'top' end
end
-- A box of a Young tableau, or an empty place of it: the next column of its row (relatex-mod-ytableau.sty).
function M.begin_young_cell()
  local context = contexts[tex.getattribute(table_attr)]
  if not (context and context.young) then return end
  context.column = context.column + 1
  context.columns = math.max(context.columns, context.column)
  M.begin_cell(context.row, context.column, 'c', 1, 0)
  cells[serial].vertical_align = 'middle'
end
function M.young_row_end()
  local context = contexts[tex.getattribute(table_attr)]
  if context and context.young then context.row, context.column = context.row + 1, 0 end
end
-- A tabularray table's preamble: each column's alignment, that of the first cell declared in it alone (l when none is).
function M.tblr_preamble(id, columns)
  local letters, first = {}, {}
  for serial_id, declaration in pairs(cells) do
    if declaration.table == id and declaration.colspan == 1 then
      local known = first[declaration.column]
      if not known or known.id > serial_id then first[declaration.column] = declaration end
    end
  end
  for column = 1, columns do letters[column] = first[column] and first[column].kind or 'l' end
  return table.concat(letters)
end
function M.end_cell()
  local current = cells[tex.getattribute(cell_attr)]
  if not current or current.table ~= tex.getattribute(table_attr) then return end
  emit('rich_table', {type = 'cell', source = 'native-array-cells', cell = current})
  last_cells[current.table] = current.id
  local previous = assert(table.remove(stack), 'Unbalanced rich cell')
  local tree = package.loaded['relatex-tree']
  if tree then tree.close_box('cell') end
  tex.setattribute(cell_attr, previous)
end
function M.multirow(rows, alignment)
  local current = cells[tex.getattribute(cell_attr)]
  if not current then return end
  current.rowspan, current.vertical_align = rows, ({t='top',c='middle',b='bottom'})[alignment] or alignment
end
function M.identity(n)
  local id = node.has_attribute(n, cell_attr)
  return cells[id] and id or nil
end
-- Whether any cell hook tagged a cell of table `id`: a package that replaces array's cell
-- internals (arydshln) runs none, and such a table keeps its classic alignment evidence.
function M.has_cells(id)
  return last_cells[id] ~= nil
end
function M.table_identity(n)
  local id = node.has_attribute(n, table_attr)
  return contexts[id] and contexts[id].modern and id or nil
end
-- The rich cell of table `parent` being typeset, if any.
function M.current_cell(parent)
  local current = cells[tex.getattribute(cell_attr)]
  if #stack > 0 and current and current.table == parent and contexts[parent] and contexts[parent].modern then return current.id end
end
function M.in_cell()
  local current = cells[tex.getattribute(cell_attr)]
  return #stack > 0 and current and current.table == tex.getattribute(table_attr)
end
function M.core_preamble_begin()
  local context = contexts[tex.getattribute(table_attr)]
  if context and not M.in_cell() then
    context.core_collecting, context.core_columns = true, 0
    snapshot_rule_meta(context)
  end
end
function M.core_column()
  local context = contexts[tex.getattribute(table_attr)]
  if context and context.core_collecting then context.core_columns = context.core_columns + 1 end
  -- A \multicolumn builds its own one-column preamble: the column its pending span belongs to.
  if context and context.core_span then context.core_span_witnessed = true end
end
function M.core_preamble_end()
  local context = contexts[tex.getattribute(table_attr)]
  if context then context.core_collecting = false end
end
-- A bare \multispan omits the template, so no cell of ours begins under it and its span must not reach
-- the next cell that does (a class head row of a deluxetable: papers5/1210 declared its first body cell
-- full-width). Only a span a \multicolumn's own preamble column witnessed is a cell's.
function M.core_span(value)
  local context = contexts[tex.getattribute(table_attr)]
  if context and not M.in_cell() then context.core_span, context.core_span_witnessed = value, false end
end
function M.core_begin(kind, padding)
  local context = contexts[tex.getattribute(table_attr)]
  local active = context and not M.in_cell() and (context.core_columns or 0) > 0
  core_stack[#core_stack + 1] = active or false
  if not active then return end
  -- A core-counted table (kernel, revtex, mdwtab): array's column-count
  -- global is not this table's, so its own numbering falls back further.
  context.own_core = true
  local row, column = context.core_row or 1, context.core_column or 1
  local span = context.core_span_witnessed and context.core_span or 1
  context.core_span, context.core_span_witnessed = nil, false
  M.begin_cell(row, column, kind, span, padding)
  column = column + span
  if column > context.core_columns then row, column = row + 1, 1 end
  context.core_row, context.core_column = row, column
end
-- A math array set inside a cell ($\begin{array}{l} +a \ -b \end{array}$) opens no table of its own, so
-- its \ reaches the enclosing table's row end: while one is open the row does not advance (papers4/1066).
function M.nested_array_begin()
  local context = contexts[tex.getattribute(table_attr)]
  if context and M.in_cell() then context.nested_arrays = (context.nested_arrays or 0) + 1 end
end
function M.nested_array_end()
  local context = contexts[tex.getattribute(table_attr)]
  if context and (context.nested_arrays or 0) > 0 then context.nested_arrays = context.nested_arrays - 1 end
end
-- \ ends a row: a row with fewer cells than the preamble starts the next row at column 1.
function M.core_row_end()
  local context = contexts[tex.getattribute(table_attr)]
  if not context or (context.core_columns or 0) == 0 or (context.core_column or 1) == 1 then return end
  if (context.nested_arrays or 0) > 0 then return end
  context.core_row, context.core_column = (context.core_row or 1) + 1, 1
end
-- AASTeX 6 (\tablehead, \zztablehead): the class opens the head with a spacer row of its own
-- (\multicolumn1c{\getDs…}\, which prints nothing) and closes it with a rule; the rows between are the
-- head the author wrote. They are the table's declared header rows (decision 111, amendment 5), unless
-- the tagging project declared some. A longtable keeps its own first head.
local function class_head_context()
  local id = tex.getattribute(table_attr)
  local context = contexts[id]
  if context and context.modern and context.kind ~= "longtable" then return id, context end
end
local function last_row(id) return last_cells[id] and cells[last_cells[id]].row or 0 end
function M.class_head_begin()
  local id, context = class_head_context()
  if id then context.class_head_spacer = last_row(id) + 1 end
end
-- AASTeX 5's \tablehead and the splitdeluxetable head (\xxtablehead): the mark runs where the author's head begins,
-- before its first row (relatex-rich-tables.sty), so the rows after the last begun one are the head's.
function M.class_head_rows_begin()
  local id, context = class_head_context()
  if id then context.class_head_spacer = last_row(id) end
end
function M.class_head_end()
  local id, context = class_head_context()
  local spacer = id and context.class_head_spacer
  if not spacer or context.declared then return end
  context.class_head_spacer = nil
  local rows = {}
  for row = spacer + 1, last_row(id) do rows[#rows + 1] = row end
  if #rows == 0 then return end
  context.declared = true
  emit("rich_table", {type = "declared_header", source = "native-array-cells", table = id,
    rows = table.concat(rows, ","), origin = "aastex-tablehead"})
end
-- AASTeX 5's own row end (\@ptabularcr) runs before the u-part of a last cell the row leaves empty (`a & b & \\`) is inserted: that cell
-- still belongs to the row, so it ends the row only where a cell holds it (the spacer row of \tablehead, `\ \\`: papers5/1245).
function M.core_row_end_in_cell()
  if M.in_cell() then M.core_row_end() end
end
function M.core_end()
  if assert(#core_stack > 0, 'Unbalanced kernel table cell') and table.remove(core_stack) then M.end_cell() end
end
local function layout_hyphen(n)
  local attribute = luatexbase.attributes['relatex.discretionary']
  return attribute and node.has_attribute(n, attribute) ~= nil
end
local graphic_item
local rule_names = node.subtypes('rule')
local function content(head, result, parent, own)
  local owner_attr = luatexbase.attributes['relatex.flow.owner']
  local slot_attr = luatexbase.attributes['relatex.flow.slot']
  for n in node.traverse(head) do
    -- A nested table's nodes are its own cells', not this cell's.
    local foreign = own and (node.has_attribute(n, table_attr) or own) ~= own
    if foreign then
    elseif n.id == glyph or n.id == rule then
      local height = n.height == -1073741824 and parent.height or n.height
      local depth = n.depth == -1073741824 and parent.depth or n.depth
      local width = n.width == -1073741824 and parent.width or n.width
      local visible = n.id == glyph or (width > 0 and height + depth > 0)
      if visible then
        if n.id == glyph then result.glyphs = result.glyphs + 1 else result.rules = result.rules + 1 end
        -- An included graphic is a rule node of its own subtype (as in paint, which emits no
        -- 'rule' record for either): 'image', or 'box' when clipped (a form), the pair the
        -- glyph map and math code call graphic -- never an ordinary (subtype 0) table rule,
        -- which stays counted above and still must match its paint. The cell holds a picture,
        -- whose own strokes are no table rules. Its ink here is that one rule node, covered
        -- by its one flow slot, as a graphic_item's ink is covered by the picture's slot.
        if n.id == rule and (rule_names[n.subtype] == 'image' or rule_names[n.subtype] == 'box') then
          result.graphics = (result.graphics or 0) + 1
          result.graphic_ink = (result.graphic_ink or 0) + 1
        end
        if n.id == glyph then
          local face = face_of(n.font)
          local size = face and face.size or 0
          if result.font_size and result.font_size ~= size then result.mixed_font_size = true end
          result.font_size = result.font_size or size
        end
        local owner, slot = node.has_attribute(n, owner_attr), node.has_attribute(n, slot_attr)
        if owner and slot then
          local previous = result.runs[#result.runs]
          if previous and previous.owner == owner and previous.last + 1 == slot then previous.last = slot
          elseif not previous or previous.owner ~= owner or previous.last ~= slot then
            result.runs[#result.runs + 1] = {owner = owner, first = slot, last = slot}
          end
        elseif n.id == rule then result.unowned_rules = result.unowned_rules + 1
        -- The hyphen of a word broken across a p-cell's lines is layout, not text.
        elseif layout_hyphen(n) then result.layout_glyphs = (result.layout_glyphs or 0) + 1
        else result.unowned_glyphs = result.unowned_glyphs + 1
        end
      end
    elseif n.id == node.id('glue') and n.leader and n.leader.id == rule and parent.id == hlist then
      local leader = n.leader
      local height = leader.height == -1073741824 and parent.height or leader.height
      local depth = leader.depth == -1073741824 and parent.depth or leader.depth
      local width = effective_glue(n, parent)
      if width > 0 and height + depth > 0 then
        result.rules, result.unowned_rules = result.rules + 1, result.unowned_rules + 1
        -- colortbl's \rowcolor and \cellcolor fill a cell with a leader as wide as the cell and
        -- as tall as the row: an area, thicker than any table rule in both directions.
        if width > fill_thickness and height + depth > fill_thickness then result.fills = (result.fills or 0) + 1 end
      end
    end
    if (n.id == hlist or n.id == vlist) and not (not foreign and graphic_item(n, result, own)) then
      content(n.head, result, n, own)
    elseif n.id == disc then content(n.replace, result, parent, own) end
  end
end
-- A picture without an inspectable source (a TikZ picture) is one flow item, its box: its
-- labels are the figure's drawing, not the cell's text (third cohort 593, 776). Its ink stays
-- in the cell's paint counts and is covered by the picture's one slot.
graphic_item = function(n, result, own)
  local graphic_attr = luatexbase.attributes['relatex.graphic.unsupported']
  local owner_attr = luatexbase.attributes['relatex.flow.owner']
  local slot_attr = luatexbase.attributes['relatex.flow.slot']
  if not (graphic_attr and node.has_attribute(n, graphic_attr)) then return false end
  local owner, slot = node.has_attribute(n, owner_attr), node.has_attribute(n, slot_attr)
  if not (owner and slot) then return false end
  local ink = {runs = {}, glyphs = 0, rules = 0, unowned_rules = 0, unowned_glyphs = 0}
  content(n.head, ink, n, own)
  result.glyphs, result.rules = result.glyphs + ink.glyphs, result.rules + ink.rules
  result.graphic_ink = (result.graphic_ink or 0) + ink.glyphs + ink.rules
  result.graphics = (result.graphics or 0) + 1
  result.runs[#result.runs + 1] = {owner = owner, first = slot, last = slot}
  return true
end
local function identities(head, result, glyph_only, own)
  for n in node.traverse(head) do
    local id = node.has_attribute(n, cell_attr)
    if cells[id] and (not glyph_only or n.id == glyph) and (not own or cells[id].table == own) then result[id] = true end
    if n.id == hlist or n.id == vlist then identities(n.head, result, glyph_only, own)
    elseif n.id == disc then identities(n.replace, result, glyph_only, own) end
  end
end
local function has_own_alignment(head, own, cache)
  -- The cache is shared by nested tables during one scan: key it by the table asked about,
  -- or a nested table's false answer hides the outer table's alignment (and its rows).
  local own_cache = cache[own]
  if not own_cache then
    own_cache = {}
    cache[own] = own_cache
  end
  for item in node.traverse(head) do
    if item.id == hlist and item.subtype == alignment and node.has_attribute(item, table_attr) == own then
      return true
    elseif item.id == hlist or item.id == vlist then
      local key = node.direct.todirect(item)
      local cached = own_cache[key]
      if cached == nil then
        cached = has_own_alignment(item.head, own, cache)
        own_cache[key] = cached
      end
      if cached then return true end
    end
  end
  return false
end
local function has_image_rule(head, own)
  for item in node.traverse(head) do
    local foreign = own and (node.has_attribute(item, table_attr) or own) ~= own
    if not foreign then
      if item.id == rule and (rule_names[item.subtype] == 'image' or rule_names[item.subtype] == 'box') then
        return true
      elseif (item.id == hlist or item.id == vlist) and has_image_rule(item.head, own) then
        return true
      elseif item.id == disc and has_image_rule(item.replace, own) then
        return true
      end
    end
  end
  return false
end
local function has_existing_cell(head, own)
  local found = {}
  identities(head, found, false, own)
  for id in pairs(found) do
    if not noalign_cells[id] then return true end
  end
  return false
end
-- A genuine \noalign box is packed inside the table itself: every glyph and graphic
-- inside it carries this table's attribute, unlike output-routine column or float
-- wrappers (e.g. revtex4-1's \box@column) packed while a longtable is open.
local function noalign_own_content(head, own)
  local graphic_attr = luatexbase.attributes['relatex.graphic.unsupported']
  local owner_attr = luatexbase.attributes['relatex.flow.owner']
  local slot_attr = luatexbase.attributes['relatex.flow.slot']
  local has_own = false
  local function walk(list)
    for item in node.traverse(list) do
      local item_table = node.has_attribute(item, table_attr)
      if item.id == glyph then
        if item_table ~= own then return false end
        has_own = true
      elseif item.id == rule and (rule_names[item.subtype] == 'image' or rule_names[item.subtype] == 'box') then
        if item_table ~= own then return false end
        has_own = true
      elseif item.id == hlist or item.id == vlist then
        if item_table and item_table ~= own then return false end
        if graphic_attr and node.has_attribute(item, graphic_attr)
            and node.has_attribute(item, owner_attr) and node.has_attribute(item, slot_attr) then
          if item_table ~= own then return false end
          has_own = true
        elseif not walk(item.head) then
          return false
        end
      elseif item.id == disc then
        if (item.pre and not walk(item.pre)) or (item.post and not walk(item.post))
            or (item.replace and not walk(item.replace)) then
          return false
        end
      end
    end
    return true
  end
  return walk(head) and has_own
end
local function has_noalign_content(n, own)
  local tree = package.loaded['relatex-tree']
  if tree and tree.is_table_noalign and not tree.is_table_noalign(n) then return false end
  if has_existing_cell(n.head, own) then return false end
  if not noalign_own_content(n.head, own) then return false end
  local probe = {runs = {}, glyphs = 0, rules = 0, unowned_rules = 0, unowned_glyphs = 0}
  content(n.head, probe, n, own)
  return probe.glyphs > 0 or (probe.graphics or 0) > 0 or (#probe.runs > 0 and has_image_rule(n.head, own))
end
local function is_noalign_candidate(n, table_id, enclosing, cache, in_vlist)
  return in_vlist and table_id and contexts[table_id] and contexts[table_id].modern
    and not contexts[table_id].tblr and M.has_cells(table_id) and table_id ~= enclosing
    and not has_own_alignment(n.head, table_id, cache) and has_noalign_content(n, table_id)
end
local function table_columns(table_id)
  local cols = 0
  for id, declaration in pairs(cells) do
    if declaration.table == table_id and not noalign_cells[id] then
      local extent = declaration.column + declaration.colspan - 1
      if extent > cols then cols = extent end
    end
  end
  if cols > 0 then return cols end
  local context = contexts[table_id]
  return (context and context.core_columns and context.core_columns > 0) and context.core_columns or 1
end
local function next_logical_row(table_id)
  local context = contexts[table_id]
  local max_row = context and context.max_row or 0
  for _, declaration in pairs(cells) do
    if declaration.table == table_id and declaration.row > max_row then max_row = declaration.row end
  end
  local next_row = max_row + 1
  if context then context.max_row = next_row end
  return next_row
end
local function stamp_cell_attr(head, serial_id, own)
  local tree = package.loaded['relatex-tree']
  local box_attr = luatexbase.attributes['relatex.box_entity']
  for item in node.traverse(head) do
    local foreign = own and (node.has_attribute(item, table_attr) or own) ~= own
    -- A float, note, note mark or furniture nested in the \noalign box is its own container:
    -- its nodes are not this cell's.
    local b = box_attr and node.has_attribute(item, box_attr)
    local barrier = tree and tree.is_table_noalign and b and b > 0 and not tree.is_table_noalign(item)
    if not foreign and not barrier then
      node.set_attribute(item, cell_attr, serial_id)
      if item.id == hlist or item.id == vlist then stamp_cell_attr(item.head, serial_id, own)
      elseif item.id == disc then
        stamp_cell_attr(item.pre, serial_id, own)
        stamp_cell_attr(item.post, serial_id, own)
        stamp_cell_attr(item.replace, serial_id, own)
      end
    end
  end
end
local function declare_noalign_cell(n, table_id)
  local existing = M.identity(n)
  if existing and noalign_cells[existing] and cells[existing].table == table_id then return existing end
  serial = serial + 1
  local row_num = next_logical_row(table_id)
  local cols = table_columns(table_id)
  local declaration = {id = serial, table = table_id, row = row_num, column = 1, kind = 'l',
    colspan = cols, rowspan = 1, vertical_align = 'top', padding_sp = 0}
  cells[serial] = declaration
  noalign_cells[serial] = true
  emit('rich_table', {type = 'cell', source = 'native-array-cells', cell = declaration})
  last_cells[table_id] = serial
  node.set_attribute(n, cell_attr, serial)
  stamp_cell_attr(n.head, serial, table_id)
  local tree = package.loaded['relatex-tree']
  if tree and tree.noalign_cell then
    tree.noalign_cell(n, table_id, row_num, {cell = serial, colspan = cols ~= 1 and cols or nil})
  end
  return serial
end
local function noalign_snapshot(n, page, selected)
  local declaration = cells[selected]
  local context = contexts[declaration.table]
  if not (context and context.modern) then return nil end
  local result = {page = page, width = n.width, height = n.height, depth = n.depth,
    table = declaration.table, logical_row = declaration.row, preamble = context.preamble,
    noalign = true, cells = {}}
  local entry = {cell = selected, left = 0, width = n.width, height = n.height, depth = n.depth,
    runs = {}, borders = {}, glyphs = 0, rules = 0, unowned_rules = 0, unowned_glyphs = 0}
  content(n.head, entry, n, declaration.table)
  entry.font_size = not entry.mixed_font_size and entry.font_size or 0
  entry.mixed_font_size = nil
  result.cells[1] = entry
  cell_boxes[node.direct.todirect(n)] = selected
  return result
end
local function scan_section_noalign(head, enclosing, cache, in_vlist)
  for n in node.traverse(head) do
    if n.id == hlist and n.subtype == alignment then
      local table_id = node.has_attribute(n, table_attr)
      if table_id and contexts[table_id] and contexts[table_id].modern then
        scan_section_noalign(n.head, table_id, cache, false)
      end
    elseif n.id == hlist or n.id == vlist then
      local table_id = node.has_attribute(n, table_attr)
      if is_noalign_candidate(n, table_id, enclosing, cache, in_vlist) then
        declare_noalign_cell(n, table_id)
        scan_section_noalign(n.head, table_id, cache, n.id == vlist)
      else
        scan_section_noalign(n.head, enclosing, cache, n.id == vlist)
      end
    end
  end
end
function M.sections(boxes)
  local cache = {}
  for _, box in pairs(boxes) do
    if box then scan_section_noalign(box.head, nil, cache, box.id == vlist) end
  end
  for role, box in pairs(boxes) do
    if box then
      local found, grouped = {}, {}
      identities(box.head, found)
      for id in pairs(found) do
        local table_id = cells[id].table
        grouped[table_id] = grouped[table_id] or {}
        grouped[table_id][#grouped[table_id] + 1] = id
      end
      for table_id, ids in pairs(grouped) do
        table.sort(ids)
        local key = table_id .. ':' .. role .. ':' .. table.concat(ids, ',')
        if not sections_seen[key] then
          sections_seen[key] = true
          emit('rich_table', {type = 'section', source = 'native-array-cells', table = table_id, role = role, cells = ids})
        end
      end
    end
  end
end
function M.caption()
  local id = tex.getattribute(table_attr)
  if not contexts[id] or contexts[id].kind ~= 'longtable' or not last_cells[id] then return end
  emit('rich_table', {type = 'caption', source = 'native-array-cells', table = id,
    cell = last_cells[id], anchor = token.get_macro('@currentHref') or ''})
end
-- Font expansion (microtype): glyph expansion_factor is in millionths; kern expansion_factor is
-- the scaled-point expansion delta itself.
local function expanded(n, amount)
  local factor = n.expansion_factor or 0
  return factor == 0 and amount or amount * (1 + factor / 1000000)
end
local function kern_width(n)
  return n.kern + (n.expansion_factor or 0)
end
-- One identified physical cell box of a row: its entry and declaration, or nil and why the row is
-- no table row.
local function cell_entry(result, n, selected, left, column)
  local declaration = cells[selected]
  if declaration.column ~= column then return nil, 'declared column differs' end
  local context = contexts[declaration.table]
  if not context.modern then return nil, 'not a rich table' end
  if result.table and result.table ~= declaration.table then return nil, 'cells of two tables' end
  result.table, result.logical_row = declaration.table, declaration.row
  result.preamble = context.preamble
  local entry = {cell = selected, left = left, width = n.width, height = n.height, depth = n.depth,
    runs = {}, borders = {}, glyphs = 0, rules = 0, unowned_rules = 0, unowned_glyphs = 0}
  content(n.head, entry, n, declaration.table)
  entry.font_size = not entry.mixed_font_size and entry.font_size or 0
  entry.mixed_font_size = nil
  for border in node.traverse(n.head) do
    if border.id == rule and border.width > 0 then
      entry.borders[#entry.borders + 1] = {x = border == n.head and 0 or node.rangedimensions(n,n.head,border),
        width = border.width, height = border.height == -1073741824 and n.height or border.height,
        depth = border.depth == -1073741824 and n.depth or border.depth}
    end
  end
  result.cells[#result.cells + 1] = entry
  cell_boxes[node.direct.todirect(n)] = selected
  return entry, declaration
end
-- The one declared cell at (table, row, column) that no box of the row has claimed, or nil when
-- there is none or more than one.
local function declared_cell(table_id, row, column, result)
  local claimed, found = {}, nil
  for _, entry in ipairs(result.cells) do claimed[entry.cell] = true end
  for id, declaration in pairs(cells) do
    if declaration.table == table_id and declaration.row == row and declaration.column == column
        and not claimed[id] then
      if found then return nil end
      found = id
    end
  end
  return found
end
-- The empty bordered cells of a row, identified by position once its other cells named the row.
local function resolve_pending(result, pending)
  for _, box in ipairs(pending) do
    local selected = result.table and declared_cell(result.table, result.logical_row, box.column, result)
    if not selected then return nil, 'cell without identity (0 glyphs, ' .. box.rules .. ' rules)' end
    local entry, declaration = cell_entry(result, box.n, selected, box.left, box.column)
    if not entry then return nil, declaration end
    if declaration.colspan ~= 1 then return nil, 'unidentified spanning cell' end
  end
  if #pending > 0 then table.sort(result.cells, function(a, b) return a.left < b.left end) end
  return true
end
local function row_snapshot(row, page)
  local result = {page = page, width = row.width, height = row.height, depth = row.depth, cells = {}}
  local own = node.has_attribute(row, table_attr)
  local left, column, remaining, spanning, pending = 0, 0, 0, nil, {}
  for n in node.traverse(row.head) do
    if n.id == hlist and n.subtype == cell then
      column = column + 1
      if remaining > 0 then
        -- TeX retains positive-width, empty physical column boxes underneath a
        -- multicolumn span. Account for their width in its one logical anchor;
        -- never skip an occupied or nonempty node list.
        if n.head or n.height ~= 0 or n.depth ~= 0 then return nil, 'occupied spanned column' end
        spanning.width, remaining = spanning.width + n.width, remaining - 1
      else
      local ids, selected, count = {}, nil, 0
      -- Spanned cells can retain inherited IDs on non-ink alignment glue.
      -- Actual glyph ownership takes precedence; empty cells use the existing
      -- first-node marker assigned by begin_cell, then the full fallback scan.
      identities(n.head, ids, true, own)
      -- The marker is a cell of this row's own table: in a nested table's cell, colortbl sets its
      -- colour node first, while the enclosing table's cell is current (book 0003: a picture cell
      -- read as the outer cell's line, its rows silently dropped).
      if not next(ids) then
        local marker = n.head and node.has_attribute(n.head, cell_attr)
        if cells[marker] and (not own or cells[marker].table == own) then ids[marker] = true
        else identities(n.head, ids, false, own) end
      end
      for id in pairs(ids) do selected, count = id, count + 1 end
      -- An empty cell (under a \multirow from above) has nothing to carry its identity;
      -- it paints nothing but perhaps its colour fill, and the reader fills it as an empty cell.
      local blank = {runs = {}, glyphs = 0, rules = 0, unowned_rules = 0, unowned_glyphs = 0}
      if count == 0 then content(n.head, blank, n, own) end
      if count == 0 and blank.glyphs == 0 and blank.rules == (blank.fills or 0) then
        if blank.rules > 0 then result.blank_fills = (result.blank_fills or 0) + blank.rules end
      elseif count == 0 and blank.glyphs == 0 then
        -- An empty cell painting only its | border (under a \multirow, with colortbl, whose colour
        -- nodes take the place the identity marker needs): its declaration is found by position
        -- once the row's other cells name the row (papers5/1224, papers5/1480, papers3/0797).
        pending[#pending + 1] = {n = n, left = left, column = column, rules = blank.rules}
      elseif count ~= 1 then return nil, count == 0 and ('cell without identity (' .. blank.glyphs .. ' glyphs, ' .. blank.rules .. ' rules)') or 'cell with several identities'
      else
      local entry, declaration = cell_entry(result, n, selected, left, column)
      if not entry then return nil, declaration end
      spanning, remaining = entry, declaration.colspan - 1
      end
      end
      left = left + n.width
    elseif n.id == node.id('glue') then
      local width = n.width
      if n.stretch_order == row.glue_order and row.glue_sign == 1 then width = width + n.stretch * row.glue_set end
      if n.shrink_order == row.glue_order and row.glue_sign == 2 then width = width - n.shrink * row.glue_set end
      if remaining > 0 then spanning.width = spanning.width + width
      elseif width < 0 and contexts[own] and contexts[own].young and #result.cells > 0 then
        -- The boxes of a Young tableau share the line between them: each one's last line is the next column's.
        local last = result.cells[#result.cells]
        last.width = last.width + width
      end
      left = left + width
    elseif n.id == node.id('kern') then
      local k = kern_width(n)
      if remaining > 0 then spanning.width = spanning.width + k end
      left = left + k
    end
  end
  if remaining ~= 0 then return nil, 'span past the row end' end
  local resolved, reason = resolve_pending(result, pending)
  if not resolved then return nil, reason end
  return #result.cells > 0 and result or nil
end
-- The rich cell a tabularray cell box is: the identity its own list carries (the cell's sep glue and content box),
-- a cell of table `own`; nil for a box another cell spans, which declared nothing.
local function tblr_cell(box, own)
  if box.id ~= hlist then return nil end
  for n in node.traverse(box.head) do
    local id = node.has_attribute(n, cell_attr)
    if cells[id] and cells[id].table == own and contexts[own].tblr then return id end
  end
end
-- The tabularray table a box is a row of: tabularray's row is a plain hbox (\__tblr_build_row:N), whose cell boxes are
-- its own children, one per column, then the box of its vertical rules.
local function tblr_row(n)
  local own = n.id == hlist and node.has_attribute(n, table_attr)
  if not (own and contexts[own] and contexts[own].tblr) then return nil end
  for child in node.traverse(n.head) do
    if tblr_cell(child, own) then return own end
  end
end
-- A tabularray row: its first `columns` hboxes are its cells. A cell spanning columns is a box as wide as its own
-- column, its content running over the boxes of the columns it spans; those are empty, and their widths and the
-- rules' gaps between them are the spanning cell's. A box under a cell spanning rows from above is empty too.
local function tblr_row_snapshot(row, page, own)
  local result = {page = page, width = row.width, height = row.height, depth = row.depth, cells = {}}
  local columns = contexts[own].columns or 0
  local left, column, remaining, spanning = 0, 0, 0, nil
  for n in node.traverse(row.head) do
    local id = column < columns and n.id == hlist and tblr_cell(n, own)
    if n.id == hlist and column >= columns then rule_boxes[node.direct.todirect(n)] = true end
    if n.id == hlist and column < columns then
      column = column + 1
      local blank = {runs = {}, glyphs = 0, rules = 0, unowned_rules = 0, unowned_glyphs = 0}
      if not id then content(n.head, blank, n, own) end
      if id and remaining > 0 then return nil, 'span past a declared cell'
      elseif id then
        local entry, declaration = cell_entry(result, n, id, left, column)
        if not entry then return nil, declaration end
        spanning, remaining = entry, declaration.colspan - 1
      elseif blank.glyphs > 0 then return nil, 'occupied spanned column'
      elseif remaining > 0 then spanning.width, remaining = spanning.width + n.width, remaining - 1
      end
      left = left + n.width
    elseif n.id == node.id('glue') or n.id == node.id('kern') then
      local width = n.id == node.id('kern') and kern_width(n) or effective_glue(n, row)
      if remaining > 0 then spanning.width = spanning.width + width end
      left = left + width
    end
  end
  if remaining ~= 0 then return nil, 'span past the row end' end
  return #result.cells > 0 and result or nil
end
-- enclosing is the table of the row being scanned inside, if any.
-- The order scan meets the rows in is the order of the page list: the final tie-breaker of M.capture's row sort.
local row_serial, serial_count = setmetatable({}, {__mode = "k"}), 0
local function note_row(snapshot)
  serial_count = serial_count + 1
  row_serial[snapshot] = serial_count
end
local function scan(head, page, matched, enclosing, align_cache, in_vlist)
  align_cache = align_cache or {}
  for n in node.traverse(head) do
    local tblr = n.subtype ~= alignment and tblr_row(n)
    if tblr and tblr ~= enclosing then
      local snapshot, reason = tblr_row_snapshot(n, page, tblr)
      if snapshot then note_row(snapshot); matched[node.direct.todirect(n)] = snapshot end
      if reason then
        emit('rich_table', {type = 'unmatched_row', source = 'native-array-cells',
          table = tblr, page = page, cells = {}, reason = reason})
      end
      scan(n.head, page, matched, tblr, align_cache, n.id == vlist)
    elseif n.id == hlist and n.subtype == alignment then
      local snapshot, reason = row_snapshot(n, page)
      if snapshot and snapshot.table == enclosing then
        -- An alignment inside a cell that is no table of its own (\shortstack's \halign) is
        -- that cell's content: its lines carry the cell's identity but are no rows (third
        -- cohort 843 read "Case" and "Study" twice). Its lines are no unmatched rows either.
        scan(n.head, page, matched, enclosing, align_cache, false)
      elseif snapshot then
        note_row(snapshot)
        matched[node.direct.todirect(n)] = snapshot
        -- A table nested in a cell has rows of its own.
        scan(n.head, page, matched, snapshot.table, align_cache, false)
      else
        local table_id = node.has_attribute(n, table_attr)
        if contexts[table_id] and contexts[table_id].modern and table_id ~= enclosing then
          local entries = {}
          for child in node.traverse(n.head) do
            if child.id == hlist or child.id == vlist then
              local all, ink, ids, glyph_ids = {}, {}, {}, {}
              identities(child.head, all); identities(child.head, ink, true)
              for id in pairs(all) do ids[#ids + 1] = id end
              for id in pairs(ink) do glyph_ids[#glyph_ids + 1] = id end
              table.sort(ids); table.sort(glyph_ids)
              entries[#entries + 1] = {kind = node.type(child.id), subtype = child.subtype,
                width = child.width, height = child.height, depth = child.depth, cells = ids, glyph_cells = glyph_ids}
            end
          end
          emit('rich_table', {type = 'unmatched_row', source = 'native-array-cells',
            table = table_id, page = page, cells = entries, reason = reason})
        end
      end
    elseif n.id == hlist or n.id == vlist then
      local table_id = node.has_attribute(n, table_attr)
      if is_noalign_candidate(n, table_id, enclosing, align_cache, in_vlist) then
        local selected = declare_noalign_cell(n, table_id)
        local snapshot = noalign_snapshot(n, page, selected)
        if snapshot then
          note_row(snapshot)
          matched[node.direct.todirect(n)] = snapshot
        end
        scan(n.head, page, matched, table_id, align_cache, n.id == vlist)
      else
        scan(n.head, page, matched, enclosing, align_cache, n.id == vlist)
      end
    end
  end
end
local function extent(n, parent)
  if n.id ~= glyph and n.id ~= rule and n.id ~= hlist and n.id ~= vlist then return 0, 0 end
  local height = n.height == -1073741824 and parent.height or n.height
  local depth = n.depth == -1073741824 and parent.depth or n.depth
  return height, depth
end
effective_glue = function(n, parent)
  local width = n.width
  if n.stretch_order == parent.glue_order and parent.glue_sign == 1 then width = width + n.stretch * parent.glue_set end
  if n.shrink_order == parent.glue_order and parent.glue_sign == 2 then width = width - n.shrink * parent.glue_set end
  return width
end
-- A dashed rule (arydshln's \hdashline) is a box leader holding glue and dash rules: the table
-- reads it as the solid rule it dashes, whose height is the dashes'.
local function dashed_rule(leader)
  if leader.id ~= hlist then return false end
  local dashes = 0
  for item in node.traverse(leader.head) do
    if item.id == rule and item.subtype == 0 then dashes = dashes + 1
    elseif item.id ~= node.id('glue') then return false end
  end
  return dashes > 0
end
-- The style of a dashed rule and the length of its dash and of the gap after it, in sp: dotted
-- when the dash is no longer than a line and a half of the rule's thickness (arydshln's
-- \hdashline[1pt/1pt] on a 0.4 pt rule is a dotted line), dashed otherwise.
local function dash_shape(dash, gap, thickness)
  local style = (thickness > 0 and dash <= thickness * 3 // 2) and 'dotted' or 'dashed'
  return {rule_style = style, dash_sp = dash, gap_sp = gap}
end
local function dashed_shape(leader, thickness)
  local dash, gap = 0, 0
  for item in node.traverse(leader.head) do
    if item.id == rule and item.subtype == 0 and dash == 0 then dash = item.width
    elseif item.id == node.id('glue') and dash > 0 and gap == 0 then gap = item.width end
  end
  return dash_shape(dash, gap, thickness)
end
-- A leader box that paints glyphs and no rule, at any depth.
local function leader_ink(head, found)
  for item in node.traverse(head) do
    if item.id == rule then found.rules = true
    elseif item.id == glyph then found.glyphs = true
    elseif item.id == hlist or item.id == vlist then leader_ink(item.head, found) end
  end
  return found
end
local function glyph_leader(box)
  local found = leader_ink(box.head, {})
  return found.glyphs and not found.rules
end
-- hhline's double rule (`=`) is a leader of a box that holds two rules and the glue between them
-- (a vbox of rules). The tiles abut, so the leader paints each of the box's rules the whole
-- width of the leader; the stack is those rules with their offsets from the box's top.
local function rule_stack(leader)
  if leader.id ~= vlist then return nil end
  local stack, offset = {}, 0
  for item in node.traverse(leader.head) do
    if item.id == rule and item.subtype == 0 and item.height >= 0 and item.depth >= 0 then
      stack[#stack + 1] = {top = offset, rule = item}
      offset = offset + item.height + item.depth
    elseif item.id == node.id('glue') and not item.leader then offset = offset + item.width
    elseif item.id == node.id('kern') then offset = offset + item.kern
    else return nil end
  end
  return #stack > 0 and stack or nil
end
-- arydshln's `:` column is an xleaders of a vbox holding a thin vertical rule between glue, in a
-- vertical list: a vertical dashed rule, read as the solid rule it dashes (as \hdashline is).
-- Its thickness is the rule's width; every rule of the box must have that same width.
local function dash_column(leader)
  if leader.id ~= vlist then return nil end
  local thickness, dash, gap
  for item in node.traverse(leader.head) do
    if item.id == rule and item.subtype == 0 and item.width > 0 and item.height > 0 and item.depth >= 0
        and (not thickness or item.width == thickness) then
      thickness = item.width
      dash = dash or item.height + item.depth
    elseif item.id == node.id('glue') and not item.leader then
      if dash and not gap then gap = item.width end
    elseif item.id ~= node.id('kern') then return nil end
  end
  return thickness, dash_shape(dash or 0, gap or 0, thickness or 0)
end
-- A solid vertical rule repeated down a vertical list (tabularray's vlines: \xleaders\vrule\vfil in each row's
-- rule box): its thickness, the rule's width.
local function solid_column(leader)
  if leader.id == rule and leader.subtype == 0 and leader.width > 0 then return leader.width end
end
-- The part of a longtable (its head, its foot) a line was set in, from the attribute TeX gave it; nil in the body.
local function part_of(n) return ltd.tree and ltd.tree.table_part(n) or nil end
local function leader_paint(n, parent, x, y, state, in_row, table_id, cell_id)
  local leader = n.leader
  -- An extensible arrow (\xrightarrow, \overrightarrow) repeats a box of its bar glyph with
  -- \cleaders, \dotfill a box of a dot: repeated glyphs that neither a cell's content nor
  -- the table's paint counts. The arrow is the formula's own drawing (MathML).
  if leader.id == hlist and glyph_leader(leader) then return end
  local thickness, shape
  if parent.id == vlist then thickness, shape = dash_column(leader) end
  if parent.id == vlist and not thickness then thickness = solid_column(leader) end
  if thickness then
    local length = effective_glue(n, parent)
    if length <= 0 then return end
    in_row = in_row == table_id
    local tally = state.counts[table_id] or {glyphs = 0, rules = 0, row_glyphs = 0, row_rules = 0}
    state.counts[table_id] = tally
    tally.rules = tally.rules + 1
    if in_row then tally.row_rules = tally.row_rules + 1 end
    emit('rich_table', {type = 'rule', source = 'native-array-cells', table = table_id, page = state.page,
      rect_sp = {x + (leader.id == vlist and leader.shift or 0), y, thickness, length},
      native_leader = true, glue_subtype = n.subtype, part = part_of(n),
      width = thickness, height = leader.height, depth = leader.depth,
      box_height = parent.height, box_depth = parent.depth, box_kind = 'vlist', in_row = not not in_row, math = false,
      rule_style = shape and shape.rule_style, dash_sp = shape and shape.dash_sp, gap_sp = shape and shape.gap_sp})
    return
  end
  local stack = parent.id == hlist and rule_stack(leader)
  if stack then
    local width = effective_glue(n, parent)
    if width <= 0 then return end
    in_row = in_row == table_id
    local tally = state.counts[table_id] or {glyphs = 0, rules = 0, row_glyphs = 0, row_rules = 0}
    state.counts[table_id] = tally
    local base = y + parent.height + leader.shift - leader.height
    for _, piece in ipairs(stack) do
      tally.rules = tally.rules + 1
      if in_row then tally.row_rules = tally.row_rules + 1 end
      emit('rich_table', {type = 'rule', source = 'native-array-cells', table = table_id, page = state.page,
        rect_sp = {x, base + piece.top, width, piece.rule.height + piece.rule.depth},
        native_leader = true, glue_subtype = n.subtype, part = part_of(n),
        width = piece.rule.width, height = piece.rule.height, depth = piece.rule.depth,
        box_height = leader.height, box_depth = leader.depth, box_kind = 'vlist', in_row = not not in_row, math = false})
    end
    return
  end
  if parent.id ~= hlist or not (dashed_rule(leader) or (leader.id == rule and leader.subtype == 0)) then
    emit('diagnostic', {code = 'unsupported_table_layout', source = 'native-array-cells',
      table = table_id, reason = 'unsupported-native-leader'})
    return
  end
  local width = effective_glue(n, parent)
  local height, depth = extent(leader, parent)
  if width <= 0 or height + depth <= 0 then return end
  local dash = dashed_rule(leader) and dashed_shape(leader, height + depth) or nil
  in_row = in_row == table_id
  local tally = state.counts[table_id] or {glyphs = 0, rules = 0, row_glyphs = 0, row_rules = 0}
  state.counts[table_id] = tally
  tally.rules = tally.rules + 1
  if in_row then tally.row_rules = tally.row_rules + 1 end
  -- colortbl's fill of a cell of this table (\cellcolor, \rowcolor, \columncolor, \rowcolors):
  -- a \vrule leader with running height and depth (as tall as the row) as wide as the cell, in the
  -- colour current where it is painted. soul's \hl highlights a word with a leader of a fixed height
  -- and depth: it paints behind that word, not the cell (slides 0018).
  local running = -1073741824
  local fill, color
  if in_row and cell_id and cells[cell_id].table == table_id and width > fill_thickness and height + depth > fill_thickness
      and leader.id == rule and leader.height == running and leader.depth == running then
    fill = cell_id
    color = state.colors and require('relatex').flow.color_hex(state.colors[#state.colors]) or nil
  end
  emit('rich_table', {type = 'rule', source = 'native-array-cells', table = table_id, page = state.page,
    rect_sp = {x, y + parent.height - height, width, height + depth},
    native_leader = true, glue_subtype = n.subtype, part = part_of(n),
    width = leader.width, height = leader.height, depth = leader.depth,
    box_height = parent.height, box_depth = parent.depth, box_kind = node.type(parent.id), in_row = not not in_row,
    -- The line in a box of a formula in the cell (a rule of inference), no line of the table. TeX sets a whole tabular in a
    -- formula, so only one that begins in the row counts. An \hrulefill right in the formula is none of its MathML and stays here.
    math = in_row and state.formula_box == true,
    -- A leader that is no fill (a \cline, a dashed rule) carries the colour it is painted in, as a plain rule does.
    cell = color and fill or nil,
    color = color or (state.colors and require('relatex').flow.color_hex(state.colors[#state.colors]) or nil),
    rule_style = dash and dash.rule_style or nil, dash_sp = dash and dash.dash_sp or nil, gap_sp = dash and dash.gap_sp or nil})
end
-- The transform a table is painted under (graphicx's \scalebox, \resizebox and \rotatebox, rotating's sidewaystable:
-- \pdfextension save, setmatrix{a b c d}, restore), followed in paint order: each setmatrix maps the page around the
-- point where it stands, {a, b, c, d, x_sp, y_sp} (the point in the coordinates of origin_sp), outermost first.
-- A row records the transforms in force where its box is painted (papers3:0789, papers5:1263: scaled tables).
local whatsit_id = node.id('whatsit')
local pdf_save, pdf_restore = node.subtype('pdf_save'), node.subtype('pdf_restore')
local pdf_setmatrix = node.subtype('pdf_setmatrix')
local function transform_step(state, n, x, y)
  if n.id ~= whatsit_id then return end
  if n.subtype == pdf_save then
    state.saves[#state.saves + 1] = #state.transforms
  elseif n.subtype == pdf_restore and #state.saves > 0 then
    local keep = table.remove(state.saves)
    for index = #state.transforms, keep + 1, -1 do state.transforms[index] = nil end
  elseif n.subtype == pdf_setmatrix then
    local a, b, c, d = (n.data or ''):match('^%s*(%S+)%s+(%S+)%s+(%S+)%s+(%S+)%s*$')
    a, b, c, d = tonumber(a), tonumber(b), tonumber(c), tonumber(d)
    if a and b and c and d then state.transforms[#state.transforms + 1] = {a, b, c, d, x, y} end
  end
end
local function transforms_copy(state)
  if #state.transforms == 0 then return nil end
  local copy = {}
  for index, matrix in ipairs(state.transforms) do copy[index] = {table.unpack(matrix)} end
  return copy
end
local function paint(head, parent, origin_x, origin_y, state, in_row, cell_id)
  local cursor, vertical = 0, parent.id == vlist
  for n in node.traverse(head) do
    local x, y = origin_x + (vertical and 0 or cursor), origin_y + (vertical and cursor or 0)
    local id = node.has_attribute(n, table_attr) or in_row
    -- A node is in a row of its own table only: a nested table's \hline lies in a row of the
    -- table around it but between its own rows (fourth cohort 1086).
    local own_row = in_row and in_row == id
    local modern = contexts[id] and contexts[id].modern
    if state.colors then require('relatex').flow.color_step(state.colors, n) end
    if n.id == math_node then state.formulas = (state.formulas or 0) + (n.subtype == 0 and 1 or -1) end
    transform_step(state, n, x, vertical and y or y + parent.height)
    local height, depth = extent(n, parent)
    local width = n.id == rule and n.width == -1073741824 and parent.width or n.width
    if modern and n.id == node.id('glue') and n.leader then leader_paint(n, parent, x, y, state, in_row, id, cell_id) end
    if modern and (n.id == glyph or (n.id == rule and width > 0 and height + depth > 0)) then
      local tally = state.counts[id] or {glyphs = 0, rules = 0, row_glyphs = 0, row_rules = 0}
      state.counts[id] = tally
      local key = n.id == glyph and 'glyphs' or 'rules'
      tally[key] = tally[key] + 1
      if own_row then tally['row_' .. key] = tally['row_' .. key] + 1 end
      local formula = luatexbase.attributes['relatex.math.formula']
      if n.id == glyph then
        local face = face_of(n.font) or {}
        local glyphs = state.glyphs[id] or {}; state.glyphs[id] = glyphs
        local info = face.characters and face.characters[n.char] or {}
        local text = decoder.character(n)
        local virtual_x, virtual_y = virtual_font.offset(n.font, n.char)
        -- The fill the glyph is painted in (the page's colour stack followed in paint order, as a cell fill's), #rrggbb,
        -- black included: its presence says the collector read it, so black is told from unrecorded.
        local ink = state.colors and require('relatex').flow.color_hex(state.colors[#state.colors]) or nil
        local slot = face.format == 'unknown' and not info.index and n.char >= 0 and n.char < 256 and n.char or nil
        glyphs[#glyphs + 1] = {text = text or '[unmapped]', char = n.char, glyph_name = info.name, slot = slot,
          baseline_sp = {x + n.xoffset + virtual_x, y + parent.height - n.yoffset + virtual_y},
          width_sp = expanded(n, n.width),
          font = face.psname or face.fullname or face.name, size_sp = face.size,
          cell = node.has_attribute(n, cell_attr), color = ink,
          -- A glyph under transforms its row does not record (a cell's \begin{sideways}, papers3/0624 Table 8) records
          -- every transform in force where it is painted, as a row does.
          transform = #state.transforms ~= (state.row_transforms or 0) and transforms_copy(state) or nil}
        if not text then
          emit('rich_table', {type = 'glyph_identity', source = 'native-array-cells', table = id,
            font = face.name, filename = face.filename, format = face.format, char = n.char,
            glyph_name = info.name, glyph_index = info.index})
        end
      end
      -- An included graphic is a rule node of its own subtype: it is an image, not rule paint.
      if n.id == rule and not (rule_names[n.subtype] == 'image' or rule_names[n.subtype] == 'box') then
        local top = vertical and y or y + parent.height - height
        local owner = node.has_attribute(n, luatexbase.attributes['relatex.flow.owner'])
        local slot = node.has_attribute(n, luatexbase.attributes['relatex.flow.slot'])
        emit('rich_table', {type = 'rule', source = 'native-array-cells', table = id, page = state.page,
          rect_sp = {x, top, width, height + depth}, width = n.width, height = n.height, depth = n.depth,
          box_height = parent.height, box_depth = parent.depth, box_kind = node.type(parent.id), in_row = not not own_row,
          owner = owner, slot = slot, part = part_of(n), math = node.has_attribute(n, formula) ~= nil,
          -- The fill the rule is painted in (the page's colour stack followed in paint order), #rrggbb: a running rule has
          -- no flow slot, so no rule_paint record (a table's \arrayrulecolor verticals, slides/0005).
          color = state.colors and require('relatex').flow.color_hex(state.colors[#state.colors]) or nil})
      end
    end
    if n.id == hlist or n.id == vlist then
      local child_x = x + (vertical and n.shift or 0)
      local child_y = y + (vertical and 0 or parent.height - n.height + n.shift)
      local row = state.matched[node.direct.todirect(n)]
      local outer_depth, outer_formulas, outer_box = state.row_transforms, state.formulas, state.formula_box
      state.formula_box = not row and (outer_box or (outer_formulas or 0) > 0)
      state.formulas = 0
      if row then row.origin_sp, row.transform, state.row_transforms = {child_x, child_y}, transforms_copy(state), #state.transforms end
      local within = row and row.table or in_row
      if rule_boxes[node.direct.todirect(n)] then within = false end
      paint(n.head, n, child_x, child_y, state, within, cell_boxes[node.direct.todirect(n)] or cell_id)
      state.row_transforms = outer_depth
      state.formulas, state.formula_box = outer_formulas, outer_box
    elseif n.id == disc then
      -- A retained discretionary replacement has real horizontal advance (for
      -- example the hyphens in authored case labels). Its glyphs and its width
      -- must both participate in the parent list's coordinates.
      cursor = cursor + paint(n.replace, parent, x, y, state, in_row, cell_id)
    end
    if n.id == node.id('glue') then cursor = cursor + effective_glue(n, parent)
    elseif n.id == node.id('kern') then cursor = cursor + kern_width(n)
    -- microtype's protrusion: a margin kern hangs a line's first glyph out ('(' or 'w' starting a
    -- line in a p cell, papers2 0309), so the glyphs after it lie where the PDF paints them.
    elseif n.id == node.id('margin_kern') then cursor = cursor + n.width
    elseif n.id == hlist or n.id == vlist or n.id == glyph or n.id == rule then
      if n.id == glyph then width = expanded(n, width) end
      cursor = cursor + (vertical and height + depth or width)
    end
  end
  return cursor
end
function M.capture(box, page)
  -- The page's colour stack as it starts (the shipout walk follows it after this capture).
  local flow = require('relatex').flow
  local state = {page = page, counts = {}, matched = {}, glyphs = {}, colors = flow and flow.color_stack(),
    transforms = {}, saves = {}}
  cell_boxes, rule_boxes = {}, {}
  scan(box.head, page, state.matched, nil, nil, box.id == vlist)
  paint(box.head, box, 0, 0, state, false)
  local rows = {}
  for _, row in pairs(state.matched) do rows[#rows + 1] = row end
  -- Rows on one baseline (the tabulars of \and-separated authors) keep their left-to-right order: the order of pairs
  -- over state.matched is not the same from one run to the next.
  table.sort(rows, function(a, b)
    if a.origin_sp[2] ~= b.origin_sp[2] then return a.origin_sp[2] < b.origin_sp[2] end
    if a.origin_sp[1] ~= b.origin_sp[1] then return a.origin_sp[1] < b.origin_sp[1] end
    if (a.table or 0) ~= (b.table or 0) then return (a.table or 0) < (b.table or 0) end
    -- Rows still equal (printed at one position) keep the order TeX set them in.
    return row_serial[a] < row_serial[b]
  end)
  for _, row in ipairs(rows) do emit('rich_table', {type = 'row', source = 'native-array-cells', snapshot = row}) end
  for id, counts in pairs(state.counts) do
    local ctx = contexts[id]
    if ctx and ctx.modern and not preamble_emitted[id] then
      preamble_emitted[id] = true
      local meta = ctx.rule_meta or {}
      local vrules = (not ctx.tblr) and parse_preamble_vrules(ctx.preamble) or nil
      if vrules or meta.rule_width_sp ~= nil or meta.double_rule_sep_sp ~= nil or meta.booktabs_rules ~= nil then
        emit('rich_table', {type = 'preamble', source = 'native-array-cells', table = id,
          preamble = ctx.preamble, vrules = vrules,
          rule_width_sp = meta.rule_width_sp, double_rule_sep_sp = meta.double_rule_sep_sp,
          booktabs_rules = meta.booktabs_rules})
      end
    end
    local glyphs = state.glyphs[id] or {}
    for first = 1, #glyphs, 128 do
      local chunk = {}
      for index = first, math.min(first + 127, #glyphs) do chunk[#chunk + 1] = glyphs[index] end
      emit('rich_table', {type = 'glyphs', source = 'native-array-cells', table = id, page = page, glyphs = chunk})
    end
    emit('rich_table', {type = 'presence', source = 'native-array-cells', table = id, page = page, counts = counts})
  end
end
function M.finish()
  assert(#stack == 0 and #core_stack == 0 and #page_stack == 0, 'Unclosed native rich cell')
  emit = nil
end
function M.page_begin()
  page_stack[#page_stack + 1] = tex.getattribute(cell_attr) or -2147483647
  tex.setattribute(cell_attr, -2147483647)
end
function M.page_end()
  local previous = assert(table.remove(page_stack), 'Unbalanced rich table page context')
  tex.setattribute(cell_attr, previous)
end
return M
