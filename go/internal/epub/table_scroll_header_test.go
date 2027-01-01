package epub

import (
	"strings"
	"testing"
)

func TestScrollGroupLabelFallsBackToFirstHeader(t *testing.T) {
	tests := []struct {
		name  string
		table string
		after string
		want  string
	}{
		{
			name:  "first header cell",
			table: `<div class="table-scroll"><table><tr><th>Cost</th><th>Time</th></tr><tr><td>1</td><td>2</td></tr></table></div>`,
			want:  "Table: Cost",
		},
		{
			name:  "nested header text",
			table: `<div class="table-scroll"><table><tr><th>  Time <em>(s)</em> </th></tr><tr><td>1</td></tr></table></div>`,
			want:  "Table: Time (s)",
		},
		{
			name:  "no header",
			table: `<div class="table-scroll"><table><tr><td>1</td></tr></table></div>`,
			want:  "Table",
		},
		{
			name:  "blank first header",
			table: `<div class="table-scroll"><table><tr><th> </th><th>Time</th></tr><tr><td>1</td></tr></table></div>`,
			want:  "Table",
		},
		{
			name:  "explicit aria-label",
			table: `<div class="table-scroll"><table aria-label="Durations"><tr><th>Cost</th></tr></table></div>`,
			want:  "Durations",
		},
		{
			name:  "caption wins",
			table: `<div class="table-scroll"><table aria-labelledby="c"><tr><th>Cost</th></tr></table></div>`,
			after: `<p id="c">Table 2. Costs</p>`,
			want:  "Table 2. Costs",
		},
		{
			name:  "missing caption falls back",
			table: `<div class="table-scroll"><table aria-labelledby="absent"><tr><th>Cost</th></tr></table></div>`,
			want:  "Table: Cost",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			html := `<html><head><title>t</title></head><body><main>` + tt.table + tt.after + `</main></body></html>`
			p := preparePage(html)
			out := p.xhtml(contentDocument{name: FirstDocument, body: p.body.Children})
			want := `role="group" aria-label="` + tt.want + `, scrollable"`
			if !strings.Contains(out, want) {
				t.Errorf("scroll wrapper label missing %q:\n%s", want, out)
			}
		})
	}
}
