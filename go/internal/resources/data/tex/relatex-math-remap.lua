-- This file is part of relatex (https://github.com/sarielhp/relatex).
-- SPDX-License-Identifier: LPPL-1.3c
-- It may be distributed and/or modified under the conditions of the LaTeX Project Public License, either
-- version 1.3c of this license or (at your option) any later version (https://www.latex-project.org/lppl.txt).
-- This work has the LPPL maintenance status "author-maintained"; its current maintainer is the relatex author.
-- Legacy math fonts beyond OML/OMS/OMX (MnSymbol, stmaryrd, ...) carry no Unicode: LuaMML
-- would write their raw slots. Each slot of such a family that a live math declaration
-- (\mathchardef, \delimiter) names gets that command's Unicode value from unicode-math's
-- table; a slot two commands give different values stays unmapped.
local M = {}

-- Classic names unicode-math defines as aliases rather than in its table.
local ALIASES = {
  {'circ', 0x2218}, {'leq', 0x2264}, {'le', 0x2264}, {'geq', 0x2265}, {'ge', 0x2265}, {'neq', 0x2260},
  {'ne', 0x2260}, {'to', 0x2192}, {'gets', 0x2190}, {'owns', 0x220B}, {'lnot', 0xAC}, {'land', 0x2227},
  {'lor', 0x2228}, {'diamond', 0x22C4}, {'mid', 0x2223}, {'parallel', 0x2225}, {'perp', 0x27C2},
  {'emptyset', 0x2205}, {'lbrace', 0x7B}, {'rbrace', 0x7D}, {'vert', 0x7C}, {'Vert', 0x2016},
  {'doteq', 0x2250}, {'lhd', 0x22B2}, {'rhd', 0x22B3}, {'unlhd', 0x22B4}, {'unrhd', 0x22B5},
  {'setminus', 0x2216}, {'colon', 0x3A}, {'cdotp', 0x22C5},
  -- \bullet is the glyph "bullet" (U+2022) its fonts name and the PDF's ToUnicode prints, in a foreign symbols family
  -- as in OMS (relatex-legacy-mappings): fourier's FMS fncsy read U+2219, the bullet operator (papers5/1370).
  {'bullet', 0x2022},
  -- \not is the symbols font's negation slash (slot "36), which unicode-math names \notaccent: in a foreign
  -- symbols font (fouriernc's fncsy) the raw slot read as the digit 6, so \ne printed "6=" (papers5/1370).
  {'not', 0x338},
  -- The capital Greek letters (txfonts and pxfonts set them in a font of their own).
  {'Gamma', 0x393}, {'Delta', 0x394}, {'Theta', 0x398}, {'Lambda', 0x39B}, {'Xi', 0x39E},
  {'Pi', 0x3A0}, {'Sigma', 0x3A3}, {'Upsilon', 0x3A5}, {'Phi', 0x3A6}, {'Psi', 0x3A8},
  {'Omega', 0x3A9},
  -- newtxmath sets its integrals in its own large-symbol fonts (LMX/ntxexx, U/ntxexa); unicode-math has no
  -- name for the sloped (sl) and upright (up) forms, which are the ordinary n-ary integrals.
  {'intslop', 0x222B}, {'iintslop', 0x222C}, {'iiintslop', 0x222D}, {'ointslop', 0x222E},
  {'oiintslop', 0x222F}, {'oiiintslop', 0x2230}, {'varointclockwiseslop', 0x2232},
  {'ointctrclockwiseslop', 0x2233}, {'sumintslop', 0x2A0B}, {'iiiintslop', 0x2A0C},
  {'fintslop', 0x2A0F}, {'sqintslop', 0x2A16},
  {'intupop', 0x222B}, {'iintupop', 0x222C}, {'iiintupop', 0x222D}, {'ointupop', 0x222E},
  {'oiintupop', 0x222F}, {'oiiintupop', 0x2230}, {'varointclockwiseupop', 0x2232},
  {'ointctrclockwiseupop', 0x2233}, {'sumintupop', 0x2A0B}, {'iiiintupop', 0x2A0C},
  {'fintupop', 0x2A0F}, {'sqintupop', 0x2A16},
  -- esint sets its integrals as \DeclareMathSymbol slots of its own font (esint10, family largesymbolsA):
  -- \iint and \int are macros around these ...op symbols, the glyphs the n-ary integrals unicode-math names.
  {'intop', 0x222B}, {'iintop', 0x222C}, {'iiintop', 0x222D}, {'iiiintop', 0x2A0C}, {'ointop', 0x222E},
  {'oiintop', 0x222F}, {'varoiintop', 0x222F}, {'ointctrclockwiseop', 0x2233}, {'ointclockwiseop', 0x2232},
  {'varointclockwiseop', 0x2232}, {'varointctrclockwiseop', 0x2233}, {'fintop', 0x2A0F},
  -- newtxmath's and txfonts' n-ary operators are \...op symbols that \sum, \prod, ... wrap in macros.
  {'sumop', 0x2211}, {'prodop', 0x220F}, {'coprodop', 0x2210}, {'bigcupop', 0x22C3}, {'bigcapop', 0x22C2},
  {'bigsqcupop', 0x2A06}, {'bigsqcapop', 0x2A05}, {'bigodotop', 0x2A00}, {'bigoplusop', 0x2A01},
  {'bigotimesop', 0x2A02}, {'biguplusop', 0x2A04}, {'bigcupdotop', 0x2A03}, {'bigwedgeop', 0x22C0},
  {'bigveeop', 0x22C1}, {'bigtimesop', 0x2A09},
  -- stmaryrd's slanted triangle relations (stmary10 "50.."53) and txfonts' \coloneqq (txsy slot 66, which mathtools
  -- builds from two characters instead): unicode-math names neither, so the slot would read as a letter.
  {'trianglelefteqslant', 0x22B4}, {'trianglerighteqslant', 0x22B5}, {'ntrianglelefteqslant', 0x22EC},
  {'ntrianglerighteqslant', 0x22ED}, {'coloneqq', 0x2254},
  -- amssymb's msam/msbm names that unicode-math's table lacks. The circle arrows are msam's glyphs
  -- "clockwise", "anticlockwise", gapped circles the PDF spells U+27F3, U+27F2 (texglyphlist).
  {'thicksim', 0x223C}, {'thickapprox', 0x2248}, {'backepsilon', 0x3F6}, {'blacklozenge', 0x29EB},
  {'blacksquare', 0x25A0}, {'centerdot', 0x22C5}, {'circlearrowleft', 0x27F2}, {'circlearrowright', 0x27F3},
  {'circledS', 0x24C8}, {'digamma', 0x3DD}, {'doteqdot', 0x2251}, {'eth', 0xF0}, {'lozenge', 0x25CA},
  {'nshortmid', 0x2224}, {'nshortparallel', 0x2226}, {'ntriangleleft', 0x22EA}, {'ntriangleright', 0x22EB},
  {'nsucceq', 0x22E1}, {'npreceq', 0x22E0}, {'shortmid', 0x2223}, {'shortparallel', 0x2225},
  {'smallfrown', 0x2322}, {'smallsetminus', 0x2216}, {'smallsmile', 0x2323}, {'square', 0x25A1},
  {'varkappa', 0x3F0}, {'varpropto', 0x221D},
  -- LaTeX's arrow shafts: \relbar is the minus sign as a relation, \Relbar the equals sign (their kernel
  -- definitions \mathrel{\smash-} and \mathrel=). mathabx declares them as glyphs of its own (matha "DD, "F9).
  {'relbar', 0x2212}, {'Relbar', 0x3D},
  -- mathabx's joined primes (matha "32 to "34): its ligature program sets \prime\prime as \second and so on
  -- (decision 149, relatex-prime-ligatures' MULTIPLE), the n-fold primes; unicode-math has no such names.
  {'second', 0x2033}, {'third', 0x2034}, {'fourth', 0x2057},
  -- stmaryrd's white square brackets (stmary10 "4A, "4B), which unicode-math names \lBrack, \rBrack.
  {'llbracket', 0x27E6}, {'rrbracket', 0x27E7},
  -- The lower-case Greek letters: unicode-math names the italic and upright forms (\mitalpha, \mupalpha), not
  -- the classic \alpha; stix declares them as OML-layout slots of its math italic font. \epsilon and \phi are
  -- the lunate epsilon and the straight phi of TeX, \varepsilon and \varphi the round ones.
  {'alpha', 0x3B1}, {'beta', 0x3B2}, {'gamma', 0x3B3}, {'delta', 0x3B4}, {'epsilon', 0x3F5}, {'zeta', 0x3B6},
  {'eta', 0x3B7}, {'theta', 0x3B8}, {'iota', 0x3B9}, {'kappa', 0x3BA}, {'lambda', 0x3BB}, {'mu', 0x3BC},
  {'nu', 0x3BD}, {'xi', 0x3BE}, {'pi', 0x3C0}, {'rho', 0x3C1}, {'sigma', 0x3C3}, {'tau', 0x3C4},
  {'upsilon', 0x3C5}, {'phi', 0x3D5}, {'chi', 0x3C7}, {'psi', 0x3C8}, {'omega', 0x3C9},
  {'varepsilon', 0x3B5}, {'vartheta', 0x3D1}, {'varpi', 0x3D6}, {'varrho', 0x3F1}, {'varsigma', 0x3C2},
  {'varphi', 0x3C6},
  -- MnSymbol's dots: \cdots is a \mathchardef alias for its own slot, \hdots (the centered ellipsis, \cdots on the same slot) and \udots
  -- (the ascending dots) have no entry in unicode-math's table, nor has the internal \@vdots under \vdots.
  {'cdots', 0x22EF}, {'hdots', 0x22EF}, {'udots', 0x22F0}, {'@vdots', 0x22EE},
  -- upgreek's upright small Greek letters (Euler roman or Symbol slots) have no unicode-math name.
  {'upalpha', 0x3B1}, {'upbeta', 0x3B2}, {'upgamma', 0x3B3}, {'updelta', 0x3B4}, {'upepsilon', 0x3B5},
  {'upzeta', 0x3B6}, {'upeta', 0x3B7}, {'uptheta', 0x3B8}, {'upiota', 0x3B9}, {'upkappa', 0x3BA},
  {'uplambda', 0x3BB}, {'upmu', 0x3BC}, {'upnu', 0x3BD}, {'upxi', 0x3BE}, {'upomicron', 0x3BF},
  {'uppi', 0x3C0}, {'uprho', 0x3C1}, {'upvarsigma', 0x3C2}, {'upsigma', 0x3C3}, {'uptau', 0x3C4},
  {'upupsilon', 0x3C5}, {'upphi', 0x3C6}, {'upchi', 0x3C7}, {'uppsi', 0x3C8}, {'upomega', 0x3C9}
}

-- The classic lower-case Greek letters set in a slanted font (a math italic family: stix's LS1 letters,
-- newtxmath's OML nxlmi) print italic, as LuaMML's own OML table reads cmmi: the mathematical italic
-- letters (U+1D6FC...), not the upright U+03B1... that MathML writes with mathvariant="normal" (papers/0007's
-- \epsilon is LibertineMathMI's italic glyph). An upright family (newtxmath's lettersA under \alphaup,
-- upgreek's fonts, slant 0) keeps the upright letters of ALIASES.
local ITALIC_GREEK = {
  alpha = 0x1D6FC, beta = 0x1D6FD, gamma = 0x1D6FE, delta = 0x1D6FF, epsilon = 0x1D716, zeta = 0x1D701,
  eta = 0x1D702, theta = 0x1D703, iota = 0x1D704, kappa = 0x1D705, lambda = 0x1D706, mu = 0x1D707,
  nu = 0x1D708, xi = 0x1D709, pi = 0x1D70B, rho = 0x1D70C, sigma = 0x1D70E, tau = 0x1D70F,
  upsilon = 0x1D710, phi = 0x1D719, chi = 0x1D712, psi = 0x1D713, omega = 0x1D714,
  varepsilon = 0x1D700, vartheta = 0x1D717, varpi = 0x1D71B, varrho = 0x1D71A, varsigma = 0x1D70D,
  varphi = 0x1D711
}

-- Fonts with one rho and one sigma glyph (Euler's zeur under mathastext's eulergreek: \let\mst@varrho=\mst@rho,
-- \let\mst@varsigma=\mst@sigma) name both commands on a slot. The glyph is the letter's own, not the variant
-- form: the variant's vote yields to the base letter's, whatever the slant.
local BASE_OF = {[0x3F1] = 0x3C1, [0x1D71A] = 0x1D70C, [0x3C2] = 0x3C3, [0x1D70D] = 0x1D70E}

-- True when the family's text font is slanted (its TFM slant parameter is positive).
local function slanted(family)
  local id = tex.getfontoffamily(family, 0)
  local data = id and id > 0 and font and font.getfont and font.getfont(id)
  return data and data.parameters and (data.parameters.slant or 0) > 0 or false
end

-- Operators MnSymbol offers in display and text sizes besides the big... ones.
local SIZED = {sum = true, prod = true, coprod = true, int = true}
-- amsmath keeps these operators' math characters as \sum@, \bigoplus@, ... and makes \sum a macro around them
-- (amsmath.sty: \let\bigoplus@\bigoplus): the named macro has no slot, so a foreign large-symbols font (fouriernc's
-- fourier-mex) read \bigoplus as its raw slot "4C, the letter L (papers5/1370).
local AMS_WRAPPED = {coprod = true, bigvee = true, bigwedge = true, biguplus = true, bigcap = true, bigcup = true,
  prod = true, sum = true, bigotimes = true, bigoplus = true, bigodot = true, bigsqcup = true}

-- The signs a command names that Unicode writes with the stroke U+0338 after them: amssymb's and stix's. A math font of another
-- layout than msbm's (AMSB_STRUCK) declares them on slots of its own.
local STRUCK_COMMANDS = {{'nleqslant', 0x2A7D}, {'ngeqslant', 0x2A7E}, {'nleqq', 0x2266}, {'ngeqq', 0x2267}, {'nsubseteqq', 0x2AC5}, {'nsupseteqq', 0x2AC6},
  {'nbumpeq', 0x224F}, {'nBumpeq', 0x224E}, {'nll', 0x226A}, {'ngg', 0x226B}, {'nsqsubset', 0x228F}, {'nsqsupset', 0x2290},
  {'ncongdot', 0x2A6D}, {'napproxeqq', 0x2A70}, {'neqsim', 0x2242}, {'neqslantless', 0x2A95}, {'neqslantgtr', 0x2A96}, {'nvarisinobar', 0x22F6},
  {'nvarniobar', 0x22FD}}

-- Names that give a slot its sign only where no other command has one (weak below): a package may declare such a name on the slot of another
-- sign (fdsymbol's \amalg is \smallcoprod), and two signs on one slot would take the sign from every command there.
local WEAK_ALIASES = {
  -- newtxmath's upright \partial read as an at sign, and its \bigcirc (also fourier's) as nothing: slot "0D is a control character.
  {'uppartial', 0x2202}, {'bigcirc', 0x25EF},
  -- amssymb's names of six signs unicode-math has under others, and of \hbar, which the math fonts declare on a slot of their own
  -- (newtxmath "7E of ntxsym, stix "60 of its letters): \hbar read as a backslash, a tilde or a quotation mark.
  {'hbar', 0x210F}, {'lvertneqq', 0x2268}, {'gvertneqq', 0x2269}, {'varsubsetneq', 0x228A}, {'varsupsetneq', 0x228B},
  {'varsubsetneqq', 0x2ACB}, {'varsupsetneqq', 0x2ACC}}

local cached
local function commands()
  if cached then return cached end
  local path = kpse.find_file('unicode-math-table.tex')
  local file = path and io.open(path, 'r')
  if not file then return {} end
  local found, weak = {}, {}
  for _, alias in ipairs(WEAK_ALIASES) do weak[#weak + 1] = {alias[1], alias[2], weak=true} end
  for _, alias in ipairs(ALIASES) do
    found[#found + 1] = alias
    -- fourier's Greek letters of the other shape, \otheralpha.
    if ITALIC_GREEK[alias[1]] or alias[2] >= 0x393 and alias[2] <= 0x3A9 and #alias[1] > 1 then
      weak[#weak + 1] = {'other' .. alias[1], alias[2], weak=true}
    end
  end
  for line in file:lines() do
    local code, name = line:match('^\\UnicodeMathSymbol{"(%x+)}{\\(%a+)%s*}')
    -- \cdotp is \cdot's glyph set as punctuation (MnSymbol declares both on one slot): the glyph
    -- is the dot operator, so the table's middle dot would only make the slot conflict.
    if code and name ~= 'cdotp' then
      found[#found + 1] = {name, tonumber(code, 16)}
      -- MnSymbol sets its operators in two sizes of its own font: \dbigoplus (display) and \tbigoplus (text)
      -- are \bigoplus, \dsum and \tsum are \sum.
      if AMS_WRAPPED[name] then found[#found + 1] = {name .. '@', tonumber(code, 16)} end
      -- newtxmath and stix set the integrals of a line in text from slots of their own, sloped and upright (\smallintsl, \smallointup).
      if name:match('int') then
        for _, form in ipairs({'sl', 'up'}) do
          weak[#weak + 1] = {'small' .. name .. form, tonumber(code, 16), weak=true}
          weak[#weak + 1] = {name .. form .. 'op', tonumber(code, 16), weak=true}
        end
      end
      if SIZED[name] then weak[#weak + 1] = {'small' .. name, tonumber(code, 16), weak=true} end
      if name:match('^big') or SIZED[name] then
        found[#found + 1] = {'d' .. name, tonumber(code, 16)}
        found[#found + 1] = {'t' .. name, tonumber(code, 16)}
      end
    end
  end
  file:close()
  table.move(weak, 1, #weak, #found + 1, found)
  cached = found
  return found
end

local function slots(name)
  local command = token.create(name)
  if command.cmdname == 'math_given' then
    local value = command.mode
    return {{value // 256 % 16, value % 256}}
  end
  if command.cmdname ~= 'call' then return {} end
  local hex = (token.get_macro(name) or ''):match('^\\delimiter%s*"(%x+)%s*$')
  if not hex then return {} end
  local value = tonumber(hex, 16)
  return {{value >> 20 & 15, value >> 12 & 255}, {value >> 8 & 15, value & 255}}
end

-- flexisym (loaded by breqn and by pslatex's math) turns LaTeX's * and \ast into the same macro,
-- "\@sym \ast \math_sym_Bin:Nn \mg@bin {03}": the character is active, so a typed * has no
-- mathcode slot, and \ast is a macro, so it has no math character either. The macro names the
-- family (\mg@bin expands to its number) and the slot of the math asterisk; nil when \ast is not
-- such a macro (a plain or stix \mathchardef, or no flexisym).
local function flexisym_asterisk()
  local command = token.create('ast')
  if not tostring(command.cmdname):match('_?call$') then return nil end
  local font, hex = (token.get_macro('ast') or ''):match('^\\@sym%s*\\ast%s*\\math_sym_%a+:Nn%s*\\mg@(%a+)%s*{(%x+)}')
  local family = font and token.get_macro('mg@' .. font)
  if not (family and family:match('^%x+$')) then return nil end
  return tonumber(family, 16), tonumber(hex, 16)
end

-- LuaMML reads Computer and Latin Modern math fonts (OML, OMS, OMX) itself. A family set in
-- another legacy font (MnSymbol replaces even the symbol families) needs its own slots.
-- cmbright's AMS fonts (cmbras10, cmbrbs10) are named like its Computer Modern layouts and are none.
local function foreign(family)
  local id = tex.getfontoffamily(family, 0)
  local name = id and id > 0 and tex.fontname(id)
  if name and name:match('^cmbr[ab]s%d') then return true end
  return name and not name:match('^cm') and not name:match('^lm') and not name:match('^eu[fs]') or false
end

-- Characters typed in math ('|' in \left| ... \right|) reach their slots through \mathcode
-- and \delcode; as delimiters '<' and '>' are angle brackets.
local function character_slots(add)
  for char = 33, 126 do
    local code = tex.getmathcode(char)
    -- Class 7 (letters, digits) takes the current family: its glyphs are the alphabet's own.
    -- A mathcode the format never set (class 0, family 0, the character's own slot: LuaTeX's initial value, as for ^
    -- and `) is no declaration: it is passed as such, and a command declared on that slot names its glyph instead.
    if type(code) == 'table' and code[1] ~= 8 and code[1] ~= 7 and code[2] and code[3] then
      add(code[2], code[3], char, code[1] == 0 and code[2] == 0 and code[3] == char)
    end
    local delimiter = tex.getdelcode(char)
    if type(delimiter) == 'table' and delimiter[1] and delimiter[1] >= 0 then
      local value = char == 60 and 0x27E8 or char == 62 and 0x27E9 or char
      -- \delcode 0 is the null delimiter (\left.), not the glyph in slot 0 of family 0.
      if delimiter[1] ~= 0 or delimiter[2] ~= 0 then add(delimiter[1], delimiter[2], value) end
      if delimiter[3] ~= 0 or delimiter[4] ~= 0 then add(delimiter[3], delimiter[4], value) end
    end
  end
end

-- A math accent (\DeclareMathAccent) is a robust command, "\protect \widehat  ", whose inner macro (named with a
-- trailing space) is the kernel's "\mathaccentV {widehat}3C2": family 3, slot "C2. MnSymbol sets \widehat and
-- \widetilde in its own large-symbols font ("C2, "C7), whose raw slots read as Â and Ç (papers6/1573). Only the wide
-- accents are read, and only on a slot nothing else settles: LuaMML spells a combining accent by its own table (U+0307
-- as "."), so newtx's \dot keeps its glyph's name ˙ (named_layouts) and txfonts' its slot (papers3/0777).
-- \vec is read too, but only where the slot's glyph is named the vector accent itself (U+20D7, which LuaMML spells →):
-- fourier's and eulervm's letters fonts (futmi, zeurm: virtual, glyph "vector" at "7E) read as the raw ~
-- (case 20261124-cov3-issue-fourier-vec).
-- Without amsmath the inner macro is the kernel's own "\mathaccent "017E\relax" (class, family, slot).
local WIDE_ACCENTS = {widehat = true, widetilde = true}
local NAMED_ACCENTS = {vec = true}
local function accent_slots(name)
  if not (WIDE_ACCENTS[name] or NAMED_ACCENTS[name]) then return {} end
  local command = token.create(name)
  if command.cmdname ~= 'call' then return {} end
  local inner = (token.get_macro(name) or ''):match('^\\protect%s*\\(%a+)%s*$')
  local accent = inner and token.get_macro(inner .. ' ') or ''
  local family, slot = accent:match('^\\mathaccentV%s*{%a+}(%x)(%x%x)')
  if not family then family, slot = accent:match('^\\mathaccent%s*"%x(%x)(%x%x)') end
  if family then return {{tonumber(family, 16), tonumber(slot, 16)}} end
  return {}
end

-- True when the glyph at a family's slot is named the character code (vector: U+20D7).
local function named_as(family, slot, code)
  local ok, glyph_names = pcall(require, 'relatex-glyph-names')
  local id = ok and tex.getfontoffamily(family, 0)
  if not (id and id > 0) then return false end
  local name, tfm = glyph_names.name(id, slot)
  return name ~= nil and glyph_names.unicode(name, tfm) == utf8.char(code)
end

-- The accents' slots that no command, typed character, fixed layout or reviewed glyph name settled. A font with a fixed
-- layout (mathabx: mathx's wide accents are Cork-named slots, "r" and "p", as its committed table and the native
-- reading spell them, papers2/0387) is read by that layout alone.
local function fixed_layout(family)
  local id = tex.getfontoffamily(family, 0)
  return id and id > 0 and M.font_layout(tex.fontname(id)) ~= nil or false
end
local function accent_layouts(maps)
  local found = {}
  for _, entry in ipairs(commands()) do
    for _, slot in ipairs(accent_slots(entry[1])) do
      local family, char = slot[1], slot[2]
      if foreign(family) and not fixed_layout(family) and not (maps[family] and maps[family][char] ~= nil)
        and (WIDE_ACCENTS[entry[1]] or named_as(family, char, entry[2])) then
        local key = family * 256 + char
        if found[key] == nil or found[key] == entry[2] then found[key] = entry[2] else found[key] = false end
      end
    end
  end
  for key, code in pairs(found) do
    if code then
      maps[key // 256] = maps[key // 256] or {}
      maps[key // 256][key % 256] = code
    end
  end
end

-- A typed character votes for its own code, though TeX's math may set it from another glyph: in a foreign symbols font
-- (fourier's FMS futsy, slot 0; stix's operators font) every typed minus read as a hyphen, "2-" (papers5/1370,
-- papers3/0549, papers6/0886). The slot's glyph decides, as the PDF reads it: a glyph named minus (or uni2212) is
-- U+2212; any other (a text font's hyphen) keeps the vote. stix's typed : and / (glyphs uni2236, uni2215) keep theirs:
-- the native reading spells them : and / as the formulas do (lane A2, 5d889672), as it spells MnSymbol's "ratio" :.
-- A typed " set from a T1 text font's slot 34 (newtxtext's math roman: $13.8"$) paints the closing double quotation
-- mark, named quotedblright, as the PDF reads it (papers2/0390).
local TYPED_GLYPHS = {
  [0x2D] = {minus = 0x2212, uni2212 = 0x2212},
  [0x22] = {quotedblright = 0x201D},
}
-- The name of the glyph at a family's slot (its text size), or nil.
local function glyph_name(family, slot)
  local ok, glyph_names = pcall(require, 'relatex-glyph-names')
  local id = ok and tex.getfontoffamily(family, 0)
  return id and id > 0 and glyph_names.name(id, slot) or nil
end

local function typed_glyph(family, slot, code)
  local names = TYPED_GLYPHS[code]
  local name = names and glyph_name(family, slot)
  return name and names[name] or nil
end

-- Twelve signs of msbm have commands that unicode-math has no name for, so no table told what they paint and they read as
-- the raw codes of their slots: \nsubseteqq as a quotation mark, \nleqq as a caron. Six are characters (the forms with a
-- stroke of another shape are the same signs), six are signs Unicode writes with the stroke U+0338 after them.
local AMSB_SIGNS = {[0x00] = 0x2268, [0x01] = 0x2269, [0x20] = 0x228A, [0x21] = 0x228B, [0x26] = 0x2ACB, [0x27] = 0x2ACC}
local AMSB_STRUCK = {[0x0A] = '\u{2A7D}\u{338}', [0x0B] = '\u{2A7E}\u{338}', [0x14] = '\u{2266}\u{338}',
  [0x15] = '\u{2267}\u{338}', [0x22] = '\u{2AC5}\u{338}', [0x23] = '\u{2AC6}\u{338}'}

-- The AMS symbol fonts (msam, msbm) have one fixed layout, which amssymb.sty names slot by slot.
-- A class may name a slot again for another command (mn2e declares \leqslant on msam "36 and lets
-- \le be it, so \le and \leqslant vote for two characters): the font's own glyph decides.
local ams_cached
local function ams_layout()
  if ams_cached then return ams_cached end
  ams_cached = {AMSa = {}, AMSb = {}}
  local path = kpse.find_file('amssymb.sty')
  local file = path and io.open(path, 'r')
  if not file then return ams_cached end
  local codes = {}
  for _, entry in ipairs(commands()) do
    if codes[entry[1]] == nil then codes[entry[1]] = entry[2] end
  end
  for line in file:lines() do
    local name, font, hex = line:match('^%s*\\DeclareMath%a+{\\(%a+)}%s*{\\%a+}{(AMS[ab])}{"(%x+)}')
    local code = name and codes[name]
    if code then
      local layout, slot = ams_cached[font], tonumber(hex, 16)
      if layout[slot] == nil then layout[slot] = code elseif layout[slot] ~= code then layout[slot] = false end
    end
  end
  file:close()
  for slot, code in pairs(AMSB_SIGNS) do ams_cached.AMSb[slot] = ams_cached.AMSb[slot] or code end
  return ams_cached
end

-- mathabx (matha, mathb, mathx) has one fixed layout, which mathabx.dcl names slot by slot. Other commands
-- share a slot: \backslash (a delimiter) and \setminus on matha "7A, \leqslant and \leq on "A4. Those votes
-- disagree, so the slot stayed unmapped and read as the raw letter "z" or the Latin-1 characters U+00A4 and
-- U+00A5 (partition, separator). The first command declared on a slot is the glyph's own name (\leq,
-- \setminus); the later ones are aliases and delimiter forms.
-- mathabx also declares typed characters on its own slots (\DeclareMathSymbol{+}{2}{matha}{"00}, ( on "70) and
-- its delimiters' large forms in mathx (\DeclareMathDelimiter{(}{matha}{"70}{mathx}{"00}). Its Type 1 programs
-- name every slot by the Cork (T1) encoding's names, whatever they paint (matha's + is "grave", ( "p"), so these
-- declarations are the only evidence of a slot's character: a typed character is itself, as TeX's math reads it
-- (- is the minus sign, * the math asterisk).
local TYPED_MATH = {['-'] = 0x2212, ['*'] = 0x2217}
local mathabx_cached
-- The slots whose sign is several characters, by font: { matha = { slot = text } }.
local mathabx_sequences = {matha = {}, mathb = {}, mathx = {}}
-- The command that names each slot first, by font.
local mathabx_commands = {matha = {}, mathb = {}, mathx = {}}
local function mathabx_declarations(line)
  local name, font, hex = line:match('^\\DeclareMathSymbol{\\?(%S-)}%s*{%d}{(math[abx])}{"(%x+)}')
  if name then return name, {{font, hex}} end
  local small_font, small, large_font, large
  name, small_font, small, large_font, large =
    line:match('^\\DeclareMathDelimiter{\\?(%S-)}%s*[{%d}]*%s*{(math[abx])}{"(%x+)}{(math[abx])}{"(%x+)}')
  if name then return name, {{small_font, small}, {large_font, large}} end
  -- The radical sign, in either of mathabx's two set-ups (\sqrt on matha "3F or mathx "60, large forms from "61).
  name, small_font, small, large_font, large =
    line:match('^%s*\\DeclareMathRadical{\\(%a+)}%s*{(math[abx])}{"(%x+)}{(math[abx])}{"(%x+)}')
  if name then return name, {{small_font, small}, {large_font, large}} end
  -- mathx's wide accents (\widehat "70, \widetilde "72, \widecheck "71; their larger sizes by the charlist): Cork-named
  -- glyphs, "p", "r", that read as those letters (papers2/0387: 85 and 162). Only an accent unicode-math names is read
  -- (accent: true); \widebar, \widearrow and \wideparen keep their slots.
  -- mathb's own dots and ring (\dot "39) likewise: \dot a was a with a 9 over it.
  name, font, hex = line:match('^\\DeclareMathAccent{\\(%a+)}%s*{%d}{(math[abx])}{"(%x+)}')
  if name then return name, {{font, hex}}, true end
end

-- A declared slot's larger sizes (the TFM's charlist: mathx's \int "B3 and its display size "BB, a delimiter's
-- \big ... \Bigg forms after "00) paint the same character; a slot mathabx.dcl declares itself keeps its own.
local function chain_successors(font_name, layout, declared)
  local path = font and font.read_tfm and kpse.find_file(font_name .. '10', 'tfm')
  if type(path) ~= 'string' or not path:match('%.tfm$') then return end
  local ok, metrics = pcall(function() return path and font.read_tfm(path, 655360) end)
  local characters = ok and type(metrics) == 'table' and metrics.characters
  if not characters then return end
  local found = {}
  for slot, code in pairs(layout) do
    local next_slot, steps = code and characters[slot] and characters[slot].next, 0
    while next_slot and not declared[next_slot] and steps < 16 do
      -- Two chains through one glyph with different characters leave it without one.
      if found[next_slot] == nil or found[next_slot] == code then found[next_slot] = code else found[next_slot] = false end
      next_slot, steps = characters[next_slot] and characters[next_slot].next, steps + 1
    end
  end
  for slot, code in pairs(found) do layout[slot] = code end
end

-- The package's other names of a declared command: \mathabx@aliases\notequiv\nequiv (or {\doteqdot\Doteq}), and a
-- macro that is the symbol with its limits (\def\int{\intop\nolimits}). { declared name => { other name, ... } }.
local function mathabx_aliases(lines)
  local others = {}
  local function add(first, other)
    others[first] = others[first] or {}
    table.insert(others[first], other)
  end
  for _, line in ipairs(lines) do
    local first, rest = line:match('^%s*\\mathabx@aliases\\(%a+)%s*(.*)$')
    if first then
      local group = rest:match('^{(.-)}')
      if group then
        for other in group:gmatch('\\(%a+)') do add(first, other) end
      else
        local other = rest:match('^\\(%a+)')
        if other then add(first, other) end
      end
    end
    local macro, symbol = line:match('^%s*\\def\\(%a+){\\(%a+)\\limits}')
    if not macro then macro, symbol = line:match('^%s*\\def\\(%a+){\\(%a+)\\nolimits}') end
    if macro then add(symbol, macro) end
  end
  return others
end

-- The hook pieces of \hookrightarrow and \hookleftarrow (mathb "E2, "E3): unicode-math names the joined
-- arrows, not the pieces, so they read U+FFFD. A piece reads as Computer Modern's hook slot does, by its
-- glyph name (arrowhookleft U+21AA, arrowhookright U+21A9 in tex/relatex-glyph-names.tsv). The mapsto bar
-- (\mapstochar, matha "DE) likewise: unicode-math does not name it, and it reads as cmsy's mapstochar slot
-- does, by its glyph name "mapsto" (U+21A6 in tex/relatex-glyph-names.tsv). The slash \not strikes through the relation
-- after it (\notsign, matha "7F, and the other design's \varnotsign, mathb "7F) reads as cmsy's negation slash does: read
-- U+FFFD, $c \not= 0$ said the opposite of the paper (papers5/1463).
local MATHABX_PIECES = {lhook = 0x21AA, rhook = 0x21A9, mapstochar = 0x21A6, notsign = 0x338, varnotsign = 0x338,
  -- \ocirc is \circledcirc here, not unicode-math's accent of that name; the accents of a mark of their own.
  ocirc = 0x229A, ring = 0x30A, dot = 0x2D9, ddot = 0xA8}

-- The signs neither unicode-math nor an alias names, judged by the painted glyph (relatex-symbol-glyphs.txt, tfm:mathabx/NAME):
-- one code, or the text of a sign Unicode writes with several (\nsubseteqq: ⫅ and the stroke).
local function mathabx_reviewed(name)
  local ok, glyph_names = pcall(require, 'relatex-glyph-names')
  local text = ok and glyph_names.scoped(name, 'mathabx')
  if not text then return nil end
  return utf8.len(text) == 1 and utf8.codepoint(text) or text
end

-- A declared name's character: its own, else the one character its package aliases agree on (\notequiv has no
-- unicode-math name, its alias \nequiv is U+2262; \doublecap's \Cap is U+22D2), else none.
local function mathabx_code(name, codes, others, table_codes)
  if MATHABX_PIECES[name] then return MATHABX_PIECES[name] end
  if codes[name] then return codes[name] end
  local found
  for _, other in ipairs(others[name] or {}) do
    local code = table_codes[other]
    if code and found and code ~= found then return nil end
    found = code or found
  end
  return found or mathabx_reviewed(name)
end

local function mathabx_layout()
  if mathabx_cached then return mathabx_cached end
  mathabx_cached = {matha = {}, mathb = {}, mathx = {}}
  local path = kpse.find_file('mathabx.dcl')
  local file = path and io.open(path, 'r')
  if not file then return mathabx_cached end
  local codes = {}
  for _, entry in ipairs(commands()) do
    if codes[entry[1]] == nil then codes[entry[1]] = entry[2] end
  end
  -- An alias reads by unicode-math's table alone, as the native checks read it (lib/relatex/mathabx_declarations.rb):
  -- \sqbullet's alias \centerdot (mathb "0D, a small black square) has no entry there, only this module's ALIASES.
  local table_codes = {}
  for index, entry in ipairs(commands()) do
    if index > #ALIASES and not entry.weak and table_codes[entry[1]] == nil then table_codes[entry[1]] = entry[2] end
  end
  local lines = {}
  for line in file:lines() do lines[#lines + 1] = line end
  file:close()
  local others = mathabx_aliases(lines)
  local seen = {matha = {}, mathb = {}, mathx = {}}
  for _, line in ipairs(lines) do
    local name, places, accent = mathabx_declarations(line)
    local code = name and (#name == 1 and not name:match('%a')) and (TYPED_MATH[name] or utf8.codepoint(name))
      or name and name:match('^%a+$') and mathabx_code(name, codes, others, table_codes)
    if accent and not code then places = nil end
    for _, place in ipairs(name and places or {}) do
      local font, slot = place[1], tonumber(place[2], 16)
      if not seen[font][slot] then
        seen[font][slot] = true
        mathabx_commands[font][slot] = name
        if type(code) == 'string' then mathabx_sequences[font][slot], code = code, false end
        mathabx_cached[font][slot] = code or false
      end
    end
  end
  for font_name, layout in pairs(mathabx_cached) do chain_successors(font_name, layout, seen[font_name]) end
  return mathabx_cached
end

-- Glyphs a font paints at a slot whatever command names it: newtxmath keeps the kernel's \star
-- (letters "3F, unicode-math's star operator), but its math italic fonts (ntxmi, ntxbmi) paint a
-- black star there, glyph "uni2605"; newpxmath's math italic fonts (zplmi, zplbmi, zplbbmi) paint
-- the same black star. Its \checkmark, \circledR and \maltese are \mathhexbox slots of
-- the AMSm font (ntxsym "D8, "F2, "FA: glyphs "check", "registered", "maltese"), no named symbol.
local NEWTX_MARKS = {[0xD8] = 0x2713, [0xF2] = 0xAE, [0xFA] = 0x2720}
local NEWTX_STAR = {[0x3F] = 0x2605}
-- latexsym's lasy fonts: the slots latexsym.sty declares (\Box "32, \Diamond "33, \lhd "01 ...). Read by their
-- ASCII codes they were digits and punctuation: \hfill $\Box$ ending a proof read "2" (papers2/0232).
local LASY = {[0x01] = 0x22B2, [0x02] = 0x22B4, [0x03] = 0x22B3, [0x04] = 0x22B5, [0x30] = 0x2127, [0x31] = 0x2A1D,
  [0x32] = 0x25A1, [0x33] = 0x25C7, [0x3B] = 0x2933, [0x3C] = 0x228F, [0x3D] = 0x2290}
-- esvect's vect fonts (vect5 to vect10) hold the pieces of \vv's arrow: the shaft ends (slots "20 and "23, \montraita
-- and \montraitd) and the heads \fldr chooses from ("11 to "18). Read by their ASCII codes the arrow was "#" and a caron.
local ESVECT = {[0x20] = 0x2212, [0x23] = 0x2212}
for slot = 0x11, 0x18 do ESVECT[slot] = 0x2192 end
local FONT_SLOTS = {ntxmi = NEWTX_STAR, ntxbmi = NEWTX_STAR, zplmi = NEWTX_STAR, zplbmi = NEWTX_STAR,
  zplbbmi = NEWTX_STAR, ntxsym = NEWTX_MARKS, ntxbsym = NEWTX_MARKS, lasy = LASY,
  lasyb = LASY, vect = ESVECT}

-- The font has msbm's layout: msbm itself, txfonts' and pxfonts' own (txsyb, pxbsyb) and cmbright's (cmbrbs).
local function ams_second(name)
  return name:match('^cmbrbs%d+$') or name:match('^msbm%d+$') or name:match('^[tp]xb?syb%d*$')
end

-- The signs of a fixed layout that Unicode writes with several characters, by slot, or nil.
function M.font_sequences(name)
  name = (name or ''):match('^%S*')
  if ams_second(name) then return AMSB_STRUCK end
  local font = name:match('^(math[abx])%d*$')
  if font then mathabx_layout() end
  return font and mathabx_sequences[font]
end

-- The command mathabx.dcl declares a slot of one of its fonts by, or nil: the fonts name no glyph.
function M.mathabx_command(name, slot)
  local font = (name or ''):match('^(math[abx])%d*%f[%s%z]')
  if font then mathabx_layout() end
  return font and mathabx_commands[font][slot]
end

-- The fixed layout of a font by its TFM name (design sizes alike: ntxmi7 is ntxmi), or nil.
function M.font_layout(name)
  -- tex.fontname spells a font loaded at another size "msam10 at 9.0pt".
  name = (name or ''):match('^%S*')
  return (name:match('^msam%d+$') or name:match('^cmbras%d+$')) and ams_layout().AMSa or ams_second(name) and ams_layout().AMSb
    or name:match('^math[abx]%d*$') and mathabx_layout()[name:match('^math[abx]')]
    or FONT_SLOTS[name:gsub('%d+$', '')]
end

-- A mathabx slot whose declared name has no Unicode character and that no alias or typed character
-- settled would print its raw code (a Latin-1 letter, a control character): it reads U+FFFD instead, which
-- the converter reports as math.unmapped_glyph.
local function mark_unknown_slots(maps, family, layout)
  for slot, code in pairs(layout or {}) do
    local map = maps[family]
    if code == false and not (map and map[slot]) then
      maps[family] = map or {}
      maps[family][slot] = 0xFFFD
    end
  end
end

local function font_layouts(maps, multi_maps)
  for family = 0, 15 do
    local id = tex.getfontoffamily(family, 0)
    local layout = id and id > 0 and M.font_layout(tex.fontname(id))
    for slot, code in pairs(layout or {}) do
      if code then
        maps[family] = maps[family] or {}
        maps[family][slot] = code
      end
    end
    local name = id and id > 0 and tex.fontname(id) or ''
    if name:match('^math[abx]%d') then mark_unknown_slots(maps, family, layout) end
    local sequences = id and id > 0 and M.font_sequences(name)
    if sequences and next(sequences) then multi_maps[family] = sequences end
  end
end

-- A virtual font's slot that sets one glyph of a font with a fixed layout paints that glyph, whatever command names the
-- slot: eulervm's symbols font zeusm10 sets \le and \ge ("14, "15) from msam10's slanted forms ("36 and "3E, ⩽ and ⩾),
-- which the \le vote read as ≤ (case 20261124-cov3-issue-eulervm-le). The slot reads as that font's layout does.
local function virtual_layouts(maps)
  local ok, glyph_names = pcall(require, 'relatex-glyph-names')
  if not (ok and glyph_names.base) then return end
  for family = 0, 15 do
    local id = tex.getfontoffamily(family, 0)
    if id and id > 0 and foreign(family) and not M.font_layout(tex.fontname(id)) then
      for slot = 0, 255 do
        local base_tfm, base_slot = glyph_names.base(id, slot)
        local layout = base_tfm and M.font_layout(base_tfm)
        local code = layout and layout[base_slot]
        if code then
          maps[family] = maps[family] or {}
          maps[family][slot] = code
        end
      end
    end
  end
end

-- Symbol fonts whose glyph names are reviewed by the painted glyph (relatex-symbol-glyphs.txt): txfonts'
-- and pxfonts' symbolsC and largesymbolsA (txsyc, pxbsyc, txexa ...), stmaryrd and wasysym. Their
-- commands unicode-math has no name for (\strictif, \lJoin, \Wr, \lambdabar, \medcirc) gave no vote, so
-- the slot read as its ASCII code ("J", "m", "o", ^^07); in text these glyphs already read by name.
-- Each entry names the first slot whose glyph name may settle a slot: stix's math fonts name the combining
-- accents and their wide variants (\widehat is letters "9A, glyph uni0302.s1) from slot "80 up, and the
-- letters below are the alphabets LuaMML maps itself. A name with a suffix (\overbrace's pieces uni23DE.l, .r, .x, .m)
-- names a piece of an extensible glyph, not the character: stix reads only a bare name or a size variant (.s1, .s2 ...).
-- newtx sets the same fonts through virtual fonts of its own (ntxsyc, ntxexa: newtxmath's and newtxsf's symbolsC and
-- largesymbolsA, whose \leadsto is a macro: slot "7B read "{", slides:0027), and newtxsf's \mathbb letters are named
-- glyphs (bbN, bbZ) of its math italic alphabet font ntxsfmia from "C1 up, which read as Latin-1 letters (Î for ℕ).
-- newtxmath's and newpxmath's own alphabet fonts (ntxmia, zplmia: \mathbb under vvarbb, uni211D at "D2 read Ò for ℝ,
-- books:0005) and their symbols fonts (ntxsy, zplsy: the accents above "80, \vec's glyph "vec" at "AE read ®, books:0006,
-- \dot's "dotacc" at "A4 read ¤, papers5:1237) are named the same way.
local NAMED_FONTS = {{'^n?[tp]xb?syc$', 0}, {'^zplb?syc$', 0}, {'^n?[tp]xb?exa$', 0}, {'^zplb?exa$', 0},
  {'^ntxsfb?mia$', 0x80}, {'^stmary%d+$', 0},
  {'^txb?mia$', 0x100},
  {'^ntxb?mia$', 0x80}, {'^zplb?mia$', 0x80}, {'^ntxb?sy%d*$', 0x80, '^[^.]*$', '%.s%d+$', 0x21}, {'^zplb?sy%d*$', 0x80, '^[^.]*$', '%.s%d+$', 0x21},
  {'^wasy%a*%d+$', 0},
  -- MnSymbol's symbol families (MnSymbolA..F): \emptyset, \varnothing and \diameter share one MnSyC slot, whose commands vote for
  -- two characters; the glyph (uni2205) is the empty set the PDF prints (papers2/0480).
  {'^MnSymbol%a%d+$', 0},
  -- stix sets symbols at slots below "80 of its alphabet fonts too (\vdots at "34 and \setminus at "30 of the script and fraktur
  -- fonts, papers2/0414): such a slot reads by its glyph's name when the name is no letter of an alphabet (low).
  -- STIX Two (stix2.sty: stix2-mathit, stix2-mathrm-bold ...) has the same layout and glyph names: its \hat (letters "82,
  -- glyph uni0302) read as the raw control U+0082 (case 20261124-cov3-issue-stix2-hat).
  {'^stix2?%-math%a*%-?%a*$', 0x80, '^[^.]*$', '%.s%d+$', 0x21},
  -- libertinust1math has stix's layout and glyph names: its accents read U+FFFD, \bullet Ö and \vdots 4.
  {'^libertinust1%-mathsym%-?%a*$', 0x80, '^[^.]*$', '%.s%l*%d+$', 0x0E},
  {'^libertinust1%-math%a*%-?%a*$', 0x80, '^[^.]*$', '%.s%l*%d+$', 0x21},
  -- mathdesign's own amssymb fonts (mdbchrma, mdugmrmb): \yen, \checkmark, \circledR and \maltese read as Latin-1 letters.
  {'^md%a+m[ab]$', 0x80, '^[^.]*$', '%.s%d+$', 0x21},
  -- The virtual fonts of eulervm (zeusm, zeurm, zeuex) and the OMS fonts of fourier, fouriernc and the psnfss layout (futsy, fncsy,
  -- zplmr7y): commands whose names differ share the slots of cmsy (\| and \parallel, \perp and \bot), and \surd and eulervm's
  -- \mapstochar are no named symbols: ‖ read "k", ⊥ a question mark, √ "p" and ↦ "7→".
  {'^zeu[srb]?[mb]%d+$', 0x80, '^[^.]*$', '%.s%d+$', 0x21}, {'^zeuex%d*$', 0x80, '^[^.]*$', '%.s%d+$', 0x21},
  {'^f[un][tc]sy%a?%d*$', 0x80, '^[^.]*$', '%.s%d+$', 0x21}, {'^%a+7y$', 0x80, '^[^.]*$', '%.s%d+$', 0x21}}

-- newtxmath's \vmathbb digits (bbzero ... bbnine, lettersA slots 43-52 of ntxmia) lie below the first named slot and read
-- as their ASCII codes (\vmathbb{1} read ",", papers3/0639); the glyph names of those slots settle them.
-- txfonts' own (txmia) has the upright Greek letters at 11 to 39 (\alphaup) and \varg, \vary, \varv, \varw at 49 to 52.
local LOW_SLOTS = {{'^ntxb?mia$', 43, 52}, {'^txb?mia$', 11, 52}}

local function low_slots(name)
  name = (name or ''):match('^%S*')
  for _, entry in ipairs(LOW_SLOTS) do
    if name:match(entry[1]) then return entry[2], entry[3] end
  end
  return math.huge, -1
end

-- The first slot of the font's glyph names that settle a slot, or nil for a font whose names are not reviewed.
local function named_font(name)
  name = (name or ''):match('^%S*')
  for _, entry in ipairs(NAMED_FONTS) do
    if name:match(entry[1]) then return entry[2], entry[3], entry[4], entry[5] end
  end
  return nil
end

-- LuaMML spells a math accent's combining mark by its own table, and U+0307 there is a period: stix's \dot (letters "86,
-- glyph uni0307) read "." (papers3/0549). The dot accent reads ˙, as txfonts' (papers3/0777) and newtx's dotacc do.
-- \bigcirc's glyph is named circlecopyrt, a combining circle (U+20DD); the operator is ◯, as cmsy's reads.
local SPACING_ACCENTS = {[0x307] = 0x2D9, [0x20DD] = 0x25EF}

-- A slot of such a font that no command or typed character settles (no vote, or votes that differ)
-- reads as the one character its glyph's reviewed name stands for. A name that stands for none reads U+FFFD (below);
-- one for several characters leaves the slot as it was.
-- A character that is no letter or digit of an alphabet: the ASCII and Latin letters and digits, the Greek letters, the letterlike
-- symbols, the mathematical alphanumerics and the private use area (stix's calligraphic letters) are the alphabets.
local function symbolic(code)
  return not (code < 0x80 and utf8.char(code):match('%w')) and not (code >= 0xC0 and code <= 0x24F)
    and not (code >= 0x370 and code <= 0x3FF) and not (code >= 0x2100 and code <= 0x214F)
    and not (code >= 0x1D400 and code <= 0x1D7FF) and not (code >= 0xE000 and code <= 0xF8FF)
end

-- A sign Unicode writes with several characters: a relation and its stroke (txsyc's nlessmuch: ≪̸), or two signs its font paints
-- as one (txsyc's squareright: □→). LuaMML's register_family takes single code points, so these are applied to the converted tree.
local function sign_sequence(text)
  if utf8.len(text) < 2 then return false end
  for _, code in utf8.codes(text) do
    if not symbolic(code) then return false end
  end
  return true
end

-- cmsy's double bar, bardbl, is one glyph for \| and for \parallel, and reads ‖ (U+2016), as in Computer Modern. The glyph list has ∥, "parallel
-- to", for that name: so read every norm of mathpazo and eulervm (books/0007), and those of bm's bold symbols, whose slots no command names.
-- A font with a sign of its own for \parallel names it otherwise (parallel, uni2225).
local NAMED_SIGNS = {bardbl = 0x2016}

local function named_layouts(maps, multi_maps)
  local ok, glyph_names = pcall(require, 'relatex-glyph-names')
  if not ok then return end
  for family = 0, 15 do
    local id = tex.getfontoffamily(family, 0)
    local first, bare, sized, low = nil, nil, nil, nil
    if id and id > 0 then first, bare, sized, low = named_font(tex.fontname(id)) end
    if first then
      local map, multi = maps[family] or {}, multi_maps[family] or {}
      -- stix reads from its low slot (NAMED_FONTS), newtxmath's \vmathbb digits from LOW_SLOTS.
      local start = low or first
      local low_first, low_last = low_slots(tex.fontname(id))
      for slot = math.min(start, low_first), 255 do
        if not map[slot] and (slot >= start or slot <= low_last) then
          local name, tfm = glyph_names.name(id, slot)
          local plain = not bare or (name and (name:match(bare) or name:match(sized)))
          local text = name and plain and glyph_names.unicode(name, tfm)
          local in_range = text and (slot >= first or slot <= low_last or symbolic(utf8.codepoint(text)))
          if in_range and utf8.len(text) == 1 then
            local code = utf8.codepoint(text)
            map[slot] = NAMED_SIGNS[name] or SPACING_ACCENTS[code] or code
          elseif in_range and sign_sequence(text) then
            multi[slot] = text
          -- A glyph whose name stands for no character (stmaryrd's \moo, the \mapsfrom and \Mapsto bar pieces, a
          -- reviewed none) has none: U+FFFD, which the converter declares as math.unmapped_glyph, never its slot's
          -- ASCII code (^^0e, "[", "Z"). stix's names below "80 and its pieces keep LuaMML's own reading.
          elseif slot >= first and name and name ~= '.notdef' and not bare and not text then map[slot] = 0xFFFD end
        end
      end
      if next(map) then maps[family] = map end
      if next(multi) then multi_maps[family] = multi end
    end
  end
end

-- The slots of STRUCK_COMMANDS that no other command, typed character or glyph name gives a sign; none where two of them differ.
local function struck_layouts(maps, multi_maps)
  local found, order = {}, {}
  for _, entry in ipairs(STRUCK_COMMANDS) do
    for _, slot in ipairs(slots(entry[1])) do
      local family, char = slot[1], slot[2]
      local settled = maps[family] and maps[family][char]
      if foreign(family) and (not settled or settled == 0xFFFD) then
        local key = family * 256 + char
        if found[key] == nil then
          found[key] = entry[2]
          order[#order + 1] = key
        elseif found[key] ~= entry[2] then found[key] = false end
      end
    end
  end
  for _, key in ipairs(order) do
    if found[key] then
      local family, signs = key // 256, {}
      for place, text in pairs(multi_maps[family] or {}) do signs[place] = text end
      signs[key % 256] = signs[key % 256] or utf8.char(found[key], 0x338)
      multi_maps[family] = signs
    end
  end
end

-- Every slot this module has given each family (LuaMML keeps a slot's value until it is set again, so a
-- slot a later install leaves out still reads as before), and the fonts (text, script, scriptscript)
-- the family held at the last install.
local registered, registrar = {}, nil

-- The character this module gave a family's slot, or nil.
function M.slot_code(family, slot)
  local entry = registered[family]
  return entry and entry.mapping[slot] or nil
end

-- Slots a conversion must read as the math asterisk even though a later binding withdraws the
-- value this module gave them. relatex-external-math re-binds every declared family from its
-- encoding on each formula (M.family), and an OMS symbols family the kernel does not call
-- \symsymbols gets no \ast entry there: the slot falls back to its raw ASCII code (papers3/0757
-- with flexisym, $C^*$ read "*").
local asterisks = {}

local function family_fonts(family)
  return {tex.getfontoffamily(family, 0) or 0, tex.getfontoffamily(family, 1) or 0,
    tex.getfontoffamily(family, 2) or 0}
end

local function same_fonts(left, right)
  return left[1] == right[1] and left[2] == right[2] and left[3] == right[3]
end

-- A family's fonts change with the math version: \boldsymbol (amsbsy) opens `\mathversion{bold}` inside its
-- own hbox, the bold fonts get installed there, and the group's end brings the normal fonts back without a
-- size change to install them again. Every set of fonts an install saw for the family is a set the family's
-- map was built for (the map only grows), so the normal fonts keep reading through it.
local function fonts_key(fonts)
  return fonts[1] .. ',' .. fonts[2] .. ',' .. fonts[3]
end

local function remember_fonts(entry)
  entry.known = entry.known or {}
  entry.known[fonts_key(entry.fonts)] = true
end

-- url.sty sets a URL (\url, \path, \doi) in math as `$\fam\z@ \textfont\z@\font ...$`: family 0
-- then holds the URL's text font (cm-super's typewriter SFTT0800 in papers2/0414), while its
-- characters keep their own slots in family 0. LuaMML's remap is keyed by family, so under stix
-- the operators font's slots (\pm "2C, \mp "2D, ( "2E, ) "2F) turned 10.1007/s00453-019 into
-- 10(1007)s00453∓019. A family whose fonts are not those its map was built for reads its slots
-- plainly while convert runs, and gets its map back afterwards.
local function apply_multi(tree, plain_families)
  if type(tree) ~= 'table' then return end
  local nodes = tree[':nodes']
  local first = nodes and nodes[1]
  local fam = first and first.fam
  local char = first and first.char
  if fam and char and not plain_families[fam] then
    local entry = registered[fam]
    local text = entry and entry.multi and entry.multi[char]
    if text then
      tree[1] = text
      if tree[0] == 'mn' or (tree[0] == 'mi' and symbolic(utf8.codepoint(text))) then
        tree[0] = 'mo'
        tree.mathvariant = nil
      end
      if tree[':actual'] then tree[':actual'] = text end
    end
  end
  for _, child in ipairs(tree) do apply_multi(child, plain_families) end
end

function M.with_family_fonts(convert)
  local detached, plain_families = {}, {}
  for family, entry in pairs(registered) do
    local current = family_fonts(family)
    if not same_fonts(current, entry.fonts) and not (entry.known and entry.known[fonts_key(current)]) then
      local plain = {}
      for char in pairs(entry.mapping) do plain[char] = char end
      registrar.register_family(family, plain)
      detached[#detached + 1] = family
      plain_families[family] = true
    end
  end
  -- The family binding above runs before this call (relatex-external-math: M.family in the
  -- callback): set the math asterisk again, still before the conversion, unless the family
  -- holds another font and reads its slots plainly.
  for _, entry in ipairs(asterisks) do
    if not plain_families[entry.family] then
      registrar.register_family(entry.family, {[entry.slot] = 0x2217})
    end
  end
  local result = table.pack(pcall(convert))
  for _, family in ipairs(detached) do registrar.register_family(family, registered[family].mapping) end
  if not result[1] then error(result[2], 0) end
  apply_multi(result[2], plain_families)
  return table.unpack(result, 2, result.n)
end

-- Gives a family back the slots this module has given it, after a binding from its declaration re-registered the
-- legacy table over them (relatex-external-math, M.family).
function M.reapply(family)
  local entry = registered[family]
  if entry and registrar and next(entry.mapping) then registrar.register_family(family, entry.mapping) end
end

-- The slots commands have voted on, by family * 256 + slot.
local function voted(maps)
  local found = {}
  for family, map in pairs(maps) do
    for char in pairs(map) do found[family * 256 + char] = true end
  end
  return found
end

function M.install()
  local ok, convert = pcall(require, 'luamml-convert')
  if not ok then return end
  registrar = convert
  for family, entry in pairs(registered) do
    entry.fonts = family_fonts(family)
    remember_fonts(entry)
  end
  local maps, multi_maps = {}, {}
  local function add(family, char, code)
    if not foreign(family) then return end
    local map = maps[family] or {}
    maps[family] = map
    if map[char] == nil then map[char] = code
    elseif BASE_OF[map[char]] == code then map[char] = code
    elseif map[char] ~= code and BASE_OF[code] ~= map[char] then map[char] = false end
  end
  -- The weak names stand last: they vote where no other command has.
  local settled
  for _, entry in ipairs(commands()) do
    if entry.weak and not settled then settled = voted(maps) end
    for _, slot in ipairs(slots(entry[1])) do
      local italic = ITALIC_GREEK[entry[1]:gsub('^other', '')]
      if not (entry.weak and settled[slot[1] * 256 + slot[2]]) then
        add(slot[1], slot[2], italic and slanted(slot[1]) and italic or entry[2])
      end
    end
  end
  -- \mapstochar is the symbols font's mapsto bar (slot "37), which unicode-math does not name: in a foreign symbols
  -- font (fourier's FMS futsy) the raw slot read as the digit 7 in every \mapsto, "7→" (papers5/1370). A bar whose
  -- glyph is named "mapstochar" (txfonts' txsys: "uni21A6.endl", the left end of its arrow, papers/0097) is ↦, as OMS reads it, which composes with its arrow into one ↦ (relatex-math-arrows)
  -- as the native reading composes the two glyphs (NativeArrows). Another font's bar stays a piece
  -- without a character here (decision 105); mathabx's bar is named by its layout (MATHABX_PIECES above).
  for _, slot in ipairs(slots('mapstochar')) do
    local name = glyph_name(slot[1], slot[2])
    if name == 'mapstochar' or name == 'uni21A6.endl' then add(slot[1], slot[2], 0x21A6) end
  end
  -- A typed character prints its slot's glyph: it settles commands sharing that glyph (\vert, \mid).
  local typed, initial = {}, {}
  character_slots(function(family, char, code, unset)
    if not foreign(family) then return end
    local key = family * 256 + char
    -- A mathcode the format never set is no declaration: a declared vote replaces it (stix declares `#` on its
    -- operators font's "7D, the initial slot of `}`, whose vote made the slot read "}" for every \#, papers3/0549).
    if unset and initial[key] == false then return end
    if not unset and initial[key] then typed[key], initial[key] = nil, nil end
    if typed[key] == nil then typed[key] = code elseif typed[key] ~= code then typed[key] = false end
    initial[key] = (unset and initial[key] ~= false) or false
  end)
  -- LaTeX's * in math is the math asterisk: plain and LaTeX give it \ast's slot
  -- (\mathcode`*="2203), and a family may declare `*` and \ast on one slot (stix.sty:239-240).
  -- Its own vote (U+002A) must not turn the command's U+2217 back into "*" (papers2/0414).
  local ast = {}
  for _, slot in ipairs(slots('ast')) do ast[slot[1] * 256 + slot[2]] = true end
  -- flexisym (papers3/0757, pslatex) declares the symbols as macros: `*` is active and \ast reads
  -- "\@sym \ast \math_sym_Bin:Nn \mg@bin {03}", so neither a command nor a typed character votes
  -- for the slot and LuaMML writes the font's own (ASCII) asterisk. The declaration names the
  -- family (\mg@bin -> its number) and slot of the math asterisk.
  local flexisym_family, flexisym_slot = flexisym_asterisk()
  asterisks = {}
  if flexisym_family and foreign(flexisym_family) then
    ast[flexisym_family * 256 + flexisym_slot] = true
    asterisks[1] = {family = flexisym_family, slot = flexisym_slot}
  end
  for key, code in pairs(typed) do
    local family = key // 256
    local mapped = maps[family] and maps[family][key % 256]
    maps[family] = maps[family] or {}
    local glyph = code and typed_glyph(family, key % 256, code)
    if glyph then
      maps[family][key % 256] = glyph
    elseif code == 0x2A and (mapped == 0x2217 or (mapped == nil and ast[key])) then
      maps[family][key % 256] = 0x2217
    elseif initial[key] and mapped then
      -- stix declares \lbrace and \rbrace on its operators font's "5E and "60, the initial slots of ^ and `, which read
      -- as those two characters in every formula (papers3:0549, a heading's \{\nabla P^N\}_{N=1}^\infty).
      maps[family][key % 256] = mapped
    else
      maps[family][key % 256] = code
    end
  end
  if flexisym_family and foreign(flexisym_family) then
    maps[flexisym_family] = maps[flexisym_family] or {}
    maps[flexisym_family][flexisym_slot] = 0x2217
  end
  font_layouts(maps, multi_maps)
  virtual_layouts(maps)
  named_layouts(maps, multi_maps)
  struck_layouts(maps, multi_maps)
  accent_layouts(maps)
  for family, map in pairs(maps) do
    local mapping = {}
    for char, code in pairs(map) do
      if code then mapping[char] = code end
    end
    convert.register_family(family, mapping)
    local entry = registered[family] or {mapping = {}, multi = {}}
    entry.multi = entry.multi or {}
    for char, code in pairs(mapping) do entry.mapping[char] = code end
    entry.fonts = family_fonts(family)
    remember_fonts(entry)
    registered[family] = entry
  end
  for family, multi in pairs(multi_maps) do
    local entry = registered[family] or {mapping = {}, multi = {}}
    entry.multi = entry.multi or {}
    for char, text in pairs(multi) do entry.multi[char] = text end
    entry.fonts = entry.fonts or family_fonts(family)
    remember_fonts(entry)
    registered[family] = entry
  end
end

-- LaTeX loads math fonts at the start of the first formula and again whenever a size change
-- (\footnotesize, \scriptsize, \textsuperscript) selects other sizes (\check@mathfonts): each
-- time the families are registered anew, before any formula is converted.
local installed
-- url.sty sets a URL's characters (`.`, `/`, `-`, ...) as family-0 slots of their own codes in a group and
-- only then opens the math (\Url@MathSetup): a first URL loads the math fonts with those mathcodes in
-- force, and their typed votes ("2E is '.', "2C is ',') overrode stix's operators (( "2E, \pm "2C), so
-- every later formula read $(x-y)$ as `. x * y /` (the size kept its signature, so nothing reinstalled).
-- No family is registered inside a URL (it reads family 0 plainly anyway); the first formula after it does.
local function inside_url()
  return token.is_defined('Url@String')
end
M.inside_url = inside_url

function M.install_once()
  if inside_url() then return end
  -- The families are registered anew only when a size change selects other fonts (the scan of the
  -- table costs milliseconds and a long paper changes size a thousand times).
  local signature = {}
  for family = 0, 15 do
    for size = 0, 2 do signature[#signature + 1] = tex.getfontoffamily(family, size) or 0 end
  end
  signature = table.concat(signature, ",")
  if signature == installed then return end
  installed = signature
  M.install()
end
return M
