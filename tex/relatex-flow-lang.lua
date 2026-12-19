-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Document language tracking and shipout audit extracted from relatex-flow.lua (kernel slimdown, Step 5).
-- Always loaded (tex/relatex-modules.json, slot lua).
local L = {}
local glyph = node.id('glyph')

function L.install(M)
  local F = M.flow
  if not F then return end
  local K = F.qed_api
  local owner_attr, slot_attr = K.owner_attr, K.slot_attr
  local language_attr = luatexbase.new_attribute('relatex.language')
  local language_ids, language_names, main_language = {}, {}, nil

  function F.language_sync(name)
    if name == '' then return end
    local id = language_ids[name]
    if not id then
      id = #language_names + 1
      language_ids[name], language_names[id] = id, name
    end
    tex.setattribute(language_attr, id)
  end

  function F.language_main(name, source, options, metadata)
    local emit = K.emit()
    if not emit then return end
    if source ~= 'none' then
      F.language_sync(name)
      main_language = language_ids[name]
    end
    emit('language', {type = 'document', source = source,
      language = source ~= 'none' and name or nil, class_options = options,
      metadata_language = metadata ~= '' and metadata or nil})
  end

  function F.audit_text_language(n, page)
    if n.id ~= glyph or not main_language then return end
    local language = node.has_attribute(n, language_attr)
    if not language or language == main_language then return end
    local id, slot = node.has_attribute(n, owner_attr), node.has_attribute(n, slot_attr)
    if not id or not slot then return end
    K.emit()('slot_fact', {type = 'text_language', page = page, owner = id, slot = slot, language = language_names[language]})
  end
end

return L
