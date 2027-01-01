-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Floats and captions: the area module of the collector that relatex.lua held
-- between its heading and theorem handlers. It reads the kernel only through K (relatex.lua M.kernel_api): emit, the
-- live scalars active, sequence and context_id, and the shared tables parents and named_contexts; it gives the
-- kernel M.current_float (M.enter, equation_begin) and M.caption_float (the subfigure label rule in M.label).
local F = {}

function F.install(M, K)
  local emit, parents, named_contexts = K.emit, K.parents, K.named_contexts

  local float_stack, caption_stack, float_categories = {}, {}, {}
  -- Whether a caption is being typeset (a class's caption layout may set it as a \list: MELBA's \@makecaption).
  function M.in_caption() return #caption_stack > 0 end

  -- The float's counter as the float began (\c@figure, \c@table), by float: whatever sets a caption's number steps it, a caption
  -- command of a class that is not \caption (aastex's \tablecaption, KOMA's \captionabove) as \caption does, a head the author
  -- typed does not.
  local float_counters, float_widths, float_heights, float_placements = {}, {}, {}, {}
  local function counter_value(category)
    local ok, value = pcall(function() return tex.count['c@' .. tostring(category)] end)
    return ok and value or nil
  end
  local function dimen_sp(name)
    local ok, value = pcall(function() return tex.dimen[name] end)
    return (ok and type(value) == 'number' and value > 0) and value or nil
  end
  local function read_fps()
    local ok, value = pcall(function() return token.get_macro('@fps') end)
    return (ok and type(value) == 'string' and value ~= '') and value or nil
  end
  function M.float_placement(spec)
    local float = float_stack[#float_stack]
    if float and type(spec) == 'string' and spec ~= '' then float_placements[float] = spec end
  end
  function M.float_width(register)
    local float = float_stack[#float_stack]
    if not float then return end
    local box = register and tex.box[register]
    if not float_widths[float] then
      local width = (box and box.head and box.width and box.width > 0) and box.width or dimen_sp('linewidth')
      if width and width > 0 then float_widths[float] = width end
    end
    if not float_heights[float] and box and box.head then
      local height = (box.height or 0) + (box.depth or 0)
      if height > 0 then float_heights[float] = height end
    end
    if not float_placements[float] then float_placements[float] = read_fps() end
  end

  function M.float_begin(category, starred)
    M.enter('paragraph')
    float_stack[#float_stack + 1] = K.context_id()
    float_categories[#float_categories + 1] = category
    float_counters[K.context_id()] = {category = category, start = counter_value(category)}
    if M.tree then M.tree.open_box('float', {category = category, context = K.context_id()}) end
    if K.active() then emit('float', {type='context',source='latex-float-environment-hooks',
      entity=K.context_id(),parent=parents[K.context_id()],category=category,starred=(starred == true)}) end
  end

  -- How many captions were set in each float, whether or not a caption formatter the collector observes set them: the
  -- \caption commands that ran (relatex-external-floats \AddToHook{cmd/caption/before}), or one when the float's counter moved
  -- (a class's own caption command). float_captions, recorded as the float ends, says it: a head printed in a float that set
  -- none is text the author typed.
  local caption_calls = {}
  function M.caption_call()
    local float = float_stack[#float_stack]
    if float then caption_calls[float] = (caption_calls[float] or 0) + 1 end
  end

  function M.float_end()
    local float = table.remove(float_stack)
    assert(float, 'Unbalanced float context')
    local counter = float_counters[float]
    local calls = caption_calls[float] or 0
    if calls == 0 and counter and counter.start and counter_value(counter.category) ~= counter.start then calls = 1 end
    local width_sp, height_sp, placement = float_widths[float], float_heights[float], float_placements[float]
    float_widths[float], float_heights[float], float_placements[float] = nil, nil, nil
    if K.active() then emit('float', {type = 'captions', float = float, calls = calls,
      width_sp = width_sp, height_sp = height_sp, placement = placement}) end
    caption_calls[float], float_counters[float] = nil, nil
    if M.tree then M.tree.close_box('float') end
    table.remove(float_categories)
    M.leave('paragraph')
  end

  -- endfloat delays a figure or table: \@efloat writes its body to a file and ends the environment
  -- as efloat@float, so env/figure/after never runs. The hook before \@efloat closes the frame the
  -- begin hook opened (nothing was typeset in it), so the "about here" marker and the text after the
  -- float are not its members (arXiv 2102.10528).
  function M.delayed_float_end(env)
    local category = env:gsub("%*$", "")
    if #float_stack > 0 and float_categories[#float_categories] == category then M.float_end() end
  end

  -- Floats of other types close at the kernel's float end. A one-column \end@dblfloat runs
  -- \end@float itself, so the second end finds its float already closed.
  local other_floats = {}
  function M.other_float_begin(category, starred)
    M.float_begin(category, starred)
    other_floats[#other_floats + 1] = K.context_id()
    return K.context_id()
  end

  -- A class float (\@float{table} from a class environment, aastex 5 deluxetable) is a float of its own
  -- only when no float is open: LaTeX floats do not nest, so inside an open table the kernel float is that
  -- table's own (sn-jnl's table wraps the original environment, papers3/0810).
  function M.class_float_begin(category, starred)
    if #float_stack == 0 then return M.other_float_begin(category, starred) end
  end

  -- id is the float to end, by the number other_float_begin gave it, where one end may be reached twice; nil for the open one.
  function M.other_float_end(id, placement)
    local open = other_floats[#other_floats]
    if open and open == float_stack[#float_stack] and (not id or id == tostring(open)) then
      M.float_placement(placement)
      table.remove(other_floats)
      M.float_end()
    end
  end

  -- The caption contexts the open captions opened, by depth of caption_stack, and a head probed before its caption
  -- opened (the caption package's \caption@@make runs before its AtBeginCaption hook opens a subcaption).
  local caption_entities, pending_head = {}, nil
  -- The float each caption context was set in (0: none).
  local caption_floats = {}

  -- The printed head of the caption being typeset (printed-0.1): the label argument of its formatter, read from the
  -- scratch box it was set in. It belongs to the innermost caption that opened a context; a formatter inside it
  -- (the caption package's \caption@@make inside \@makecaption) is the same caption, and its first probe counts.
  -- With no caption open it waits for the next caption that opens before any other record.
  function M.caption_head(register, source)
    local record = M.probe.read(register, source)
    for depth = #caption_stack, 1, -1 do
      local state = caption_stack[depth]
      if state == true or state == 'style' then
        M.probe.observe('caption_head', caption_entities[depth], record)
        return
      end
      if state ~= 'inside' then return end
    end
    if #caption_stack == 0 then pending_head = {record = record, seq = K.sequence()} end
  end

  function M.caption_begin(counter, numbered, source, subcaption)
    source = source or 'caption-package-public-hooks'
    assert(source == 'caption-package-public-hooks' or
      (source == 'latex-native-caption-hooks-1' and os.getenv('RELATEX_STRATEGY') == 'external'),
      'Unsupported caption observer')
    -- Any caption is observed: in a float (whose type it need not share) or on its own
    -- (a listing's caption), where it reads as an ordinary paragraph labels can name. A caption the
    -- class formatter hook already opened (the caption package keeping IEEEtran's \@makecaption) is
    -- that same caption.
    -- A pending head is this caption's only when nothing was recorded since it was probed.
    local head = pending_head and pending_head.seq == K.sequence() and pending_head.record or nil
    pending_head = nil
    if caption_stack[#caption_stack] == 'style' then
      caption_stack[#caption_stack + 1] = 'inside'
      return
    end
    local supported = type(counter) == 'string' and counter:match('^%a+$') ~= nil
    caption_stack[#caption_stack + 1] = supported
    if not supported then
      if K.active() then emit('diagnostic', {code='unsupported_caption_counter',counter=counter}) end
      return
    end
    M.enter('paragraph')
    -- A subcaption (caption3 \@subcaptype defined) names the sub counter: a plain label after the subcaptions
    -- names the float's own caption (papers3/0781).
    local named = subcaption and 'sub' .. counter or counter
    named_contexts[named] = numbered and K.context_id() or nil
    caption_floats[K.context_id()] = float_stack[#float_stack] or 0
    if K.active() then emit('caption', {type='context',source=source,
      entity=K.context_id(),parent=parents[K.context_id()],category=counter,numbered=numbered,float=float_stack[#float_stack] or 0}) end
    -- A caption inside a subfigure (subcaption, subfig, subfigure) names its panel: the figure environment and subfigure number the graphics records carry
    -- (relatex-graphics ltd@graphics@figure, ltd@graphics@sub), tied to the caption's entity.
    local sub = tonumber(token.get_macro('ltd@graphics@sub') or '') or 0
    if sub > 0 and K.active() then emit('caption', {type='panel', entity=K.context_id(),
      figure=tonumber(token.get_macro('ltd@graphics@figure') or '') or 0, sub=sub}) end
    caption_entities[#caption_stack] = K.context_id()
    if M.tree then M.tree.open_box('caption', {category = counter, context = K.context_id()}) end
    if K.active() and M.printed_labels then
      M.probe.expect('caption_head', K.context_id(), numbered and {unobserved = 'no probe'} or {unobserved = 'unnumbered'})
      if head then M.probe.observe('caption_head', K.context_id(), head) end
    end
    if M.flow then M.flow.caption_entity(K.context_id(), float_stack[#float_stack] or 0) end
  end

  function M.caption_end()
    caption_entities[#caption_stack] = nil
    pending_head = nil
    local supported = table.remove(caption_stack)
    assert(supported ~= nil, 'Unbalanced caption context')
    if supported == true and M.tree then M.tree.close_box('caption') end
    if supported == true or supported == 'style' then M.leave('paragraph') end
  end

  -- A float-package style typesets its caption itself (\@fs@capt). The caption package may
  -- already observe that caption; a style caption inside it is the same caption.
  function M.style_caption_begin(counter)
    if #caption_stack > 0 then
      caption_stack[#caption_stack + 1] = 'inside'
      return
    end
    if os.getenv('RELATEX_STRATEGY') ~= 'external' then
      caption_stack[#caption_stack + 1] = false
      if K.active() then emit('diagnostic', {code='unsupported_caption_counter',counter=counter}) end
      return
    end
    M.caption_begin(counter, true, 'latex-native-caption-hooks-1')
    if caption_stack[#caption_stack] == true then caption_stack[#caption_stack] = 'style' end
  end

  function M.style_caption_end()
    M.caption_end()
  end

  function M.in_caption() return #caption_stack > 0 end
  function M.current_float() return float_stack[#float_stack] end
  function M.caption_float(entity) return caption_floats[entity] end
end

return F
