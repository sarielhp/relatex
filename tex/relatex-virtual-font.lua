-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- A virtual font's displacement of a glyph from the pen position TeX records (collectors that record where a glyph prints).
local M = {}
-- A virtual font's character is a small program; one that moves before setting its first real
-- character is drawn displaced from TeX's pen position (mathptmx's math italic f and p).
-- font.read_vf reads the .vf the backend uses; TFM fonts only, once per font. The collectors that record a glyph's
-- place (the glyph map, the table painter) add it, so a record says where the glyph prints (papers3/0615's ptmr8c *).
local virtual = {}
function M.offset(font_id, char)
  local chars = virtual[font_id]
  if chars == nil then
    local f = font.getfont(font_id) or {}
    local ok, vf = false, nil
    if f.name and (f.format == nil or f.format == 'unknown') and not f.filename then
      ok, vf = pcall(font.read_vf, f.name, f.size)
    end
    chars = ok and vf and vf.characters or false
    virtual[font_id] = chars
  end
  local commands = chars and chars[char] and chars[char].commands
  if not commands then return 0, 0 end
  local dx, dy = 0, 0
  for _, command in ipairs(commands) do
    local name = command[1]
    if name == 'char' or name == 'slot' or name == 'rule' or name == 'image' then break end
    if name == 'right' then dx = dx + command[2] elseif name == 'down' then dy = dy + command[2] end
  end
  return dx, dy
end

return M
