-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- The listings module's Lua part (from relatex.lua): loaded by relatex-mod-listings.sty.
local L = {}

function L.install(M)
  -- A display listing (listings: lstlisting, \lstinputlisting) is a code block (decision 120): its
  -- lines are one structural context, role code. Listings do not nest; a listing set in a box (a
  -- table cell) stays text of its box.
  local listing_open = false
  function M.listing_begin()
    if listing_open then return end
    listing_open = true
    M.enter('code')
  end

  -- Fixed-column listings (columns=fixed, \lst@ifflexible false) set each character in a box of
  -- \lst@width: record that exact column width on the listing's print-tree entity so the word check
  -- can verify even a one-token listing against TeX's width (test/cases/20261124-listings-lone-token).
  function M.listing_columns(width_sp)
    if not listing_open or not M.kernel_api or not M.kernel_api.active() then return end
    if type(width_sp) ~= 'number' or width_sp <= 0 then return end
    local entity = M.tree and M.tree.current_box() or 0
    if entity > 0 then M.kernel_api.emit('listing', {type = 'columns', entity = entity, width_sp = width_sp}) end
  end

  function M.listing_end()
    if not listing_open then return end
    listing_open = false
    M.leave('code')
  end

  -- Listings' breaklines discretionary (\lst@@discretionary, decision 12): prebreak/postbreak
  -- text lives in a discretionary with an empty replace list. Capture its non-math glyphs as
  -- conditional flow items with their own slots: when the line breaks, M.retained ships their
  -- slots into the listing line; when it does not break, their slots never ship and the reader
  -- skips them (neverShipped).
  local glyph_id, hlist_id, vlist_id = node.id('glyph'), node.id('hlist'), node.id('vlist')
  local function break_glyphs(head)
    local text, has_math = false, false
    local function walk(list)
      for n in node.traverse(list) do
        if n.id == glyph_id then
          if M.math_bridge and M.math_bridge.is_math(n) then has_math = true else text = true end
        elseif (n.id == hlist_id or n.id == vlist_id) and n.head then
          walk(n.head)
        end
      end
    end
    if head then walk(head) end
    return text and not has_math
  end

  if M.flow then
    M.flow.code_break = function(n, state, collect_list)
      local has_pre, has_post = break_glyphs(n.pre), break_glyphs(n.post)
      if not has_pre and not has_post then return end
      local space, glue, gaps, gap_width, f = state.space, state.space_glue, state.gaps, state.gap_width, state.font
      local before = #state.items
      state.code_break = true
      if has_pre then collect_list(n.pre) end
      if has_post then
        if #state.items > before then state.space, state.space_glue, state.gaps, state.gap_width = ' ', nil, 0, 0 end
        collect_list(n.post)
      end
      state.code_break = nil
      state.space, state.space_glue, state.gaps, state.gap_width, state.font = space, glue, gaps, gap_width, f
    end
  end
end

return L
