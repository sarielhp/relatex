-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Proofs and QED marks: the area module relatex.lua held after its context
-- functions. It reads the kernel through K (relatex.lua M.kernel_api): the live context role, id and total, the
-- context attribute, and the proof tables the kernel shares with headings and capture (proof_names, proof_frames,
-- proof_content).
local P = {}
local glyph, hlist, vlist = node.id('glyph'), node.id('hlist'), node.id('vlist')

function P.install(M, K)
  local proof_names, proof_frames, proof_content = K.proof_names, K.proof_frames, K.proof_content

  -- Proofs, whatever defines them (plans/proof-marks.md, phase 1). `proof` (amsthm, ntheorem, the classes,
  -- beamer) and every environment whose name says proof (IEEEproof, proofExt, altproof, proofsketch, Beweis,
  -- preuve, dimostrazione, demostración) open a proof context. An environment whose begin code itself opens
  -- a proof (a wrapper: \newenvironment{proofExt}{\begin{proof}}{\end{proof}}) gives one proof, not one inside
  -- another: an inner proof that starts before the outer one holds anything (no paragraph or box captured
  -- for it, no context opened inside it, nothing set in the current list) is the same proof. A proof inside
  -- a proof that already has content stays nested, as the author wrote it.
  local proof_words = {'proof', 'beweis', 'preuve', 'dimostrazione', 'demostracion', 'demostraci\195\179n'}

  local function proof_name(name)
    if name:find('@', 1, true) then return false end
    local lower = name:lower()
    -- A derivation tree (bussproofs and ebproof: prooftree) is a display of inference rules, not a proof; its
    -- macros build boxes the proof context must not enter (papers/0229: A <box> was supposed to be here).
    if lower:find('prooftree', 1, true) then return false end
    for _, word in ipairs(proof_words) do
      if lower:find(word, 1, true) then return true end
    end
    return false
  end

  -- At \begin{document}: the proof environments the document defines besides `proof` (hooked in relatex.sty).
  function M.proof_environments()
    local found, hash = {}, tex.hashtokens()
    for _, name in ipairs(hash) do
      if type(name) == 'string' and name ~= 'proof' and proof_name(name)
          and token.is_defined(name) and token.is_defined('end' .. name) then
        found[#found + 1] = name
      end
    end
    table.sort(found)
    for _, name in ipairs(found) do
      proof_names[name] = true
      tex.sprint('\\AddToHook{env/' .. name .. '/begin}{\\directlua{ltd.proof_begin()}}'
        .. '\\AddToHook{env/' .. name .. '/end}{\\directlua{ltd.flow.proof_ending(true)}}'
        .. '\\AddToHook{env/' .. name .. '/after}{\\directlua{ltd.proof_end()}}')
    end
    M.qed_marks(hash)
  end

  -- QED marks by command and by position (decision 176). The mark commands are wrapped in one symbol box
  -- (relatex-flow qed_before/qed_after): \qedsymbol unless it is one of the pinned definitions relatex-proof.sty
  -- observes, the one command it aliases (\def\qedsymbol{\myqedsymbol}), IEEEtran's and others' QED commands,
  -- ntheorem's per-environment symbol (\proofSymbol) of every proof environment, and the mark macros a proof
  -- environment's end code calls (\newenvironment{proofExt}{...}{\hfill\myqedsymbol}), found through at most
  -- three levels of macros. A mark macro draws something (a formula, an image, a rule or a known symbol
  -- command) and lays nothing out (no paragraph, glue, penalty or list command); internal (@) commands are
  -- neither wrapped nor followed.
  local PINNED_QED = {['\\openbox '] = true, DONE = true, ['\\textsquare '] = true}
  local QED_COMMANDS = {'IEEEQED', 'IEEEQEDclosed', 'IEEEQEDopen', 'IEEEQEDhere', 'squareforqed', 'qedsymbol'}
  local LAYOUT = {}
  for name in ([[par hfill hfil hss hfilneg hskip hspace quad qquad enspace vskip vspace unskip nobreak penalty
      end endtrivlist endlist item list trivlist popQED pushQED qed qedhere newline linebreak leavevmode
      noindent indent smallskip medskip bigskip endgroup begingroup egroup bgroup relax ignorespaces
      unhbox unhcopy unvbox kern vbox vtop parbox minipage centering raggedleft]]):gmatch('%S+') do
    LAYOUT[name] = true
  end
  local DRAWS = {}
  for name in ([[includegraphics rule vrule hrule ensuremath blacksquare square Box openbox lozenge blacklozenge
      diamond Diamond blacktriangleleft blacktriangleright triangleleft triangleright textsquare ding
      smiley frownie checkmark bigstar]]):gmatch('%S+') do
    DRAWS[name] = true
  end

  local function macro_body(name)
    if not token.is_defined(name) then return nil end
    local ok, body = pcall(token.get_macro, name)
    return ok and type(body) == 'string' and body or nil
  end

  -- A command a mark box can wrap: a macro without parameters (its before and after hooks then enclose all it
  -- typesets), not one of the drawing commands themselves (\rule, \includegraphics take arguments).
  local function wrappable(name)
    if DRAWS[name] or not macro_body(name) then return false end
    local ok, meaning = pcall(token.get_meaning, name)
    return ok and type(meaning) == 'string' and meaning:sub(1, 2) == '->'
  end

  local function draws_without_layout(body)
    local draws = body:find('$', 1, true) ~= nil or body:find('\\(', 1, true) ~= nil
      or body:find('[\226][\150\136]') ~= nil -- a literal box or square sign (U+25xx, U+220E)
    for name in body:gmatch('\\([%a@]+)') do
      if LAYOUT[name] then return false end
      if DRAWS[name] then draws = true end
    end
    return draws
  end

  local function end_marks(body, depth, found)
    for name in body:gmatch('\\([%a@]+)') do
      if not name:find('@', 1, true) and not LAYOUT[name] and not found[name] then
        local inner = macro_body(name)
        if inner and draws_without_layout(inner) and wrappable(name) then
          found[name] = true
        elseif inner and depth < 3 then
          end_marks(inner, depth + 1, found)
        end
      end
    end
  end

  -- ntheorem's [thmmarks] places a proof's end mark through \mark<n><environment><n>, defined from the aux file
  -- with the environment's symbol as its body.
  local function ntheorem_marks(hash, proofs, found)
    for _, name in ipairs(hash) do
      if type(name) == 'string' and name:sub(1, 4) == 'mark' then
        for _, proof in ipairs(proofs) do
          local body = name:match('^mark[ivxlcdm]+' .. proof:gsub('%p', '%%%0') .. '([ivxlcdm]*)$')
          local mark = body and macro_body(name)
          if mark and draws_without_layout(mark) then found[name] = true end
        end
      end
    end
  end

  function M.qed_marks(hash)
    local found = {}
    local symbol = macro_body('qedsymbol')
    if symbol and not PINNED_QED[symbol] then
      local alias = symbol:match('^\\([%a]+) ?$')
      local aliased = alias and macro_body(alias)
      if draws_without_layout(aliased or symbol) then found.qedsymbol = true end
      if aliased and draws_without_layout(aliased) then found[alias] = true end
    end
    for _, name in ipairs(QED_COMMANDS) do
      local body = name ~= 'qedsymbol' and macro_body(name)
      if body and draws_without_layout(body) then found[name] = true end
    end
    local proofs = {'proof'}
    for name in pairs(proof_names) do proofs[#proofs + 1] = name end
    for _, name in ipairs(proofs) do
      local mark = macro_body(name .. 'Symbol')
      if mark and draws_without_layout(mark) then found[name .. 'Symbol'] = true end
      local ending = macro_body('end' .. name)
      if ending then end_marks(ending, 1, found) end
    end
    ntheorem_marks(hash, proofs, found)
    if PINNED_QED[symbol or ''] then found.qedsymbol = nil end
    local names = {}
    for name in pairs(found) do
      if wrappable(name) then names[#names + 1] = name else found[name] = nil end
    end
    if found.qedsymbol and M.flow then M.flow.qed_symbol_wrapped() end
    table.sort(names)
    for _, name in ipairs(names) do
      tex.sprint('\\AddToHook{cmd/' .. name .. '/before}{\\directlua{ltd.flow.qed_before()}}'
        .. '\\AddToHook{cmd/' .. name .. '/after}{\\directlua{ltd.flow.qed_after()}}')
    end
  end

  -- 1 when the environment is a proof (so the theorem observers leave it to the proof hooks), else 0.
  function M.proof_environment(name) tex.sprint(proof_names[name] and '1' or '0') end

  -- Something the proof OWNER set in an open paragraph (a paragraph the proof began inside may hold earlier text): a glyph, a rule, a formula or a box with content (not the empty
  -- indentation box). A vertical list may still hold lines set before the proof began, so it does not count;
  -- the proof's own finished paragraphs are counted by capture (proof_content).
  local horizontal_modes = {}
  for value, name in pairs(tex.getmodevalues()) do
    if name == 'horizontal' then horizontal_modes[value], horizontal_modes[-value] = true, true end
  end
  local function list_has_material(owner)
    local nest = tex.nest[tex.nest.ptr]
    if not nest or not horizontal_modes[nest.mode] or not nest.head then return false end
    for n in node.traverse(nest.head) do
      local set = n.id == glyph or n.id == node.id('rule') or n.id == node.id('math')
        or ((n.id == hlist or n.id == vlist) and n.head)
      if set and node.has_attribute(n, K.context_attr) == owner then return true end
    end
    return false
  end

  function M.proof_begin()
    local top = proof_frames[#proof_frames]
    if top and not top.alias and K.context() == 'proof' and K.context_id() == top.id and K.context_total() == top.total
        and not proof_content[top.id] and not list_has_material(top.id) then
      proof_frames[#proof_frames + 1] = {alias = true}
      return
    end
    M.enter('proof')
    M.proof_head_expect()
    proof_frames[#proof_frames + 1] = {id = K.context_id(), total = K.context_total()}
  end

  function M.proof_end()
    local frame = assert(table.remove(proof_frames), 'Unbalanced proof context')
    if not frame.alias then M.leave('proof') end
    M.proof_head_clear()
    if M.flow then M.flow.proof_ending(false) end
  end
end

return P
