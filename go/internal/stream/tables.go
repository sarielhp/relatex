package stream

import "github.com/sarielhp/relatex/internal/stagefail"

func validateTableAdapter(header, record map[string]any) {
	diagnostic := record["kind"] == "diagnostic"
	modern := record["kind"] == "rich_table"
	cell := flowHasField(record, "table_cell", "table")
	if (modern || cell) && !Enabled(header, "tables-0.2") {
		stagefail.Fail("Rich table evidence without declared extension")
	}
	code := record["code"]
	event := record["kind"] == "table" || (diagnostic && code == "unsupported_table_layout")
	_, hasTable := record["table"]
	bound := diagnostic && code == "unclassified_running_rule" && hasTable
	if (event || bound) && !Enabled(header, "tables-0.1") {
		stagefail.Fail("Table evidence without declared extension")
	}
}
