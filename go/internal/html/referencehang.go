package html

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

const maxHangMilliEm = 2500

// referenceHangCSS emits hanging-indent rules for unlabelled bibliography entries that were
// printed with a hanging indent (papersource/referencehang.go), grouped by size and capped at 2.5em.
func referenceHangCSS(doc *paperdoc.Document) string {
	if doc == nil {
		return ""
	}
	byHang := map[int64][]string{}
	for id, node := range doc.Nodes {
		if node == nil || node.Type != "paragraph" || node.HangMilliEm == nil || *node.HangMilliEm <= 0 {
			continue
		}
		selector := cssIDSelector(id)
		if selector == "" {
			continue
		}
		value := min(*node.HangMilliEm, maxHangMilliEm)
		byHang[value] = append(byHang[value], selector)
	}
	if len(byHang) == 0 {
		return ""
	}
	sizes := make([]int64, 0, len(byHang))
	for size := range byHang {
		sizes = append(sizes, size)
	}
	slices.Sort(sizes)
	var css strings.Builder
	for _, size := range sizes {
		ids := byHang[size]
		slices.Sort(ids)
		em := strconv.FormatFloat(float64(size)/1000, 'f', -1, 64) + "em"
		css.WriteString(strings.Join(ids, ",") + "{padding-inline-start:" + em + ";text-indent:-" + em + "}\n")
	}
	return css.String()
}

func cssIDSelector(id string) string {
	if id == "" {
		return ""
	}
	var out strings.Builder
	out.WriteByte('#')
	for i := range len(id) {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			out.WriteByte(c)
			continue
		}
		return ""
	}
	return out.String()
}
