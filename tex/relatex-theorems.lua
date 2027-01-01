-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Theorems, subequations, and equation context tracking: the area module extracted from relatex.lua
-- (kernel slimdown, Step 1). Reads kernel state through K (relatex.lua M.kernel_api).
local T = {}

function T.install(M, K)
  local emit, active = K.emit, K.active
  local parents, named_contexts = K.parents, K.named_contexts
  local proof_names, theorem_counters = K.proof_names, K.theorem_counters

  -- Labels set right after \begin{subequations} name the first display of the group.
  local subequations_open, subequation_labels = false, {}
  -- A display set inside another (align* in gather) is a cell of the outer display, like aligned.
  local equation_depth = 0
  local theorem_frames = {}
  local theorem_skipped = false
  local pending_theorem, pending_proof = nil, nil
  -- The contexts of theorems and proofs, whose heads are awaited or were.
  local headed = {}

  local function within(entity, ancestor)
    while entity and entity ~= 0 do
      if entity == ancestor then return true end
      entity = parents[entity]
    end
    return false
  end

  function M.equation_tag(on)
    if M.flow then M.flow.equation_tag(on) end
  end

  function M.equation_reference(on)
    if M.flow then M.flow.equation_reference(on) end
  end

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
    local context = K.context()
    local context_id = K.context_id()
    if context ~= 'theorem' and theorem_frames[#theorem_frames] == true then return end
    assert(context == 'theorem', 'Native theorem outside its structural context')
    local stack = K.context_stack()
    local previous = assert(stack[#stack], 'Missing theorem parent')
    if not numbered or counter ~= 'theorem' then named_contexts.theorem = previous.named end
    theorem_counters[context_id] = numbered and counter or false
    if numbered then
      assert(counter ~= '', 'Missing native theorem counter')
      named_contexts[counter] = context_id
    end
  end

  function M.skip_theorem() theorem_skipped = true end

  function M.proof_head_expect()
    if active() and M.printed_labels then
      local context_id = K.context_id()
      M.probe.expect('proof_head', context_id, {unobserved = 'no probe'})
      pending_proof, headed[context_id] = context_id, true
    end
  end

  function M.proof_head_clear() pending_proof = nil end

  function M.theorem_context(environment, counter, title)
    if theorem_skipped then theorem_skipped = false; return end
    if proof_names[environment] then return end
    local context_id = K.context_id()
    local numbered = counter ~= ''
    M.theorem_counter(counter, numbered)
    if numbered then named_contexts[environment] = context_id end
    local register = token.create('c@' .. counter)
    local shared = token.create('c@theorem')
    emit('theorem', {type='context',source='amsthm-arguments',entity=context_id,
      parent=parents[context_id],environment=environment,counter=counter,title=title,numbered=numbered,
      counter_register=register.cmdname == 'assign_int' and register.mode or nil,
      theorem_register=shared.cmdname == 'assign_int' and shared.mode or nil})
    if active() and M.printed_labels then
      M.probe.expect('theorem_head', context_id, {unobserved = 'no probe'})
      pending_theorem, headed[context_id] = context_id, true
    end
  end

  -- What waits for its head around a paragraph that begins inside it, 'proof' or 'theorem'; nil past another theorem or
  -- proof, whose head the box may hold.
  local function awaited_around(context_id)
    local entity = context_id
    while entity and entity ~= 0 do
      if entity == pending_proof then return 'proof' end
      if entity == pending_theorem then return 'theorem' end
      if headed[entity] then return nil end
      entity = parents[entity]
    end
  end

  -- The paragraph that prints a head begins in its theorem. captioned: LaTeX's block module is about to print a block's
  -- head in it; that module gives the head of a theorem that opens with a list a paragraph of its own, which begins in
  -- the list (decision 278). Any other box is not read there: it holds an item's label.
  function M.theorem_head(register, captioned)
    local context_id = K.context_id()
    local kind = pending_proof == context_id and 'proof' or pending_theorem == context_id and 'theorem'
      or captioned and awaited_around(context_id)
    if kind == 'proof' then
      local proof = pending_proof
      pending_proof = nil
      M.probe.observe('proof_head', proof, M.probe.read(register))
    elseif kind == 'theorem' then
      local entity = pending_theorem
      pending_theorem = nil
      M.probe.observe('theorem_head', entity, M.probe.read(register))
    end
  end

  function M.theorem_item(register)
    local context_id = K.context_id()
    local proof = pending_proof
    if proof and register >= 0 and context_id ~= proof and within(context_id, proof) then
      pending_proof = nil
      M.probe.observe('proof_head', proof, M.probe.read(register))
      return
    end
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

  function M.subequations_hold(record)
    if not (subequations_open and M.flow) then return false end
    subequation_labels[#subequation_labels + 1] = record
    return true
  end

  function M.equation_nested() return equation_depth > 1 end

  function M.equation_begin(environment)
    equation_depth = equation_depth + 1
    if equation_depth > 1 then return end
    M.enter('paragraph')
    local context_id = K.context_id()
    named_contexts.equation = context_id
    if M.tree then M.tree.set_display(context_id, M.tree.open_box('display', {context = context_id, environment = environment})) end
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
end

return T
