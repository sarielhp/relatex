-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- QED marks and symbol-box handling extracted from relatex-flow.lua (kernel slimdown, Step 5).
-- Always loaded (tex/relatex-modules.json, slot lua).
local Q = {}
local glyph, rule, hlist, vlist = node.id('glyph'), node.id('rule'), node.id('hlist'), node.id('vlist')
local math_max = _G.math.max

local math_modes = {}
for value, name in pairs(tex.getmodevalues and tex.getmodevalues() or {}) do
  if name == 'math' then math_modes[value], math_modes[-value] = true, true end
end

local qed_spacing = {}
for _, name in ipairs({'glue', 'kern', 'penalty', 'whatsit', 'math', 'dir', 'local_par', 'boundary', 'margin_kern'}) do
  local id = node.id(name)
  if id then qed_spacing[id] = true end
end

function Q.install(M)
  local F = M.flow
  if not F then return end
  local K = F.qed_api
  local symbol_attr, symbol_stack, qed_ids = K.symbol_attr, K.symbol_stack, K.qed_ids
  local qed_symbol_wrapped = false
  local qed_frames, qed_depth, ending = {}, 0, 0

  function F.qed_symbol_wrapped() qed_symbol_wrapped = true end

  function F.unsupported_qed(code)
    code = code or 'unsupported_qed_definition'
    if code == 'unsupported_qed_definition' and qed_symbol_wrapped then return end
    K.emit_qed(code)
  end

  function F.symbol_begin(supported)
    local emit = K.emit()
    if not emit then return end
    symbol_stack[#symbol_stack + 1] = tex.getattribute(symbol_attr) or -2147483647
    if not supported or K.math().current_formula() then
      F.unsupported_qed(supported and 'unsupported_qed_context' or 'unsupported_qed_definition')
      tex.setattribute(symbol_attr, -2147483647)
      return
    end
    local id = K.next_symbol()
    tex.setattribute(symbol_attr, id)
    emit('symbol_candidate', {symbol = id, name = 'qed_open_square'})
  end

  function F.symbol_end()
    if not K.emit() then return end
    assert(#symbol_stack > 0, 'Unbalanced symbol context')
    tex.setattribute(symbol_attr, table.remove(symbol_stack))
  end

  function F.is_symbol_box(n)
    return n.id == hlist and node.has_attribute(n, symbol_attr) ~= nil
  end

  function F.in_qed()
    return qed_depth > 0
  end

  function F.qed_before()
    local wrap = K.emit() ~= nil and qed_depth == 0 and not math_modes[tex.nest.top.mode]
    qed_frames[#qed_frames + 1] = wrap
    if wrap then tex.sprint('\\leavevmode\\directlua{ltd.flow.qed_start()}\\hbox\\bgroup') end
  end

  function F.qed_start()
    symbol_stack[#symbol_stack + 1] = tex.getattribute(symbol_attr) or -2147483647
    local id = K.next_symbol()
    qed_depth = qed_depth + 1
    tex.setattribute(symbol_attr, id)
  end

  function F.qed_after()
    local wrapped = table.remove(qed_frames)
    assert(wrapped ~= nil, 'Unbalanced QED mark')
    if wrapped then tex.sprint('\\egroup\\directlua{ltd.flow.qed_finish()}') end
  end

  local function unmark_symbol(n)
    node.unset_attribute(n, symbol_attr)
    if (n.id == hlist or n.id == vlist) and n.head then
      for inner in node.traverse(n.head) do unmark_symbol(inner) end
    end
  end

  local function qed_content(head, found)
    local character, graphics = K.character(), K.graphics()
    for n in node.traverse(head) do
      if n.id == glyph then
        found.glyphs = found.glyphs + 1
        local text = character(n)
        if type(text) ~= 'string' or text:find('[%w]') then found.letters = true end
      elseif n.id == rule and graphics and graphics.identity(n) then
        found.images = found.images + 1
      elseif n.id == rule then
        found.rules = found.rules + 1
      elseif (n.id == hlist or n.id == vlist) and n.head then
        if F.graphic_of(n) then found.other = true else qed_content(n.head, found) end
      elseif not qed_spacing[n.id] then
        found.other = true
      end
    end
    return found
  end

  local function qed_accept(box, id)
    local emit = K.emit()
    local found = qed_content(box.head, {glyphs = 0, images = 0, rules = 0})
    local f = font.getfont(font.current())
    local quad = f and f.parameters and f.parameters.quad or tex.sp('10pt')
    local small = box.width <= 3 * quad and box.height + box.depth <= 3 * quad
    local one = (found.glyphs > 0 and found.glyphs <= 3 and not found.letters and found.images == 0)
      or (found.glyphs == 0 and found.images == 1) or (found.glyphs == 0 and found.images == 0 and found.rules > 0)
    if small and one and not found.other then
      qed_ids[id] = true
      emit('symbol_candidate', {symbol = id, name = 'qed'})
    else
      unmark_symbol(box)
      emit('diagnostic', {code = 'unsupported_qed_definition'})
    end
  end

  function F.qed_finish()
    qed_depth = qed_depth - 1
    local id = tex.getattribute(symbol_attr)
    tex.setattribute(symbol_attr, table.remove(symbol_stack))
    local box = tex.nest.top.tail
    if not (box and box.id == hlist and node.has_attribute(box, symbol_attr) == id) then
      K.emit()('diagnostic', {code = 'unsupported_qed_definition'})
      return
    end
    qed_accept(box, id)
  end

  function F.proof_ending(on)
    ending = math_max(0, ending + (on and 1 or -1))
  end

  function F.ending_mark(head)
    if not K.emit() or ending == 0 or qed_depth > 0 or not head or head.next then return false end
    if status.output_active then return false end
    if head.id ~= node.id('noad') or head.sub or head.sup then return false end
    local nucleus = head.nucleus
    return nucleus ~= nil and nucleus.id == node.id('math_char')
  end

  function F.wrap_ending_mark(head)
    local id = K.next_symbol()
    local box = node.hpack(head)
    node.set_attribute(box, symbol_attr, id)
    qed_accept(box, id)
    return box
  end

  local function qed_character(n)
    local f = font.getfont(n.font)
    local layout = f and require('relatex-math-remap').font_layout(f.name)
    local code = layout and layout[n.char]
    if code then return utf8.char(code) end
    return K.character()(n)
  end

  function F.qed_item(n, item)
    local graphics = K.graphics()
    local text, image = {}, nil
    local function walk(head)
      for inner in node.traverse(head) do
        if inner.id == glyph then text[#text + 1] = qed_character(inner) or ''
        elseif inner.id == rule and graphics and graphics.identity(inner) then image = graphics.identity(inner)
        elseif (inner.id == hlist or inner.id == vlist) and inner.head then walk(inner.head) end
      end
    end
    walk(n.head)
    if #text > 0 then item.text = table.concat(text) end
    if image then item.image = image end
  end
end

return Q
