-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Native latex-lab note/mark identities; scalar snapshots only.
local M = {}
local mark_attr = luatexbase.new_attribute('relatex.note.mark')
local number_attr = luatexbase.new_attribute('relatex.note.number')
local emit, collector, body
local mark_stack, number_stack = {}, {}

function M.start(writer, context)
  emit, collector = writer, context
end

-- Whether the stream carries printed facts (extension printed-0.1).
function M.printed() return collector ~= nil and collector.printed_labels == true end

-- info: what else is known of the mark, for its entity of the print tree: within_note, a \footnote in a minipage inside the body of another
-- note, words of that body; unlinked, a mark hyperref sets no link on.
function M.mark_begin(id, number, label, printed, info)
  if not emit then return end
  assert(id > 0, 'Missing native footnote mark identity')
  mark_stack[#mark_stack + 1] = tex.getattribute(mark_attr) or -2147483647
  tex.setattribute(mark_attr, id)
  local tree = _G.ltd and _G.ltd.tree
  info = info or {}
  info.mark = id
  if tree then tree.open_box('note_mark', info) end
  emit('note', {type = 'mark', source = M.source or 'latex-lab-footnote-sockets', mark = id,
    number = number, label = label, printed = printed})
end

function M.mark_end()
  if not emit then return end
  local saved = assert(table.remove(mark_stack), 'Unbalanced footnote mark')
  local tree = _G.ltd and _G.ltd.tree
  if tree then tree.close_box('note_mark') end
  tex.setattribute(mark_attr, saved)
end

function M.body_enter(number)
  if not emit then return end
  assert(not body, 'Nested footnote bodies are unsupported')
  local parent = collector.current_parent()
  collector.enter('footnote')
  body = {number = number, entity = collector.current_context(), parent = parent, marks = #mark_stack}
end

function M.in_body() return body ~= nil end

-- Whether the sign of a mark set within the open body is being printed.
function M.in_mark() return body ~= nil and #mark_stack > body.marks end

-- foot: the number of the minipage at whose foot the body is set, nil for one of the page.
function M.body_bind(id, marks, title, printed, foot)
  if not emit then return end
  assert(body and not body.note and id > 0, 'Unbalanced native footnote body')
  body.note = id
  emit('note', {type = 'body', source = M.source or 'latex-lab-footnote-sockets', note = id,
    entity = body.entity, parent = body.parent, number = body.number, marks = marks, title = title or nil, printed = printed,
    foot = foot})
end

function M.body_end()
  if not emit then return end
  assert(body and body.note, 'Unclosed native footnote body')
  collector.leave('footnote')
  body = nil
end

function M.number_begin()
  if not emit then return end
  assert(body and body.note, 'Footnote label outside a body')
  number_stack[#number_stack + 1] = tex.getattribute(number_attr) or -2147483647
  tex.setattribute(number_attr, body.note)
end

function M.number_end()
  if not emit then return end
  local saved = assert(table.remove(number_stack), 'Unbalanced footnote label')
  tex.setattribute(number_attr, saved)
end

function M.identify(n, item)
  local mark, number = node.has_attribute(n, mark_attr), node.has_attribute(n, number_attr)
  if mark then item.note_mark = mark end
  if number then item.note_number = number end
end

-- A formula's note call (\footnote in a display, balls.tex 456 of papers2/0235): the mark's box is in the math
-- list, and the flow already reads it as the note's call. Its MathML reading drops the mark's nodes, so the
-- formula does not print the call a second time; the PDF is untouched (the formula's copy is read). A formula
-- that is all mark (one set inside the mark's own box) is kept as it is.
-- A cell of align sets its formula in braces: the mark is then in the list of an atom's part.
local parts = {'nucleus', 'sub', 'sup', 'num', 'denom'}
local noad, fraction, sub_mlist = node.id('noad'), node.id('fraction'), node.id('sub_mlist')

local function drop_in_parts(n)
  if n.id ~= noad and n.id ~= fraction then return end
  for _, name in ipairs(parts) do
    local part = node.has_field(n, name) and n[name]
    if part and part.id == sub_mlist and part.head then
      local kept = M.drop_marks(part.head)
      if kept ~= part.head then part.head = kept end
    end
  end
end

function M.drop_marks(head)
  local n = head
  while n and node.has_attribute(n, mark_attr) do n = n.next end
  if not n then return head end
  n = head
  while n do
    local following = n.next
    if node.has_attribute(n, mark_attr) then
      head = node.remove(head, n)
      node.flush_node(n)
    else
      drop_in_parts(n)
    end
    n = following
  end
  return head
end

function M.finish()
  assert(not body and #mark_stack == 0 and #number_stack == 0, 'Unclosed footnote capture')
  emit = nil
end

return M
