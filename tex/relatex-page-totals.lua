-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
local M = {}
local writer, shipouts, last_geom
local expected = '7979159e363fabfc2f9e9680313683de0207157c2d5f46145f18c03eaa6c78c3'
function M.start(emit, counter) writer, shipouts, last_geom = emit, counter, nil end
function M.supported()
 local path = kpse.find_file('totpages.sty')
 local file = path and io.open(path,'rb')
 if not file then return false end
 local bytes = file:read(262145); file:close()
 if not bytes or #bytes > 262144 then return false end
 local hash = sha2.digest256(bytes):gsub('.',function(c) return string.format('%02x',c:byte()) end)
 return hash == expected
end
function M.unsupported(source)
 writer('page',{type = 'total_unsupported', source = source or 'totpages-2.00-hyperref'})
end
function M.observe(total, cached, anchor, source)
 writer('page',{type = 'total', source = source or 'totpages-2.00-hyperref',
  package_sha256 = expected, label = 'TotPages', total = total, cached = cached,
  shipouts = shipouts(), anchor = anchor})
end
local function safe_dimen(name)
 local ok, v = pcall(function() return tex.dimen[name] end)
 if ok and type(v) == 'number' then return math.floor(v) end
 return nil
end
local function safe_skip(name)
 local ok, v = pcall(function() local s = tex.skip[name]; return s and s.width or nil end)
 if ok and type(v) == 'number' then return math.floor(v) end
 return nil
end
local function safe_rule_dimen(name)
 local v = safe_dimen(name)
 if v ~= nil then return v end
 if token and token.get_macro then
  local ok, raw = pcall(token.get_macro, name)
  if ok and type(raw) == 'string' and raw ~= '' then
   local ok_sp, sp = pcall(tex.sp, raw)
   if ok_sp and type(sp) == 'number' then return math.floor(sp) end
  end
 end
 return nil
end
local function safe_normal_size()
 local ok, v = pcall(function() local f = font.getfont(font.current()); return f and f.size or nil end)
 if ok and type(v) == 'number' and v > 0 then return math.floor(v) end
 return nil
end
-- Whether the columns of an eqnarray begin at \mathindent, by its definition or by the one a package saved and calls in its own
-- (hyperref's \H@eqnarray).
local function begins_at_mathindent(name, seen)
 if seen[name] then return false end
 seen[name] = true
 local ok, definition = pcall(token.get_macro, name)
 if not ok or type(definition) ~= 'string' then return false end
 if definition:find('\\tabskip%s*\\mathindent') then return true end
 for saved in definition:gmatch('\\([%a@]*eqnarray)%f[^%a@]') do
  if begins_at_mathindent(saved, seen) then return true end
 end
 return false
end
-- Where a class sets displays at the left: how far from the margin. amsmath's own displays follow its switch, and an eqnarray its
-- definition (fleqn.clo, iopart); amsart with fleqn has a \mathindent and an eqnarray in the middle.
local function display_indents(rec, fleqn)
 if fleqn == true then rec.display_indent_sp = safe_skip('@mathmargin') end
 if begins_at_mathindent('eqnarray', {}) then rec.eqnarray_indent_sp = safe_skip('mathindent') or safe_dimen('mathindent') end
end
function M.observe_geometry(two_column, two_side, leqno, tags_left, beamer, fleqn)
 if not writer then return end
 local rec = {type = 'geometry', source = 'latex-page-geometry'}
 local pw = safe_dimen('paperwidth')
 if not pw and type(tex.pagewidth) == 'number' and tex.pagewidth > 0 then pw = math.floor(tex.pagewidth) end
 local ph = safe_dimen('paperheight')
 if not ph and type(tex.pageheight) == 'number' and tex.pageheight > 0 then ph = math.floor(tex.pageheight) end
 rec.paper_width_sp = pw
 rec.paper_height_sp = ph
 rec.text_width_sp = safe_dimen('textwidth') or safe_dimen('hsize')
 rec.text_height_sp = safe_dimen('textheight') or safe_dimen('vsize')
 rec.column_width_sp = safe_dimen('columnwidth')
 rec.column_sep_sp = safe_dimen('columnsep')
 rec.odd_side_margin_sp = safe_dimen('oddsidemargin')
 rec.even_side_margin_sp = safe_dimen('evensidemargin')
 rec.top_margin_sp = safe_dimen('topmargin')
 rec.head_height_sp = safe_dimen('headheight')
 rec.head_sep_sp = safe_dimen('headsep')
 rec.foot_skip_sp = safe_dimen('footskip')
 rec.h_offset_sp = safe_dimen('hoffset')
 rec.v_offset_sp = safe_dimen('voffset')
 rec.par_indent_sp = safe_dimen('parindent')
 rec.par_skip_sp = safe_skip('parskip')
 rec.baseline_skip_sp = safe_skip('baselineskip')
 rec.top_skip_sp = safe_skip('topskip')
 rec.array_rule_width_sp = safe_dimen('arrayrulewidth')
 rec.double_rule_sep_sp = safe_dimen('doublerulesep')
 rec.tab_col_sep_sp = safe_dimen('tabcolsep')
 rec.fbox_rule_sp = safe_dimen('fboxrule')
 rec.fbox_sep_sp = safe_dimen('fboxsep')
 rec.head_rule_width_sp = safe_rule_dimen('headrulewidth')
 rec.foot_rule_width_sp = safe_rule_dimen('footrulewidth')
 rec.heavy_rule_width_sp = safe_dimen('heavyrulewidth')
 rec.light_rule_width_sp = safe_dimen('lightrulewidth')
 rec.cmidrule_width_sp = safe_dimen('cmidrulewidth')
 rec.normal_size_sp = safe_normal_size()
 if type(two_column) == 'boolean' then rec.two_column = two_column end
 if type(two_side) == 'boolean' then rec.two_side = two_side end
 if leqno == true or tags_left == true then
  rec.tags_left = true
 elseif leqno == false or tags_left == false then
  rec.tags_left = false
 end
 if type(beamer) == 'boolean' then rec.beamer = beamer end
 display_indents(rec, fleqn)
 last_geom = {text_width_sp = rec.text_width_sp, text_height_sp = rec.text_height_sp,
  two_column = rec.two_column}
 writer('page', rec)
end
function M.observe_geometry_delta(two_column)
 if not writer then return end
 local tw = safe_dimen('textwidth') or safe_dimen('hsize')
 local th = safe_dimen('textheight') or safe_dimen('vsize')
 local tc = nil
 if type(two_column) == 'boolean' then tc = two_column end
 if not last_geom then
  last_geom = {text_width_sp = tw, text_height_sp = th, two_column = tc}
  return
 end
 if tw == last_geom.text_width_sp and th == last_geom.text_height_sp and tc == last_geom.two_column then
  return
 end
 last_geom = {text_width_sp = tw, text_height_sp = th, two_column = tc}
 local p = shipouts and shipouts() or nil
 local rec = {type = 'geometry_delta', source = 'latex-page-geometry',
  page = (type(p) == 'number' and p > 0) and p or nil,
  text_width_sp = tw, text_height_sp = th}
 if tc ~= nil then rec.two_column = tc end
 writer('page', rec)
end
function M.finish() writer, shipouts, last_geom = nil, nil, nil end
return M
