package html

// linkedFormulaCSS underlines a formula in a link (\href{…}{…$N+O(N)$…}) as a whole, below its lowest sign. The browser's own line goes under
// letters: it left the formula out but for the signs a line may break at, and a ≤ with a line under it is another sign (books/0008).
const linkedFormulaCSS = `a[data-kind="math"]:not([data-decoration]) { text-decoration: none; }
a[data-kind="math"]:not([data-decoration]) math { padding-bottom: .25em; margin-bottom: -.25em; background: linear-gradient(currentColor, currentColor) 0 100% / 100% 1px no-repeat; }
@media print { a[data-kind="math"]:not([data-decoration]) math { background: none; } }
`
