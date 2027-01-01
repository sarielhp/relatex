-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Headings, chapters, contents lists, and PDF outline strings: the area module extracted from relatex.lua
-- (kernel slimdown, Step 1). Reads kernel state through K (relatex.lua M.kernel_api).
local H = {}

function H.install(M, K)
  local emit, active = K.emit, K.active
  local named_contexts, tree_sections = K.named_contexts, K.tree_sections
  local context_attr, proof_frames = K.context_attr, K.proof_frames
  local section_levels = {}
  -- A part and a chapter sit above the section (book, report, memoir, amsbook). In a class with
  -- chapters the reported depth counts from the chapter: chapter 1, section 2 (a part shares the top).
  local heading_levels = {part=-1, chapter=0, section=1, subsection=2, subsubsection=3, paragraph=4, subparagraph=5}
  local level_offset = 0

  -- The heading a label names (print tree, plan step E2 "headings"; decision 200).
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

  function M.label_heading()
    if not M.tree then return nil end
    local state, number = reference_state()
    local open = heading_open
    if open and open.title and state ~= open.state and M.tree.current_box() == open.title then return open.context end
    if heading_states[state] ~= nil then return heading_states[state] or nil end
    if number:sub(1, 1) == '\0' then return nil end
    return heading_numbers[number] or nil
  end

  -- Printed heading numbers (printed-0.1).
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
    local context_id = K.context_id()
    M.probe.expect('heading_number', context_id, {unobserved = 'no probe'})
    labelled_heading = context_id
    local value = counter_value(counter)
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

  local function external_section(counter, runin)
    local level = heading_levels[counter] or 1
    local parent = 0
    for index = level - 1, -1, -1 do
      if section_levels[index] then parent = section_levels[index]; break end
    end
    for index = level, 5 do section_levels[index] = nil end
    local context_id
    if runin then
      M.context('paragraph', parent)
      context_id = K.context_id()
      K.set_pending_runin(context_id)
      K.set_section_id(parent)
    else
      M.context('section', parent)
      context_id = K.context_id()
      K.set_section_id(context_id)
      section_levels[level] = context_id
    end
    if M.tree then
      tree_sections[context_id] = M.tree.open_section(level, {counter = counter, runin = runin and true or nil, context = context_id})
      local title = not runin and M.tree.open_title(context_id, tree_sections[context_id]) or nil
      heading_state_begin(context_id, title, counter)
    end
    named_contexts.section = section_levels[1]
    named_contexts[counter] = context_id
    if active() then emit('heading', {type='context', entity=context_id,
      parent=parent, counter=counter, level=math.max(1, level + level_offset), runin=runin and true or false}) end
    if active() and M.printed_labels then heading_expected(counter) end
  end

  -- A class with \chapter: its headings are observed, and sections count one level deeper.
  function M.chapter_levels() level_offset = 1 end

  local function pdf_string_text(raw)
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
    if not active() or M.probe.active then return end
    local context_id = K.context_id()
    if K.context() ~= 'section' and K.pending_runin() ~= context_id then return end
    emit('heading', {type = 'pdf_string', entity = context_id, text = pdf_string_text(raw)})
  end

  function M.unprinted_heading(raw, level)
    if not active() or M.probe.active then return end
    emit('heading', {type = 'unprinted', text = pdf_string_text(raw),
      level = tonumber(level) or level})
  end

  function M.outline_bookmark(raw, level)
    if not active() or M.probe.active then return end
    emit('heading', {type = 'bookmark', text = pdf_string_text(raw),
      level = tonumber(level) or level})
  end

  local contents_total, contents_open = 0, {}
  function M.contents_begin(file)
    if not active() or M.probe.active then return end
    contents_total = contents_total + 1
    contents_open[#contents_open + 1] = contents_total
    emit('range', {type = 'begin', range = 'contents', id = contents_total, file = file})
  end
  function M.contents_entry(level)
    local open = contents_open[#contents_open]
    if not active() or M.probe.active or not open then return end
    emit('range', {type = 'entry', range = 'contents', id = open, level = level})
  end
  function M.contents_end()
    if not active() or M.probe.active or #contents_open == 0 then return end
    emit('range', {type = 'end', range = 'contents', id = table.remove(contents_open)})
  end

  function M.matter()
    if os.getenv('RELATEX_STRATEGY') ~= 'external' or #K.context_stack() > 0 then return end
    for index = -1, 5 do section_levels[index] = nil end
    named_contexts.section, named_contexts.chapter, named_contexts.part = nil, nil, nil
    K.set_section_id(0)
    M.context('paragraph', 0)
  end

  local reported_headings = {}
  local function heading_inside_block(counter)
    if not active() then return end
    local stack = K.context_stack()
    local file = ((status.filename or tex.jobname or ''):gsub('^%./', ''))
    local key = file .. ':' .. tex.inputlineno .. ':' .. counter
    if reported_headings[key] then return end
    reported_headings[key] = true
    emit('diagnostic', {code = 'heading_inside_block', source = 'latex-heading-hooks', counter = counter,
      block = stack[#stack].entered, file = file, line = tex.inputlineno})
  end

  local continued_roles = {proof = true, theorem = true}
  local resumed_blocks = nil

  local function interruptible()
    local stack = K.context_stack()
    for _, frame in ipairs(stack) do
      if not continued_roles[frame.entered] or not frame.entity then return false end
    end
    return K.context_id() == stack[#stack].entity
  end

  local function interrupt_blocks()
    local stack = K.context_stack()
    local frames = {}
    for index = #stack, 1, -1 do
      local frame = stack[index]
      if active() then
        emit('block_part', {type = 'interrupted', entity = frame.entity, role = frame.entered})
      end
      table.insert(frames, 1, frame)
    end
    K.set_context_stack({})
    K.set_context(frames[1].role, frames[1].id)
    tex.setattribute('global', context_attr, frames[1].id)
    resumed_blocks = frames
  end

  local function resume_blocks()
    local frames = resumed_blocks
    resumed_blocks = nil
    if not frames then return end
    if K.context() ~= 'paragraph' or K.context_id() == K.pending_runin() then M.context('paragraph', K.section_id()) end
    local stack = K.context_stack()
    for _, frame in ipairs(frames) do
      local parent, named = M.current_parent(), named_contexts[frame.entered]
      local continued = {id = K.context_id(), role = K.context(), entered = frame.entered, named = frame.named,
        first = frame.first or frame.entity, environment = frame.environment}
      stack[#stack + 1] = continued
      M.context(frame.entered, parent, frame.environment)
      named_contexts[frame.entered] = named
      continued.entity = K.context_id()
      if active() then
        emit('block_part', {type = 'continued', entity = K.context_id(), of = continued.first, role = frame.entered})
      end
      for _, proof in ipairs(proof_frames) do
        if proof.id == frame.entity then proof.id, proof.total = K.context_id(), nil end
      end
    end
  end

  function M.section_begin(counter, runin)
    counter = counter or 'section'
    resume_blocks()
    local previous = named_contexts.section
    local stack = K.context_stack()
    if #stack > 0 and interruptible() then
      interrupt_blocks()
    elseif #stack > 0 then
      K.set_skipped_headings(K.skipped_headings() + 1)
      heading_inside_block(counter)
      return
    end
    if os.getenv('RELATEX_STRATEGY') == 'external' then external_section(counter, runin); return end
    if runin then
      M.context('paragraph', K.section_id())
      K.set_pending_runin(K.context_id())
    else
      local top = counter == 'section' or counter == 'chapter' or counter == 'part'
      M.context('section', top and 0 or K.section_id())
      if top then K.set_section_id(K.context_id()) else named_contexts.section = previous end
    end
    named_contexts[counter] = K.context_id()
  end

  local runin_saved = {}

  function M.runin_begin(id)
    runin_saved[#runin_saved + 1] = tex.attribute[context_attr]
    if M.tree and tree_sections[id] then M.tree.open_title(id, tree_sections[id]) end
    tex.setattribute(context_attr, id)
    if M.flow then M.flow.runin_title(true) end
  end

  function M.runin_end()
    tex.setattribute(context_attr, table.remove(runin_saved))
    if M.tree then M.tree.close_title() end
    if M.flow then M.flow.runin_title(false) end
  end

  function M.section_end(runin)
    local skipped = K.skipped_headings()
    if skipped > 0 then K.set_skipped_headings(skipped - 1); return end
    if M.tree then M.tree.close_title() end
    if not runin then M.context('paragraph', K.section_id()) end
    heading_finished()
    resume_blocks()
  end

  local heading_counters = {
    ['section-@startsection'] = 'section', ['subsection-@startsection'] = 'subsection',
    ['subsubsection-@startsection'] = 'subsubsection', ['paragraph-@startsection'] = 'paragraph',
    ['subparagraph-@startsection'] = 'subparagraph', chapter = 'chapter', part = 'part',
    ['-@startsection'] = 'section'
  }

  function M.heading(name, ending, runin, keep_block)
    local counter = heading_counters[name]
    if not counter then return end
    if #K.context_stack() > 0 and (keep_block or not interruptible()) then
      if not ending then heading_inside_block(counter) end
      return
    end
    if ending then
      if not runin then M.section_end() end
      local runin_id = K.pending_runin()
      if runin and runin_id then tex.sprint(string.format('\\csname ltd@runinwrap\\endcsname{%d}', runin_id)) end
      if runin then heading_finished(); resume_blocks() end
    else
      M.section_begin(counter, runin)
    end
  end

  -- A heading of a document LaTeX tags itself (relatex-area-headings.sty): the name latex-lab gives it and its template
  -- instance's definition, which names the run-in template. The heading's end passes no name. A \part is a heading only
  -- in a class with chapters, as \ltd@chapterheadings has it.
  local lab_counters = {['chapter*'] = 'chapter', specialsection = 'section'}
  local lab_heading, lab_runin
  function M.lab_heading(name, instance)
    if name then
      local counter = name:gsub('%-@startsection$', '')
      counter = lab_counters[counter] or counter
      lab_heading, lab_runin = counter, instance:find('heading/runin', 1, true) ~= nil
      if counter == 'part' and level_offset == 0 then lab_heading = nil end
      if counter == 'chapter' then M.chapter_command() elseif counter ~= 'part' then lab_heading = counter .. '-@startsection' end
    end
    M.heading(lab_heading, not name, lab_runin)
  end
end

return H
