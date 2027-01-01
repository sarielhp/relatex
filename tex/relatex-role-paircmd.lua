-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status 'author-maintained'; its current maintainer is the relatex author.
-- An environment entry's paired commands once (front-matter area periphery, out of relatex-roles.lua):
-- \abstract ... \endabstract used directly are the same invocation the environment makes. Entered at
-- cmd/<env>/before (outside any box the begin code opens) or at env/<env>/begin, left once at
-- cmd/end<env>/after, at env/<env>/after, or at the end of a braced group following the command
-- (\abstract{...} with no \endabstract; the group taker is in relatex-role-paircmd.sty). A command-entered
-- entry whose group form was not taken (the class's \abstract takes its own argument, or text follows with
-- no \endabstract) is closed at the next sectioning command (the collector's heading entry points
-- ltd.heading / ltd.section_begin, wrapped in install) and at the end of the document, whichever comes
-- first, and recorded as an unclosed-structural-context diagnostic. The kernel (relatex-roles.lua) keeps
-- only the tap guard, the title_end reset and the calls into this module; entry state (envcmd, via_env,
-- branch, gobblelead) lives on the profile entry tables it exposes.
local P = {}
local roles
local atletter

local function tex_run(text)
  atletter = atletter or luatexbase.registernumber('catcodetable@atletter')
  tex.sprint(atletter, text)
end

local function defined(name) return token.create(name).cmdname ~= 'undefined_cs' end

local function entry(index) return roles and roles.entries() and roles.entries()[index] end

-- An environment entry's paired commands, also when \begin{env} invokes them: env and command hooks are one
-- invocation, recorded once. An abstract entry also enters the abstract tap, so its fact agrees.
function P.enter_once(index)
  local e = entry(index)
  if not e or e.envcmd then return end
  e.envcmd = true
  roles.enter_entry(index)
  if e.role == 'abstract' then roles.enter('abstract') end
end

function P.leave_once(index)
  local e = entry(index)
  if not e or not e.envcmd or e.via_env then return end
  e.envcmd = false
  if e.role == 'abstract' then roles.leave('abstract') end
  roles.leave_entry()
end

-- The environment hook's enter and leave: an env-entered entry is left at env/after, after its group closes.
function P.enter_env(index)
  local e = entry(index)
  if e then e.via_env = true end
  P.enter_once(index)
end

function P.leave_env(index)
  local e = entry(index)
  if not e or not e.envcmd then return end
  e.via_env = false
  e.envcmd = false
  if e.role == 'abstract' then roles.leave('abstract') end
  roles.leave_entry()
end

-- cmd/<env>/before: enter unless the environment hook already did, and remember who entered for the after
-- hook ('take': a following braced group delimits it; 'env': the following text is its body).
function P.cmd_before(index)
  local e = entry(index)
  if not e then return end
  if e.envcmd then
    e.branch = 'env'
  else
    P.enter_once(index)
    e.branch = 'take'
  end
end

-- cmd/<env>/after: \ltd@role@cmdbranch is the group taker only when the direct command entered; when the
-- environment entered, no group is taken. The taker takes the hook's teardown token, then peeks for a braced
-- group (\abstract{...}: its end delimits the role) in one conditional, the kernel's \@ifnextchar shape.
function P.cmd_after(index)
  local e = entry(index)
  local branch = '\\ltd@role@noop'
  if e then
    if e.branch == 'take' and not e.via_env then branch = '\\ltd@role@cmdtake' end
    e.branch = nil
  end
  tex_run('\\let\\ltd@role@cmdbranch' .. branch)
end

-- Close a command-entered entry that no \end<env> and no braced group closed: at the next sectioning
-- command, and at the end of the document (final). An entry whose command is still running (branch 'take'
-- and not yet through its after hook; a gobblelead entry has no after hook) is not closed at a heading its
-- own begin code sets (article's \section*{\abstractname} in a twocolumn \abstract). An env-entered entry
-- is never closed here. The close is recorded as a collector diagnostic (unclosed_structural_context: the
-- environment's end was never observed), which the conversion reports as the existing warning
-- structure.context_unclosed -- no new diagnostic code is needed. The record is held until the role facts are
-- written (P.install wraps roles.finish): a record only the marks produce must not renumber the stream the
-- collector writes without them (test/role_marks_support.rb, the marks change nothing).
local pending = {}
function P.close_unclosed(final)
  local entries = roles and roles.entries()
  if not entries then return end
  for index, e in ipairs(entries) do
    if e.envcmd and not e.via_env and (final or e.branch == nil or e.gobblelead) then
      e.branch = nil
      P.leave_once(index)
      pending[#pending + 1] = {code = 'unclosed_structural_context', contexts = {e.env}}
    end
  end
end

local function flush_pending()
  for _, record in ipairs(pending) do roles.emit_record('diagnostic', record) end
  pending = {}
end

-- Whether the code of an environment ends in \ignorespaces, or in an environment it opens last that does so, whatever its arguments (SIAM's
-- \begin{@abssec}{\abstractname}, papers2/0476): an after hook ends that scan, and the line end behind \begin{abstract} prints as a space.
local function ends_in_ignorespaces(text, hops)
  text = text:gsub('%s+$', '')
  while text:find('\\fi$') do text = text:sub(1, -4):gsub('%s+$', '') end
  if text:find('\\ignorespaces$') then return true end
  local group = hops > 0 and text:match('(%b{})$')
  while group do
    text = text:sub(1, -#group - 1):gsub('%s+$', '')
    if text:find('\\begin$') then return ends_in_ignorespaces(token.get_macro(group:sub(2, -2)) or '', hops - 1) end
    group = text:match('(%b{})$')
  end
  return false
end

-- Hook installation for one env entry (called from the kernel's install_entry): the environment hooks and
-- the paired-command hooks. A begin code ending in a lead gobble (IEEEtran's \@IEEEgobbleleadPARNLSP, or
-- delegating in one token to a macro that ends in it, ieeecolor's \IEEEkeywords -> \keywords) peeks
-- at the next token, so an after hook would obstruct it: a gobblelead entry gets none (its group form is
-- not taken; close_unclosed still closes it at a heading or the end).
function P.install_entry(e)
  e.envcmd, e.via_env, e.branch = false, false, nil
  tex_run(string.format('\\AddToHook{env/%s/begin}{\\ltd@role@enterenv{%d}}\\AddToHook{env/%s/after}{\\ltd@role@leaveenv{%d}}',
    e.env, e.index, e.env, e.index))
  if defined(e.env) and defined('end' .. e.env) then
    local body = token.get_macro(e.env) or ''
    -- A stored value (svjour's \abstract#1) is marked when the title prints it.
    -- A command hook here would consume the setter's argument as a second body.
    if e.how == 'slot' and (token.get_meaning(e.env) or ''):match('^#') then return end
    -- A document environment (cas-sc's Abstract) has a generated argument
    -- dispatcher, not a pair of ordinary commands. The env hooks above cover it.
    if body:find('\\__cmd_start_env:', 1, true) then return end
    -- A begin code of one macro delegating to another (ieeecolor's
    -- \IEEEkeywords is just \keywords, whose body ends in the gobble) ends
    -- where the delegate ends: follow the delegation, bounded, or the after
    -- hook's first token is what the gobble takes instead of the author's
    -- leading space (papers/0098: the space prints and the first word of
    -- the keywords loses its marks).
    local UNITS = {pt=1, pc=1, ['in']=1, bp=1, cm=1, mm=1, dd=1, cc=1, sp=1, em=1, ex=1, px=1, mu=1}
    local function lead_gobble(text, hops)
      if text:match('\\[%a@]*gobble[%a@]*%s*$') or text:match('\\ignorespaces%s*$') then return true end
      -- An unterminated TeX dimension/glue at the end of a begin macro (e.g. ws-ijmpa's
      -- `\noindent\leftskip18pt\rightskip18pt `) scans optional spaces for `plus`/`minus`;
      -- an after hook stops that scan early and leaks the author's leading newline as a space.
      local unit = text:match('%d%s*(%a%a)%s*$')
      if unit and UNITS[unit:lower()] then return true end
      -- LaTeX's skip commands finish with \vspace, whose \@esphack must
      -- see the author's next token to discard the leading space.
      local last = text:match('\\([%a@]+)%s*$')
      if last == 'smallskip' or last == 'medskip' or last == 'bigskip' then return true end
      -- Any other peek at the next token (an optional-argument or star test) is obstructed the same way.
      for _, peek in ipairs({'\\@ifnextchar', '\\kernel@ifnextchar', '\\@ifstar', '\\futurelet', '\\peek_'}) do
        if text:find(peek, 1, true) then return true end
      end
      if hops == 0 then return false end
      local inner = text:match('^\\([%a@]+)%s*$')
      return inner ~= nil and lead_gobble(token.get_macro(inner) or '', hops - 1)
    end
    e.gobblelead = lead_gobble(body, 4) or ends_in_ignorespaces(body, 4)
    tex_run(string.format('\\AddToHook{cmd/%s/before}{\\directlua{ltd.role_paircmd.cmd_before(%d)}}%s\\AddToHook{cmd/end%s/after}{\\ltd@role@leaveonce{%d}}',
      e.env, e.index,
      e.gobblelead and '' or string.format('\\AddToHook{cmd/%s/after}{\\ltd@role@cmdafter{%d}}', e.env, e.index),
      e.env, e.index))
  end
end

-- The collector's heading entry points: a sectioning command closes a leaked command-entered entry before
-- its heading is observed (the wrappers flush the open paragraph first, so its glyphs keep the mark).
function P.install(collector)
  roles = collector.roles
  collector.roles.paircmd = P
  local finish = roles.finish
  roles.finish = function(...)
    finish(...)
    flush_pending()
  end
  local heading, section_begin = collector.heading, collector.section_begin
  if heading then
    collector.heading = function(name, ending, runin, keep_block)
      if not ending then P.close_unclosed() end
      return heading(name, ending, runin, keep_block)
    end
  end
  if section_begin then
    collector.section_begin = function(counter, runin)
      P.close_unclosed()
      return section_begin(counter, runin)
    end
  end
end

return P
