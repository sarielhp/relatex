-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- The titlesec module's Lua part (from relatex.lua): loaded by relatex-mod-titlesec.sty, which only a
-- document using titlesec loads. It reads the kernel's heading state through the kernel API (relatex.lua M.kernel_api).
local T = {}

function T.install(M, K)
  -- A titlesec run-in title is set in a box while its heading runs (\ttl@box) and unboxed in the next paragraph: its
  -- glyphs carry the run-in mark from the start (a kernel run-in title is marked where it is set, \ltd@runinwrap).
  -- The print tree's title entity of a titlesec run-in heading is open from on to off (a displayed one opened with
  -- its section, external_section).
  local titlesec_title = false
  function M.titlesec_runin_title(on)
    local skipped, pending = K.skipped_headings(), K.pending_runin()
    if M.flow and (not on or skipped == 0) then M.flow.runin_title(on) end
    if not M.tree then return end
    if on and skipped == 0 and pending and K.tree_sections[pending] then
      M.tree.open_title(pending, K.tree_sections[pending])
      titlesec_title = true
    elseif not on and titlesec_title then
      M.tree.close_title()
      titlesec_title = false
    end
  end
end

return T
