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
local algorithms, algorithm_total, algorithm_open = 0, 0, {}
function M.algorithm(step)
  algorithms = math.max(algorithms + step, 0)
  if not emit then return end
  if step > 0 then
    algorithm_total = algorithm_total + 1
    algorithm_open[#algorithm_open + 1] = algorithm_total
    emit('range', {type = 'begin', range = 'algorithmic', id = algorithm_total})
  elseif #algorithm_open > 0 then
    emit('range', {type = 'end', range = 'algorithmic', id = table.remove(algorithm_open)})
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

function M.finish(kind)
  local frame = assert(table.remove(frames), 'Unbalanced list observation')
  assert(frame.kind == kind, 'Mismatched list observation')
  if frame.item then core.leave('list_item') end
  if frame.base then core.leave(roles[frame.base]) end
end

return M
