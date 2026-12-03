package canonjson

// Strings copies a string list into its canonical JSON array, including [] for nil.
func Strings(values []string) []any {
	items := make([]any, len(values))
	for i, value := range values {
		items[i] = value
	}
	return items
}

// StringMap copies a string dictionary into its canonical JSON object, including {} for nil.
func StringMap(values map[string]string) map[string]any {
	object := make(map[string]any, len(values))
	for key, value := range values {
		object[key] = value
	}
	return object
}
