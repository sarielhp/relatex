-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- General spelling-changing discretionaries (\discretionary{k-}{k}{ck}: German Drucker -> Druk- / ker,
-- test/cases/20261124-cov-hyphenation-breaks): the reflowable export keeps the unbroken logical word (replace = "ck"),
-- and when TeX actually breaks the line there at shipout, the collector records the exact replace, pre and post texts
-- at that owner/slot range so the native checks verify the broken form without loosening character comparison.
local M = {}
local glyph = node.id('glyph')
local disc_break_attr = luatexbase.new_attribute('relatex.flow.disc_break')
local breaks = {}
local next_id = 0

local function has_later_glyph(n)
  for item in node.traverse(n) do
    if item.id == glyph then return true end
  end
  return false
end

local function is_hyphen(char)
  return char == 45 or char == 8208
end

-- Whether g in a discretionary's pre-break list is the inserted line-end hyphen rather than a
-- replacement character: a trailing hyphen of a ligature break (ff -> f- + f) or after at least one
-- pre-break glyph before a post-break list (ck -> k- + k). A lone hyphen in pre (en-dash -> - + -) is kept.
function M.inserted_hyphen(g, in_pre, ligature, has_post, assigned)
  if not in_pre or not is_hyphen(g.char) or has_later_glyph(g.next) then return false end
  return ligature or (assigned > 0 and has_post)
end

local function list_text(head, character, drop_trailing_hyphen, ligature, has_post)
  if not head then return '' end
  local parts = {}
  local count = 0
  for g in node.traverse_id(glyph, head) do
    if drop_trailing_hyphen and M.inserted_hyphen(g, true, ligature, has_post, count) then
      break
    end
    local text = character(g)
    if type(text) == 'string' then parts[#parts + 1] = text end
    count = count + 1
  end
  return table.concat(parts)
end

-- Records a general discretionary whose broken form (pre without inserted line-end hyphen + post)
-- spells different characters from its unbroken replacement, and marks its first pre/post glyph so
-- M.shipped emits a discretionary_break slot_fact only if TeX actually breaks the line there.
function M.observe(source, before, post, owner_id, first_slot, last_slot, ligature, character, first_glyph)
  if not first_glyph or not first_slot or not last_slot then return end
  local replace_text = list_text(source.replace, character, false, false, false)
  if replace_text == '' then return end
  local pre_text = list_text(before, character, true, ligature, post ~= nil)
  local post_text = list_text(post, character, false, false, false)
  if (pre_text == '' and post_text == '') or (pre_text .. post_text == replace_text) then return end
  next_id = next_id + 1
  breaks[next_id] = {
    owner = owner_id, first = first_slot, last = last_slot,
    replace = replace_text, pre = pre_text, post = post_text, emitted = {}
  }
  node.set_attribute(first_glyph, disc_break_attr, next_id)
end

-- Called from relatex-flow.lua M.retained at shipout: emits the discretionary_break slot_fact once
-- per (break, page) when TeX actually ships the broken pre/post glyphs instead of replace.
function M.shipped(n, page, emit)
  if not page or not emit then return end
  local id = node.has_attribute(n, disc_break_attr)
  local entry = id and breaks[id]
  if not entry or entry.emitted[page] then return end
  entry.emitted[page] = true
  emit('slot_fact', {
    type = 'discretionary_break', owner = entry.owner, first = entry.first, last = entry.last,
    page = page, replace = entry.replace, pre = entry.pre, post = entry.post
  })
end

return M
