-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Observe explicit LaTeX list lifetimes without replacing list commands.
local M = {}
local core, emit
local frames = {}
local roles = {itemize='unordered_list', enumerate='ordered_list', description='description_list'}
local romans = {'i', 'ii', 'iii', 'iv', 'v', 'vi', 'vii', 'viii', 'ix', 'x'}

-- A list environment under another name (decision 046, amendment 1): enumitem's
-- \newlist{compactenumA}{enumerate}{5} or paralist's compactenum is a list of its base kind.
-- An inline base (enumerate*) runs its items into the paragraph: such a name has no role.
-- counter names the family whose counters number its items: 'enum' for LaTeX's enumi..enumiv
-- (enumerate and paralist's compactenum), the list's own name for enumitem's compactenumAi.
local aliases = {}

function M.install(collector) core = collector end
function M.start(writer) emit = writer end

function M.alias(name, base, counter)
  aliases[name] = {base=base, counter=counter or name}
end

local function base_of(name)
  if roles[name] then return name end
  local alias = aliases[name]
  return alias and roles[alias.base] and alias.base or nil
end

local function counter_family(name)
  if name == 'enumerate' then return 'enum' end
  return aliases[name] and aliases[name].counter or name
end

-- An algorithmic environment (algorithmic.sty, algorithmicx's algpseudocode) sets its numbered lines as a raw
-- \begin{list}: they are an algorithm's lines, no list (papers5:1263). The environment is recorded as a range,
-- kind range (range algorithmic) begin {id} .. end {id}, in a float or not: its line numbers ("2:") are the
-- algorithm's, no item labels (papers6/0819, papers5/1242, slides/0017, 0023 set it outside any float).
local totals, open_ranges = {}, {}
local function range(name, step, behind)
  if not emit then return end
  open_ranges[name] = open_ranges[name] or {}
  local open = open_ranges[name]
  if step > 0 then
    totals[name] = (totals[name] or 0) + 1
    open[#open + 1] = totals[name]
    emit('range', {type = 'begin', range = name, id = totals[name], behind_paragraph = behind or nil})
  elseif #open > 0 then
    emit('range', {type = 'end', range = name, id = table.remove(open)})
  end
end

local algorithms = 0
function M.algorithm(step)
  algorithms = math.max(algorithms + step, 0)
  range('algorithmic', step)
end

-- A quotation (quote, quotation; decision 268) is recorded alike: the paragraphs set between its two records are quoted. Its begin code ends
-- the paragraph before it and then starts its one \item, where the record is made (quotation_item). The list the \item is of tells it, one
-- level deeper than the environment began at: in beamer the environment at the \item is altenv.
local quotations = {}
function M.quotation(step, depth)
  if step > 0 then
    quotations[#quotations + 1] = {depth = depth + 1}
  elseif (table.remove(quotations) or {}).begun then
    range('quotation', -1)
  end
end

-- Without a depth: the block of the environment itself begins, in a document LaTeX tags (relatex-area-lists.sty). There the paragraph before
-- it may be open still (behind): its record comes after this one.
function M.quotation_item(depth, behind)
  local open = quotations[#quotations]
  if open and not open.begun and (depth or open.depth) == open.depth then
    open.begun = true
    range('quotation', 1, behind)
  end
end

function M.begin(kind, depth)
  local base = base_of(kind)
  -- A raw \begin{list}{LABEL}{DECLARATIONS} is known only once \list has run its declarations: its first
  -- item decides (raw_item).
  -- A raw list a caption is set in (MELBA's \@makecaption hangs a long caption's label as \begin{list}{#1:}, papers/0161)
  -- is the caption's layout, no list.
  local raw = kind == 'list' and algorithms == 0 and not (core.in_caption and core.in_caption())
  frames[#frames + 1] = {kind=kind, base=base, depth=depth + 1, item=false, raw=raw}
  if base then core.enter(roles[base], base) end
end

-- A list of a document LaTeX tags itself, under a name no begin hook knows (latex-lab's \newlist, an environment that
-- runs \itemize): latex-lab names its base kind (itemize, enumerate or description) as the block starts
-- (relatex-area-lists.sty). False when the list's own begin hook has begun it.
function M.begin_named(name, base, depth)
  local open = frames[#frames]
  if not roles[base] or open and open.kind == name and open.depth == depth + 1 then return false end
  if not aliases[name] then M.alias(name, base) end
  M.begin(name, depth)
  return true
end

-- A raw list is ordered when its declarations called \usecounter (\if@nmbrlist, its counter \@listctr), and
-- unordered when it prints a label of its own (\@itemlabel not empty: compactItemize's $\bullet$); a list
-- with an empty label (\begin{list}{}{...}, the indentation idiom) stays no list.
local function raw_item(frame, numbered, counter, labelled)
  frame.raw = false
  if numbered and counter ~= '' then
    frame.base, frame.counter = 'enumerate', counter
  elseif labelled then
    frame.base = 'itemize'
  end
  if frame.base then core.enter(roles[frame.base], 'list') end
end

-- The environments of the package tasks (relatex-mod-tasks.sty, decision 270): numbered lists that run no \item. Each \task is an item from
-- its begin to its end. Its label is set behind its text, in a paragraph of its own: that is the range task_label.
function M.begin_tasks()
  frames[#frames + 1] = {kind='tasks', base='enumerate', item=false, labelled=false}
  core.enter(roles.enumerate, 'list')
end

function M.begin_task()
  local frame = frames[#frames]
  if not frame or frame.kind ~= 'tasks' or frame.item then return end
  core.enter('list_item')
  frame.item = true
end

function M.task_label(step)
  local frame = frames[#frames]
  if frame and frame.item and frame.labelled ~= (step > 0) then
    frame.labelled = step > 0
    range('task_label', step)
  end
end

function M.end_task()
  local frame = frames[#frames]
  if not frame or frame.kind ~= 'tasks' or not frame.item then return end
  if frame.labelled then M.task_label(-1) end
  core.leave('list_item')
  frame.item = false
end

function M.finish_tasks()
  local frame = frames[#frames]
  if frame and frame.kind == 'tasks' then M.finish('tasks') end
end

-- The counter of an ordered item: the family's name and the item's depth among the open lists
-- of the same family (enumii in an enumerate inside an enumerate).
local function item_counter(frame)
  local family, level = counter_family(frame.kind), 0
  for _, open in ipairs(frames) do
    if open.base == 'enumerate' and counter_family(open.kind) == family then level = level + 1 end
  end
  return romans[level] and family .. romans[level]
end

function M.item(kind, depth, numbered, counter, labelled)
  M.quotation_item(depth)
  local frame = frames[#frames]
  if not frame then return end
  if frame.raw and kind == 'list' and depth == frame.depth then raw_item(frame, numbered, counter, labelled) end
  -- center, quote, flushleft and theorems are trivlists: their internal \item is no list item;
  -- nor is an item of an inline list.
  if not (base_of(kind) or kind == 'list') or not frame.base then return end
  if kind ~= frame.kind or depth ~= frame.depth then
    emit('diagnostic', {code='unsupported_list_context', source='latex-list-hooks',
      environment=kind, depth=depth, expected_environment=frame.kind, expected_depth=frame.depth})
    return
  end
  if frame.item then core.leave('list_item') end
  core.enter('list_item')
  frame.item = true
  if frame.base == 'enumerate' then
    local counter = frame.counter or item_counter(frame)
    if counter then core.name_context(counter) end
  end
end

-- Without a kind it ends the list begin_named began.
function M.finish(kind)
  local frame = assert(table.remove(frames), 'Unbalanced list observation')
  assert(not kind or frame.kind == kind, 'Mismatched list observation')
  if frame.item then core.leave('list_item') end
  if frame.base then core.leave(roles[frame.base]) end
end

return M
