-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Logical spaces are captured before line breaking can remove their glue.
local M = {}
local owner_attr = luatexbase.new_attribute('relatex.flow.owner')
local slot_attr = luatexbase.new_attribute('relatex.flow.slot')
local reference_attr = luatexbase.new_attribute('relatex.flow.reference')
local fragment_attr = luatexbase.new_attribute('relatex.flow.fragment')
local symbol_attr = luatexbase.new_attribute('relatex.flow.symbol')
-- 1 on a glyph that shares the slot of the glyph before it: the post-break half of a ligature a line
-- break split (broken_slots). It is shipped text, but its slot is already read.
local echo_attr = luatexbase.new_attribute('relatex.flow.echo')
-- A run-in heading's title (\@svsechd), set at the start of the paragraph it opens.
local runin_attr = luatexbase.new_attribute('relatex.flow.runin')
-- A display's tag: the material amsmath's \maketag@@@ (or the kernel's \@eqnnum) sets, never an
-- \eqref's number, which is formatted the same way in the text (approved 2026-11-10).
local tag_attr = luatexbase.new_attribute('relatex.flow.tag')
-- The owner and slot a footnote call's glyph had in its own box before a formula that holds the box
-- (a \footnote in a display, a matrix or $..$) took the glyph over: the call's box is then read as a
-- flow occurrence of its own, beside the formula's (M.retained).
local note_owner_attr = luatexbase.new_attribute('relatex.flow.note_owner')
local note_slot_attr = luatexbase.new_attribute('relatex.flow.note_slot')
local glyph, rule, glue, hlist, vlist, disc = node.id('glyph'), node.id('rule'), node.id('glue'), node.id('hlist'), node.id('vlist'), node.id('disc')
local penalty = node.id('penalty')
local kern = node.id('kern')
local math_node = node.id('math')
local margin_kern = node.id('margin_kern')
-- LuaTeX's init and select discretionaries: the pair a ligature over two hyphenation points makes.
local first_disc, second_disc
for id, name in pairs(node.subtypes('disc')) do
  if name == 'first' then first_disc = id elseif name == 'second' then second_disc = id end
end
local emit, math, character, owner, reference = nil, nil, nil, 0, 0
local layout_discretionary
local notes, graphics
local reference_stack = {}
local symbol_stack, symbol, qed_ids = {}, 0, {}
local pending_diagnostics = {}
local owner_contexts = {}
-- The owners that are a footnote call's own box (one text item with a note mark).
local call_boxes = {}
local math_max = _G.math.max

M.qed_api = {
  symbol_attr = symbol_attr,
  symbol_stack = symbol_stack,
  qed_ids = qed_ids,
  owner_attr = owner_attr,
  slot_attr = slot_attr,
  emit = function() return emit end,
  math = function() return math end,
  character = function() return character end,
  graphics = function() return graphics end,
  queue_qed = function(code) pending_diagnostics[#pending_diagnostics + 1] = code end,
  emit_qed = function(code)
    if emit then emit('diagnostic', {code = code})
    else pending_diagnostics[#pending_diagnostics + 1] = code end
  end,
  next_symbol = function() symbol = symbol + 1; return symbol end,
}

function M.start(writer, bridge, decoder, discretionary_reader, note_reader, graphic_reader)
  emit, math, character = writer, bridge, decoder
  layout_discretionary = discretionary_reader
  notes, graphics = note_reader, graphic_reader
  for _, code in ipairs(pending_diagnostics) do emit('diagnostic', {code = code}) end
  pending_diagnostics = {}
end

-- The run-in title's glyphs carry runin_attr: the reader keeps them apart from the body (decision 088, amendment).
function M.runin_title(on)
  tex.setattribute(runin_attr, on and 1 or -2147483647)
end

-- \eqref formats its number through \tagform@ too: inside it, a tag macro marks nothing.
local tag_suppressed, tag_saved = 0, {}
function M.equation_tag(on)
  if on then
    tag_saved[#tag_saved + 1] = tex.getattribute(tag_attr) or -2147483647
    if tag_suppressed == 0 then tex.setattribute(tag_attr, 1) end
  else
    tex.setattribute(tag_attr, table.remove(tag_saved) or -2147483647)
  end
end
function M.equation_reference(on)
  tag_suppressed = math_max(0, tag_suppressed + (on and 1 or -1))
end

function M.reference_begin(target, selector)
  if not emit then return end
  -- A reference inside a probed value is no reference of the paper; its end pops the marker.
  if require('relatex-probe').active then reference_stack[#reference_stack + 1] = false; return end
  reference = reference + 1
  reference_stack[#reference_stack + 1] = tex.getattribute(reference_attr) or -2147483647
  tex.setattribute(reference_attr, reference)
  emit('reference', {reference = reference, target = target, selector = selector})
end

-- cleveref: the labels one \cref call names, in the order its hyperlinks open.
local cref_queue = {}
function M.cref_labels(first, second)
  cref_queue = {first, second}
end
function M.cref_begin()
  M.reference_begin(table.remove(cref_queue, 1) or '', '\\cref')
end

-- hyperref's \autoref: the label it names, kept for the span its patched number opens.
local autoref_target = ''
function M.autoref_label(label)
  autoref_target = label
end
function M.autoref_begin()
  M.reference_begin(autoref_target, '\\@firstoffive')
end

function M.reference_end()
  if not emit then return end
  assert(#reference_stack > 0, 'Unbalanced reference context')
  local saved = table.remove(reference_stack)
  if saved ~= false then tex.setattribute(reference_attr, saved) end
end

-- QED marks and symbol-box handling live in relatex-flow-qed.lua (slot lua).

-- A graphic without an inspectable source (a TikZ picture) is one item, like a symbol box:
-- its labels are part of the figure, not prose. The attribute exists once graphics load.
function M.graphic_of(n)
  if n.id ~= hlist and n.id ~= vlist then return nil end
  local attr = luatexbase.attributes['relatex.graphic.unsupported']
  return attr and node.has_attribute(n, attr) or nil
end

-- A picture contained in the current material. Material typeset inside a picture (a diagram's
-- cell formula) carries that picture's attribute itself; only a different picture is contained.
function M.contained_graphic(n)
  local id = M.graphic_of(n)
  if not id then return nil end
  return id ~= tex.getattribute(luatexbase.attributes['relatex.graphic.unsupported']) and id or nil
end

local function count_rules(head)
  local count = 0
  for n in node.traverse(head) do
    if n.id == rule then count = count + 1 end
    if n.id == hlist or n.id == vlist then count = count + count_rules(n.head) end
  end
  return count
end

local function literal_hyphen_pair(n)
  local before, replacement = n.pre, n.replace
  return before and replacement and before.id == glyph and replacement.id == glyph
    and not before.next and not replacement.next and before.char == 45
    and replacement.char == 45 and before.font == replacement.font
end

local function literal_hyphen(n)
  local before, replacement = n.pre, n.replace
  if literal_hyphen_pair(n) then
    for _, attribute in ipairs{owner_attr, slot_attr, reference_attr, fragment_attr} do
      node.set_attribute(before, attribute, node.has_attribute(replacement, attribute) or -2147483647)
    end
  end
end

-- The characters a glyph spells: a ligature glyph (ff, ffi) names the glyphs it was built from.
local function spelled(g)
  local count = 0
  for c in node.traverse_id(glyph, g.components) do count = count + spelled(c) end
  return count > 0 and count or 1
end

-- A line broken at a discretionary ships its pre/post lists instead of the replace list, so
-- text held only by the replacement (an ff/ffi ligature or an en dash spanning the break)
-- lost its slot. Give the replacement's slots, in order, to the pre-break glyphs, then to the
-- post-break glyphs; a trailing pre glyph beyond the slots is the inserted hyphen and stays
-- layout-only. A ligature glyph spells several characters ("ef-fects": one ff glyph in the
-- replacement, f- before the break and f after it): its slot serves one glyph per character,
-- so the post-break piece is owned too (papers6/0689 read "efects"); the inserted hyphen then
-- stays layout-only whatever the slots left. An unbroken line still ships the replacement itself.
-- The second disc of a ligature's pair (LuaTeX's select discretionary, `second_disc`) never ships its replacement
-- unbroken; broken there, its replacement ends the line (the pre-break text: "suff-" over an f + fi ligature) and its
-- post-break list starts the next. Both stand for the first disc's replacement (the whole ligature), so they take its
-- slots (`source`, the first disc); a hyphen in that replacement is then the inserted one.
local function broken_slots(n, source)
  source = source or n
  local before = source == n and n.pre or n.replace
  local slots, echoes, ligature = {}, {}, false
  local first_slot, last_slot
  for g in node.traverse_id(glyph, source.replace) do
    local id, slot = node.has_attribute(g, owner_attr), node.has_attribute(g, slot_attr)
    if id == owner and slot then
      first_slot = first_slot or slot
      last_slot = slot
      for copy = 1, spelled(g) do
        slots[#slots + 1] = g
        echoes[#slots] = copy > 1
      end
      ligature = ligature or spelled(g) > 1
    end
  end
  if #slots == 0 or literal_hyphen_pair(source) then return end
  local ok_disc, text_disc = pcall(require, 'relatex-text-discretionary')
  local index, first_glyph = 1, nil
  for _, list in ipairs({before, n.post}) do
    for g in node.traverse_id(glyph, list) do
      if index > #slots then return end -- record nothing rather than name glyphs that never got an owner
      local inserted = ok_disc and text_disc.inserted_hyphen(g, list == before, ligature, n.post ~= nil, index - 1)
        or (ligature and (g.char == 45 or g.char == 8208) and list == before)
      if node.has_attribute(g, owner_attr) == nil and not inserted then
        for _, attribute in ipairs{owner_attr, slot_attr, reference_attr, fragment_attr} do
          node.set_attribute(g, attribute, node.has_attribute(slots[index], attribute) or -2147483647)
        end
        if echoes[index] then node.set_attribute(g, echo_attr, 1) end
        first_glyph = first_glyph or g
        index = index + 1
      end
    end
  end
  if ok_disc then text_disc.observe(source, before, n.post, owner, first_slot, last_slot, ligature, character, first_glyph) end
end

-- A line broken at a discretionary ends in the hyphen the break inserted: TeX moves the
-- pre-break list into the line before the emptied discretionary node, so the last glyph
-- (past glue, penalties, kerns and empty discretionaries; or inside a disc's own pre list)
-- is a layout-only glyph owned by no slot (paper 68: "interfer-" / "ence"). microtype's protrusion
-- puts a margin kern after it (book 0003: "triangula-" / "tion" in a table-cell minipage).
local function hyphenated_line(line)
  local last
  for n in node.traverse(line.head) do
    local empty_disc = n.id == disc and n.pre == nil and n.post == nil and n.replace == nil
    if n.id ~= glue and n.id ~= penalty and n.id ~= kern and n.id ~= margin_kern and not empty_disc then last = n end
  end
  if last and last.id == disc then last = last.pre and node.tail(last.pre) end
  return last ~= nil and last.id == glyph and layout_discretionary ~= nil and layout_discretionary(last) and
    node.has_attribute(last, owner_attr) == nil or false
end

-- A paragraph of another entity keeps its glyphs, except those a native display row has just
-- re-identified as its own formula (a display set inside a tcolorbox is typeset into the box's
-- paragraph first; the shipped row is composed later): the row's math flow reads them. That
-- includes the row's equation number, read as text by the paragraph (a display in a minipage).
local function recomposed_math(n, prior, state)
  if state.group ~= 'math' or not prior.items then return false end
  local item = prior.items[node.has_attribute(n, slot_attr)]
  local now = math.identity(n)
  return item and now and (item.type ~= 'math' or item.fragment ~= now.fragment)
end

-- Whether an \item is open: from \@item (which sets the label box) to the paragraph that takes the box. Every box
-- captured meanwhile is the item's label (item_label on its flow_candidate), never a box the author typed at a paragraph's
-- start (`$\bullet$ text`).
-- An open item has the level of the vertical list it stands in, the number of its boxes, and in inner the level of a list
-- inside a box packed on its own (a footnote or a small page in a line of a tabbing) once a paragraph or an item has come
-- there: that paragraph takes no label of the item, and the boxes of its list are none. The items of that list are open
-- inside the item: the last of items is the innermost.
local items = {}

-- The level of the nearest vertical list, and whether a paragraph is open on it: an unrestricted horizontal level above
-- it. \@item packs its label boxes in vertical mode; a box packed inside a paragraph is the paragraph's own
-- (flushleft's `\item\relax` packs no box, papers/0198: the author's `{\color{red}$\blacksquare$} text` is no label).
local vertical_mode, horizontal_mode
for id, name in pairs(tex and tex.getmodevalues and tex.getmodevalues() or {}) do
  if name == 'vertical' then vertical_mode = id elseif name == 'horizontal' then horizontal_mode = id end
end
local function vertical_list()
  local paragraph = false
  for level = horizontal_mode and tex.nest.ptr or -1, 0, -1 do
    local mode = tex.nest[level].mode
    if mode == horizontal_mode then paragraph = true end
    if mode == vertical_mode or mode == -vertical_mode then return level, paragraph end
  end
  return 0, paragraph
end
-- Whether a list on the level stands inside a box packed on the item's list.
local function boxed_in(item, level) return level > item.level and tex.nest[item.level + 1].mode == -horizontal_mode end
-- The innermost open item once the lists deeper than the level are left.
local function item_at(level)
  while #items > 0 and items[#items].level > level do items[#items] = nil end
  return items[#items]
end
function M.item_open()
  local level = vertical_list()
  -- The item before it in its list, and those around a list that stands in no box of theirs, are over.
  local outer = item_at(level - 1)
  while outer and not boxed_in(outer, level) do
    items[#items] = nil
    outer = items[#items]
  end
  if outer and (not outer.inner or level < outer.inner) then outer.inner = level end
  items[#items + 1] = {level = level, boxes = 0}
end

-- The float each caption context belongs to (0 for a caption outside any float).
local caption_floats = {}
function M.caption_entity(entity, float)
  caption_floats[entity] = float
end

-- A caption set as a box (a one-line caption is an \hbox to \hsize) in a float that wrapfig
-- inserts into the next paragraph is that float's caption, not the paragraph's text (cohort 73,
-- third cohort 726). So is a caption of the paragraph's own float: two minipages side by side, each
-- with its picture and one-line caption, are one paragraph line of the float, and each caption keeps
-- its own owner and slots as a caption set as a paragraph (a longer one) already does (papers2/0387
-- Figures 1 and 2: both read as one paragraph of the float, no caption of their own).
local function foreign_caption(prior, state)
  return state.group == 'paragraph' and caption_floats[prior.entity] ~= nil
end

local function foreign_paragraph(n, state)
  local prior = owner_contexts[node.has_attribute(n, owner_attr)]
  -- Of the notes of a page set run-in, one is read at a time (relatex-flow-notes.lua).
  local other = M.run_in and M.run_in(prior, n)
  if other ~= nil then return other end
  -- A paragraph of the same context is one paragraph broken by a display, never foreign. Entity 0 is no
  -- context: every paragraph before the first section has it, so a title page set as a minipage inside a
  -- paragraph (CSL.cls, arXiv 2210.07084) would otherwise read all of it as the enclosing paragraph's. A picture in a
  -- box of its own size is the line's there too (relatex-flow-picture.lua).
  if not prior or (prior.entity == state.entity and (state.entity ~= 0 or n == state.picture)) then return false end
  return (prior.group == 'paragraph' or foreign_caption(prior, state)) and not recomposed_math(n, prior, state)
end

-- A paragraph starts at the item `slot` of this owner when the glyph that makes the item belongs to another
-- paragraph owner than the item before it, or when it began a paragraph inside the owner it was read from (a
-- minipage's paragraphs, repacked once by the cell and again by the table that holds it). `slot` is the
-- observable the reading binds to the item: the paragraph breaks of a table cell come from it.
local function paragraph_boundary(n, state)
  if state.group ~= 'paragraph' then return end
  local previous = node.has_attribute(n, owner_attr)
  local context = owner_contexts[previous]
  local slot = #state.items + 1
  if context and context.group == 'align_set' then state.cell_text = slot end
  if not context or context.group ~= 'paragraph' then return end
  -- A small page behind text of the cell itself stands on its line, whatever paragraph another cell ended with.
  local beside = state.cell_text == slot - 1 and slot > 1 and state.items[slot - 1].table_cell and not (state.breaks and state.breaks[slot - 1])
  if state.paragraph and state.paragraph ~= previous and #state.items > 0 and not beside then
    state.space = ' '
    state.starts[slot] = true
    emit('slot_fact', {type='paragraph_boundary',
      owner=owner, previous_owner=state.paragraph, next_owner=previous, slot=slot})
  elseif #state.items > 0 and context.starts and context.starts[node.has_attribute(n, slot_attr)] then
    state.starts[slot] = true
    emit('slot_fact', {type='paragraph_boundary',
      owner=owner, previous_owner=previous, next_owner=previous, slot=slot,
      inherited_slot=node.has_attribute(n, slot_attr)})
  end
  state.paragraph = previous
end

-- state.space_glue of a space only the end of a line stands for.
local LINE_END = {}

local function prior_space(n, item, state)
  local context = owner_contexts[node.has_attribute(n, owner_attr)]
  if not context or context.group ~= 'paragraph' or not context.items then return end
  local original = context.items[node.has_attribute(n, slot_attr)]
  if original and original.type == item.type and original.text == item.text
      and original.table_cell == item.table_cell then
    if original.space == ' ' then return ' ' end
    -- A line TeX broke inside the paragraph where no space stands (behind a slash or a dash, between Chinese characters):
    -- the end of the line is no space. A break at the author's \hfill still parts two words.
    local at = node.has_attribute(n, slot_attr)
    if state.space_glue == LINE_END and at > 1 and not state.starts[#state.items + 1] and (context.fills[at] or 0) <= 0 then return '' end
  end
end

-- A rule with a size running to its box (\vrule in a line, an \hrule across a vbox) is
-- read with the text; its size is known at shipout. Formula and table rules are not,
-- nor the sides of a frame around another paragraph: they belong to no line of it.
local running_size = -1073741824
local function running_rule(n)
  if n.id ~= rule or (n.width <= 0 and n.width ~= running_size) then return false end
  local runs_vertically = n.height == running_size or n.depth == running_size
  if n.width ~= running_size and not runs_vertically then return false end
  -- An \hrule of no height and depth paints nothing.
  if not runs_vertically and n.height + n.depth <= 0 then return false end
  for _, name in ipairs({'relatex.math.formula', 'relatex.table'}) do
    local attribute = luatexbase.attributes[name]
    if attribute and node.has_attribute(n, attribute) then return false end
  end
  return true
end

local function holds_foreign_paragraph(head, state)
  for n in node.traverse(head) do
    if n.id == glyph and foreign_paragraph(n, state) then return true end
    if (n.id == hlist or n.id == vlist) and holds_foreign_paragraph(n.head, state) then return true end
  end
  return false
end

local function frames_paragraph(head, state)
  for n in node.traverse_id(vlist, head) do
    if holds_foreign_paragraph(n.head, state) then return true end
  end
  return false
end

-- \accent sets its accent between two accent kerns that cancel its width (or in a raised box
-- between them): no advance of its own. Its combining mark follows the letter it is set on.
local accentkern
local function accent_set(n)
  if accentkern == nil then
    accentkern = false
    for id, name in pairs(node.subtypes('kern')) do if name == 'accentkern' then accentkern = id end end
  end
  local function accent_kern(k) return k and k.id == node.id('kern') and k.subtype == accentkern and k.kern end
  local after = accent_kern(n.next)
  if not after then return false end
  local net = (accent_kern(n.prev) or 0) + n.width + after
  return net >= -1 and net <= 1
end

local function accented_text(n, state)
  local text = character(n)
  local row = state.under_letter
  local last = row and not accent_set(n) and state.items[#state.items]
  local under = last and M.mark_under and
    M.mark_under(text, require('relatex-text-symbols').accent(n, text), last.text, row.below or (state.raise or 0) < row.raise)
  if under then return under, last end
  local mark = (state.accent_box or accent_set(n)) and require('relatex-text-symbols').accent(n, text)
  if mark then
    state.accent = mark
    return ''
  end
  local accent = state.accent
  state.accent = nil
  if not accent or not text then return text end
  -- The dotless letters carry an accent in place of their dot: Unicode spells í as i + U+0301.
  return (text == 'ı' and 'i' or text == 'ȷ' and 'j' or text) .. accent
end

-- Packing a box converts glue without stretch into a kern: \enspace, \quad and an explicit
-- \hskip in a heading's number or a caption's label arrive here as user kerns. A kern as wide
-- as the font's interword space is a word gap; a thinner one (\thinspace, \;) or a font kern
-- is not.
-- A glue narrower than this fraction of the font's size is no word space.
local HAIRLINE_EM = 0.1
local function hairline(state)
  local parameters = state.font and font.getfont(state.font)
  return parameters and (parameters.size or 0) * HAIRLINE_EM or 0
end

-- The font a word space between two glyphs of one font was set in, when it is another one
-- (\texttt{repeat} \texttt{repeat}: the roman space between two typewriter words, papers4/0919;
-- decided 2026-11-09): the glyphs' font does not set the glue's natural width (its interword space,
-- or that plus its extra space after a sentence) and one declared text font does. Nil otherwise.
local function sets_space(id, width)
  local f = id and font.getfont(id)
  local parameters = (id and font.getparameters and font.getparameters(id)) or (f and f.parameters)
  local space = parameters and parameters.space
  -- An OpenType font's parameters are scaled reals (218234.88sp); its glue rounds them.
  local function near(value) return width - value < 1 and value - width < 1 end
  return space ~= nil and space > 0 and (near(space) or near(space + (parameters.extra_space or 0)))
end
local function foreign_space_style(space, glyph_font)
  if not space or not space.font or not M.text_styles or not M.text_styles.space_font then return end
  if sets_space(space.font, space.width) or sets_space(glyph_font, space.width) or not M.text_styles.identity_of(glyph_font) then return end
  return M.text_styles.space_font(function(id) return sets_space(id, space.width) end)
end

-- A user kern between words of font font_id is a word gap when it is as wide as the font's interword space
-- (\enspace packed into a box), or when it closes a run of adjacent user kerns that reaches the font's narrowest
-- interword space, its space less its shrink: revtex prints a subsubsection reference \thesection\,\thesubsection\,
-- with an empty subsection letter, "II\,\,2" (papers2/0355), a gap as wide as a word space at 8pt as at 10pt.
-- One thin space, a thinner run and a font kern are none. userkern is the kern subtype of a user kern. This reader and
-- relatex-probe's read a printed number alike, so a reference's text is its label's printed number.
function M.kern_gap(n, font_id, userkern)
  if not font_id or not userkern or n.subtype ~= userkern or n.kern <= 0 then return false end
  local parameters = font.getfont(font_id)
  local space = parameters and parameters.parameters and parameters.parameters.space or 0
  if space <= 0 then return false end
  if n.kern >= space then return true end
  local run, before = n.kern, n.prev
  while before and before.id == n.id and before.subtype == userkern and before.kern > 0 do
    run, before = run + before.kern, before.prev
  end
  return run > n.kern and run >= space - (parameters.parameters.space_shrink or 0)
end

local userkern
local function kern_subtype()
  if userkern == nil then
    userkern = false
    for id, name in pairs(node.subtypes('kern')) do if name == 'userkern' then userkern = id end end
  end
  return userkern
end
local function word_gap(n, state)
  if n.id ~= kern or not state.font then return false end
  return M.kern_gap(n, state.font, kern_subtype())
end

-- A positive author kern after a text item (ccicons' \ccby sets \kern0.1em between two symbols) that is no word gap
-- still moves the next glyph: a slot_fact record of type kern holds its width (sp) at the item it follows, by owner and slot, so the
-- word check accepts a native gap that is exactly that kern. Nothing in the node list changes.
local function record_user_kern(n, state)
  if n.id ~= kern or n.kern <= 0 or n.subtype ~= kern_subtype() then return false end
  if #state.items > 0 or (state.gaps or 0) > 0 then
    require('relatex-wide-space').add(state, n.kern)
  end
  local last = state.items[#state.items]
  if last and (last.type == 'text' or last.type == 'math') then
    emit('slot_fact', {type = 'kern', owner = owner, slot = #state.items, width = n.kern})
  end
  return true
end

-- A glue of no natural width takes the width its box sets it to: the \hfil after a table of
-- contents entry's number (\numberline) and the \hss before its page number are packed to as
-- wide a gap as the surrounding text shows. Where that set width (node.effective_glue in the
-- parent box) reaches the font's interword space, the glue is a word space wherever its
-- natural width is zero. A formula's own boxes (a matrix's cells) space math, not reading.
-- TeX rounds a box's glue ratio, so a \hfil packed to the interword space comes out a few
-- thousandths of a point short of it (paper 229: 294126sp for a 294912sp space, 0.3%): a set
-- width within SET_TOLERANCE of the space is that space.
-- The interword glue itself shrinks to its space less its shrink, so a set width that reaches
-- that narrowest word space is one too (a two-digit chapter number fills more of \numberline's
-- box: amsldoc's "10 Error messages" leaves 0.35em).
-- The fonts of formulas have no space: after a formula (a contents entry that ends in $\sqrt{n}$, decision 221) a third of the em counts,
-- which is the space of the text fonts.
local SET_TOLERANCE = 0.01
local function set_word_gap(n, state, box)
  -- Only a horizontal box sets a gap between words: a vertical box's \vss (the raised A of the
  -- \LaTeX logo) is set to a height.
  if not box or box.id ~= hlist or state.group == 'math' or state.role == 'code' or not state.font then return false end
  local parameters = font.getfont(state.font)
  local space = parameters and parameters.parameters.space or 0
  if parameters and space <= 0 then space = (parameters.parameters.quad or 0) / 3 end
  local narrowest = space - (parameters and parameters.parameters.space_shrink or 0)
  return space > 0 and node.effective_glue(n, box) >= narrowest * (1 - SET_TOLERANCE)
    and not (M.formula_part and M.formula_part(box.head))
end

-- Word-space rules an area module registers: a glue or kern its predicate
-- (n, state) accepts is a word space, tested where the paragraph walk tested the rule before, in registration order.
-- soul's leaders (relatex-flow-leaders.lua) are the first.
M.word_space_rules = {}
local function registered_word_space(n, state)
  for _, rule in ipairs(M.word_space_rules) do
    if rule(n, state) then return true end
  end
  return false
end

-- A negative user kern or plain glue (\!, \hskip -1em) that is neither picture positioning nor
-- ulem's \uline leader cancellation reduces the horizontal gap between adjacent glyphs; when the
-- net gap falls to a hairline or below, a pending word space is cancelled (Notation\!\! before
-- amsthm's space, papers/0102; \hskip -1em after \quad, cvpr). Where positive gaps outrun
-- backspaces (acmsmall's \enspace + \labelsep - \labelsep; amsthm's \thm@headsep + \labelwidth
-- - \labelwidth - \labelsep, papers5:1185), a gap still prints.
local function apply_negative_gap(n, state)
  -- A text-only picture's kerns place its text; they take back no word space.
  if not state.font or state.positioned or state.in_vlist then return false end
  local width
  if n.id == kern and kern_subtype() and n.subtype == kern_subtype() then width = n.kern end
  if n.id == glue and (n.subtype == 0 or n.subtype == 13) then width = n.width end
  if not width or width >= 0 or require('relatex-leaders').overlaps(n) then return false end
  -- ulem's \uline sets each word as rule leaders of the word's width (between two overlaps of minus a pixel), then a
  -- kern of minus that width, then the word: the kern takes back its own leaders, not the word space before them
  -- ("shows that the \uline{expected optimism}", papers2/0482). A kern that closes a run of glue and kerns holding
  -- leaders, whose advances it cancels, is no backspace over a gap.
  local before, advance, leaders = n.prev, width, false
  while before and (before.id == glue or before.id == kern) do
    advance = advance + (before.id == glue and before.width or before.kern)
    leaders = leaders or (before.id == glue and before.leader ~= nil)
    before = before.prev
  end
  if leaders and advance == 0 then return false end
  if #state.items > 0 or (state.gaps or 0) > 0 then
    require('relatex-wide-space').add(state, width)
    if (state.gaps or 0) > 0 and state.gap_width <= hairline(state) then
      state.space, state.space_glue, state.gaps = '', nil, 0
    end
  end
  return true
end

-- The rows of an overlay (\ooalign: \baselineskip 0pt and \lineskiplimit -\maxdimen, the circle
-- of \textcircled over its digit) share one baseline: the interline glue after a row takes back
-- its depth and the next row's height, so the next row starts no lower. Such a row ends no word. Nor does a letter over its
-- mark (\d, \b: \oalign with a \lineskip of .25ex): the mark's baseline is half an x-height under the letter's box, and
-- a line of text is as high as its letters. A bold dot is 0.6 of an x-height away. A mark is one sign under one letter
-- (\accent sets an accent over it between two kerns): in large type the rows of a \shortstack stand as near.
local MARK_ROOM = 0.7
local hidewidth = -1000 * 65536
local function row_signs(list, font_id)
  local signs = 0
  for n in node.traverse(list) do
    if n.id == glyph then signs, font_id = signs + 1, font_id or n.font
    elseif n.id == kern and n.subtype == accentkern then signs = signs - 0.5
    elseif n.id == hlist or n.id == vlist then
      local inner, inner_font = row_signs(n.head, font_id)
      signs, font_id = signs + inner, inner_font
    end
  end
  return signs, font_id
end
local function overlaid_row(n)
  local room = 0
  local following = n.next
  while following and following.id ~= hlist and following.id ~= vlist do
    if following.id == glue or following.id == kern then room = room + (following.width or following.kern or 0) end
    following = following.next
  end
  -- Without measured heights (a box the unit harness builds) nothing overlays.
  if not following or n.depth == nil or following.height == nil then return false end
  room = room + following.height
  if n.depth + room <= 0 then return true end
  local signs, id = row_signs(following.head)
  if signs ~= 1 or row_signs(n.head) ~= 1 then return false end
  local size = id and font.getfont(id)
  local x_height = size and size.parameters and size.parameters.x_height or 0
  return n.depth <= x_height and room < MARK_ROOM * x_height, true
end

-- The width a row sets before its first glyph, rule or formula: the left margin and the tab fields
-- before it (tabbing's \+ and \=). Boxes holding text are entered, empty boxes count their width.
local function leading_width(list)
  local width = 0
  for n in node.traverse(list) do
    if n.id == glyph or n.id == rule or n.id == math_node then return width, true end
    if n.id == glue or n.id == kern then
      width = width + (n.width or n.kern or 0)
    elseif (n.id == hlist or n.id == vlist) and n.head then
      local inner, found = leading_width(n.head)
      if found then return width + inner, true end
      width = width + (n.width or 0)
    elseif n.id == disc and n.replace then
      local inner, found = leading_width(n.replace)
      if found then return width + inner, true end
    end
  end
  return width, false
end

-- hlist subtype of a paragraph's broken line: those wrap. A row of a box (tabbing's rows, a box's rows set one
-- under the other) has another subtype and is a line of its own.
local line_subtype = 1

-- The first glyph of a list that an owner has read, with its owner and slot. A discretionary's replacement is read
-- where it stands (collect reads it): a literal hyphen opening a row is a disc whose replacement is its "-", and skipping
-- it put the row's start after the sign ("- 2.5" in a table cell, papers6/1507).
local function first_read(list)
  for n in node.traverse(list) do
    if n.id == glyph or n.id == rule then
      local who, slot = node.has_attribute(n, owner_attr), node.has_attribute(n, slot_attr)
      if who and slot then return who, slot end
    elseif ((n.id == hlist or n.id == vlist) and n.head) or (n.id == disc and n.replace) then
      local who, slot = first_read(n.id == disc and n.replace or n.head)
      if who then return who, slot end
    end
  end
  return nil
end

-- The row of the vertical list before the row. The list is walked forward from its head: the
-- first node's prev need not be nil (an alignment's rows keep a prev to TeX's own list head, whose stale prev
-- points back at the row), so walking prev pointers circled for ever (arXiv 2007.08523, an align after an eqnarray).
local function row_before(head, n)
  local before
  for m in node.traverse(head) do
    if m == n then return before end
    if m.id == hlist and not (M.empty_formula_row and M.empty_formula_row(head, m)) then before = m end
  end
end

-- Whether another line (an hlist) follows the line in its vertical list.
local function following_line(head, n)
  local seen = false
  for m in node.traverse(head) do
    if seen and m.id == hlist then return true end
    if m == n then seen = true end
  end
  return false
end

-- A line broken at a literal hyphen ships the discretionary's pre-break '-', which carries the slot of
-- the replacement '-' it stands for (literal_hyphen); the hyphen a break inserts has none. A capture that
-- reads those broken lines again (overwrite: beamer's title page boxes the \date text twice) reads that
-- hyphen as its text, or it keeps the first capture's owner and parts the paragraph around a lone hyphen
-- (slides 0019, papers4 1538). Only the hyphen: a ligature's pre-break piece (broken_slots) stands for
-- the whole ligature ("ff" broken as f- f), and reading it alone would drop a letter (papers5/1480).
local function carried_text(n, overwrite)
  local slot = overwrite and n.char == 45 and node.has_attribute(n, slot_attr)
  return slot ~= nil and slot ~= false and slot > 0
end

-- relatex.decoration: 1 on a text underline's glyphs, 2 on its rule (M.text_underline; before LaTeX 2025-11,
-- relatex-external-math's math-mode underline), 3 on struck-out glyphs (soul's \st; relatex-external.sty).
-- soul's \ul marks its words 1; soul draws its lines as leaders, read as word spaces (leader_word_space).
local text_decorations = {[1] = 'underline', [3] = 'strike'}
local text_scripts = {[1] = 'super', [2] = 'sub'}

-- More than a point above the line: a raised glyph (a citation's superscript number, M.collect's state.raise).
local script_raise = 65536

local function decoration(n)
  local attribute = luatexbase.attributes['relatex.decoration']
  return attribute and node.has_attribute(n, attribute) or nil
end

local function decoration_rule(n)
  return n.id == rule and decoration(n) == 2
end

-- Text-mode \underline{X} (the kernel's \underline@text since LaTeX 2025-11: X in an \hbox over an
-- \hrule, no formula; relatex-external.sty wraps it): its rule is set with relatex.decoration = 2,
-- X with 1, so X's glyphs read as underlined text and the rule as their decoration.
function M.text_underline(value)
  local attribute = luatexbase.attributes['relatex.decoration'] or luatexbase.new_attribute('relatex.decoration')
  tex.setattribute(attribute, value)
end

function M.text_script(value)
  local attribute = luatexbase.attributes['relatex.text_script'] or luatexbase.new_attribute('relatex.text_script')
  tex.setattribute(attribute, value)
end

-- After the underline box is appended: an underline over no text (\underline{\hspace{3cm}}, a blank
-- to fill in, or only a formula) draws a rule, not a decoration, so its rule keeps no mark.
function M.text_underline_end()
  local box = tex.nest.top.tail
  local attribute = luatexbase.attributes['relatex.decoration']
  if not (box and attribute and (box.id == hlist or box.id == vlist)) then return end
  local function text_glyph(list)
    for n in node.traverse(list) do
      if n.id == glyph and not (math and math.identity(n)) then return true end
      if (n.id == hlist or n.id == vlist) and n.head and text_glyph(n.head) then return true end
    end
    return false
  end
  if text_glyph(box.head) then return end
  local function unmark(list)
    for n in node.traverse(list) do
      if n.id == rule and node.has_attribute(n, attribute) == 2 then node.unset_attribute(n, attribute) end
      if (n.id == hlist or n.id == vlist) and n.head then unmark(n.head) end
    end
  end
  unmark(box.head)
end

-- Whether a discretionary is a formula's text: the glyph after it (the "cycle" of \text{$2\ell$-cycle}) is the
-- formula's; after an inline formula in a line of text ($\ell$-dependent) it is plain text.
local function math_text(n)
  if not (math and math.identity) then return false end
  for after in node.traverse_id(glyph, n.next) do return math.identity(after) ~= nil end
  return false
end

local form_rules = {}
for key, name in pairs(node.subtypes('rule')) do
  if name == 'box' or name == 'image' then form_rules[key] = true end
end

local function item_marker(n)
  local marker = luatexbase.attributes['relatex.item_marker']
  return marker ~= nil and node.has_attribute(n, marker) ~= nil
end

-- A formula an enclosing box reads again (a one-line caption is an \hbox around the formulas already
-- captured) keeps the items of its own flow, which know no space before it: the word space ahead of
-- its first glyph is recorded as a diagnostic for that item (the reading adds it) and consumed here,
-- so it neither goes missing before the formula nor lands on the text after it ("of $d$ and $\alpha$.").
-- The diagnostic is recorded even for an empty space: it tells the reading the formula sits inside that
-- box, which a formula ending the box ("inside $S_j$") shows nowhere else.
local recorded_math_space = {}
local function space_before_captured_math(n, state)
  local owner_id, slot = node.has_attribute(n, owner_attr), node.has_attribute(n, slot_attr)
  local context = owner_contexts[owner_id]
  local first = context and context.items and slot and context.items[slot]
  if not (first and first.type == 'math') then return end
  -- Behind the first glyph the space is the formula's own ("$20~\mathrm{dB}$, QPSK"), and stands before nothing that follows it.
  if first.position ~= 1 then
    state.space, state.space_glue, state.gaps, state.gap_width = '', nil, 0, 0
    return
  end
  local key = owner_id .. ':' .. slot
  if not recorded_math_space[key] or state.space ~= '' then
    recorded_math_space[key] = true
    emit('slot_fact', {type = 'math_space', owner = owner_id, slot = slot, space = state.space})
  end
  state.space, state.space_glue, state.gaps, state.gap_width = '', nil, 0, 0
end

-- A text box an enclosing box reads again (\textsuperscript in a table cell: CH$_3$OH \tablenotemark{b})
-- loses the space ahead of its glyph the same way: this walk clears it below, so record it under
-- math_space, keyed by the glyph's own owner and slot, for the reading to put before that item. A
-- cell's own glyphs are not recorded: the glue ahead of them in an outer walk is the gap between cells.
local function space_before_owned_text(n, state)
  if state.space == '' then return end
  local owner_id, slot = node.has_attribute(n, owner_attr), node.has_attribute(n, slot_attr)
  local context = owner_contexts[owner_id]
  local item = context and context.items and slot and context.items[slot]
  if not (item and item.type == 'text') then return end
  if context.group == 'align_set' or context.group == 'paragraph' then return end
  local key = owner_id .. ':' .. slot
  if recorded_math_space[key] then return end
  recorded_math_space[key] = true
  emit('slot_fact', {type = 'math_space', owner = owner_id, slot = slot, space = state.space})
end

-- The role mark (relatex-roles) of the front matter the glyph was typeset in: the flow item it makes carries it
-- in the run only; the stream's flow records stay as they are.
local function note_role(state, n)
  local roles = _G.ltd and _G.ltd.roles
  local name = roles and roles.of(n)
  if name then
    state.roles = state.roles or {}
    state.roles[#state.items] = name
  end
  local entry, inst, call
  if roles then entry, inst, call = roles.entry_of(n) end
  if entry then
    state.marks = state.marks or {}
    state.marks[#state.items] = {entry, inst, call}
  end
end

local function collect(head, state, overwrite, box)
  for n in node.traverse(head) do
    if n.id == glyph then state.font = n.font end
    if foreign_paragraph(n, state) then
      -- Repacking an independent paragraph must preserve its existing owner.
      state.foreign = true
    elseif M.graphic_of(n) then
      local item = {type = 'graphic', graphic = M.graphic_of(n), space = state.space,
        width = n.width, height = n.height, depth = n.depth}
      -- A picture in a rich table cell belongs to that cell (third cohort 593, 776).
      if M.rich_tables then
        item.table_cell = M.rich_tables.identity(n)
        item.table = M.rich_tables.table_identity(n)
      end
      -- A picture inside \href (\orcidlink's logo) names its link: an ORCID logo becomes the link.
      if M.external_links then M.external_links.identify(n, item) end
      state.space, state.gaps, state.gap_width = '', 0, 0
      state.items[#state.items + 1] = item
      note_role(state, n)
      node.set_attribute(n, owner_attr, owner)
      node.set_attribute(n, slot_attr, #state.items)
    elseif M.is_symbol_box and M.is_symbol_box(n) then
      local item = {type = 'symbol', symbol = node.has_attribute(n, symbol_attr), space = state.space,
        width = n.width, height = n.height, depth = n.depth, rules = count_rules(n.head)}
      if qed_ids[item.symbol] then M.qed_item(n, item) end
      if notes then notes.identify(n, item) end
      state.space, state.gaps, state.gap_width = '', 0, 0
      state.items[#state.items + 1] = item
      note_role(state, n)
      node.set_attribute(n, owner_attr, owner)
      node.set_attribute(n, slot_attr, #state.items)
    elseif decoration_rule(n) then
      -- The rule of a text underline is its decoration, not text (relatex-external-math, text_underline).
    elseif n.id == rule and form_rules[n.subtype] and not (graphics and graphics.identity(n)) and not item_marker(n) then
      -- A form or image no graphic claims paints no rule: a decoration picture's shading (the rounded theme's
      -- table of contents ball, relatex-beamer; slides/0029) is a reused XObject, not a filled rectangle. A beamer
      -- item's ball is such a form too, and stays the item's marker (decision 127; slides/0029, 0031).
    elseif n.id == glyph or (n.id == rule and n.width ~= 0 and n.height + n.depth > 0) or (running_rule(n) and not frames_paragraph(head, state)) then
      local item = (graphics and graphics.identity(n)) or math.identity(n)
      local changed_math = item and item.fragment ~= node.has_attribute(n, fragment_attr)
      if (state.code_break or not layout_discretionary(n) or carried_text(n, overwrite))
          and (overwrite or changed_math or not node.has_attribute(n, owner_attr)) then
        paragraph_boundary(n, state)
        if item and item.type == 'image' then
          -- Source use and native resource identity were bound before packing.
        elseif item then
          -- A formula among struck-out words is struck out with them (decision 260). A line under one is a part of it.
          item.type, item.decoration = 'math', decoration(n) == 3 and 'strike' or nil
          node.set_attribute(n, fragment_attr, item.fragment)
        elseif n.id == glyph then
          local text, letter = accented_text(n, state)
          item = {type = 'text', text = text or '[unmapped]'}
          -- A known symbol font's glyph with no character keeps its name (marvosym's Tumbler),
          -- which a screen reader speaks in place of the character.
          if not text then
            local _, evidence = character(n)
            if type(evidence) == 'table' and type(evidence.name) == 'string' then item.glyph_name = evidence.name end
          end
          if M.text_styles then
            item.style = M.text_styles.identity(n)
            -- A direct TeX font has no NFSS style; name it so a run in another face (a
            -- small-caps word inside a heading) keeps its own style (paper 0593).
            if not item.style and n.font and n.font > 0 then item.font = n.font end
          end
          -- A mark under a letter is of the letter's run, also when it is set in a smaller font (\textcommabelow).
          if letter then item.style, item.font = letter.style, letter.font end
          item.decoration = text_decorations[decoration(n)]
        else
          item = {type = 'unsupported', text = '[rule]', width = n.width, height = n.height, depth = n.depth}
          -- A beamer item marker drawn as this rule (relatex-beamer, decision 127).
          local marker = luatexbase.attributes['relatex.item_marker']
          local shape = marker and node.has_attribute(n, marker)
          if shape then item.item_marker = shape == 1 and 'square' or 'disc' end
        end
        if node.has_attribute(n, runin_attr) then item.runin_title = true end
        -- Images and graphics carry no tag mark (the schema has none; an image in a tag, books/0003).
        if node.has_attribute(n, tag_attr) == 1 and item.type ~= 'image' and item.type ~= 'graphic' then
          item.tag = true
          -- A display's number is text in the font \maketag@@@ selects (\normalfont at the size
          -- around): its glyph names that text style, the style of the number's span (reading).
          if item.type == 'math' and n.id == glyph and M.text_styles and M.text_styles.identity_of(n.font) then
            item.tag_style = n.font
          end
        end
        local ref = item.type ~= 'symbol' and node.has_attribute(n, reference_attr)
        if ref then
          item.reference = ref
          -- A reference printed inside a formula (\eqref in its \text{}) has no flow text:
          -- its glyphs carry the printed number so the reader can record the use.
          if item.type == 'math' then
            local printed = math.printed_character(n) or character(n)
            if printed then item.text = printed end
          end
        end
        if M.citations then M.citations.identify(n, item) end
        -- A citation's glyph set more than a point above its line (the cite package's superscript \@citess,
        -- natbib's \textsuperscript) prints as a superscript: its span is marked so (script).
        if item.citation and item.type == 'text' and (state.raise or 0) > script_raise then item.script = 'super' end
        if M.external_links then M.external_links.identify(n, item) end
        if notes then notes.identify(n, item) end
        if item.type == 'text' and not item.note_mark and not item.note_number and not item.reference and not item.script then
          local sa = luatexbase.attributes['relatex.text_script']
          local sv = sa and node.has_attribute(n, sa)
          if sv and text_scripts[sv] then item.script = text_scripts[sv] end
        end
        if M.rich_tables then
          item.table_cell = M.rich_tables.identity(n)
          item.table = M.rich_tables.table_identity(n)
        end
        -- A containing paragraph may repack the already broken lines of a
        -- p/m/b cell in the same entity. Its discarded break glue is still
        -- known by the original scalar slot; preserve that logical space.
        item.space = prior_space(n, item, state) or state.space
        -- A fill of the paragraph itself (REVTeX's \hfil before the page number of a contents entry) parts two words, decision 226.
        if item.space == '' and state.fills and #state.items > 0 and (state.fills[#state.items + 1] or 0) > 0 then item.space = ' ' end
        if item.type == 'text' and item.space == ' ' and n.id == glyph then
          item.space_style = foreign_space_style(state.space_glue, n.font)
        end
        require('relatex-wide-space').record(emit, state, item, owner,
          item.type ~= 'math' and node.has_attribute(n, owner_attr) or nil, hairline(state))
        state.space, state.space_glue, state.gaps, state.gap_width = '', nil, 0, 0
        state.items[#state.items + 1] = item
        note_role(state, n)
        if item.type == 'text' and item.note_mark then call_boxes[owner] = true end
        -- A call glyph the call's own box owned (text, note_mark) keeps that identity once a formula
        -- takes it over; the first owner is the box's, later takeovers (the paragraph) keep it.
        local previous = node.has_attribute(n, owner_attr)
        if item.type == 'math' and item.note_mark and previous and previous ~= owner and call_boxes[previous]
            and not node.has_attribute(n, note_owner_attr) then
          node.set_attribute(n, note_owner_attr, previous)
          node.set_attribute(n, note_slot_attr, node.has_attribute(n, slot_attr))
        end
        node.set_attribute(n, owner_attr, owner)
        node.set_attribute(n, slot_attr, #state.items)
      elseif math and math.identity(n) then
        space_before_captured_math(n, state)
      elseif not layout_discretionary(n) and node.has_attribute(n, owner_attr) then
        -- An already-owned text glyph in a non-overwrite box (\eqref inside an align_set cell)
        -- ends any pending gap before it, so leading glue never leaks across it onto following text.
        space_before_owned_text(n, state)
        state.space, state.space_glue, state.gaps, state.gap_width = '', nil, 0, 0
      end
    elseif state.under_letter and n.id == glue and n.width == hidewidth then
      -- What centres a mark under its letter (\hidewidth) is no word space.
    -- A box leader set once (acmart's affiliation comma, \cleaders\copy\@ACM@commabox) is that box's
    -- text; a fill that repeats its box (\dotfill) stays a gap (relatex-leaders).
    elseif n.id == glue and n.leader and require('relatex-leaders').single_copy(n, box) then
      collect(n.leader, state, overwrite, box)
    elseif (n.id == kern or n.id == glue) and require('relatex-wide-space').own_room(n, box, state) then
      -- the room of a scaled, included or drawn thing, no space
    -- Glue wider than the hairline is a word space: a plain interword one, and zero-width
    -- fill (\numberline's \hfil, the \hss before a page number) where its box sets it as wide
    -- as the font's interword space. Zero-width glue below that is a break opportunity, not a
    -- word space (babel puts it between CJK characters with the spaceskip subtype); neither
    -- is a hairline (an author mark's gap).
    elseif n.id == glue and (n.subtype == 13 or n.subtype == 0)
        and (n.width > hairline(state) or set_word_gap(n, state, box)) then
      local effective = n.width > hairline(state) and n.width or node.effective_glue(n, box)
      require('relatex-wide-space').add(state, effective)
      if state.gap_width > hairline(state) then
        if n.subtype == 13 and M.text_styles and M.text_styles.space_glue then M.text_styles.space_glue(state.font, n) end
        state.space, state.gaps = ' ', (state.gaps or 0) + 1
        state.space_glue = {width = n.width, font = state.font}
      end
    elseif registered_word_space(n, state) then
      state.space, state.gaps, state.gap_width = ' ', 0, 0
      state.space_glue = {width = n.width, font = state.font}
    -- \newline and \\ end a line with \hfil\break: stretch but no width, so the words on both
    -- sides would read as one. Inside a box (a class's running-head \hbox) \break breaks no
    -- line: the glue prints as nothing, so the words stay one (papers4/1090's "gap: Missingness").
    elseif n.id == glue and n.next and n.next.id == penalty and n.next.penalty <= -10000
        and state.group == 'paragraph' and not box then
      state.space, state.gaps, state.gap_width = ' ', 0, 0
    -- A forced break with no glue before it (amsldoc's "often to the\break complex") still ends
    -- the paragraph's line: the words on the two lines are two words.
    elseif n.id == penalty and n.penalty <= -10000 and state.group == 'paragraph' and not box then
      state.space, state.gaps, state.gap_width = ' ', 0, 0
    elseif n.id == glue and n.width >= 0 and (n.stretch_order or 0) > 0 and state.fills and not box then
      state.fills[#state.items + 1] = (state.fills[#state.items + 1] or 0) + n.stretch * 2.0 ^ (16 * n.stretch_order)
    elseif word_gap(n, state) then
      require('relatex-wide-space').add(state, n.kern)
      if state.gap_width > hairline(state) then
        state.space, state.gaps = ' ', (state.gaps or 0) + 1
      end
    elseif record_user_kern(n, state) then
      -- gap width updated and text-item thin kern recorded
    elseif apply_negative_gap(n, state) then
      -- gap width updated and cancelled if <= hairline
    elseif n.id == hlist or n.id == vlist then
      -- A raised accent is the one glyph of a box set between its accent kerns.
      state.accent_box = n.id == hlist and n.head ~= nil and n.head.next == nil and n.head.id == glyph and accent_set(n)
      local vertical_line = state.in_vlist and n.id == hlist
      local outer, positioned, raise = state.in_vlist, state.positioned, state.raise
      -- A box in a horizontal list is raised by its negative shift (\raise, a formula's script box); in a
      -- vertical list the shift moves it sideways.
      if not outer and n.shift and n.shift ~= 0 then state.raise = (raise or 0) - n.shift end
      state.in_vlist = n.id == vlist
      state.positioned = positioned or (graphics and graphics.limits and graphics.limits.positioned(n))
      local read, foreign = #state.items, state.foreign
      local space, space_glue, gaps, gap_width = state.space, state.space_glue, state.gaps, state.gap_width
      state.foreign = false
      local boxed = state.boxed
      if not boxed and state.group == 'paragraph' then state.picture = M.lone_picture and M.lone_picture(n, graphics) end
      state.boxed = boxed or n.id == vlist
      local before = vertical_line and n.subtype ~= line_subtype and row_before(head, n)
      local overlaid, below
      if before and before.subtype ~= line_subtype then overlaid, below = overlaid_row(before) end
      local under_letter = state.under_letter
      -- One sign over or under one letter may be a mark of it (relatex-flow-marks.lua).
      if overlaid and row_signs(n.head) == 1 and row_signs(before.head) == 1 then
        state.under_letter = {below = below, raise = state.raise or 0}
      end
      collect(n.head, state, overwrite, n)
      -- The spaces inside a box that holds only another paragraph's text (a minipage in a line) are no spaces of this one.
      if state.foreign and #state.items == read then
        state.space, state.space_glue, state.gaps, state.gap_width = space, space_glue, gaps, gap_width
      end
      state.foreign = foreign or state.foreign
      state.in_vlist, state.positioned, state.raise, state.boxed = outer, positioned, raise, boxed
      state.under_letter = under_letter
      -- A row of a box after another row starts a line: the item that opens it is recorded with the width the
      -- row sets before its text (the tab indent), so the reading ends the line before it. A row set over the one before
      -- it, or a mark under it, starts none; the number of a line (lineno) beside a line of a paragraph does.
      if before and not overlaid then
        local who, slot = first_read(n.head)
        if who then emit('flow_row', {owner = who, slot = slot, indent = (leading_width(n.head))}) end
      end
      state.accent_box = false
      -- A line of a vertical list (an \IEEEauthorblockA row, a broken line of a box) ends a word
      -- when another line follows it: a forced break (\\) leaves no glue to say so, unless the
      -- line ends in a hyphen: a literal one, or the layout-only hyphen a discretionary break inserted
      -- (its word goes on). A box of one line (the raised A of the \LaTeX logo) breaks nothing, nor
      -- does a row the next row overlays (\ooalign).
      if vertical_line and following_line(head, n) and not overlaid_row(n)
          and not (M.last_formula_row and M.last_formula_row(head, n, box, hairline(state))) then
        local last = state.items[#state.items]
        state.gap_width = 0
        if last and not (last.text and last.text:sub(-1) == '-') and not hyphenated_line(n) then
          state.space, state.gaps, state.space_glue = ' ', 0, LINE_END
          state.breaks = state.breaks or {}
          state.breaks[#state.items] = true
        end
      end
    elseif n.id == disc then
      -- A hyphen in a formula's text (\text{$2\ell$-cycle}) is a discretionary beside the formula's glyphs; its
      -- glyph has no fragment (relatex-math marks no discretionary) and keeps the owner the formula's capture
      -- gave it: read again (a tcolorbox repacks its lines) it made a paragraph "-" between the rows of an
      -- align* (papers2/0236).
      -- The second disc of a ligature's pair (LuaTeX's init/select, "suf-fi" over an f + fi ligature): its replacement
      -- is no text of its own (papers6/1404 read "suffiff-cent"); unbroken, the first disc's replacement ships the
      -- whole ligature; broken at the first, the first's post-break list becomes the second's replacement.
      if second_disc and n.subtype == second_disc then
        local first = n.prev
        if first and first.id == disc and first.subtype == first_disc then broken_slots(n, first) end
      elseif state.role == 'code' and not n.replace and M.code_break then
        M.code_break(n, state, function(list) collect(list, state, overwrite and not math_text(n), box) end)
      else
        collect(n.replace, state, overwrite and not math_text(n), box)
        literal_hyphen(n)
        broken_slots(n)
      end
    end
  end
end

-- RELATEX_LEAN (see relatex.lua): the text flow is read for the document, not for the SyncTeX.
local LEAN = os.getenv('RELATEX_LEAN') ~= nil

-- What the owner of a node was captured as: {group, entity, role, box, items, ...}, nil for a node of no owner.
function M.context_of(n) return owner_contexts[node.has_attribute(n, owner_attr)] end

-- box: the print-tree box the text belongs to, where it is not the one in force.
function M.capture(head, group, entity, role, box)
  if LEAN or not emit then return end
  local tree = _G.ltd and _G.ltd.tree
  box = box or tree and tree.current_box() or 0
  owner = owner + 1
  owner_contexts[owner] = {group = group or 'box', entity = entity, role = role, box = box}
  if M.text_styles then M.text_styles.new_owner() end
  local state = {items = {}, starts = {}, fills = {}, space = '', entity = entity, group = group or 'box', role = role}
  collect(head, state, group == 'paragraph' or group == 'math')
  owner_contexts[owner].items = state.items
  owner_contexts[owner].starts, owner_contexts[owner].fills = state.starts, state.fills
  -- \@item ends the paragraph before it itself (a paragraph captured with no label box yet is that one); the paragraph
  -- that takes the label box is the first captured after a box, and it is not the label.
  local labelled = false
  local level, in_paragraph = 0, false
  if #items > 0 then level, in_paragraph = vertical_list() end
  local item = item_at(level)
  if item then
    if item.inner and level < item.inner then item.inner = nil end
    labelled = group ~= 'paragraph' and not in_paragraph and not item.inner
    if group ~= 'paragraph' then item.boxes = item.boxes + 1
    elseif item.boxes > 0 and boxed_in(item, level) then item.inner = item.inner or level
    elseif item.boxes > 0 then items[#items] = nil end
  end
  if #state.items > 0 then
    -- The print-tree box entity in force as the owner is captured (relatex-tree): the reading takes note membership
    -- from it (go/internal/notes/membership.go).
    emit('flow_candidate', {owner = owner, group = group or 'box', entity = entity, role = role, items = state.items,
      item_label = labelled or nil, box_entity = box > 0 and box or nil})
    if state.roles then _G.ltd.roles.note_items(owner, state.roles, #state.items) end
    if state.roles or state.marks then _G.ltd.roles.note_entries(owner, state.roles, state.marks, state.breaks, #state.items, role) end
  end
end

-- A text underline list (its glyphs marked 1 before conversion, relatex-external-math): its rules are
-- the decoration (2). This runs before relatex.external.math.end, so the marks are set here, before
-- this list or its paragraph is captured.
local function mark_underline_rules(head)
  local attribute = luatexbase.attributes['relatex.decoration']
  if not attribute then return end
  -- Only a list whose every glyph is underlined text: a formula holding a nested underline keeps its rules.
  local marked, unmarked = 0, 0
  local function walk(list, mark)
    for n in node.traverse(list) do
      if n.id == glyph then
        if node.has_attribute(n, attribute) == 1 then marked = marked + 1 else unmarked = unmarked + 1 end
      end
      if mark and n.id == rule then node.set_attribute(n, attribute, 2) end
      if (n.id == hlist or n.id == vlist) and n.head then walk(n.head, mark) end
    end
  end
  walk(head, false)
  if marked > 0 and unmarked == 0 then walk(head, true) end
end

luatexbase.add_to_callback('post_mlist_to_hlist_filter', function(head)
  if not emit or require('relatex-probe').active then return head end
  local entity, role = math.context()
  mark_underline_rules(head)
  M.capture(head, 'math', entity, role)
  return head
end, 'relatex.flow.math')
-- This callback is a reverselist: declared before means executed after.
luatexbase.declare_callback_rule('post_mlist_to_hlist_filter',
  'relatex.flow.math', 'before', 'relatex.math.fragments')

-- The page color stack (\pdfextension colorstack 0), followed in paint order across
-- pages, gives a rule its fill color. Black is the default and is not recorded.
local colorstack = node.subtype('pdf_colorstack')
local whatsit = node.id('whatsit')
local colors = {'0 g 0 G'}
local math_min, math_max = _G.math.min, _G.math.max
local function round(value) return _G.math.floor(value + 0.5) end

-- Follows one node of the walk on stack: a page color stack whatsit sets, pushes or pops.
function M.color_step(stack, n)
  if n.id ~= whatsit or n.subtype ~= colorstack or n.stack ~= 0 then return end
  if n.command == 0 then stack[#stack] = n.data
  elseif n.command == 1 then stack[#stack + 1] = n.data
  elseif n.command == 2 and #stack > 1 then stack[#stack] = nil end
end

-- The page's scale (\scalebox, \resizebox: graphicx saves the graphics state, sets a matrix and
-- restores it), followed in paint order: a rule painted inside paints at that scale. A matrix that
-- rotates or skews leaves the scale as it was.
local pdf_save, pdf_restore = node.subtype('pdf_save'), node.subtype('pdf_restore')
local pdf_setmatrix = node.subtype('pdf_setmatrix')
local scales = {{1, 1}}
function M.scale_step(stack, n)
  if n.id ~= whatsit then return end
  if n.subtype == pdf_save then stack[#stack + 1] = {stack[#stack][1], stack[#stack][2]}
  elseif n.subtype == pdf_restore and #stack > 1 then stack[#stack] = nil
  elseif n.subtype == pdf_setmatrix then
    local a, b, c, d = (n.data or ''):match('^%s*(%S+)%s+(%S+)%s+(%S+)%s+(%S+)%s*$')
    a, b, c, d = tonumber(a), tonumber(b), tonumber(c), tonumber(d)
    if a and d and b == 0 and c == 0 then stack[#stack] = {stack[#stack][1] * a, stack[#stack][2] * d} end
  end
end

function M.paint(n)
  M.color_step(colors, n)
  M.scale_step(scales, n)
end

-- A copy of the page color stack as the shipout walk left it: before a page's walk, the stack
-- at its start (the table capture follows its own copy through the page).
function M.color_stack()
  local copy = {}
  for index, data in ipairs(colors) do copy[index] = data end
  return copy
end

-- The fill color a color stack entry sets, as #rrggbb (black included), or nil when it sets
-- no gray, RGB or CMYK fill.
function M.color_hex(data)
  local words, values = {}, {}
  for word in (data or ''):gmatch('%S+') do words[#words + 1] = word end
  for i, word in ipairs(words) do
    local count = ({g = 1, rg = 3, k = 4})[word]
    if count and i > count then
      for j = 1, count do values[j] = tonumber(words[i - count + j - 1]) or 0 end
      values.n = count
    end
  end
  local rgb
  if values.n == 1 then rgb = {values[1], values[1], values[1]}
  elseif values.n == 3 then rgb = {values[1], values[2], values[3]}
  elseif values.n == 4 then
    rgb = {}
    for j = 1, 3 do rgb[j] = (1 - values[j]) * (1 - values[4]) end
  else return nil end
  -- (math is the formula module here.)
  local function byte(value) return (math_min(math_max(value, 0), 1) * 255 + 0.5) // 1 end
  return string.format('#%02x%02x%02x', byte(rgb[1]), byte(rgb[2]), byte(rgb[3]))
end

local function fill_color(data)
  local hex = M.color_hex(data)
  if hex ~= '#000000' then return hex end
end

-- The boxes enclosing the node being walked at shipout, outermost first.
local boxes = {}
function M.enter(box) boxes[#boxes + 1] = box end
function M.leave() boxes[#boxes] = nil end
function M.reset_boxes()
  boxes = {}
  scales = {{1, 1}}
end

-- A collected glyph painted in a fill other than black records that color at shipout, by its
-- flow slot (the text counterpart of rule_paint). Black is the default and is not recorded.
function M.audit_text_color(n, page)
  if n.id ~= glyph then return end
  local id, slot = node.has_attribute(n, owner_attr), node.has_attribute(n, slot_attr)
  if not id or not slot then return end
  local color = fill_color(colors[#colors])
  if color then emit('slot_fact', {type = 'text_paint', page = page, owner = id, slot = slot, color = color}) end
end

-- Document language tracking and shipout audit live in relatex-flow-lang.lua (slot lua).

-- A collected rule records its running size (its box's), its fill color and its overlay
-- margins at shipout.
-- Uncollected running vertical rules inherit their visible height/depth from their box;
-- they have no ordinary positive-size flow slot: never silently certify them.
function M.audit_running_rule(n, parent, page)
  local running = -1073741824
  local id, slot = node.has_attribute(n, owner_attr), node.has_attribute(n, slot_attr)
  if n.id == rule and parent and id and slot then
    local color = fill_color(colors[#colors])
    local left, right = M.overlay_margins(n, boxes)
    if not color and left == 0 and right == -n.width then color = M.black_ground(n, boxes, scales[#scales][2]) end
    local x, y = scales[#scales][1], scales[#scales][2]
    if running_rule(n) or color or left or x ~= 1 or y ~= 1 then
      local function size(value, box, factor) return round((value == running and box or value) * factor) end
      local function scaled(value) return value and round(value * x) end
      emit('slot_fact', {type = 'rule_paint', page = page, owner = id, slot = slot, color = color,
        margin_left = scaled(left), margin_right = scaled(right), width = size(n.width, parent.width, x),
        height = size(n.height, parent.height, y), depth = size(n.depth, parent.depth, y)})
    end
    if running_rule(n) then return end
  end
  if n.id ~= rule or not parent or n.width <= 0
      or (n.height ~= running and n.depth ~= running) then return end
  local formula_attribute = luatexbase.attributes['relatex.math.formula']
  if formula_attribute and node.has_attribute(n, formula_attribute) then return end
  local height = n.height == running and parent.height or n.height
  local depth = n.depth == running and parent.depth or n.depth
  if height + depth <= 0 then return end
  emit('diagnostic', {code = 'unclassified_running_rule', page = page,
    width = n.width, height = n.height, depth = n.depth,
    box_height = parent.height, box_depth = parent.depth, box_kind = node.type(parent.id),
    table = luatexbase.attributes['relatex.table'] and node.has_attribute(n, luatexbase.attributes['relatex.table'])})
end

function M.retained(n, runs, page)
  local visible_rule = n.id == rule and n.width ~= 0 and n.height + n.depth > 0 or running_rule(n)
  if n.id ~= glyph and not visible_rule and not (M.is_symbol_box and M.is_symbol_box(n)) and not M.graphic_of(n) then return false end
  local id = node.has_attribute(n, owner_attr)
  if not id then return false end
  if n.id == glyph and page then
    local ok_disc, text_disc = pcall(require, 'relatex-text-discretionary')
    if ok_disc then text_disc.shipped(n, page, emit) end
  end
  local slot = node.has_attribute(n, slot_attr)
  -- The second half of a split ligature: its slot is read with the first half.
  if node.has_attribute(n, echo_attr) then return true end
  local last = runs[#runs]
  if last and last.owner == id and last.last + 1 == slot then
    last.last = slot
  else
    M.flush_notes(runs)
    runs[#runs + 1] = {owner = id, first = slot, last = slot}
  end
  local note = node.has_attribute(n, note_owner_attr)
  if note then
    runs.notes = runs.notes or {}
    runs.notes[#runs.notes + 1] = {owner = note, first = node.has_attribute(n, note_slot_attr),
      last = node.has_attribute(n, note_slot_attr)}
  end
  return true
end

-- The calls of footnotes the formula just read holds: their boxes are read as occurrences right after
-- the formula's run (never inside it), before the next run or at the end of the page.
function M.flush_notes(runs)
  local notes = runs.notes
  if not notes then return end
  runs.notes = nil
  for _, run in ipairs(notes) do runs[#runs + 1] = run end
end

-- True on the post-break half of a split ligature: it repeats its first half's slot, so a consumer that
-- counts slots (citation and bibliography retention) must not count it twice.
function M.is_echo(n)
  return node.has_attribute(n, echo_attr) ~= nil
end

function M.scalar_identity(n)
  local id, slot = node.has_attribute(n, owner_attr), node.has_attribute(n, slot_attr)
  if id and slot and owner_contexts[id] and slot > 0 then return id, slot end
end

function M.finish()
  assert(#reference_stack == 0, 'Unclosed reference context')
  assert(#symbol_stack == 0, 'Unclosed symbol context')
  emit = nil
end

return M
