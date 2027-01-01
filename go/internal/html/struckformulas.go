package html

// struckFormulaCSS draws the line through a formula among struck-out words (\sout{$x+1=1$}, slides/0029), through the middle of its box and in
// its colour. The browser's own line goes through letters: it leaves a formula out, or runs above it, and is made invisible.
const struckFormulaCSS = `[data-kind="math"][data-decoration="strike"] { text-decoration-color: transparent !important; }
[data-kind="math"][data-decoration="strike"] math { background: linear-gradient(currentColor, currentColor) 0 55% / 100% max(1px, .06em) no-repeat; -webkit-print-color-adjust: exact; print-color-adjust: exact; }
`
