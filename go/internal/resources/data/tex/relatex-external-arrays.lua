-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Scalar MathML from executed alignment cells, attached only as Lua properties.
-- The engine's lists, dimensions and PDF output are never rewritten.
local M, trees = {}, {}
local colors = require('relatex-math-colors')
local carry = require('relatex-external-convert').carry
local properties = node.get_properties_table()
local hlist, vlist, rule = node.id('hlist'), node.id('vlist'), node.id('rule')
local sub_box, sub_mlist = node.id('sub_box'), node.id('sub_mlist')
local noad, accent, radical, fraction = node.id('noad'), node.id('accent'), node.id('radical'), node.id('fraction')
local choice, style_node, glue, kern = node.id('choice'), node.id('style'), node.id('glue'), node.id('kern')
local branches = {'display', 'text', 'script', 'scriptscript'}
local alignment, cell
for key, name in pairs(node.subtypes(hlist)) do
  if name == 'alignment' then alignment = key end
  if name == 'cell' then cell = key end
end

local function scalar_copy(value)
  if type(value) ~= 'table' then return value end
  local result = {}
  carry(value, result)
  for key, child in pairs(value) do
    if type(key) == 'number' or (type(key) == 'string' and not key:match('^:') and not key:match('^tex:')) then
      if type(child) ~= 'userdata' and type(child) ~= 'function' then result[key] = scalar_copy(child) end
    end
  end
  return result
end

M.scalar_tree = scalar_copy

function M.save(id, tree)
  trees[id] = scalar_copy(tree)
  colors.saved(id, tree)
end

function M.tree(id)
  return trees[id] and colors.adopted(id, scalar_copy(trees[id])) or nil
end

-- Returns true when the list holds a glyph outside every formula (text beside a formula).
local function collect_ids(head, bridge, ids)
  local text = false
  for n in node.traverse(head) do
    local identity = bridge.identity(n)
    if identity and identity.formula then ids[identity.formula] = true
    elseif n.id == node.id('glyph') then text = true end
    if (n.id == hlist or n.id == vlist) and collect_ids(n.head, bridge, ids) then text = true end
  end
  return text
end

local function cell_tree(box, bridge, adopted)
  local ids, count, id = {}, 0
  -- A cell with text beside its formula ($x$ \, . in a tabular) is no scalar formula cell:
  -- the vertical box reader keeps both.
  if collect_ids(box.head, bridge, ids) then return nil end
  -- A formula inside the cell's \text is one the cell's own formula was composed of.
  local nested = {}
  for found in pairs(ids) do
    for child in pairs(bridge.composed and bridge.composed(found) or {}) do nested[child] = true end
  end
  for child in pairs(nested) do ids[child] = nil end
  for found in pairs(ids) do count = count + 1; id = found end
  if count ~= 1 or not trees[id] then return nil end
  local tree = M.tree(id)
  tree[0], tree.display, tree.xmlns = 'mrow', nil, nil
  adopted[id] = true
  return {[0]='mtd', tree}
end

-- Whether a node prints. The glue, kerns and strut of a column do not, and a line as high as its row, outside every formula, belongs
-- to the table; a formula that holds such a line prints it. The formulas found, which may print nothing either, are collected in ids.
local RUNNING = -1073741824
local glyph, disc, whatsit, math_node = node.id('glyph'), node.id('disc'), node.id('whatsit'), node.id('math')
local drawing = {}
for key, name in pairs(node.whatsits and node.whatsits() or {}) do
  if name == 'pdf_literal' or name == 'special' then drawing[key] = true end
end
-- colortbl paints the ground of a cell (\cellcolor, \rowcolor, \columncolor) before the entry: a leader of a rule as high as the row and as
-- wide as the cell with the space of its columns, between two kerns over that space and a skip back. Together they have no width; they
-- are no ink of the entry and no space of the columns.
local function ground(n)
  local leader = n.id == glue and n.leader
  return leader and leader.id == rule and leader.height == RUNNING and leader.depth == RUNNING and n.stretch_order > 0
end

-- The nodes that paint the ground of a cell, by their numbers, and the leader among them; none and nil without a ground.
local number = node.direct.todirect
local function ground_of(box)
  local parts = {}
  for n in node.traverse(box.head) do
    if ground(n) then
      local before, after = n.prev, n.next
      parts[number(n)] = true
      if before and before.id == kern then parts[number(before)] = true end
      if after and after.id == kern then
        parts[number(after)] = true
        if after.next and after.next.id == glue then parts[number(after.next)] = true end
      end
      return parts, n
    end
  end
  return parts
end

-- The colour of the ground of a cell: '#rrggbb', or 'other' for one that is not known; nil without a ground.
local function ground_color(box)
  local _, leader = ground_of(box)
  if not leader then return nil end
  local stack = {colors.current()}
  for n in node.traverse(box.head) do
    if number(n) == number(leader) then return colors.ground(stack[#stack]) end
    if n.id == whatsit then colors.step(stack, n) end
  end
end

local function cell_alignment(box)
  local left, right, ink = false, false, false
  local wrapper, wrappers, painted = nil, 0, ground_of(box)
  for n in node.traverse(box.head) do
    if n.id == glue and not painted[number(n)] and n.stretch > 0 and n.stretch_order > 0 then
      if ink then right = true else left = true end
    elseif n.id == node.id('glyph') or n.id == hlist or n.id == vlist then
      ink = true
      if n.id == hlist then wrapper, wrappers = n, wrappers + 1 end
    end
  end
  if not left and not right and wrappers == 1 then return cell_alignment(wrapper) end
  if left and not right then return 'right' end
  if right and not left then return 'left' end
  return 'center'
end

local blank
local function prints(n, bridge, ids, in_formula)
  local identity = bridge.identity(n)
  if identity and identity.formula then ids[identity.formula] = true end
  if n.id == hlist or n.id == vlist then return not blank(n.head, bridge, ids) end
  if n.id == rule then
    return n.width ~= 0 and (n.height == RUNNING and in_formula or n.height ~= RUNNING and n.height + n.depth ~= 0)
  end
  return n.id == glyph or n.id == disc or n.id == whatsit and drawing[n.subtype] or n.id == glue and n.leader and not ground(n)
end

blank = function(head, bridge, ids)
  local in_formula = false
  for n in node.traverse(head) do
    if n.id == math_node then in_formula = n.subtype == 0
    elseif prints(n, bridge, ids, in_formula) then return false end
  end
  return true
end

-- The entry of a cell that prints nothing. TeX leaves a box without contents for each further column of an entry over several
-- (\multicolumn): the table is not read then.
local function empty_cell(box, bridge, adopted)
  local ids = {}
  if not box.head or not blank(box.head, bridge, ids) then return nil end
  for id in pairs(ids) do adopted[id] = true end
  return {[0]='mtd'}
end

-- The fixed space of a cell before and after what it prints. That of a formula that prints is the formula's own; one that holds only
-- space (@{\quad}, or an entry \hspace{1em}) is counted, and alone in formulas. The room between the two lines of || is theirs, not
-- the columns'; that of an @{...} between two lines is a formula and counts.
local function cell_space(box, bridge)
  local space = {first=0, last=0, formulas=0, ink=false}
  local own, in_formula, printed, behind_line = 0, false, false, nil
  local painted = ground_of(box)
  local function add(width)
    behind_line = behind_line and behind_line + width
    if space.ink then space.last = space.last + width else space.first = space.first + width end
  end
  for n in node.traverse(box.head) do
    if painted[number(n)] then -- no space of the entry
    elseif n.id == math_node then
      if n.subtype == 0 then own, in_formula, printed, behind_line = 0, true, false, nil
      else
        if printed then space.ink, space.last = true, 0 else add(own); space.formulas = space.formulas + own end
        in_formula = false
      end
    elseif n.id == rule and n.width > 0 and n.height == RUNNING and not in_formula then
      if behind_line then add(-behind_line) end
      behind_line = 0
    elseif prints(n, bridge, {}, in_formula) then
      if in_formula then printed = true else space.ink, space.last, behind_line = true, 0, nil end
    else
      if n.id == hlist or n.id == vlist then behind_line = nil end
      local width = n.id == glue and n.stretch_order == 0 and n.width or n.id == kern and n.kern
        or (n.id == hlist or n.id == vlist) and n.width or 0
      if in_formula then own = own + width else add(width) end
    end
  end
  return space
end

-- The spaces of the cells of a row, each with the glue TeX set before it.
local function row_spaces(row, bridge)
  local spaces, skip = {}, 0
  for n in node.traverse(row.head) do
    if n.id == glue then skip = skip + n.width
    elseif n.id == hlist and n.subtype == cell then
      spaces[#spaces + 1] = cell_space(n, bridge)
      spaces[#spaces].skip, skip = skip, 0
    end
  end
  return spaces
end

local function inked(rows, index)
  for _, row in ipairs(rows) do if row[index] and row[index].ink then return row[index] end end
end

-- The space before and after the entries of a column: of the first that prints, or half of a cell's each in one where none does.
local function around(rows, index)
  local entry = inked(rows, index)
  if entry then return entry.first, entry.last end
  for _, row in ipairs(rows) do
    if row[index] then
      local half = (row[index].first + row[index].last - row[index].formulas) / 2
      return half, half
    end
  end
  return 0, 0
end

-- The distances of the columns of a table and the spaces at its sides, where they are not the usual ones of an array, which are the
-- page's own: aligned, split and cases have none at the sides, r@{}l sets both sides of an equation next to each other.
local USUAL_LEAST, USUAL_MOST = 0.75, 1.05
local function column_spaces(rows, columns)
  if columns < 2 then return nil end
  local quad = tex.getmath and tex.getmath('quad', 'text') or 655360
  local left, before = around(rows, 1)
  local distances, usual = {}, left / quad > 0.01
  for index = 2, columns do
    local after, last = around(rows, index)
    local skip = 0
    for _, row in ipairs(rows) do if row[index] then skip = row[index].skip; break end end
    local distance = math.max(0, before + skip + after) / quad
    usual = usual and distance >= USUAL_LEAST and distance <= USUAL_MOST
    distances[index - 1] = ('%.4fem'):format(distance)
    before = last
  end
  usual = usual and before / quad > 0.01
  if usual then return nil end
  return table.concat(distances, ' '), left / quad, before / quad
end

-- The table between the spaces at its sides, which one with distances of its own does not have on the page.
local function between_spaces(tree, left, right)
  if (left or 0) <= 0.01 and (right or 0) <= 0.01 then return tree end
  local row = {[0]='mrow'}
  if left > 0.01 then row[1] = {[0]='mspace', width=('%.4fem'):format(left)} end
  row[#row + 1] = tree
  if right > 0.01 then row[#row + 1] = {[0]='mspace', width=('%.4fem'):format(right)} end
  return row
end

-- An entry that prints nothing but is wider than the space around the others of its column, as \hspace{1em} or \phantom{x}, keeps
-- what it is wider.
local function keep_widths(result, rows, columns)
  for index = 1, columns do
    local other = inked(rows, index)
    for place, row in ipairs(rows) do
      local own = row[index]
      if own and not own.ink then
        local width = other and own.first + own.last - other.first - other.last or own.formulas
        if width > 65536 then result[place][index][1] = {[0]='mspace', width=('%.6fpt'):format(width / 65536)} end
      end
    end
  end
end

-- Two lines are one double line of the page when nothing stands between them and they are no further apart than this: \doublerulesep is 2pt.
local PAIR = 5 * 65536

-- How far a node behind a line of a cell moves the next one away; endless when it is no space.
local function apart(n, box)
  if n.id == glue then return node.effective_glue(n, box) end
  if n.id == kern then return n.kern end
  local space = n.id == math_node or n.id == whatsit or (n.id == hlist or n.id == vlist) and n.width == 0
  return space and 0 or math.huge
end

-- Whether a cell has a line at its left (beyond) and at its right (index), as high as its row: the | of an array is a rule whose
-- height TeX leaves open, beside the cell's contents, which are a formula even in an empty entry. upright counts the rows with a line
-- after each column, rows is the last of each;
-- the lines of two cells side by side are one. twice counts the rows with two in one cell (||), whose table says double; a third, or
-- one further away, is more than it can say.
local function side_lines(box, index, row, upright, rows, twice)
  local place, in_formula, seen, away = index - 1, false, {}, 0
  for n in node.traverse(box.head) do
    if n.id == rule and n.width > 0 and n.height == RUNNING and not in_formula then
      if rows[place] ~= row then upright[place], rows[place] = (upright[place] or 0) + 1, row end
      seen[place] = (seen[place] or 0) + 1
      if seen[place] > 1 then twice[place] = (twice[place] or 0) + (seen[place] == 2 and away <= PAIR and 1 or math.huge) end
      away = 0
    else away = away + apart(n, box) end
    if n.id == math_node then in_formula, place = n.subtype == 0, index
    elseif (n.id == hlist or n.id == vlist) and n.width ~= 0 or n.id == node.id('glyph') then place = index end
  end
end

-- The lines between count parts of a table that has all pieces of them, as MathML writes them (nil without one); double, for two side by
-- side, is relatex's own word.
local function between(lines, count, pieces, twice, dashed)
  local written, any = {}, false
  for index = 1, count - 1 do
    local solid = (lines[index] or 0) >= pieces
    written[index], any = solid and (twice[index] and 'double' or dashed[index] and 'dashed' or 'solid') or 'none', any or solid
  end
  return any and table.concat(written, ' ') or nil
end

-- The lines TeX printed in a table: between its columns, between its rows, and around it when all four are there. upright and across
-- count the pieces of the lines after each column and row, 0 for those before the first; an upright line has one in every row.
-- False when it cannot say the lines: one beside some of the rows only, or around a part of the table, or two at its left or right.
-- Of several lines above or below the table, or far apart between two rows, it says one: a table with one line is worth more to a reader
-- than letters without a table. pairs are the places between rows with two lines close together.
local function record_lines(result, columns, upright, across, twice, pairs_across, dashed, dashes)
  local rows, around = #result, 0
  for place, count in pairs(upright) do if place > columns or count < rows then return false end end
  for place, count in pairs(twice) do if place < 1 or place >= columns or count ~= rows then return false end end
  for _, line in ipairs({upright[0] or 0, upright[columns] or 0, across[0] or 0, across[rows] or 0}) do
    if line > 0 then around = around + 1 end
  end
  if around % 4 ~= 0 then return false end
  local kinds = 0
  for _, line in pairs({dashed[0], dashed[columns], dashes[0], dashes[rows]}) do kinds = kinds + (line and 1 or 0) end
  if kinds % 4 ~= 0 then return false end
  result.columnlines, result.rowlines = between(upright, columns, rows, twice, dashed), between(across, rows, 1, pairs_across, dashes)
  if around == 4 then result.frame = kinds == 4 and 'dashed' or 'solid' end
  return true
end

-- Rows that end early get the entries they leave out, and the columns at the end that no row prints anything in and that have no width
-- (amsmath closes every row of aligned with one) are left out. widths are those of the columns.
local function level_rows(result, widths)
  local columns = 0
  for _, row in ipairs(result) do
    for index, value in ipairs(row) do if value[1] or (widths[index] or 0) > 0 then columns = math.max(columns, index) end end
  end
  for _, row in ipairs(result) do
    for index = #row, columns + 1, -1 do row[index] = nil end
    for index = #row + 1, columns do row[index] = {[0]='mtd'} end
  end
  return columns
end

-- The alignment of the columns: that of the entries that print something, or of the cells of an empty column. In a row that sets one
-- otherwise the entry has its own.
local function align(result, sides, columns)
  local common = {}
  for index = 1, columns do
    for row in ipairs(result) do common[index] = common[index] or result[row][index][1] and sides[row][index] end
    common[index] = common[index] or sides[1][index] or 'center'
  end
  for row, entries in ipairs(result) do
    for index, value in ipairs(entries) do
      if value[1] and sides[row][index] ~= common[index] then value.columnalign = sides[row][index] end
    end
  end
  result.columnalign = table.concat(common, ' ')
end

-- The box of an alignment without the boxes around it that hold nothing else, as amsmath's split puts one around its rows.
local function unwrapped(box)
  while box and box.id == vlist do
    local inner, others
    for n in node.traverse(box.head) do
      if n.id == vlist and not inner then inner = n elseif n.id == vlist or n.id == hlist or n.id == rule then others = true end
    end
    if not inner or others then return box end
    box = inner
  end
end

-- What a box holds beside glue without leaders and the marks of colours, which print nothing: its nodes in order.
local function held(box)
  local nodes = {}
  for n in node.traverse(box.head) do
    if n.id ~= whatsit and (n.id ~= glue or n.leader) then nodes[#nodes + 1] = n end
  end
  return nodes
end

-- An upright line of arydshln, which hangs in a box of no size at the line's place: how high it is and whether it is dashed, nil for anything
-- else. The line is one rule, or dashes with a leader of them.
local function hanging_line(box)
  if box.id ~= vlist or box.width ~= 0 or box.height ~= 0 or box.depth ~= 0 then return nil end
  local inner = held(box)
  local raised = #inner == 1 and inner[1].id == hlist and held(inner[1])
  local line = raised and #raised == 1 and raised[1].id == vlist and raised[1]
  if not line then return nil end
  local dashed = false
  for _, n in ipairs(held(line)) do
    if n.id == glue and n.leader.id == vlist then dashed = true elseif n.id ~= rule then return nil end
  end
  return line.height + line.depth, dashed
end

-- The upright lines a row of arydshln's draws: those before the \hss of an entry stand at its left, the others at its right. Adds to lines, by
-- the column each stands after, the heights of the pieces side by side; false when the row holds anything else, or pieces of two kinds in
-- one line.
local function hanging_lines(row, lines)
  local column = 0
  for entry in node.traverse(row.head) do
    if entry.id == hlist then
      local place, away = column, math.huge
      column = column + 1
      for n in node.traverse(entry.head) do
        if n.id == glue and not n.leader then
          if n.stretch_order > 0 and n.shrink_order > 0 then place, away = column, math.huge else away = away + n.width end
        elseif n.id ~= whatsit then
          local height, dashed = hanging_line(n)
          if not height then return false end
          local own = lines[place] or {}
          lines[place] = own
          if away > 0 then own[#own + 1] = {height=0, dashed=dashed, away=away} end
          if own[#own].dashed ~= dashed then return false end
          own[#own].height, away = own[#own].height + height, 0
        end
      end
    elseif entry.id ~= glue then return false end
  end
  return true
end

-- arydshln ends every array with rows of its own: two for the upright lines, without height, and one of a single entry, a rule of no width and
-- height, as deep as arydshln measured the last row, over which it is drawn back up. They are no rows of the table. The result has their
-- numbers and the lines; it is empty for any other end.
local function closing_rows(box)
  local found, lines, last = {}, {}, nil
  for row in node.traverse(box.head) do if row.id == hlist and row.subtype == alignment then last = row end end
  local entry = last and last.height <= 0 and last.head
  while entry and entry.id == glue do entry = entry.next end
  local strut = entry and entry.id == hlist and entry.subtype == cell and entry.head
  if not strut or strut.id ~= rule or strut.width ~= 0 or strut.height ~= 0 or strut.depth ~= last.depth or strut.next then return found, lines end
  for other in node.traverse(entry.next) do if other.id ~= glue then return found, lines end end
  found[number(last)] = true
  local row, count = last.prev, 0
  while row and count < 2 and (row.id == glue or row.id == hlist and row.subtype == alignment and row.height == 0 and row.depth == 0) do
    if row.id == hlist then
      if not hanging_lines(row, lines) then return {}, {} end
      found[number(row)], count = true, count + 1
    end
    row = row.prev
  end
  return found, lines
end

-- Counts arydshln's upright lines as the lines of every row of the table they stand in, height being that of its rows and lines without the
-- room between two \hline, where arydshln draws none. False when one is shorter, which stands beside some of the rows only, or when more
-- than two stand side by side, or two far apart.
local function count_hanging(lines, height, rows, upright, twice, dashed)
  for place, own in pairs(lines) do
    if #own > 2 or own[2] and own[2].away > PAIR then return false end
    for _, line in ipairs(own) do if line.height < height - 65536 then return false end end
    upright[place], dashed[place] = rows, own[1].dashed
    if own[2] then twice[place] = rows end
  end
  return true
end

-- The height of the rows and lines of a table up to one more node; the room behind a line counts only when no other line follows it.
local function added_height(n, box, height, line_before, room)
  if n.id == glue then
    local width = node.effective_glue(n, box)
    if line_before then return height, true, room + width end
    return height + width, false, 0
  elseif n.id == kern then
    if line_before then return height, true, room + n.kern end
    return height + n.kern, false, 0
  elseif n.id == rule then return height + math.max(0, n.height + n.depth), true, 0
  elseif n.id == hlist or n.id == vlist then return height + room + n.height + n.depth, false, 0 end
  return height, line_before, room
end

-- Whether a row is arydshln's \hdashline: an entry of dashes with a leader of them, as wide as the table, and nothing else.
local function dashed_across(row, box)
  local width, leaders = 0, 0
  for entry in node.traverse(row.head) do
    if entry.id == hlist then
      for n in node.traverse(entry.head) do
        if n.id == glue then
          if n.leader and n.leader.id == hlist then
            for _, dash in ipairs(held(n.leader)) do if dash.id ~= rule then return false end end
            leaders = leaders + 1
          end
          width = width + node.effective_glue(n, entry)
        elseif n.id == rule then width = width + n.width
        elseif n.id ~= whatsit then return false end
      end
    elseif entry.id ~= glue then return false end
  end
  return leaders == 1 and width >= box.width - 65536
end

local function alignment_tree(box, bridge)
  box = unwrapped(box)
  if not box then return end
  local closing, hanging = closing_rows(box)
  local result, adopted, sides, widths, spaces = {[0]='mtable'}, {}, {}, {}, {}
  local y, previous = box.height, nil
  local upright, rows, across, twice, pairs_across, line = {}, {}, {}, {}, {}, nil
  local dashed, dashes, height, line_before, room, ended = {}, {}, 0, false, 0, false
  -- Several lines between two rows are dashed only when all of them are.
  local function line_across(is_dashed)
    local place = #result
    across[place] = (across[place] or 0) + 1
    pairs_across[place], line = across[place] == 2 and line - y <= PAIR or nil, y
    dashes[place] = is_dashed and (across[place] == 1 or dashes[place]) or nil
  end
  for row in node.traverse(box.head) do
    if closing[number(row)] then ended = true elseif not ended then height, line_before, room = added_height(row, box, height, line_before, room) end
    if row.id == hlist or row.id == vlist then y = y - row.height
    elseif row.id == kern then y = y - row.kern
    elseif row.id == glue then y = y - node.effective_glue(row, box)
    elseif row.id == rule and row.height + row.depth > 0 and (row.width == RUNNING or row.width >= box.width - 1) then
      line_across(false)
    end
    if row.id == hlist and row.subtype == alignment and not closing[number(row)] and dashed_across(row, box) then
      line_across(true)
    elseif row.id == hlist and row.subtype == alignment and not closing[number(row)] then
      -- An ooalign relation/decoration uses coincident baselines, not table
      -- rows. Let the native box adapter retain those physical placements.
      if previous and y >= previous - 1 then return end
      previous = y
      local xml, row_sides = {[0]='mtr'}, {}
      for column in node.traverse(row.head) do
        if column.id == hlist and column.subtype == cell then
          local value = empty_cell(column, bridge, adopted) or cell_tree(column, bridge, adopted)
          if not value then return end
          value.ground = ground_color(column)
          xml[#xml + 1] = value
          row_sides[#xml], widths[#xml] = cell_alignment(column), column.width
          side_lines(column, #xml, #result + 1, upright, rows, twice)
        end
      end
      if #xml == 0 then return end
      spaces[#spaces + 1] = row_spaces(row, bridge)
      result[#result + 1], sides[#result + 1] = xml, row_sides
    elseif (row.id == hlist or row.id == vlist) and not closing[number(row)] and not blank(row.head, bridge, {}) then return
    end
    if row.id == hlist or row.id == vlist then y = y - row.depth end
  end
  local columns = #result > 0 and level_rows(result, widths) or 0
  if columns > 0 then
    align(result, sides, columns)
    local left, right
    result.columnspacing, left, right = column_spaces(spaces, columns)
    keep_widths(result, spaces, columns)
    if not count_hanging(hanging, height, #result, upright, twice, dashed) then return end
    if not record_lines(result, columns, upright, across, twice, pairs_across, dashed, dashes) then return end
    return between_spaces(result, left, right), adopted
  end
end

-- TeX centres the box of \vcenter in its line, as the page does a table. That of aligned[t] or array[b] stands on the line of one of
-- its rows: how far its middle is from where the page puts it. A sign made of rows (\mathrel{\vbox{...}}) is no table; a brace
-- (\underbrace, an operator) and an arrow over a formula, drawn with leaders, stay what they are.
local noad_kinds = {}
for key, name in pairs(node.subtypes(noad) or {}) do noad_kinds[name] = key end
local operators = {}
for name, key in pairs(noad_kinds) do if name:match('^op') and name ~= 'open' then operators[key] = true end end
local stretched
stretched = function(head)
  for n in node.traverse(head) do
    if n.id == glue and n.leader and not ground(n) or (n.id == hlist or n.id == vlist) and stretched(n.head) then return true end
  end
  return false
end
local function on_its_line(tree, box, owner, style)
  if not owner or owner.id ~= noad or owner.subtype == noad_kinds.vcenter then return tree end
  if stretched(box.head) or operators[owner.subtype] then return tree end
  if owner.subtype ~= noad_kinds.ord and owner.subtype ~= noad_kinds.inner then
    -- The one sign that is known by its two rows, as breqn and older packages build it: \cong (decision 236).
    return require('relatex-math-arrows').congruent(tree) and tree or nil
  end
  local axis = tex.getmath and tex.getmath('axis', branches[style // 2 + 1]) or 0
  local offset = (box.height - box.depth) // 2 - axis
  if math.abs(offset) <= 65536 then return tree end
  local function points(value) return ('%.6fpt'):format(value / 65536) end
  return {[0]='mpadded', width=points(box.width), height=points(box.height), depth=points(box.depth), voffset=points(offset), tree}
end

local walk
local function kernel(value, bridge, adopted, style, owner)
  if not value then return end
  if value.id == sub_mlist then walk(value.head, bridge, adopted, style); return end
  if value.id ~= sub_box then return end
  local tree, children = alignment_tree(value.head, bridge)
  tree = tree and on_its_line(tree, value.head, owner, style)
  if not tree then return end
  local props = properties[value] or {}
  if props.mathml_table ~= nil then return end
  props.mathml_table = tree
  properties[value] = props
  for id in pairs(children) do adopted[id] = true end
end

walk = function(head, bridge, adopted, style)
  if not head then return end
  for n in node.traverse(head) do
    if n.id == style_node then style = n.subtype
    elseif n.id == choice then walk(n[branches[style // 2 + 1]], bridge, adopted, style)
    elseif n.id == noad or n.id == accent or n.id == radical then
      kernel(n.nucleus, bridge, adopted, style, n)
      kernel(n.sub, bridge, adopted, style // 4 * 2 + 5)
      kernel(n.sup, bridge, adopted, style // 4 * 2 + 4 + style % 2)
    elseif n.id == fraction then
      kernel(n.num, bridge, adopted, style + 2 - style // 6 * 2)
      kernel(n.denom, bridge, adopted, style // 2 * 2 + 3 - style // 6 * 2)
    end
  end
end

function M.prepare(head, bridge, style)
  local adopted, ids = {}, {}
  walk(head, bridge, adopted, style or 2)
  for id in pairs(adopted) do ids[#ids + 1] = id end
  table.sort(ids)
  return ids
end

return M
