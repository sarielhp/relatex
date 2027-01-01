-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- The notes of a page that are set run-in (footmisc's and manyfoot's option para): each is typeset as a line box of its own, and when the
-- page is made one paragraph is set of all these lines. Its words are those of the notes, so it is read once for each note, as the
-- paragraph an ordinary note is, and only what belongs to no note is read as the page's.
local N = {}

function N.install(M)
  local flow = M.flow
  if not flow then return end -- a build that records no words
  local boxed = false

  -- The notes whose line boxes stand in the lines of the paragraph, in its order: {entity, box}. A vertical box in a line is a small
  -- page: its notes stand at its own foot.
  local function notes_of(head, found)
    for n in node.traverse(head) do
      if n.id == node.id('hlist') then notes_of(n.head, found) end
      local context = n.id == node.id('glyph') and flow.context_of(n)
      if context and context.role == 'footnote' and context.group ~= 'paragraph' then
        local note = found.of[context.entity]
        if not note then
          note = {entity = context.entity}
          found[#found + 1], found.of[context.entity] = note, note
        end
        if context.group == 'hbox' then note.box = note.box or context.box end
      end
    end
    return found
  end

  local capture = flow.capture
  function flow.capture(head, group, entity, role, ...)
    boxed = boxed or group == 'hbox' and role == 'footnote'
    if group ~= 'paragraph' or not (boxed and M.notes) or M.notes.in_body() then return capture(head, group, entity, role, ...) end
    local found = notes_of(head, {of = {}})
    for _, note in ipairs(found) do
      -- A space has no owner: it is read with the words around it.
      flow.run_in = function(prior, n)
        if prior then return prior.role ~= 'footnote' or prior.entity ~= note.entity end
        return n.id == node.id('glyph') or n.id == node.id('rule')
      end
      capture(head, group, note.entity, 'footnote', note.box)
    end
    -- The text of a note is no text of this paragraph, also where it stands in a small page of it.
    flow.run_in = function(prior) if prior and prior.role == 'footnote' then return true end end
    capture(head, group, entity, role, ...)
    flow.run_in = nil
  end
end

return N
