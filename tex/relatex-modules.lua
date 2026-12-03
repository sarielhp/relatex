-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Collector modules: the construct code of a package or class lives in a
-- module of its own, tex/relatex-modules.json names it with the condition that loads it, and the kernel loads it
-- only when the document uses that package or class. The collector loads at begindocument/before, after every
-- package and the class: a package is loaded when \ver@NAME.sty is defined, a class when \ver@NAME.cls is. A slot is
-- a place in a kernel file where its modules load (the place their code had, so hook order is kept); a module of a
-- group loads only when no earlier module of its group did. Each load is the guarded hook class module:NAME: the crash
-- fallback switches a module off as it switches a hook off (\ltd@hookoff@module:NAME).
local M = {}

local manifest
local loaded_groups = {}

local function data()
  if manifest then return manifest end
  local path = kpse.find_file('relatex-modules.json', 'tex')
  local file = path and io.open(path, 'rb')
  if not file then
    manifest = { modules = {} }
    return manifest
  end
  local text = file:read('*a')
  file:close()
  manifest = utilities.json.tolua(text) or { modules = {} }
  return manifest
end

-- Defined and not \relax: \@ifpackageloaded and \@ifclassloaded leave \ver@NAME.EXT \relax when they ask about a
-- package or class that is not loaded (\csname makes it), and the kernel reads \relax as not loaded too.
local function defined(name) return token.is_defined(name) and token.create(name).cmdname ~= 'relax' end

-- Whether any name of the condition holds: a package, a class or a defined macro (a sentinel the package defines,
-- for a class that copies the package's code).
local function any(condition)
  if not condition then return false end
  for _, name in ipairs(condition.packages or {}) do if defined('ver@' .. name .. '.sty') then return true end end
  for _, name in ipairs(condition.classes or {}) do if defined('ver@' .. name .. '.cls') then return true end end
  for _, name in ipairs(condition.defined or {}) do if defined(name) then return true end end
  return false
end

local function wanted(entry)
  if entry.group and loaded_groups[entry.group] then return false end
  if any(entry.unless) then return false end
  return entry.always or any(entry.when)
end

M.loaded = {}

-- \ltd@modules{SLOT}: \RequirePackage each wanted module of the slot, in the manifest's order, under its hook class.
function M.load(slot)
  local atletter = luatexbase.registernumber('catcodetable@atletter')
  for _, entry in ipairs(data().modules) do
    if entry.slot == slot and wanted(entry) then
      if entry.group then loaded_groups[entry.group] = true end
      M.loaded[#M.loaded + 1] = entry.module or entry.lua
      if entry.lua then
        -- An area module of Lua only: installed now, with the kernel API (relatex.lua M.kernel_api).
        require(entry.lua).install(ltd, ltd.kernel_api)
      else
        tex.sprint(atletter, '\\ltd@ifhookon{module:' .. entry.module .. '}{\\RequirePackage{' .. entry.module .. '}}{}')
      end
    elseif entry.slot == slot and entry.module and not entry.group and not any(entry.unless) then
      -- A package loaded after the collector (\AtBeginDocument{\usepackage{soul}}) loads its module when it loads.
      for _, name in ipairs(entry.when and entry.when.packages or {}) do
        tex.sprint(atletter, '\\AddToHook{package/' .. name .. '/after}[relatex-modules]{\\ltd@ifhookon{module:'
          .. entry.module .. '}{\\RequirePackage{' .. entry.module .. '}}{}}')
      end
    end
  end
end

return M
