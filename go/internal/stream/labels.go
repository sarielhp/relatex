package stream

func requireLabelFields(record map[string]any, protocol string) {
	requireReadingFields(record, "counter", "anchor", "target_entity")
	formula := record["formula"]
	if formula != nil && formula != false && (protocol == "0.5" || protocol == "0.6") {
		requireReadingFields(record, "math_environment")
	}
}
