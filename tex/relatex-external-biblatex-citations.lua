-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Native biblatex citation evidence, without rewriting the PDF.
local M = require('relatex-external-citations')
M.profile('biblatex-command-hooks')

-- \blx@tempb is an etoolbox list: one <key>| item per cited key.
local function keys(text)
  local result = {}
  for key in text:gmatch('([^|]*)|') do result[#result + 1] = key end
  return table.concat(result, ',')
end

-- The citation calls open (depth), the key the citation loop prints now (its data loaded) and, per
-- \hyper@natlinkstart, whether it opened a citation link.
local depth, current, opened = 0, nil, {}

function M.biblatex_begin(raw, section)
  if raw ~= '' then
    M.begin(raw, section)
    depth = depth + 1
  end
end

function M.biblatex_sorted(raw)
  M.sorted(keys(raw))
end

function M.biblatex_key(key, number)
  current = {key=key, number=number}
end

-- \bibhyperref's target is <refsection>@<key>: a citation link, opened inside a citation call only. A
-- \bibhyperlink (<refsection>:<name>) or a link outside a call (a bibliography driver) is none.
function M.biblatex_link_begin(target)
  local key = target:match('^%d+@(.*)$')
  local link = key ~= nil and depth > 0
  if link then
    local number = current and current.key == key and current.number or nil
    M.link_begin(key, number, M.unprinted('biblatex label not probed', number))
  end
  opened[#opened + 1] = link
end

function M.biblatex_link_end()
  if table.remove(opened) then M.link_end() end
end

function M.biblatex_finish()
  M.finish_call()
  depth = math.max(depth - 1, 0)
  current = nil
end

function M.biblatex_entry(key, number)
  M.entry(key)
  M.anchor(key, number, M.unprinted('biblatex label not probed', number))
end

return M
