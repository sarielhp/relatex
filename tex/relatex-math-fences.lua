-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- The printed heights of the delimiters of \left, \middle and \right, and of \big and its larger forms where LaTeX sets them as
-- one sign (\Uvextensible, with \DocumentMetadata), whose size LuaMML gives in points only (decision 273). A browser chooses a delimiter that covers what is between two of
-- them as TeX does, but reserves the width of the largest one the font has, before it knows how tall the contents are: the round
-- brackets of one line of text stood 0.2 em too far off on both sides. TeX sets a copy of the formula here, whose delimiters are
-- measured; LuaMML's tree gets their heights, in ems of the size they stand in, and the page the width its own font has there.
local M = {}

local fence, mark
local boxes = {}
local kinds = {'head', 'nucleus', 'sub', 'sup', 'num', 'denom', 'degree', 'display', 'text', 'script', 'scriptscript'}

local function names()
  if fence then return end
  fence = node.id('fence')
  for _, name in ipairs({'hlist', 'vlist', 'sub_box'}) do boxes[node.id(name)] = true end
  mark = luatexbase.new_attribute('relatex@fence')
end

-- The delimiters of a list and of the lists in it, each with its number as an attribute. A finished box has none left. (A sub_mlist has
-- its list under two names, head and list: read under both, nested lists took twice the time with every level.)
local function number_fences(list, found)
  for n in node.traverse(list) do
    if n.id == fence and n.delim then
      found[#found + 1] = n
      node.set_attribute(n.delim, mark, #found)
    end
    for _, field in ipairs(kinds) do
      if node.has_field(n, field) then
        local child = n[field]
        if child and node.is_node(child) and not boxes[child.id] then number_fences(child, found) end
      end
    end
  end
end

local function measure(list, heights)
  for n in node.traverse(list) do
    if boxes[n.id] then
      -- The box of a delimiter has the attributes of the delimiter.
      local number = node.get_attribute(n, mark)
      if number then heights[number] = n.height + n.depth else measure(n.head, heights) end
    end
  end
end

-- The heights of the delimiters of a formula by their nodes; nil for a formula without any. list is relatex's copy, not TeX's.
function M.heights(list, style)
  names()
  local found, heights, printed = {}, {}, {}
  number_fences(list, found)
  if #found == 0 then return nil end
  local set = node.mlist_to_hlist(node.copy_list(list), style, false)
  measure(set, heights)
  node.flush_list(set)
  for number, n in ipairs(found) do
    if heights[number] then printed[node.direct.todirect(n.delim)] = heights[number] end
  end
  return printed
end

-- The size of a style (display, text, script, scriptscript, each with its cramped form): 0 text, 1 script, 2 scriptscript.
local sizes = {[0] = 0, 0, 0, 0, 1, 1, 2, 2}

-- Writes the heights into LuaMML's tree, whose operators still know their nodes.
function M.apply(tree, printed)
  if type(tree) ~= 'table' or not printed then return end
  local delimiter = tree[0] == 'mo' and tree.fence and tree[':nodes'] and tree[':nodes'][1]
  local height = delimiter and printed[node.direct.todirect(delimiter)]
  if height and height > 0 and tree.stretchy ~= false then
    -- The size of the letters there: the quad of a small font is wider than its size.
    local letters = font.getfont(node.family_font(1, sizes[tree[':style'] or 2]))
    if letters then tree['data-relatex-height'] = ('%.3f'):format(height / letters.size) end
  end
  for _, child in ipairs(tree) do M.apply(child, printed) end
end

return M
