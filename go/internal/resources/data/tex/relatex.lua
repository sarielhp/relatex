-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Scalar snapshots only: no node pointers survive a callback.
require('lualibs')
local glyphs = require('relatex-glyphs')
local M = {}
M.text_symbols = require('relatex-text-symbols')
M.probe = require('relatex-probe')
M.probe.install(M)
if os.getenv('RELATEX_STRATEGY') == 'bridge' or os.getenv('RELATEX_STRATEGY') == 'external' then
  M.math_bridge = require('relatex-math')
  M.flow = require('relatex-flow')
end
local candidate_attr = luatexbase.new_attribute('relatex.candidate')
local position_attr = luatexbase.new_attribute('relatex.position')
local context_attr = luatexbase.new_attribute('relatex.context')
local discretionary_attr = luatexbase.new_attribute('relatex.discretionary')
local decoration_attr = luatexbase.new_attribute('relatex.page_decoration')
local decoration_style_attr = luatexbase.new_attribute('relatex.decoration_style')
local page_attributes = {}
local active, output, sequence, total, candidate, page = false, nil, 0, 0, 0, 0
local context, context_id = 'paragraph', 0
local context_total, section_id = 0, 0
-- Proof environments and their open frames (M.proof_begin).
local proof_names, proof_frames, proof_content = {proof = true}, {}, {}
local pending_runin
local section_levels = {}
-- A part and a chapter sit above the section (book, report, memoir, amsbook). In a class with
-- chapters the reported depth counts from the chapter: chapter 1, section 2 (a part shares the top).
local heading_levels = {part=-1, chapter=0, section=1, subsection=2, subsubsection=3, paragraph=4, subparagraph=5}
local level_offset = 0
local contexts = {[0] = 'paragraph'}
local parents, context_stack = {[0] = 0}, {}
local math_events = 0
local named_contexts = {}
-- Labels set right after \begin{subequations} name the first display of the group.
local subequations_open, subequation_labels = false, {}
-- A display set inside another (align* in gather) is a cell of the outer display, like aligned.
local equation_depth = 0
local theorem_counters = {}
local glyph_mappings = {}
local character
local glyph, glue, hlist, vlist, disc = node.id('glyph'), node.id('glue'), node.id('hlist'), node.id('vlist'), node.id('disc')
local penalty = node.id('penalty')

local function layout_discretionary(n)
  return node.has_attribute(n, discretionary_attr) ~= nil
end

local function emit(kind, payload)
  sequence = sequence + 1
  payload.seq, payload.kind = sequence, kind
  local line = utilities.json.tostring(payload)
  -- Bounds sized for long real papers (2 of 50 cohort papers exceeded 16 MB / 256 KB; a 104-page
  -- paper of displays and \mathchoice accents, third cohort 853, about 75 MB / 290 000 records;
  -- the 838-page Geometric Approximation Algorithms book, over 128 MiB).
  assert(#line <= 1048576, 'relatex record limit')
  total = total + #line + 1
  assert(total <= 268435456 and sequence <= 1600000, 'relatex stream limit')
  output:write(line, '\n')
  output:flush()
end

-- Hooks that did not attach (\ltd@ifhookable, \ltd@ifhookon in relatex.sty; architecture plan step B): each class
-- and reason once, written at the end of the run so no record of the stream moves.
local hook_skips, hook_skip_seen = {}, {}
function M.hook_skipped(class, reason)
  local key = class .. '\0' .. reason
  if hook_skip_seen[key] then return end
  hook_skip_seen[key] = true
  hook_skips[#hook_skips + 1] = {code = 'hook_unattached', source = 'relatex-hooks', hook = class, reason = reason}
end

-- The hook class whose code runs now (\ltd@ifhookon, \ltd@hookenter), named in the terminal output and the log after
-- any TeX error raised inside it: the crash fallback (go/internal/engine/hookfallback.go) reads it and builds again
-- with that class switched off. A leave removes the class's last entry, so a code path that never reaches its leave
-- (a formatter that ends without its after-hook) cannot shift the names of the others.
local hook_stack = {}
function M.hook_enter(class) hook_stack[#hook_stack + 1] = class end
function M.hook_leave(class)
  for index = #hook_stack, 1, -1 do
    if class == nil or hook_stack[index] == class then
      table.remove(hook_stack, index)
      return
    end
  end
end
if luatexbase and luatexbase.add_to_callback then
  luatexbase.add_to_callback('show_error_hook', function()
    if #hook_stack > 0 then texio.write_nl('term and log', 'relatex-hook-class: ' .. hook_stack[#hook_stack]) end
  end, 'relatex.hooks')
end

function M.start()
  if active then M.text_symbols.observe(); return end
  output = assert(io.open(assert(os.getenv('RELATEX_STREAM')), 'wb'))
  local header = {protocol = '0.6', collector = '0.6.3', attempt = os.getenv('RELATEX_ATTEMPT'),
    pass = tonumber(os.getenv('RELATEX_PASS')), input = os.getenv('RELATEX_INPUT'),
    engine = status.banner, adapter = os.getenv('RELATEX_STRATEGY')}
  if M.notes then header.extensions = {'notes-0.1'} end
  if M.graphics then
    header.extensions = header.extensions or {}
    header.extensions[#header.extensions + 1] = 'graphics-0.2'
  end
  if M.tables then
    header.extensions = header.extensions or {}
    header.extensions[#header.extensions + 1] = 'tables-0.1'
    if M.tables.modern then header.extensions[#header.extensions + 1] = 'tables-0.2' end
  end
  if M.page_totals then
    header.extensions = header.extensions or {}
    header.extensions[#header.extensions + 1] = 'page-totals-0.1'
  end
  if os.getenv('RELATEX_STRATEGY') == 'external' and M.math_bridge then
    header.extensions = header.extensions or {}
    header.extensions[#header.extensions + 1] = 'external-math-0.1'
  end
  if M.text_styles then
    header.extensions = header.extensions or {}
    header.extensions[#header.extensions + 1] = 'text-style-0.1'
  end
  if M.external_lists then
    header.extensions = header.extensions or {}
    header.extensions[#header.extensions + 1] = 'lists-0.1'
  end
  if M.citations then
    header.extensions = header.extensions or {}
    header.extensions[#header.extensions + 1] = 'citations-0.1'
  end
  if M.external_links then
    header.extensions = header.extensions or {}
    header.extensions[#header.extensions + 1] = 'external-links-0.1'
  end
  if M.printed_labels then
    header.extensions = header.extensions or {}
    header.extensions[#header.extensions + 1] = 'printed-0.1'
  end
  if M.roles then
    header.extensions = header.extensions or {}
    header.extensions[#header.extensions + 1] = 'roles-0.1'
  end
  emit('header', header)
  active = true
  if M.citations then M.citations.start(emit, M.flow) end
  if M.external_links then M.external_links.start(emit) end
  if M.index then M.index.start(emit) end
  if M.roles then M.roles.start(emit) end
  if M.external_lists then M.external_lists.start(emit) end
  if M.text_styles then M.text_styles.start(emit) end
  M.text_symbols.observe()
  if M.math_bridge then M.math_bridge.start(emit, M.current_context) end
  if M.notes then M.notes.start(emit, M) end
  if M.graphics then M.graphics.start(emit) end
  if M.tables then M.tables.start(emit) end
  if M.page_totals then M.page_totals.start(emit, function() return page end) end
  if M.beamer then M.beamer.start(emit) end
  if M.tree then M.tree.start() end
  if M.flow then M.flow.start(emit, M.math_bridge, character, layout_discretionary, M.notes, M.graphics) end
end

function M.current_context()
  return context_id, context
end

function M.current_parent()
  return context == 'paragraph' and parents[context_id] or context_id
end

local decoration_codes = {['latex-outputpage'] = 1, ['acmart-copyright'] = 2, ['background'] = 3}
local decoration_names = {'latex-outputpage', 'acmart-copyright', 'background'}

function M.page_begin(source)
  page_attributes[#page_attributes + 1] = tex.getattribute(decoration_attr) or -2147483647
  tex.setattribute(decoration_attr, decoration_codes[source] or 1)
  if M.tree then M.tree.page_begin() end
  if M.math_bridge then M.math_bridge.page_begin() end
  if M.tables then M.tables.page_begin() end
end

function M.page_end()
  if M.tree then M.tree.page_end() end
  if M.tables then M.tables.page_end() end
  if M.math_bridge then M.math_bridge.page_end() end
  local saved = assert(table.remove(page_attributes), 'Unbalanced page decoration context')
  tex.setattribute(decoration_attr, saved)
end

-- Names the current context as the owner of a LaTeX counter, so a \label under
-- that counter (an enumerate item's enumi) targets it.
function M.name_context(counter) named_contexts[counter] = context_id end

-- Forgets the owner of a counter whose \label runs before its caption is set (a listing's
-- label= key, which listings runs ahead of the caption in either position): the label then names
-- the caption that follows it, not the previous listing's.
function M.forget_context(counter) named_contexts[counter] = nil end

-- environment: a list's base environment (itemize, enumerate, description, or list for a raw \begin{list}).
function M.context(name, parent, environment)
  context_total = context_total + 1
  context, context_id = name, context_total
  contexts[context_id] = name
  parents[context_id] = parent or 0
  if name ~= 'paragraph' then named_contexts[name] = context_id end
  -- Logical section/environment lifetime follows explicit hooks, not a TeX
  -- styling group (thebibliography starts its heading inside such a group).
  tex.setattribute('global', context_attr, context_id)
  if active then
    -- The print-tree box entity in force as the context opens (relatex-tree): the product reads note membership from it
    -- (go/internal/notes/membership.go). A footnote context opens before its own note entity: it names the box around it.
    local box_entity = M.tree and M.tree.current_box() or 0
    emit('context', {entity = context_id, role = name, parent = parents[context_id], environment = environment,
      box_entity = box_entity > 0 and box_entity or nil})
  end
end

-- The heading a label names (print tree, plan step E2 "headings"; decision 200): TeX's reference state, hyperref's
-- anchor, the counter and the label text in force (\@currentHref, \@currentcounter, \@currentlabel), as a heading
-- begins and as it ends. A heading that ends in another state than it began in set that state (\refstepcounter, a
-- starred heading's anchor); a label set while the state is still in force (nothing stepped since) is that heading's:
-- the label records its context (tree_heading), the print tree's heading_title entity of which (info.context) holds
-- the title as it printed. A state two headings set names neither. A label set in an open heading's title is that
-- heading's when the heading has already set a state. A heading that sets nothing (\section* without hyperref) is
-- named by no label: its labels carry the state of the heading before it, as LaTeX's \ref prints. hyperref sets the
-- anchor globally, while LaTeX restores the counter and the label text at a group's end: after a float (MNRAS's
-- \label{lastpage} after an appendix figure, papers3/0669) the anchor is the float's and the rest the heading's. A
-- label whose whole state no heading set names the heading whose counter and label text it carries, when one heading
-- alone set them by stepping its counter (a starred heading steps neither).
local heading_states, heading_numbers, heading_open = {}, {}, nil
local function reference_state()
  local parts = {}
  for index, name in ipairs({'@currentHref', '@currentcounter', '@currentlabel'}) do
    local ok, value = pcall(token.get_macro, name)
    parts[index] = ok and value or ''
  end
  return table.concat(parts, '\0'), table.concat(parts, '\0', 2)
end
-- A chapter steps its counter (\@chapter) and a starred one sets its anchor (hyperref's \@schapter) before its head
-- begins: its begin state is taken as \chapter begins (M.chapter_command).
local chapter_state, chapter_number = nil, nil
local function heading_state_begin(heading, title, counter)
  local state = counter == 'chapter' and chapter_state or nil
  local stepped = counter == 'chapter' and chapter_number or nil
  chapter_state, chapter_number = nil, nil
  if not M.tree then return end
  local now, number = reference_state()
  heading_open = {context = heading, title = title, state = state or now, number = stepped or number}
end
local function heading_state_end()
  local open = heading_open
  heading_open = nil
  if not open then return end
  local state, number = reference_state()
  if state == open.state then return end
  heading_states[state] = heading_states[state] == nil and open.context or false
  if number ~= open.number then heading_numbers[number] = heading_numbers[number] == nil and open.context or false end
end
local function label_heading()
  if not M.tree then return nil end
  local state, number = reference_state()
  local open = heading_open
  if open and open.title and state ~= open.state and M.tree.current_box() == open.title then return open.context end
  if heading_states[state] ~= nil then return heading_states[state] or nil end
  -- Counter and label text name a heading only together: a class that sets no \@currentcounter (aastex63, whose
  -- \tablecaption label carries the number 1 beside section 1) leaves the label text alone, which any object prints
  -- (papers2/0372: tab:zp_check named "1. INTRODUCTION").
  if number:sub(1, 1) == '\0' then return nil end
  return heading_numbers[number] or nil
end

-- Printed heading numbers (printed-0.1, docs/reviews/collector-2026-11.md, "Step 7 T2 facts as built"): the heading
-- that is open, its counter's value and \@svsec as it began. When it ends (heading_finished) a counter that did not
-- move says the heading is unnumbered; one that moved, with \@svsec set anew (the kernel's \@sect and the classes
-- that keep it set it to \@seccntformat, the number as the heading prints it), has \@svsec read in the scratch box.
-- Chapters and parts print their number in their own head, not from \@svsec: a numbered one has its class's number
-- (\ltd@chapternumber, \ltd@partnumber) read in the scratch box. \@chapter steps its counter before the chapter head
-- begins: a chapter is numbered when its counter differs from the value it had when \chapter began (chapter_command).
-- titlesec prints the label of its \titleformat in the shape that sets the heading (\ttlh@hang and the others):
-- heading_label reads it there, before any other probe of the heading.
local pending_heading, probed_heading, labelled_heading = nil, nil, nil
local chapter_start = nil
local function counter_value(counter)
  local ok, value = pcall(function() return tex.count['c@' .. counter] end)
  if ok then return value end
end
local function svsec_text()
  local ok, value = pcall(token.get_macro, '@svsec')
  if ok then return value end
end
-- The token list \@svsec holds: each assignment makes a new one, also with the same text. REVTeX keeps \@svsec
-- unexpanded (\@seccntformat{section}), so a heading's \@svsec reads like the one its level's previous heading set
-- (papers/0021: every section after I. and every subsection after A. had "no probe").
local function svsec_list()
  local ok, value = pcall(function() return token.create('@svsec').mode end)
  if ok then return value end
end

-- The chapter counter as \chapter begins, before \@chapter steps it.
function M.chapter_command()
  chapter_start = counter_value('chapter')
  chapter_state, chapter_number = reference_state()
end

local function heading_expected(counter)
  M.probe.expect('heading_number', context_id, {unobserved = 'no probe'})
  labelled_heading = context_id
  local value = counter_value(counter)
  -- A chapter head no \chapter began (a class that calls it from another command) stays unobserved.
  if counter == 'chapter' then value, chapter_start = chapter_start, nil end
  pending_heading = {entity = context_id, counter = counter, value = value, svsec = svsec_text(), svsec_list = svsec_list()}
end

local function heading_finished()
  heading_state_end()
  local heading = pending_heading
  pending_heading, labelled_heading = nil, nil
  if not heading or not heading.value then return end
  local value = counter_value(heading.counter)
  if value == heading.value then
    M.probe.observe('heading_number', heading.entity, {unobserved = 'unnumbered'})
    return
  end
  if heading.counter == 'chapter' or heading.counter == 'part' then
    probed_heading = heading.entity
    tex.sprint('\\csname ltd@probe@' .. heading.counter .. '\\endcsname')
    return
  end
  local svsec = svsec_text()
  if not svsec or (svsec == heading.svsec and svsec_list() == heading.svsec_list) then return end
  probed_heading = heading.entity
  tex.sprint('\\csname ltd@probe@heading\\endcsname')
end

-- A titlesec shape's label (its second argument, what the heading prints before its separator), typeset in the
-- scratch box in register when the heading is numbered (\ifttl@label); without a register the heading printed no
-- label. It belongs to the heading that began last, once: a shape no heading context began for (a heading set inside
-- a block) observes nothing.
function M.heading_label(register, source)
  local record = register and M.probe.read(register, source) or {unobserved = 'unnumbered'}
  local entity = labelled_heading
  labelled_heading = nil
  if entity then M.probe.observe('heading_number', entity, record) end
end

function M.heading_printed(register, source)
  local entity = probed_heading
  probed_heading = nil
  local record = M.probe.read(register, source or '\\@svsec')
  if entity then M.probe.observe('heading_number', entity, record) end
end

-- The print tree's section entity of each heading context (PROTOTYPE, arch/proto-headings).
local tree_sections = {}

local function external_section(counter, runin)
  local level = heading_levels[counter] or 1
  local parent = 0
  for index = level - 1, -1, -1 do
    if section_levels[index] then parent = section_levels[index]; break end
  end
  for index = level, 5 do section_levels[index] = nil end
  if runin then
    M.context('paragraph', parent)
    pending_runin = context_id
    section_id = parent
  else
    M.context('section', parent)
    section_id = context_id
    section_levels[level] = context_id
  end
  if M.tree then
    tree_sections[context_id] = M.tree.open_section(level, {counter = counter, runin = runin and true or nil, context = context_id})
    -- A displayed heading sets its title now (closed at M.section_end); a run-in one with its paragraph (M.runin_begin).
    local title = not runin and M.tree.open_title(context_id, tree_sections[context_id]) or nil
    heading_state_begin(context_id, title, counter)
  end
  named_contexts.section = section_levels[1]
  named_contexts[counter] = context_id
  -- The heading's sectioning command, for writers that rebuild the author's structure.
  if active then emit('heading', {type='context', entity=context_id,
    parent=parent, counter=counter, level=math.max(1, level + level_offset), runin=runin and true or false}) end
  if active and M.printed_labels then heading_expected(counter) end
end

-- A class with \chapter: its headings are observed, and sections count one level deeper.
function M.chapter_levels() level_offset = 1 end

-- \frontmatter, \mainmatter and \backmatter close every open part and chapter: the back
-- matter's bibliography and index are not inside the last part.
-- The bookmark text hyperref makes of the heading just begun (\pdfstringdef of its title, relatex.sty \ltd@pdfstring):
-- heading_pdf_string {entity, text}, the PDF string decoded (octal escapes; UTF-16BE after its byte-order mark), so
-- an outline entry \texorpdfstring sets apart from the printed title binds to its heading (papers2/1182).
local function pdf_string_text(raw)
  -- Decode the escapes in one pass: an octal escape may spell a backslash byte, and a second pass would strip that byte
  -- as if it were an escape itself. In the UTF-16BE strings hyperref writes, that byte is text (U+005C), not an escape.
  local decoded, at = {}, 1
  while at <= #raw do
    local start, finish, octal = raw:find('^\\(%d%d?%d?)', at)
    if start then
      decoded[#decoded + 1] = string.char(tonumber(octal, 8) % 256)
      at = finish + 1
    else
      local character = raw:sub(at, at)
      decoded[#decoded + 1] = character == '\\' and raw:sub(at + 1, at + 1) or character
      at = at + (character == '\\' and 2 or 1)
    end
  end
  local bytes = table.concat(decoded)
  if bytes:sub(1, 2) ~= '\254\255' then
    return (bytes:gsub('[\128-\255]', function(byte) return utf8.char(byte:byte()) end))
  end
  local out, i = {}, 3
  while i + 1 <= #bytes do
    local unit = bytes:byte(i) * 256 + bytes:byte(i + 1)
    i = i + 2
    if unit >= 0xD800 and unit < 0xDC00 and i + 1 <= #bytes then
      local low = bytes:byte(i) * 256 + bytes:byte(i + 1)
      i = i + 2
      unit = 0x10000 + (unit - 0xD800) * 0x400 + (low - 0xDC00)
    end
    out[#out + 1] = utf8.char(unit)
  end
  return table.concat(out)
end
function M.heading_pdf_string(raw)
  if not active or M.probe.active then return end
  if context ~= 'section' and pending_runin ~= context_id then return end
  emit('heading', {type = 'pdf_string', entity = context_id, text = pdf_string_text(raw)})
end
-- A bookmark hyperref writes for a part that prints no heading (relatex-external.sty \ltd@unprintedheading: beamer's
-- sections, IEEEtran's biographies, revtex's acknowledgments without a heading): heading unprinted {text, level}, the
-- bookmark's PDF string decoded and its outline level. It sets no glyph and opens no context (author's decision,
-- 2026-11-22): the headings check owns the outline entry of that exact text by it.
function M.unprinted_heading(raw, level)
  if not active or M.probe.active then return end
  emit('heading', {type = 'unprinted', text = pdf_string_text(raw),
    level = tonumber(level) or level})
end

-- Every bookmark hyperref or the bookmark package writes (relatex-external.sty \ltd@outlinebookmark): heading bookmark
-- {text, level}, the bookmark's PDF string decoded and the level it is written at. It sets no glyph and opens no
-- context (author's decision, 2026-11-23): the headings check compares the PDF outline's entries and depths with them.
function M.outline_bookmark(raw, level)
  if not active or M.probe.active then return end
  emit('heading', {type = 'bookmark', text = pdf_string_text(raw),
    level = tonumber(level) or level})
end

-- A contents list (\tableofcontents, \listoffigures, \listoftables: \@starttoc reading the .toc, .lof or .lot file)
-- is recorded as a range record (kind range, range contents): begin {id, file} .. end {id}, with an entry {id,
-- level} for each \contentsline it sets: the numbers its lines print ("I. Introduction 1") are the contents', no item
-- labels (papers3/0599, 0751, 0786, papers4/1126). A range, not a context: the reading of the lines is unchanged.
local contents_total, contents_open = 0, {}
function M.contents_begin(file)
  if not active or M.probe.active then return end
  contents_total = contents_total + 1
  contents_open[#contents_open + 1] = contents_total
  emit('range', {type = 'begin', range = 'contents', id = contents_total, file = file})
end
function M.contents_entry(level)
  local open = contents_open[#contents_open]
  if not active or M.probe.active or not open then return end
  emit('range', {type = 'entry', range = 'contents', id = open, level = level})
end
function M.contents_end()
  if not active or M.probe.active or #contents_open == 0 then return end
  emit('range', {type = 'end', range = 'contents', id = table.remove(contents_open)})
end

function M.matter()
  if os.getenv('RELATEX_STRATEGY') ~= 'external' or #context_stack > 0 then return end
  for index = -1, 5 do section_levels[index] = nil end
  named_contexts.section, named_contexts.chapter, named_contexts.part = nil, nil, nil
  section_id = 0
  M.context('paragraph', 0)
end

-- Headings skipped by section_begin: their section_end is skipped too.
local skipped_headings = 0

-- A heading skipped inside the open block: the diagnostic names the heading's command, the block and
-- the source position (once per position, the heading's own wrappers may both observe it).
local reported_headings = {}
local function heading_inside_block(counter)
  if not active then return end
  local file = ((status.filename or tex.jobname or ''):gsub('^%./', ''))
  local key = file .. ':' .. tex.inputlineno .. ':' .. counter
  if reported_headings[key] then return end
  reported_headings[key] = true
  emit('diagnostic', {code = 'heading_inside_block', source = 'latex-heading-hooks', counter = counter,
    block = context_stack[#context_stack].entered, file = file, line = tex.inputlineno})
end

-- A heading set inside an open proof or theorem (a proof split over several sections, second cohort 268: papers2/0268)
-- interrupts it (author's decision, 2026-11-22): block_part interrupted {entity, role} for each open block, innermost
-- first; the blocks are closed, the heading is recorded as any other, and as the heading ends each block is opened
-- again, outermost first, as a new context of the same role in the new section: block_part continued {entity, of, role},
-- of the block's first part. The block's later paragraphs and its end mark belong to the continuation, which the
-- environment's end closes. Any other open context (a list, a float, a footnote, a display, a listing) keeps the
-- heading out of the structure (heading_inside_block).
local continued_roles = {proof = true, theorem = true}
local resumed_blocks = nil

local function interruptible()
  for _, frame in ipairs(context_stack) do
    if not continued_roles[frame.entered] or not frame.entity then return false end
  end
  return context_id == context_stack[#context_stack].entity
end

local function interrupt_blocks()
  local frames = {}
  for index = #context_stack, 1, -1 do
    local frame = context_stack[index]
    if active then
      emit('block_part', {type = 'interrupted', entity = frame.entity, role = frame.entered})
    end
    table.insert(frames, 1, frame)
  end
  context_stack = {}
  context, context_id = frames[1].role, frames[1].id
  tex.setattribute('global', context_attr, context_id)
  resumed_blocks = frames
end

local function resume_blocks()
  local frames = resumed_blocks
  resumed_blocks = nil
  if not frames then return end
  -- After a run-in heading the open context is the heading's own paragraph: the blocks' text after the heading
  -- and the text after them belong to the section, not to the heading.
  if context ~= 'paragraph' or context_id == pending_runin then M.context('paragraph', section_id) end
  for _, frame in ipairs(frames) do
    local parent, named = M.current_parent(), named_contexts[frame.entered]
    local continued = {id = context_id, role = context, entered = frame.entered, named = frame.named,
      first = frame.first or frame.entity, environment = frame.environment}
    context_stack[#context_stack + 1] = continued
    M.context(frame.entered, parent, frame.environment)
    named_contexts[frame.entered] = named
    continued.entity = context_id
    if active then
      emit('block_part', {type = 'continued', entity = context_id, of = continued.first, role = frame.entered})
    end
    -- A proof begun in the continuation is a proof inside it, never the same proof (M.proof_begin).
    for _, proof in ipairs(proof_frames) do
      if proof.id == frame.entity then proof.id, proof.total = context_id, nil end
    end
  end
end

function M.section_begin(counter, runin)
  counter = counter or 'section'
  -- A heading whose end was not observed: its blocks go on before this one.
  resume_blocks()
  local previous = named_contexts.section
  -- A heading set inside an open proof or theorem interrupts it; inside a list, a float or another block (a
  -- \subsection in an itemize is legal LaTeX) it has no place in the bounded structure: its title stays text of the
  -- enclosing block, and says so.
  if #context_stack > 0 and interruptible() then
    interrupt_blocks()
  elseif #context_stack > 0 then
    skipped_headings = skipped_headings + 1
    heading_inside_block(counter)
    return
  end
  if os.getenv('RELATEX_STRATEGY') == 'external' then external_section(counter, runin); return end
  -- Subheadings own their title, while body/float scope remains the enclosing
  -- top-level section. Complete heading hierarchy is outside this bounded IR.
  if runin then
    M.context('paragraph', section_id)
    pending_runin = context_id
  else
    local top = counter == 'section' or counter == 'chapter' or counter == 'part'
    M.context('section', top and 0 or section_id)
    if top then section_id = context_id else named_contexts.section = previous end
  end
  named_contexts[counter] = context_id
end

local runin_saved = {}

function M.runin_begin(id)
  runin_saved[#runin_saved + 1] = tex.attribute[context_attr]
  if M.tree and tree_sections[id] then M.tree.open_title(id, tree_sections[id]) end
  tex.setattribute(context_attr, id)
  if M.flow then M.flow.runin_title(true) end
end

-- A display's tag (\maketag@@@, \@eqnnum) and an \eqref, whose number is set the same way.
function M.equation_tag(on)
  if M.flow then M.flow.equation_tag(on) end
end
function M.equation_reference(on)
  if M.flow then M.flow.equation_reference(on) end
end

function M.runin_end()
  tex.setattribute(context_attr, table.remove(runin_saved))
  if M.tree then M.tree.close_title() end
  if M.flow then M.flow.runin_title(false) end
end

-- runin: the heading ran in (titlesec's runin shape, relatex.sty \ltd@titlesec@level): its paragraph context stays open
-- for the text after the title, as at the end of a kernel run-in heading (M.heading).
function M.section_end(runin)
  if skipped_headings > 0 then skipped_headings = skipped_headings - 1; return end
  if M.tree then M.tree.close_title() end
  if not runin then M.context('paragraph', section_id) end
  heading_finished()
  resume_blocks()
end


local heading_counters = {
  ['section-@startsection'] = 'section', ['subsection-@startsection'] = 'subsection',
  ['subsubsection-@startsection'] = 'subsubsection', ['paragraph-@startsection'] = 'paragraph',
  ['subparagraph-@startsection'] = 'subparagraph', chapter = 'chapter', part = 'part',
  -- A heading of no sectioning level: amsart's contents title (\@starttoc's \@startsection{}\@M..., papers/0042) is an
  -- unnumbered section heading, its contents list the section's text.
  ['-@startsection'] = 'section'
}

-- keep_block: a heading that never interrupts a block (a beamer frame title set in a block stays its text).
function M.heading(name, ending, runin, keep_block)
  local counter = heading_counters[name]
  if not counter then return end
  -- A heading inside a list or another block that is no proof or theorem has no place in the bounded structure:
  -- its title stays text of the block, and says so. One inside a proof or theorem interrupts it (M.section_begin).
  if #context_stack > 0 and (keep_block or not interruptible()) then
    if not ending then heading_inside_block(counter) end
    return
  end
  if ending then
    if not runin then M.section_end() end
    -- A run-in title is typeset with the next paragraph, which may already be a theorem's:
    -- its glyphs carry the heading's own entity.
    if runin and pending_runin then tex.sprint(string.format('\\csname ltd@runinwrap\\endcsname{%d}', pending_runin)) end
    if runin then heading_finished(); resume_blocks() end
  else
    M.section_begin(counter, runin)
  end
end

-- Floats and captions live in relatex-floats.lua: an area module relatex-modules.lua
-- installs from tex/relatex-modules.json (slot lua) through the kernel API (M.kernel_api); it gives back M.current_float and M.caption_float.

-- Print tree prototype: the structural contexts that are tree containers (relatex-tree.lua).
local tree_kinds = {ordered_list = {'list', 'scope'}, unordered_list = {'list', 'scope'}, description_list = {'list', 'scope'},
  list_item = {'item', 'scope'}, theorem = {'theorem', 'scope'}, proof = {'proof', 'scope'},
  footnote = {'note', 'box'}, code = {'listing', 'box'}, framed = {'framed', 'box'}}

function M.enter(name, environment, package)
  -- List begin hooks precede the list's implicit paragraph break. Finish the
  -- run-in scope now so its deferred packing cannot overwrite the list context.
  if pending_runin and context_id == pending_runin and (name == 'ordered_list' or name == 'unordered_list' or name == 'description_list') then
    pending_runin = nil
    M.context('paragraph', section_id)
  end
  -- A frame keeps the context to return to (id, role) and the block entered (entity, environment).
  local frame = {id = context_id, role = context, entered = name, named = named_contexts[name]}
  context_stack[#context_stack + 1] = frame
  local parent = M.current_parent()
  local float = M.current_float()
  local in_float = name ~= 'paragraph' and float ~= nil and context_id == float
  M.context(name, parent, environment)
  frame.entity, frame.environment = context_id, environment
  local tree_kind = M.tree and tree_kinds[name]
  if tree_kind then
    frame.tree = tree_kind
    local info = {context = context_id, role = name, environment = environment, package = package}
    if tree_kind[2] == 'box' then M.tree.open_box(tree_kind[1], info) else M.tree.open_scope(tree_kind[1], info) end
  end
  -- A list or theorem set in a float's body (an algorithm's steps) is a member of that float;
  -- its structural parent stays the float's own.
  if in_float and active then
    emit('float', {type='member', entity=context_id,
      parent=parent, role=name, float=float})
  end
end

-- A theorem observer's entry for ENVIRONMENT; a proof environment (a proof declared with \newtheorem, as
-- ntheorem's \newtheorem*{proof} or an author's proofsketch) is left to the proof hooks, so it is one proof,
-- not a theorem inside a proof. theorem_leave closes what theorem_enter opened.
local theorem_frames = {}
function M.theorem_enter(environment)
  local skipped = proof_names[environment] == true
  theorem_frames[#theorem_frames + 1] = skipped
  if not skipped then M.enter('theorem') end
end

function M.theorem_leave()
  local skipped = table.remove(theorem_frames)
  assert(skipped ~= nil, 'Unbalanced theorem observer')
  if not skipped then M.leave('theorem') end
end

function M.theorem_counter(counter, numbered)
  if context ~= 'theorem' and theorem_frames[#theorem_frames] == true then return end
  assert(context == 'theorem', 'Native theorem outside its structural context')
  local previous = assert(context_stack[#context_stack], 'Missing theorem parent')
  if not numbered or counter ~= 'theorem' then named_contexts.theorem = previous.named end
  theorem_counters[context_id] = numbered and counter or false
  if numbered then
    assert(counter ~= '', 'Missing native theorem counter')
    named_contexts[counter] = context_id
  end
end

-- A theorem set outside an environment of its own (thm-restate at the document level) has no
-- context: its observation is skipped.
local theorem_skipped = false
function M.skip_theorem() theorem_skipped = true end
-- The theorem whose head is read next (M.theorem_head).
local pending_theorem = nil

function M.theorem_context(environment, counter, title)
  if theorem_skipped then theorem_skipped = false; return end
  if proof_names[environment] then return end -- a proof declared with \newtheorem (M.theorem_enter)
  local numbered = counter ~= ''
  M.theorem_counter(counter, numbered)
  if numbered then named_contexts[environment] = context_id end
  local register = token.create('c@' .. counter)
  local shared = token.create('c@theorem')
  emit('theorem', {type='context',source='amsthm-arguments',entity=context_id,
    parent=parents[context_id],environment=environment,counter=counter,title=title,numbered=numbered,
    counter_register=register.cmdname == 'assign_int' and register.mode or nil,
    theorem_register=shared.cmdname == 'assign_int' and shared.mode or nil})
  if active and M.printed_labels then
    M.probe.expect('theorem_head', context_id, {unobserved = 'no probe'})
    pending_theorem = context_id
  end
end

-- Whether context entity is ancestor or one of its descendants.
local function within(entity, ancestor)
  while entity and entity ~= 0 do
    if entity == ancestor then return true end
    entity = parents[entity]
  end
  return false
end

-- \@item sets its label box (ltd.item_label_begin); relatex-flow.lua ends the interval at the paragraph that takes the box.
function M.item_label_begin()
  if M.flow then M.flow.item_open(true) end
  -- The print tree's label entity: the box \@item packs first at this group level (\sbox\@tempboxa{\makelabel}).
  if M.tree then M.tree.arm_label({context = context_id}) end
end

-- The printed head of the theorem just begun (printed-0.1): the box its head macro set (\@labels), read and not
-- typeset when a paragraph begins with it pending. Only the theorem whose context was recorded last, only in a
-- paragraph of its own context (a list label pending elsewhere is not its head), and only once.
function M.theorem_head(register)
  local entity = pending_theorem
  if entity ~= context_id then return end
  pending_theorem = nil
  M.probe.observe('theorem_head', entity, M.probe.read(register))
end

-- A body that opens with a list adds the first item's label to the head's box (\@item under \if@inlabel), so the
-- head is read as that \item begins: register is \@labels, or -1 when it is void. Only an \item in a context inside
-- the theorem's own: the theorem's own \item comes before its context opens.
function M.theorem_item(register)
  local entity = pending_theorem
  if not entity or register < 0 or context_id == entity or not within(context_id, entity) then return end
  pending_theorem = nil
  M.probe.observe('theorem_head', entity, M.probe.read(register))
end


function M.subequations_begin() subequations_open, subequation_labels = true, {} end

function M.subequations_end()
  subequations_open = false
  for _, record in ipairs(subequation_labels) do emit('label', record) end
  subequation_labels = {}
end

function M.equation_nested() return equation_depth > 1 end

function M.equation_begin(environment)
  equation_depth = equation_depth + 1
  if equation_depth > 1 then return end
  M.enter('paragraph')
  named_contexts.equation = context_id
  if M.tree then M.tree.set_display(context_id, M.tree.open_box('display', {context = context_id, environment = environment})) end
  -- A display set in a float (amsldoc's table of display examples) is a member of that float.
  emit('equation', {type='context', source='latex-equation-hooks',
    entity=context_id, parent=parents[context_id], environment=environment, float=M.current_float()})
  if subequations_open then
    for _, record in ipairs(subequation_labels) do
      record.target_entity = context_id
      emit('label', record)
    end
    subequation_labels = {}
    subequations_open = false
  end
end

function M.equation_end()
  equation_depth = equation_depth - 1
  if equation_depth > 0 then return end
  if M.tree then M.tree.close_box('display') end
  M.leave('paragraph')
end

function M.leave(name)
  local previous = assert(table.remove(context_stack), 'Unbalanced structural context')
  assert(previous.entered == name, 'Mismatched structural context')
  if previous.tree then
    if previous.tree[2] == 'box' then M.tree.close_box(previous.tree[1]) else M.tree.close_scope(previous.tree[1]) end
  end
  context, context_id = previous.role, previous.id
  tex.setattribute('global', context_attr, context_id)
end

-- Proofs and QED marks live in relatex-proofs.lua: an area module installed from tex/relatex-modules.json
-- (slot lua) through M.kernel_api.


-- LuaTeX's select discretionary: the second of the pair a ligature over two hyphenation points makes.
local second_disc
for id, name in pairs(node.subtypes('disc')) do if name == 'second' then second_disc = id end end

-- All break material is marked. Value 2 identifies pre-break material for the glyph map;
-- a pre-break copy of a literal hyphen takes value 1 in literal_hyphen below.
local function mark_discretionary(head, part)
  for n in node.traverse(head) do
    if n.id == glyph then node.set_attribute(n, discretionary_attr, part)
    elseif n.id == node.id('hlist') or n.id == node.id('vlist') then mark_discretionary(n.head, part) end
  end
end

character = function(n)
  local text, basis, evidence = glyphs.character(n)
  if active and basis == 'components' then
    local key = n.font .. ':' .. n.char .. ':' .. text
    if not glyph_mappings[key] then
      emit('glyph', {type = 'ligature_components',
        font = n.font, char = n.char, text = text})
      glyph_mappings[key] = true
    end
  end
  if active and basis == 'text-symbol' then
    local key = 'text:' .. n.font .. ':' .. n.char .. ':' .. text
    if not glyph_mappings[key] then
      evidence.code = 'glyph_declared_text_symbol'
      emit('diagnostic', evidence)
      glyph_mappings[key] = true
    end
  end
  if active and basis == 'math-symbol' then
    local key = 'math:' .. n.font .. ':' .. n.char .. ':' .. text
    if not glyph_mappings[key] then
      evidence.code = 'glyph_declared_math_symbol'
      emit('diagnostic', evidence)
      glyph_mappings[key] = true
    end
  end
  if basis == 'symbol-font' then return nil, evidence end
  return text
end

local function literal_hyphen(n)
  local before, replacement = n.pre, n.replace
  if before and replacement and before.id == glyph and replacement.id == glyph
      and not before.next and not replacement.next and before.char == 45
      and replacement.char == 45 and before.font == replacement.font then
    node.set_attribute(before, discretionary_attr, 1) -- this pre-break glyph spells the literal replacement
    node.set_attribute(before, candidate_attr, node.has_attribute(replacement, candidate_attr) or -2147483647)
    node.set_attribute(before, position_attr, node.has_attribute(replacement, position_attr) or -2147483647)
  end
end

local function word_space_userskip(n, font_id)
  if not font_id or n.width <= 0 then return false end
  local f = font.getfont(font_id)
  local params = (font.getparameters and font.getparameters(font_id)) or (f and f.parameters)
  local space = params and params.space or 0
  return space > 0 and n.width >= space - (params.space_shrink or 0)
end

local function has_following_glyph(head, nested)
  for n in node.traverse(head) do
    if n.id == glyph then return true end
    if n.id == disc and n.replace and has_following_glyph(n.replace, nested) then return true end
    if nested and (n.id == hlist or n.id == vlist or n.id == node.id('math') or n.id == node.id('mlist'))
        and has_following_glyph(n.head, nested) then
      return true
    end
  end
  return false
end

local function collect(head, pieces, positions, id, nested, style_font, last_font, in_paragraph)
  if nested and not style_font and M.text_styles then
    for n in node.traverse(head) do
      if n.id == glyph then
        style_font = M.text_styles.identity(n)
        if style_font then break end
      end
    end
  end
  for n in node.traverse(head) do
    if n.id == glyph then
      if n.font then last_font = n.font end
      local own_style = nested and M.text_styles and M.text_styles.identity(n)
      if not layout_discretionary(n) and not node.has_attribute(n, candidate_attr)
          and not (M.math_bridge and M.math_bridge.is_math(n) and not node.has_attribute(n, decoration_attr))
          and not (nested and M.text_styles and not own_style and not style_font) then
        local text, evidence = character(n)
        if not text then
          -- A known symbol font's glyph also names its source and command (marvosym's \Tumbler).
          local diagnostic = {code = 'unmapped_glyph', font = n.font, char = n.char}
          if evidence then diagnostic.source, diagnostic.command, diagnostic.name = evidence.source, evidence.command, evidence.name end
          emit('diagnostic', diagnostic)
          text = '[unmapped]'
        end
        positions[#positions + 1] = text
        pieces[#pieces + 1] = text
        node.set_attribute(n, candidate_attr, id)
        node.set_attribute(n, position_attr, #positions)
        if own_style then
          style_font = own_style
        elseif style_font and not (M.math_bridge and M.math_bridge.is_math(n)) then
          -- A math glyph (a blackboard R in a running head) is drawn by a math font: it never
          -- takes the surrounding text face, whose linked font lacks it.
          node.set_attribute(n, decoration_style_attr, style_font)
        end
      elseif own_style then
        style_font = own_style
      end
    elseif n.id == glue and n.subtype == 13 and n.width > 0 then
      pieces[#pieces + 1] = ' '
    -- A forced line break (\newline or \\: glue followed by \penalty -10000) ends the line at
    -- paragraph level, separating words on either side (papers4/0958, papers4/1001, papers5/1289);
    -- inside a box (a running-head \hbox, papers4/1090) it breaks no line and prints no gap.
    elseif n.id == glue and n.next and n.next.id == penalty and n.next.penalty <= -10000 then
      if in_paragraph and #pieces > 0 and pieces[#pieces] ~= ' ' and has_following_glyph(n.next, nested) then
        pieces[#pieces + 1] = ' '
      end
    -- Plain userskip glue at least as wide as the preceding font's narrowest interword space
    -- (\maybe@ic@ re-inserting an interword space before \textsf in a running header:
    -- "OPTIONS FOR THE AMSMATH PACKAGE", books/0001) parts words when another glyph follows.
    elseif n.id == glue and n.subtype == 0 and word_space_userskip(n, last_font)
        and #pieces > 0 and pieces[#pieces] ~= ' '
        and has_following_glyph(n.next, nested) then
      pieces[#pieces + 1] = ' '
    -- Infinitely stretchable glue (\hfil between a footer's text and its page number) parts words.
    elseif n.id == glue and n.subtype == 0 and n.stretch_order >= 1 and n.stretch > 0 and #pieces > 0 and pieces[#pieces] ~= ' ' then
      pieces[#pieces + 1] = ' '
    elseif n.id == disc then
      mark_discretionary(n.pre, 2)
      mark_discretionary(n.post, 1)
      -- The second disc of a ligature's pair (LuaTeX's select discretionary) ships its replacement only as the text
      -- before its break, like a pre-break list; the first disc's replacement holds the ligature (papers6/1404).
      if second_disc and n.subtype == second_disc then
        mark_discretionary(n.replace, 2)
      else
        collect(n.replace, pieces, positions, id, nested, style_font, last_font, in_paragraph)
        literal_hyphen(n)
      end
    elseif nested and (n.id == hlist or n.id == vlist or n.id == node.id('math') or n.id == node.id('mlist')) then
      collect(n.head, pieces, positions, id, nested, style_font, last_font, false)
    end
  end
end

local function first_glyph_context(head)
  for n in node.traverse(head) do
    if n.id == glyph then return node.has_attribute(n, context_attr) end
    if n.id == hlist or n.id == vlist then
      local found = first_glyph_context(n.head)
      if found then return found end
    end
  end
end

-- A line packed while the page is being output (\@outputpage: its head and foot) is page decoration,
-- including the boxes it copies: llncs and svjour set the running title and authors in boxes at
-- \maketitle (\titrun, \authrun) and \copy them into each head, so their glyphs carry the attributes
-- of the title page, not the page's (papers2/0339 "H. Wang et al." read as body text).
--
-- The page body is never decoration: revtex4-1's output routine packs the whole text block into an
-- \hbox inside \@outputpage, and marking every box it holds read the entire paper as page decoration
-- (arXiv 1501.00009: no flow, no blocks). A running head, a foot or a margin note is far shorter than
-- the page, so a vertical box taller than half the page's text height is the body: left alone.
local function is_page_body(n)
  if n.id ~= vlist then return false end
  -- A source that redefines \textheight as a macro (\renewcommand{\textheight}{235mm}, arXiv 1909.03650)
  -- makes tex.dimen.textheight an error inside this filter; \vsize is the same height as an engine dimension.
  local found, page_height = pcall(function() return tex.dimen.textheight end)
  if not found then page_height = tex.dimen.vsize end
  return page_height ~= nil and page_height > 0 and n.height + n.depth > page_height / 2
end

local function mark_page_decoration(head, value)
  for n in node.traverse(head) do
    if (n.id == glyph or n.id == node.id('rule')) and not node.has_attribute(n, decoration_attr) then
      node.set_attribute(n, decoration_attr, value)
    elseif (n.id == hlist or n.id == vlist) and not is_page_body(n) then
      mark_page_decoration(n.head, value)
    elseif n.id == disc then
      if n.pre then mark_page_decoration(n.pre, value) end
      if n.post then mark_page_decoration(n.post, value) end
      if n.replace then mark_page_decoration(n.replace, value) end
    end
  end
end

local function capture(head, group)
  if not active or M.probe.active then return head end
  -- A QED mark box is one symbol (relatex-flow, decision 176): what is packed inside it is not read apart.
  if M.flow and M.flow.in_qed() then return head end
  local decoration = tex.getattribute(decoration_attr)
  if group ~= 'paragraph' and decoration and decoration > 0 then mark_page_decoration(head, decoration) end
  if M.math_bridge then M.math_bridge.capture_box(head) end
  candidate = candidate + 1
  local pieces, positions = {}, {}
  local entity
  for n in node.traverse(head) do
    if n.id == glyph and not node.has_attribute(n, candidate_attr) then
      entity = node.has_attribute(n, context_attr) or 0
      break
    end
  end
  -- A paragraph with no glyph of its own (a theorem head broken off by the display that opens
  -- the theorem: testmath's lemma) belongs where its glyphs were set, not to the display whose
  -- start breaks it.
  if group == 'paragraph' and not entity and context_id == named_contexts.equation then
    entity = first_glyph_context(head)
  end
  -- An item whose paragraph holds only its label and formulas (papers6/0926) is broken off by the next \item, when
  -- that item's context is already open: the row belongs to its first glyph's context (the label's), not to it.
  if group == 'paragraph' and not entity and contexts[context_id] == 'list_item' then
    entity = first_glyph_context(head)
  end
  entity = entity or context_id
  collect(head, pieces, positions, candidate, decoration and decoration > 0, nil, nil, group == 'paragraph')
  if M.flow then M.flow.capture(head, group, entity, contexts[entity]) end
  if #positions > 0 then
    if contexts[entity] == 'proof' then proof_content[entity] = true end
    emit('candidate', {candidate = candidate, entity = entity, role = contexts[entity],
      group = group or 'paragraph', text = table.concat(pieces), glyphs = #positions})
  end
  -- A page's running head set as a paragraph (acmart's, by the output routine a run-in heading's page break
  -- fires before its title is typeset) is no paragraph of the heading: the run-in title still waits for its own
  -- (papers4:0977, 3.2.3 at a page top).
  if group == 'paragraph' and pending_runin == entity and not (decoration and decoration > 0) then
    pending_runin = nil
    if context_id == entity then M.context('paragraph', section_id) end
  end
  return head
end

-- A paragraph typeset before the collector started (relatex-preamble.lua), read now in the open
-- context: its boxes innermost first, as box packing reads them, then the paragraph.
local function capture_boxes(head)
  for n in node.traverse(head) do
    node.set_attribute(n, context_attr, context_id)
    if n.id == hlist or n.id == vlist then
      capture_boxes(n.head)
      capture(n.head, 'box')
    end
  end
end

function M.capture_detached(head)
  if not active then return end
  capture_boxes(head)
  capture(head, 'paragraph')
end

-- RELATEX_LEAN: a build that wants only the SyncTeX (the glyph map and the math records) skips the
-- readings of paragraphs and boxes, and below of each page.
local LEAN = os.getenv('RELATEX_LEAN') ~= nil

-- A float box can hold material no box packing has read: a float-package style's rules
-- (\@fs@pre, \@fs@mid, \@fs@post) are set in a \vbox. Read once the box is complete, in the
-- float's own context; otherwise the output routine's column packing reads it in whatever
-- context is open then (third cohort 539: an algorithm's rules owned by a later figure).
function M.float_box(number)
  local box = tex.box[number]
  if LEAN or not box or not box.head then return end
  capture(box.head, 'box')
end

if not LEAN then
  luatexbase.add_to_callback('pre_linebreak_filter', function(head) return capture(head, 'paragraph') end, 'relatex.paragraph')
  luatexbase.add_to_callback('hpack_filter', capture, 'relatex.box')
end

-- beamer typesets covered material (\uncover, \onslide, \visible, \pause on a slide that does not
-- show it) between \pgfsys@begininvisible and \pgfsys@endinvisible: literals that move the
-- placement 2000 bp off the page and back, nesting. Their text is expanded only at shipout, so
-- relatex-beamer.sty writes a marker beside each (cover_mark), in the same place of the stream.
-- What the shipped stream sets between the markers is off the sheet, no content of the slide.
local whatsit_id, user_subtype = node.id('whatsit'), node.subtype('user_defined')
local cover_id = luatexbase.new_whatsit('relatex.cover')
-- The glyph map counts the same markers (relatex-glyph-map.lua literal_box).
M.cover_id = cover_id
local covered_depth = 0

function M.cover_mark(shift)
  local mark = node.new(whatsit_id, user_subtype)
  mark.user_id, mark.type, mark.value = cover_id, 100, shift
  node.write(mark)
end

local function invisibility(n)
  if n.id == whatsit_id and n.subtype == user_subtype and n.user_id == cover_id then return n.value end
  return 0
end

local function emit_page_decoration(n, source_code)
  local record = {code = 'excluded_page_decoration', page = page,
    source = decoration_names[source_code] or 'latex-outputpage'}
  if n.id == glyph then
    record.char, record.text = n.char, character(n) or '[unmapped]'
    record.candidate, record.position = node.has_attribute(n, candidate_attr), node.has_attribute(n, position_attr)
    -- The flow item the glyph was set as (relatex-flow's owner and slot, nil when none): the glyph map
    -- records the same pair with the glyph's place on the page, so a check finds where this decoration
    -- printed (slides/0016's frame number "18", on one baseline with an overflowing textblock).
    local owner_id, slot_id = luatexbase.attributes['relatex.flow.owner'], luatexbase.attributes['relatex.flow.slot']
    if owner_id and slot_id then
      record.owner, record.slot = node.has_attribute(n, owner_id), node.has_attribute(n, slot_id)
    end
    if M.text_styles then
      record.style = M.text_styles.identity(n) or node.has_attribute(n, decoration_style_attr)
    end
    -- A glyph of a math font has no text face; it says so, so a text glyph without one is an error.
    if not record.style and M.math_bridge and M.math_bridge.is_math(n) then record.math = true end
  else
    record.width, record.height, record.depth = n.width, n.height, n.depth
  end
  emit('diagnostic', record)
end

local function retained(head, runs, math_runs, flow_runs, parent, citation_runs, bibliography_runs)
for n in node.traverse(head) do
  local shift = invisibility(n)
  if shift ~= 0 then covered_depth = math.max(covered_depth + shift, 0) end
  if covered_depth > 0 and shift == 0 then
    -- Covered: off the page. A box is still read for the literal that ends the cover inside it.
    if n.id == hlist or n.id == vlist then
      if M.flow then M.flow.enter(n) end
      retained(n.head, runs, math_runs, flow_runs, n, citation_runs, bibliography_runs)
      if M.flow then M.flow.leave() end
    end
  elseif M.graphics and M.graphics.limits.link_space_glyph(n) then
      -- ocgx2's tiny link-end space: link styling, never text.
    elseif (n.id == glyph or n.id == node.id('rule')) and node.has_attribute(n, decoration_attr) then
      local code = node.has_attribute(n, decoration_attr)
      if code ~= decoration_codes.background then emit_page_decoration(n, code) end
    else
      if M.graphics then M.graphics.limits.retained(n, page) end
      if M.flow then
        M.flow.paint(n)
        M.flow.audit_text_color(n, page)
        M.flow.audit_text_language(n, page)
        M.flow.audit_running_rule(n, parent, page)
        local found = M.flow.retained(n, flow_runs, page)
        -- A literal hyphen can use a discretionary's pre-list while retaining
        -- its original logical slot. Only unmapped layout hyphens are omitted.
        -- A painted rule read in a bibliography entry is part of it, as a glyph is.
        if M.citations and ((n.id == glyph and (found or not node.has_attribute(n, discretionary_attr))) or (n.id == node.id('rule') and found)) then
          M.citations.retained(n, citation_runs, bibliography_runs)
        end
        if not found and n.id == glyph and not node.has_attribute(n, discretionary_attr) then
          emit('diagnostic', {code = 'unclassified_flow_glyph', char = n.char, page = page})
        end
      end
      if M.flow and (M.flow.is_symbol_box(n) or M.flow.graphic_of(n)) then
        -- The guarded default QED is one semantic box, including running rules; so is a
        -- graphic without an inspectable source.
      elseif M.math_bridge and M.math_bridge.retained(n, math_runs) then
        -- Formula evidence is reconciled separately from prose glyphs.
      elseif n.id == glyph then
        local id = node.has_attribute(n, candidate_attr)
        if id then
          local position = node.has_attribute(n, position_attr)
          local last = runs[#runs]
          if last and last.candidate == id and last.last + 1 == position then
            last.last = position
          else
            runs[#runs + 1] = {candidate = id, first = position, last = position}
          end
        elseif not node.has_attribute(n, discretionary_attr) then
          emit('glyph', {type = 'unclassified', char = n.char, page = page})
        end
      elseif n.id == hlist or n.id == vlist then
        if M.flow then M.flow.enter(n) end
        retained(n.head, runs, math_runs, flow_runs, n, citation_runs, bibliography_runs)
        if M.flow then M.flow.leave() end
      elseif n.id == node.id('glue') and n.leader and require('relatex-leaders').single_copy(n, parent) then
        -- A box leader set once (acmart's affiliation comma) ships its box's text there, as the
        -- flow read it (relatex-leaders).
        retained(n.leader, runs, math_runs, flow_runs, parent, citation_runs, bibliography_runs)
      elseif n.id == disc and not (second_disc and n.subtype == second_disc) then
        -- A select disc ships no replacement unbroken (relatex-flow broken_slots: the first disc holds the ligature).
        retained(n.replace, runs, math_runs, flow_runs, parent, citation_runs, bibliography_runs)
      end
    end
  end
end

local function observe_page(box)
  if M.graphics then M.graphics.limits.mark(box.head, page) end
  if M.external_equations then M.external_equations.shipout(box.head) end
  if M.tables then M.tables.capture(box, page) end
  local runs, math_runs, flow_runs = {}, {}, {}
  if M.flow then M.flow.reset_boxes() end
  local citation_runs, bibliography_runs = {}, {}
  covered_depth = 0
  retained(box.head, runs, math_runs, flow_runs, box, citation_runs, bibliography_runs)
  if M.flow then M.flow.flush_notes(flow_runs) end
  for _, run in ipairs(runs) do
    run.page = page
    emit('occurrence', run)
  end
  for _, run in ipairs(math_runs) do
    run.page = page
    emit('math_occurrence', run)
  end
  for _, run in ipairs(flow_runs) do
    run.page = page
    emit('flow_occurrence', run)
  end
  if M.citations then M.citations.shipout(page, citation_runs, bibliography_runs) end
end

-- textpos in absolute mode keeps a page's textblocks in \TP@holdbox and paints them at the
-- shipout/foreground or background hook, after this page was observed at shipout/before: their
-- text was captured but never shipped (slides/0016's eleven "Source: ..." attributions). The box
-- belongs to the page just counted; it is read, not changed (textpos still paints it).
function M.textblock(number)
  if not active or LEAN then return end
  local box = tex.box[number]
  if not box or not box.head then return end
  local ok, problem = pcall(function()
    local runs, math_runs, flow_runs = {}, {}, {}
    retained(box.head, runs, math_runs, flow_runs, box, {}, {})
    if M.flow then M.flow.flush_notes(flow_runs) end
    for _, run in ipairs(runs) do run.page = page; emit('occurrence', run) end
    for _, run in ipairs(math_runs) do run.page = page; emit('math_occurrence', run) end
    for _, run in ipairs(flow_runs) do run.page = page; emit('flow_occurrence', run) end
  end)
  if not ok then emit('diagnostic', {code = 'collector_error', page = page, message = tostring(problem):sub(1, 300)}) end
end

-- Observation must never stop the ordinary build: an error is recorded in the stream (the
-- reader then refuses the incomplete evidence) and the page ships unchanged.
function M.shipout(box, printed)
  if not active then return end
  page = page + 1
  if LEAN then
    -- display rows are formulas of their own: their math records are what the SyncTeX places
    if M.external_equations then pcall(M.external_equations.shipout, box.head) end
    return
  end
  -- The printed page number (\thepage as it ships): what \pageref prints for a label on this page.
  if type(printed) == 'string' then emit('page', {type = 'number', page = page, printed = printed}) end
  local ok, problem = pcall(observe_page, box)
  if ok and M.index then ok, problem = pcall(M.index.shipout, box.head, page, printed) end
  if not ok then emit('diagnostic', {code = 'collector_error', page = page, message = tostring(problem):sub(1, 300)}) end
end

local function collect_shipout_decorations(head, target, parent)
  for n in node.traverse(head) do
    local shift = invisibility(n)
    if shift ~= 0 then covered_depth = math.max(covered_depth + shift, 0) end
    if covered_depth > 0 and shift == 0 then
      if n.id == hlist or n.id == vlist then collect_shipout_decorations(n.head, target, n) end
    elseif M.graphics and M.graphics.limits.link_space_glyph(n) then
    elseif (n.id == glyph or n.id == node.id('rule')) and node.has_attribute(n, decoration_attr) == target then
      emit_page_decoration(n, target)
    elseif n.id == hlist or n.id == vlist then
      collect_shipout_decorations(n.head, target, n)
    elseif n.id == node.id('glue') and n.leader and require('relatex-leaders').single_copy(n, parent) then
      collect_shipout_decorations(n.leader, target, parent)
    elseif n.id == disc and not (second_disc and n.subtype == second_disc) then
      collect_shipout_decorations(n.replace, target, parent)
    end
  end
end

-- Observes shipout/background overlays (relatex-mod-background.sty) after shipout/background
-- has populated ShipoutBox, without re-emitting output-routine decorations observed at shipout/before.
function M.shipout_decorations(box, source)
  if not active or LEAN or not box or not box.head then return end
  local target = decoration_codes[source]
  if not target then return end
  local ok, problem = pcall(function()
    covered_depth = 0
    collect_shipout_decorations(box.head, target, box)
  end)
  if not ok then emit('diagnostic', {code = 'collector_error', page = page, message = tostring(problem):sub(1, 300)}) end
end

-- The page number as the page prints it (printed-0.1): \thepage typeset in the scratch box at shipout/before, after
-- M.shipout counted the page; a fact of the page (its physical index), beside its page record of type number.
function M.page_printed(register)
  if not active or LEAN or not M.printed_labels then return end
  M.probe.expect('page_number', page, {unobserved = 'no probe'})
  M.probe.observe('page_number', page, M.probe.read(register, '\\thepage'))
end

-- The label record that waits for its printed number, and whether it is emitted when that arrives.
local held, held_immediate = nil, false

-- A label whose probe never came (the printed number was not observed) is emitted as it is.
local function flush_held()
  local record, immediate = held, held_immediate
  held, held_immediate = nil, false
  if record and M.printed_labels then record.printed = {unobserved = 'no probe'} end
  if record and immediate then emit('label', record) end
end

local function hold(record, immediate)
  if not M.printed_labels then
    if immediate then emit('label', record) end
    return
  end
  held, held_immediate = record, immediate
end

function M.label(name, number, counter, anchor, environment, row, title)
  if M.probe.active then return end
  flush_held()
  if active then
    local record = {name = name, number = number, entity = context_id}
    -- The title \nameref prints (nameref's \@currentlabelname, the third field of \newlabel).
    if type(title) == 'string' and title ~= '' then record.title = title end
    if M.flow then
      record.anchor, record.counter = anchor, counter
      -- The heading whose reference state the label carries (label_heading), by its context.
      record.tree_heading = label_heading()
      -- A subfigure label (subcaption, subfig) names the subcaption being typeset: the open
      -- caption of its float type.
      -- The subfigure package sets no subcaption context: the open caption of the float type is then the last one
      -- recorded, which belongs to an earlier float when this float's own caption comes after its subfigures
      -- (papers6:1211); such a label names the float it was set in.
      local parent_counter = type(counter) == 'string' and counter:match('^sub(%a+)$')
      local target = named_contexts[counter]
      if not target and parent_counter then
        target = named_contexts[parent_counter]
        local float = M.current_float()
        if target and float and M.caption_float(target) ~= float then target = float end
      end
      record.target_entity = target or 0
      if context == 'theorem' and theorem_counters[context_id] == false then record.target_entity = 0 end
      record.formula = M.math_bridge.current_formula()
      if record.formula then
        record.math_environment = environment
        if environment == 'align' or environment == 'align*' or environment == 'gather' or environment == 'gather*' then
          record.math_row = row
        end
      end
    end
    if subequations_open and M.flow then
      record.target_entity = 0
      subequation_labels[#subequation_labels + 1] = record
      hold(record, false)
    elseif not (M.external_equations and M.external_equations.defer(record, environment, row)) then
      hold(record, true)
    else
      hold(record, false)
    end
  end
end

-- The printed number of the label just recorded (relatex-probe, extension printed-0.1). A label that is
-- emitted at once waits for it; a deferred one (subequations, an alignment row) holds the same table, so the
-- field is there when it is emitted.
function M.label_printed(source, register)
  local record, immediate = held, held_immediate
  held, held_immediate = nil, false
  if not record then return end
  record.printed = M.probe.read(register, source)
  if immediate then emit('label', record) end
end

function M.external_equation_label(record)
  emit('label', record)
end

function M.external_equation_unsupported(record)
  record.type = 'unsupported'
  emit('alignment', record)
end
-- A row of a native display alignment and the formula it sets (kind alignment, type row).
function M.external_equation_row(record)
  record.type = 'row'
  emit('alignment', record)
end

function M.math(xml)
  if active then
    math_events = math_events + 1
    emit('math', {mathml = xml, entity = context_id, retention = 'unresolved', provenance = 'converted-hook'})
  end
end

function M.external_math(xml, formula, entity, source)
  assert(active and os.getenv('RELATEX_STRATEGY') == 'external', 'External math outside external collection')
  emit('math', {mathml = xml, entity = entity or context_id, retention = 'unresolved',
    provenance = 'luamml-mlist', formula = formula, source = source})
end

function M.external_math_layout(xml, style)
  emit('formula', {type = 'layout_only',
    mathml = xml, style = style, entity = context_id})
end

-- A display environment's source lines (decision 064); its formulas name the group.
function M.math_source_group(fields)
  fields.code, fields.source = 'math_source_group', 'latex-math-source'
  emit('diagnostic', fields)
end

-- A candidate math macro's meaning (decision 064).
function M.math_macro(fields)
  fields.code, fields.source = 'math_macro', 'latex-math-source'
  emit('diagnostic', fields)
end

function M.external_math_diagnostic(code, fields)
  assert(active and os.getenv('RELATEX_STRATEGY') == 'external', 'External diagnostic outside collection')
  fields.code, fields.source = code, 'native-math-boxes'
  emit('diagnostic', fields)
end

local function sidecar_math(block)
  local first = block:find('<math[%s>]')
  if not first then return end
  local position, depth = first, 0
  while true do
    local start, last, closing = block:find('<(/?)math[%s>]', position)
    if not start then return end
    depth = depth + (closing == '/' and -1 or 1)
    if depth == 0 then return block:sub(first, last) end
    position = last + 1
  end
end

function M.finish()
  if not active then return end
  flush_held()
  -- An environment whose end was never observed must not cost the paper its PDF: record
  -- what stayed open; the reader reports it.
  if #context_stack > 0 then
    local open = {}
    for _, entry in ipairs(context_stack) do open[#open + 1] = entry.entered end
    emit('diagnostic', {code = 'unclosed_structural_context', contexts = open})
    context_stack = {}
  end
  -- latex-lab replaces LuaMML's converted hook in file-output mode.
  -- Read its completed output as uncorrelated math evidence, not retained math.
  local mathml_path = os.getenv('RELATEX_MATHML') or (tex.jobname .. '-luamml-mathml.html')
  local file = io.open(mathml_path, 'rb')
  if file then
    local bytes = file:read(16777217)
    file:close()
    assert(#bytes <= 16777216, 'relatex math sidecar limit')
    if math_events == 0 then
      for block in bytes:gmatch('<div>.-</div>') do
        local xml = sidecar_math(block)
        if xml then
          local record = {mathml = xml, entity = 0, retention = 'unresolved', provenance = 'latex-lab-file'}
          if M.math_bridge then record.formula = tonumber(block:match('<h2>\\mml%s+(%d+)%s*</h2>')) end
          emit('math', record)
        end
      end
    end
  end
  if M.external_equations then M.external_equations.flush() end
  if M.tree then M.tree.flush() end
  if M.math_bridge then M.math_bridge.finish() end
  if M.graphics then M.graphics.finish() end
  if M.external_links then M.external_links.finish() end
  if M.tables then M.tables.finish() end
  if M.page_totals then M.page_totals.finish() end
  if M.citations then M.citations.finish() end
  if M.flow then M.flow.finish() end
  if M.notes then M.notes.finish() end
  if M.roles then M.roles.finish() end
  if M.printed_labels then M.probe.flush(emit) end
  for _, skip in ipairs(hook_skips) do emit('diagnostic', skip) end
  emit('end', {pages = page, records = sequence + 1})
  active = false
  output:close()
end

-- The kernel API an area module reads: the record writer, the live scalars it may not copy, and the
-- tables it shares by reference. Nothing else of this file is visible to a module.
M.kernel_api = {
  emit = emit,
  active = function() return active end,
  sequence = function() return sequence end,
  context_id = function() return context_id end,
  parents = parents,
  named_contexts = named_contexts,
  -- The heading state a run-in title module reads (relatex-mod-titlesec.lua).
  skipped_headings = function() return skipped_headings end,
  pending_runin = function() return pending_runin end,
  tree_sections = tree_sections,
  -- What the proofs area reads (relatex-proofs.lua).
  context = function() return context end,
  context_total = function() return context_total end,
  context_attr = context_attr,
  proof_names = proof_names,
  proof_frames = proof_frames,
  proof_content = proof_content,
}
return M
