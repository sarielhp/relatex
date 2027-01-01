-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status 'author-maintained'; its current maintainer is the relatex author.
-- Role marks (docs/reviews/collector-2026-11.md, section 4.4 level 0, extension roles-0.1): the typesetting code
-- of the front matter sets an attribute on what it typesets, never a token in the text. Taps: \maketitle and the
-- abstract environment. The flow notes which of its items carry the mark (note_items); the records are written
-- once, at the end of the run, so no record shifts another's number: one role_fact per tap, with the flow items
-- (owner, first..last slot) it marked, or why it observed nothing.
--
-- Step 5 adds the role table (relatex-roles.json: profiles chosen by the macros a paper defines, one entry per role
-- with the way it is tapped: slot, toks, setter, between, env or list). An entry's glyphs carry the attributes
-- relatex.role_entry (the entry's index) and relatex.role_inst (the author, for roles that repeat); a line break inside
-- one closes its span. Each entry is recorded as one role_fact with its profile and case style, so the product never reads the table.
local M = {}
local attribute = luatexbase.new_attribute('relatex.role')
local UNSET = -2147483647
local TAPS = {'maketitle', 'abstract'}
-- The attribute's value is the tap's index in TAPS.
local taps = {}
for index, name in ipairs(TAPS) do taps[name] = {index = index, installed = false, ran = 0, items = 0, spans = {}} end
local saved = {}
local decoration
local emit

function M.install(collector) M.core = collector end
function M.start(writer) emit = writer end

-- A tap exists: its hook is installed (the abstract environment is defined, \maketitle takes no argument).
function M.installed(name) if taps[name] then taps[name].installed = true end end

-- The reason a tap cannot be installed, recorded as that tap's fact.
function M.undefined(name, reason) if taps[name] then taps[name].undefined = reason end end

-- The print tree (relatex-tree.lua, decision 200): a tap is a box entity of type front_matter (its attribute is local,
-- as a box entity's is), an entry a scope entity of type role (its attributes are global, as a scope's are), one per
-- author where the entry steps its instance. The role marks themselves are unchanged.
local function tree() return M.core and M.core.tree end
local tap_boxes = {}

function M.enter(name)
  local tap = taps[name]
  if not tap or tap.active then return end
  tap.active = true
  saved[#saved + 1] = tex.getattribute(attribute) or UNSET
  tap.ran = tap.ran + 1
  tex.setattribute(attribute, tap.index)
  local t = tree()
  tap_boxes[#tap_boxes + 1] = t and t.open_box('front_matter', {tap = name}) or false
end

-- The typed-text scratch box exists only with the marks: what it opens takes mark-only entity ids.
function M.scratch(on)
  local t = tree()
  if t then t.mark_only(on == 1) end
end

function M.leave(name)
  if name and taps[name] then
    if not taps[name].active then return end
    taps[name].active = false
  end
  if #saved > 0 then tex.setattribute(attribute, table.remove(saved)) end
  local t = tree()
  if table.remove(tap_boxes) and t then t.close_box('front_matter') end
end

-- The tap whose code typeset the node, or nil. The glyphs of a running head or foot copied while a tap ran
-- (llncs's \titrun, an output routine firing inside \maketitle) carry the mark but are page decoration.
function M.of(n)
  local value = node.has_attribute(n, attribute)
  if not value or value == UNSET then return nil end
  decoration = decoration or luatexbase.attributes['relatex.page_decoration']
  if decoration and node.has_attribute(n, decoration) then return nil end
  return TAPS[value]
end

-- The flow items of one owner that carry a mark: roles[slot] = tap name. Runs of one tap are one span.
function M.note_items(owner, roles, count)
  local span, current
  for slot = 1, count do
    local name = roles[slot]
    if name ~= current then
      span, current = nil, name
    end
    if name then
      local tap = taps[name]
      if not span then
        span = {owner = owner, first = slot, last = slot}
        tap.spans[#tap.spans + 1] = span
      end
      span.last = slot
      tap.items = tap.items + 1
    end
  end
end

-- The tap's fact: its spans, or the reason it has none (docs/reviews/collector-2026-11.md, 4.6).
local function reason(tap, name)
  if tap.undefined then return 'tap undefined: ' .. name .. ' ' .. tap.undefined end
  if not tap.installed then return 'tap undefined: ' .. name end
  if tap.ran == 0 then return 'tap not executed' end
  if tap.items == 0 then return 'no glyphs' end
end

local LEAN = os.getenv('RELATEX_LEAN') ~= nil
local layout_pages, page_boxes, page_order = {}, {}, {}

function M.finish()
  if not emit then return end
  for _, name in ipairs(TAPS) do
    local tap = taps[name]
    local why = reason(tap, name)
    local record = {type = 'fact', role = 'frontmatter', tap = name, ran = tap.ran, unobserved = why}
    if not why then record.items, record.spans = tap.items, tap.spans end
    emit('role', record)
  end
  M.finish_entries()
  if not LEAN then
    for _, layout in ipairs(layout_pages) do emit('role_layout', layout) end
  end
end

-- ---------------------------------------------------------------------------------------------------------------
-- The role table (step 5). An entry is {role, how = 'slot'|'setter'|'between'|'list', macro | macros | env | call, case,
-- split}; an env entry may also be a slot of `macros` (svjour's abstract: an environment, or EPJ's \@abstract); a slot may be
-- bracketed `during` a macro instead of at \maketitle (elsart's \title@fmt{\@title}).
local entry_attribute = luatexbase.new_attribute('relatex.role_entry')
local inst_attribute = luatexbase.new_attribute('relatex.role_inst')
local call_attribute = luatexbase.new_attribute('relatex.role_call')  -- which call of a between entry (one affiliation)
local profile            -- the chosen profile: {name, detect, entries, lists, notes}
local entry_stack = {}
local group = 1
local atletter

-- The chosen profile and its entries, for the periphery modules relatex-role-paircmd (which sets M.paircmd) and relatex-role-switches (M.switches).
function M.chosen() return profile end
function M.entries() return profile and profile.entries end
function M.emit_record(kind, record) if emit then emit(kind, record) end end

local function tex_run(text)
  atletter = atletter or luatexbase.registernumber('catcodetable@atletter')
  tex.sprint(atletter, text)
end

local function defined(name) return token.create(name).cmdname ~= 'undefined_cs' end

local function table_data()
  local path = kpse.find_file('relatex-roles.json', 'tex')
  local file = path and io.open(path, 'rb')
  if not file then return nil end
  local data = file:read('*a')
  file:close()
  return utilities.json.tolua(data)
end

-- The most specific profile whose macros are all defined: the one listing the most of them.
-- One rule holds when one of its macros has a body that holds every listed name.
-- A hyperref snapshot (HyOrg@<X>) is inspected only while live <X> delegates to it:
-- a derived class that redefines <X> without calling \HyOrg@<X> leaves a stale copy.
local function invokes_macro(body, target)
  local needle, pos = '\\' .. target, 1
  while true do
    local at, last = body:find(needle, pos, true)
    if not at then return false end
    if not body:sub(last + 1, last + 1):match('[%a@]') then return true end
    pos = last + 1
  end
end

local function active_macro(macro)
  local base = macro:match('^HyOrg@(.+)$')
  if not base then return true end
  return invokes_macro(token.get_macro(base) or '', macro)
end

local function rule_holds(rule)
  for _, macro in ipairs(rule.macros) do
    if active_macro(macro) then
      local body, all = token.get_macro(macro) or '', true
      for _, name in ipairs(rule.contains) do all = all and body:find(name, 1, true) ~= nil end
      if all then return true end
    end
  end
  return false
end

-- `prints` is a rule, or a list of rules that must all hold: the class's own \maketitle typesets what the table taps
-- (a class built on another's macros, acmart on amsart's, defines them without calling them).
local function prints(candidate)
  local rules = candidate.prints
  if not rules then return true end
  if rules.macros then rules = {rules} end
  for _, rule in ipairs(rules) do
    if not rule_holds(rule) then return false end
  end
  return true
end

local function choose(data)
  local best
  for name, candidate in pairs(data) do
    local all = prints(candidate)
    for _, macro in ipairs(candidate.detect) do all = all and defined(macro) end
    if all and (not best or #candidate.detect > #best.detect
        or (#candidate.detect == #best.detect and name < best.name)) then
      best = candidate
      best.name = name
    end
  end
  return best
end

local function find_entry(role)
  for _, entry in ipairs(profile.entries) do
    if entry.role == role then return entry end
  end
end

-- `typed_by` names the command a setter changes the case of its value with (amsart's \uppercasenonmath\@title,
-- \MakeUppercase{\authors}): while the setter runs, that command first types its argument as the author gave it
-- (\ltd@role@typed, in the setter's own fonts), and the argument's text is the entry's typed text.
local function install_setter(entry, macro)
  local hooks = {}
  if entry.typed_by then
    hooks[#hooks + 1] = string.format('\\AddToHook{cmd/%s/before}{\\ltd@role@typedby{%d}{\\%s}}\\AddToHook{cmd/%s/after}{\\ltd@role@typedrestore{\\%s}}',
      macro, entry.index, entry.typed_by, macro, entry.typed_by)
  end
  hooks[#hooks + 1] = string.format('\\AddToHook{cmd/%s/before}{\\ltd@role@enter{%d}}\\AddToHook{cmd/%s/after}{\\ltd@role@leave}',
    macro, entry.index, macro)
  if entry.split and entry.split.macro then
    hooks[#hooks + 1] = string.format('\\AddToHook{cmd/%s/before}{\\ltd@role@split{\\%s}{\\%s}}', macro, entry.split.macro, entry.split.token)
  end
  tex_run(string.format('\\ltd@ifhookable\\%s{+}{%s}{}', macro, table.concat(hooks)))
end

-- A setter may name several macros (`macros`: revtex prints its authors through one of two, by option); it is undefined
-- when none is. A split `before` a macro steps the author before that macro typesets the next one (revtex's affiliation
-- groups); such an entry starts before its first author (0), so the first group is author 1 and what follows the last
-- group (revtex's address notes) stays with it. A split `at` a macro steps the author there too, the entry starting at
-- author 1: the macro is the separator printed between two names (beamer's \beamer@andtitle, which \and is there).
local function install_entry(entry)
  local macro = entry.macro or entry.call
  if entry.env and M.paircmd then M.paircmd.install_entry(entry) end
  if entry.how == 'slot' and entry.macros then
    -- A slot of several value macros (aa's five abstract parts) is read at \maketitle: the author may set them after
    -- \begin{document}.
    entry.slots = true
  elseif entry.how == 'slot' and entry.during then
    -- A slot `during` a macro is bracketed while that macro runs, not at \maketitle: the class prints the value where
    -- the author calls the command, through a setter that also prints other text before it (elsart's and ifacconf's
    -- \title@fmt{\@title}{…} sets the article type and a \vphantom{Aye!} first). The value is set just before the macro
    -- runs, so it need not be defined at \begin{document}.
    if defined(entry.during) then
      tex_run(string.format('\\ltd@ifhookable\\%s{+}{\\AddToHook{cmd/%s/before}{\\ltd@role@wrapslot{%d}{\\%s}}\\AddToHook{cmd/%s/after}{\\ltd@role@unwrapslot{%d}{\\%s}}}{}',
        entry.during, entry.during, entry.index, macro, entry.during, entry.index, macro))
    else
      entry.undefined = entry.during
    end
  elseif entry.how == 'setter' then
    local installed = false
    for _, name in ipairs(entry.macros or {macro}) do
      -- `if_set`: a value macro the class tests with \ifx against \@empty (beamer's \insertsubtitle) is tapped only when it
      -- holds a value; a hook would make an empty one test as set.
      local empty = entry.if_set and (token.get_macro(name) or '') == ''
      if defined(name) and not empty then install_setter(entry, name); installed = true end
    end
    if not installed then entry.undefined = table.concat(entry.macros or {macro}, ' ') end
  elseif entry.how == 'between' then
    if defined(entry.after) and defined(entry.before) then
      tex_run(string.format('\\ltd@ifhookable\\%s{+}{\\ltd@ifhookable\\%s{+}{\\AddToHook{cmd/%s/after}{\\ltd@role@enter{%d}}\\AddToHook{cmd/%s/before}{\\ltd@role@leave}}{}}{}',
        entry.after, entry.before, entry.after, entry.index, entry.before))
    else
      entry.undefined = entry.after .. ' ' .. entry.before
    end
  elseif entry.how == 'toks' then
    -- A toks entry may name several registers (`macros`: jaa's \affilOne … \affilTwentyfive, which \maketitle prints
    -- one after the other with \the); those the class defines are bracketed, and it is undefined when none is.
    entry.registers = {}
    for _, name in ipairs(entry.macros or {macro}) do
      if defined(name) then entry.registers[#entry.registers + 1] = name end
    end
    if #entry.registers == 0 then entry.undefined = table.concat(entry.macros or {macro}, ' ') end
  elseif entry.how == 'slot' and not defined(macro) then
    entry.undefined = macro
  end
  if M.switches then M.switches.install_entry(entry) end
  local steps = entry.split and (entry.split.before or entry.split.at)
  for _, name in ipairs(type(steps) == 'table' and steps or {steps}) do
    if not entry.undefined and defined(name) then
      tex_run(string.format('\\ltd@ifhookable\\%s{+}{\\AddToHook{cmd/%s/before}{\\ltd@role@step}}{}', name, name))
    end
  end
  -- `unwrap_before` and `unwrap_after`: a slot the class reads again inside its own \maketitle, after printing it (aa
  -- and svjour cut the running head's names from the authors at the first \and), holds its own value again, globally,
  -- before (after) that macro runs.
  for _, when in ipairs({'before', 'after'}) do
    local unwrap = entry.how == 'slot' and entry['unwrap_' .. when] or nil
    for _, name in ipairs(type(unwrap) == 'table' and unwrap or {unwrap}) do
      if not entry.undefined and defined(name) then
        tex_run(string.format('\\ltd@ifhookable\\%s{+}{\\AddToHook{cmd/%s/%s}{\\ltd@role@gunwrapslot{%d}{\\%s}}}{}',
          name, name, when, entry.index, macro))
      end
    end
  end
end

-- An open slot relies on the slot set after it to close it (`closes`: the kernel's names, closed by \@date). A class whose
-- title macros never print that slot (wlscirep's \@maketitle sets its abstract after the names, with no date) would leave
-- the names' marks running on, so there the slot is closed after its value, unless the value ends a table row (`\\`, as
-- NeurIPS authors are typed in the kernel's tabular): a token after it would start a row of its own (`row_open`).
local function stays_open(entry)
  if not entry.open or not entry.closes then return entry.open end
  entry.row_open = true
  local rules = profile.prints
  if rules.macros then rules = {rules} end
  for _, rule in ipairs(rules) do
    for _, macro in ipairs(rule.macros) do
      if (token.get_macro(macro) or ''):find('\\' .. entry.closes, 1, true) then return true end
    end
  end
  return false
end

-- `case_when` sets an entry's printed case by a class option: the value of a macro (acmart's \ACM@format@nr) among the
-- listed ones.
local function entry_case(entry)
  local rule = entry.case_when
  if not rule then return entry.case end
  local value = token.get_macro(rule.macro)
  for _, wanted in ipairs(rule['in']) do
    if value == wanted then return rule.case end
  end
  return entry.case
end

-- Installs the taps of the chosen profile (at \begin{document}); a tap whose macro is missing is that role's fact.
function M.profile()
  local data = table_data()
  profile = data and choose(data)
  if not profile then return end
  for index, entry in ipairs(profile.entries) do
    entry.index, entry.ran, entry.items, entry.spans, entry.envcmd = index, 0, 0, {}, false
    entry.case, entry.open = entry_case(entry), stays_open(entry)
    install_entry(entry)
  end
  for _, list in pairs(profile.lists or {}) do
    -- A class built on amsart that prints no list (acmart 2020: \def\@setaddresses{}) keeps entries of its own in it
    -- (\affiliation{..}{..}); running the list to rewrite it would typeset them at the end (papers/0007). Not tapped.
    local silent = defined(list.before) and (token.get_macro(list.before) or '') == ''
    local calls = {}
    for _, entry in ipairs(profile.entries) do
      if entry.how == 'list' and entry.list == list.macro then
        calls[#calls + 1] = string.format('\\ltd@role@listcall{%s}{%d}', entry.call, entry.index)
        if silent then entry.undefined = list.before .. ' prints nothing' end
      end
    end
    calls[#calls + 1] = string.format('\\ltd@role@liststep{%s}', list.step)
    if not silent then
      tex_run(string.format('\\ltd@ifhookable\\%s{+}{\\AddToHook{cmd/%s/before}{\\directlua{ltd.roles.list_begin()}\\ltd@role@rewrite{\\%s}{%s}}}{}',
        list.before, list.before, list.macro, table.concat(calls)))
    end
  end
end

-- A value that ends with \\ (spaces aside) ends a table row.
function M.ends_row(macro)
  local body = (token.get_macro(macro) or ''):gsub('%s+$', '')
  return body:sub(-2) == '\\\\'
end

-- A slot of several value macros (`macros`): each one that holds a value at \maketitle is bracketed under a key of its
-- own (entry-part), its glyphs the entry's. An empty part (aa tests \ifx\aa@abstract@i\longempty) stays as it is, so
-- the class still sees it empty; one the author never set (an \@abstract set by \abstract) is skipped.
local function wrap_slots(entry)
  entry.wrapped = {}
  for part, name in ipairs(entry.macros) do
    if defined(name) and (token.get_macro(name) or '') ~= '' then
      local key = string.format('%d-%d', entry.index, part)
      entry.wrapped[#entry.wrapped + 1] = string.format('\\ltd@role@unwrapslot{%s}{\\%s}', key, name)
      tex_run(string.format('\\ltd@role@wrapslotas{%s}{%d}{\\%s}', key, entry.index, name))
    end
  end
end

-- \maketitle begins: the slots in use are bracketed, and \and (the author separator of a slot split at a token) steps
-- the author. A slot split before a macro (LIPIcs: each \author entry opens with \noexpandarg) leaves \and alone: there
-- it separates two affiliations of one author; ws steps at its \authorfont only. A toks entry is a token register
-- the class typesets with \the (jheppub's \auth@toks): its value is bracketed the same way.
function M.title_begin()
  if not profile then return end
  if M.switches then M.switches.title_begin() end
  for _, entry in ipairs(profile.entries) do
    if entry.slots then
      wrap_slots(entry)
    elseif entry.how == 'slot' and not entry.undefined and not entry.during then
      if entry.row_open then entry.open = M.ends_row(entry.macro) end
      -- An empty value (\author{}) is left unbracketed (\ltd@role@wrapslot) and prints nothing: no loss.
      local value = token.get_macro(entry.macro)
      entry.blank = entry.blank ~= false and (value == '' or value == '\\@empty ')
      tex_run(string.format('\\ltd@role@wrapslot%s{%d}{\\%s}', entry.open and 'open' or entry.plain and 'plain' or '', entry.index, entry.macro))
      if entry.split and entry.split.token then tex_run('\\ltd@role@andstep') end
    elseif entry.how == 'toks' and not entry.undefined then
      for _, name in ipairs(entry.registers) do
        tex_run(string.format('\\ltd@role@wraptoks{%d}{\\%s}', entry.index, name))
      end
    end
  end
end

-- \maketitle ends: nothing a bracket left open marks the body, and a slot the class kept holds its own value again.
function M.title_end()
  if not profile then return end
  if taps.abstract and taps.abstract.active then M.leave('abstract') end
  entry_stack = {}
  local t = tree()
  if t then repeat until not t.close_scope('role') end
  tex.setattribute('global', entry_attribute, UNSET)
  tex.setattribute('global', inst_attribute, UNSET)
  tex.setattribute('global', call_attribute, UNSET)
  local restore = {'\\ltd@role@andrestore'}
  for _, entry in ipairs(profile.entries) do
    entry.envcmd, entry.via_env = false, false
    if entry.slots then
      for _, unwrap in ipairs(entry.wrapped or {}) do restore[#restore + 1] = unwrap end
    elseif entry.how == 'slot' and not entry.undefined and not entry.during then
      restore[#restore + 1] = string.format('\\ltd@role@unwrapslot{%d}{\\%s}', entry.index, entry.macro)
    elseif entry.how == 'toks' and not entry.undefined then
      for _, name in ipairs(entry.registers) do
        restore[#restore + 1] = string.format('\\ltd@role@unwraptoks{%d}{\\%s}', entry.index, name)
      end
    end
  end
  tex_run(table.concat(restore))
  if M.switches then M.switches.title_end() end
end

-- The mark of a `plain` entry ends with the group it began in: a class that takes the value apart may set its end elsewhere (siamart sets what
-- follows \thanks into the note). In a table a \\ of the value ends the group, and the mark goes on.
local ROW_ENDS = {'@tabularcr', '@arraycr', '@stackcr', 'LT@tabularcr'}
local function in_table()
  local newline = token.get_macro('\\')
  for _, name in ipairs(ROW_ENDS) do
    if newline and newline == token.get_macro(name) then return true end
  end
  return false
end
local function mark(grouped, attribute, value)
  if grouped then tex.setattribute(attribute, value) else tex.setattribute('global', attribute, value) end
end

function M.enter_entry(index)
  local entry = profile and profile.entries[index]
  if not entry then return end
  -- An open slot (a value a table row ends on: a token after its text would start a row of its own) has no leave; the next
  -- entry closes it, unless that entry is nested: typeset inside the slot's value (IEEEtran's \IEEEmembership in \@author).
  local current = profile.entries[tex.getattribute(entry_attribute)]
  if current and current.open and not entry.nested then M.leave_entry() end
  local grouped = entry.plain and not in_table()
  entry_stack[#entry_stack + 1] = {tex.getattribute(entry_attribute) or UNSET, tex.getattribute(inst_attribute) or UNSET,
    tex.getattribute(call_attribute) or UNSET, grouped, entry = index}
  entry.ran = entry.ran + 1
  mark(grouped, entry_attribute, index)
  -- A nested entry belongs to the author whose block it is typeset in.
  local inst = entry.how == 'list' and group or M.switches and M.switches.group(entry) or 1
  -- A class that sets each \author where it is called, each followed by its own \address lines (iopart): every call of
  -- an `each_call` entry is the next author, and an entry `of` it belongs to the author its last call set.
  if entry.each_call then inst = entry.ran end
  if entry.of then
    local owner = find_entry(entry.of)
    inst = math.max(owner and owner.ran or 1, 1)
  end
  if entry.split and entry.split.before then inst = 0 end
  if entry.nested and current then inst = tex.getattribute(inst_attribute) or 1 end
  mark(grouped, inst_attribute, inst)
  mark(grouped, call_attribute, entry.how == 'between' and entry.ran or UNSET)
  local t = tree()
  if t then t.open_scope('role', {role = entry.role, entry = index, inst = inst, profile = profile.name}) end
end

function M.top_entry() return entry_stack[#entry_stack] end
function M.mark_call(number) tex.setattribute('global', call_attribute, number) end

function M.pop_entry()
  local previous = table.remove(entry_stack)
  local t = tree()
  if previous and t then t.close_scope('role') end
  if previous then
    mark(previous[4], entry_attribute, previous[1])
    mark(previous[4], inst_attribute, previous[2])
    mark(previous[4], call_attribute, previous[3])
  end
end

-- What began an entry ends it, and with it the switch on top of it (relatex-role-switches.lua).
function M.leave_entry()
  local top = M.top_entry()
  if top and top.switch then M.pop_entry() end
  M.pop_entry()
  if top and M.switches then M.switches.left(top.entry) end
end

-- The typed text of an entry whose class prints it in a case of its own (\ltd@role@typed): the printed-facts reading of
-- the scratch box ({text, scripts}, or why it holds none). A setter that changes the case of each value apart (acmart's
-- \MakeUppercase{name} per author) gives one copy per value: they are joined by " and ".
function M.typed(index, register)
  local entry = profile and profile.entries[index]
  local record = M.core.probe.read(register, '')
  if not entry then return end
  record.tex = nil
  local kept = entry.typed_text
  if not kept or kept.unobserved then
    entry.typed_text = record
  elseif record.text and record.text ~= '' then
    kept.text, kept.scripts = kept.text .. ' and ' .. record.text, kept.scripts .. '-----' .. record.scripts
  end
end

-- An author separator (or the \author entry of a list): the next glyphs are the next author's.
function M.step()
  local index = tex.getattribute(entry_attribute)
  local entry = index and profile and profile.entries[index]
  if entry and entry.split then
    local inst = (tex.getattribute(inst_attribute) or 1) + 1
    tex.setattribute('global', inst_attribute, inst)
    -- The next author is an entity of its own.
    local t = tree()
    if t and t.close_scope('role') then
      t.open_scope('role', {role = entry.role, entry = index, inst = inst, profile = profile.name})
    end
  elseif profile and profile.lists and not entry then
    group = group + 1
  end
end

function M.list_begin() group = 1 end

local MARK_ROLES = {authors = true, address = true, email = true}
function M.entry_role(index)
  local entry = profile and profile.entries[index]
  return entry and entry.role
end
-- Passive check for inline math created inside authors/address/email.
function M.in_mark_role(n)
  if not profile then return false end
  decoration = decoration or luatexbase.attributes['relatex.page_decoration']
  if decoration and ((n and node.has_attribute(n, decoration)) or (tex.getattribute(decoration) or UNSET) ~= UNSET) then
    return false
  end
  local index = n and node.has_attribute(n, entry_attribute)
  if not index or index == UNSET then index = tex.getattribute(entry_attribute) end
  local entry = index and index ~= UNSET and profile.entries[index]
  return entry and MARK_ROLES[entry.role] == true or false
end

-- Passive shipout role_layout accumulator (called from relatex-glyph-map.lua; buffered until M.finish()).
local direct = node.direct
function M.note_shipout_glyph(n, x, y, px, py, page_height, matrix, adv, formula)
  if LEAN or not profile then return end
  decoration = decoration or luatexbase.attributes['relatex.page_decoration']
  if decoration and direct.has_attribute(n, decoration) then return end
  local entry_idx = direct.has_attribute(n, entry_attribute)
  local role_name = entry_idx and entry_idx ~= UNSET and M.entry_role(entry_idx)
  if not role_name then return end
  local inst = direct.has_attribute(n, inst_attribute)
  if not inst or inst == UNSET then inst = 1 end
  local call = direct.has_attribute(n, call_attribute)
  if call == UNSET then call = nil end
  adv = math.floor(adv + 0.5)
  local gh, gd = math.floor(direct.getheight(n) + 0.5), math.floor(direct.getdepth(n) + 0.5)
  local gx, gy = math.floor(px + 0.5), math.floor(page_height - py + 0.5)
  local x0, y0, x1, y1 = gx, gy - gh, gx + adv, gy + gd
  if matrix then
    x0, y0, x1, y1 = nil, nil, nil, nil
    for _, c in ipairs({{x, y - gd}, {x + adv, y - gd}, {x, y + gh}, {x + adv, y + gh}}) do
      local cx = matrix[1]*c[1] + matrix[3]*c[2] + matrix[5]
      local cy = page_height - (matrix[2]*c[1] + matrix[4]*c[2] + matrix[6])
      x0, x1 = math.min(x0 or cx, cx), math.max(x1 or cx, cx)
      y0, y1 = math.min(y0 or cy, cy), math.max(y1 or cy, cy)
    end
    x0, y0, x1, y1 = math.floor(x0 + 0.5), math.floor(y0 + 0.5), math.floor(x1 + 0.5), math.floor(y1 + 0.5)
  end
  local key = entry_idx .. ':' .. inst .. ':' .. (call or '')
  local b = page_boxes[key]
  if not b then
    b = {role = role_name, inst = inst, call = call, x0 = x0, y0 = y0, x1 = x1, y1 = y1,
         baseline_y = gy, has_text = formula == 0}
    page_boxes[key], page_order[#page_order + 1] = b, b
  else
    if x0 < b.x0 then b.x0 = x0 end
    if y0 < b.y0 then b.y0 = y0 end
    if x1 > b.x1 then b.x1 = x1 end
    if y1 > b.y1 then b.y1 = y1 end
    if not b.has_text and formula == 0 then b.baseline_y, b.has_text = gy, true end
  end
end

function M.end_shipout_page(page_number)
  if not LEAN and #page_order > 0 then
    for _, b in ipairs(page_order) do b.has_text = nil end
    layout_pages[#layout_pages + 1] = {page = page_number, boxes = page_order}
  end
  page_boxes, page_order = {}, {}
end

-- The entry and author a glyph's role marks name (the page decoration never carries one).
function M.entry_of(n)
  local entry = node.has_attribute(n, entry_attribute)
  if not entry or entry == UNSET then return nil end
  decoration = decoration or luatexbase.attributes['relatex.page_decoration']
  if decoration and node.has_attribute(n, decoration) then return nil end
  local call = node.has_attribute(n, call_attribute)
  return entry, node.has_attribute(n, inst_attribute) or 1, call ~= UNSET and call or nil
end

-- The flow items of one owner by entry: marks[slot] = {entry, instance}; a break after a slot closes the span. Notes of
-- the title page that nothing else marks are the profile's notes role (the kernel's \thanks bodies). A span that takes up
-- its role and author again on the line where another entry's glyphs interrupted it (a nested entry) `joins` that line.
function M.note_entries(owner, tap_marks, marks, breaks, count, kind)
  if not profile then return end
  local note = profile.notes and find_entry(profile.notes)
  local span, key
  local line = {}  -- the keys with a span on the current line
  for slot = 1, count do
    local mark = marks and marks[slot]
    -- A footnote of the title region is a note whatever mark it carries (an open slot's mark may run on into it), unless
    -- the entry whose setter typeset it `keeps_notes` (aastex 5's \altaffiltext: an address set as a title footnote).
    local keeps = mark and profile.entries[mark[1]] and profile.entries[mark[1]].keeps_notes
    if note and kind == 'footnote' and tap_marks and tap_marks[slot] == 'maketitle' and not keeps then
      mark = {note.index, 1}
    end
    -- A between entry's call (one acmart \affiliation) is part of the key and recorded: its lines are one value.
    local now = mark and (mark[1] .. ':' .. mark[2] .. (mark[3] and (':' .. mark[3]) or ''))
    if now ~= key then span, key = nil, now end
    if mark then
      local entry = profile.entries[mark[1]]
      if not span then
        span = {owner = owner, first = slot, last = slot, inst = mark[2], joins = line[now], call = mark[3]}
        entry.spans[#entry.spans + 1] = span
        line[now] = true
      end
      span.last = slot
      entry.items = entry.items + 1
    end
    if breaks and breaks[slot] then span, key, line = nil, nil, {} end
  end
end

local function entry_reason(entry)
  -- An untapped entry: the class prints the role where no mark reaches it (jaa's addresses, token registers).
  if entry.how == 'untapped' then return 'untapped: ' .. (entry.why or 'no tap') end
  if entry.undefined then return 'tap undefined: ' .. entry.undefined end
  if entry.ran == 0 and entry.items == 0 then return entry.blank and 'empty value' or 'tap not executed' end
  if entry.items == 0 then return 'no glyphs' end
end

function M.finish_entries()
  if not profile then
    emit('role', {type = 'fact', role = 'profile', tap = 'profile', unobserved = 'no profile'})
    return
  end
  for _, entry in ipairs(profile.entries) do
    local why = entry_reason(entry)
    local record = {type = 'fact', role = entry.role, profile = profile.name, tap = entry.how or 'env',
      ran = entry.ran, case = entry.case, lines = entry.lines, label = entry.label, unobserved = why}
    if not why then record.items, record.spans = entry.items, entry.spans end
    record.typed = entry.typed_text
    if M.switches then M.switches.finish_entry(entry, record) end
    emit('role', record)
  end
end

return M
