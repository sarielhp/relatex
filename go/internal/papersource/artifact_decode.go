package papersource

import (
	"bytes"
	"fmt"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func decodeJSONValue(data []byte) (any, error) {
	value, err := canonjson.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, systemError{err}
	}
	return value, nil
}

func readObject(value any) (map[string]any, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, failuref("expected an object, got %T", value)
	}
	return object, nil
}

func decodeJSONObject(data []byte) (map[string]any, error) {
	value, err := decodeJSONValue(data)
	if err != nil {
		return nil, err
	}
	return readObject(value)
}

func requiredField[T any](object map[string]any, key, description string) (T, error) {
	value, ok := object[key]
	if !ok {
		var zero T
		return zero, missingKey(key)
	}
	typed, ok := value.(T)
	if !ok {
		return typed, failuref("expected %s, got %T", description, value)
	}
	return typed, nil
}

func missingKey(key string) error {
	return stagefail.Failure{Message: fmt.Sprintf("key not found: %q", key), Lookup: true}
}

func failuref(format string, args ...any) error {
	return stagefail.Failure{Message: fmt.Sprintf(format, args...)}
}

func decodeArtifactManifest(data []byte) (map[string]string, error) {
	value, err := decodeJSONValue(data)
	if err != nil {
		return nil, err
	}
	raw, ok := value.(map[string]any)
	if !ok || len(raw) == 0 {
		return nil, failuref("Empty paper artifact inventory")
	}
	out := make(map[string]string, len(raw))
	for name, value := range raw {
		if entry, isMap := value.(map[string]any); isMap {
			var exists bool
			value, exists = entry["sha256"]
			if !exists {
				return nil, missingKey("sha256")
			}
		}
		out[name], _ = value.(string)
	}
	return out, nil
}

func decodeSelectedPaper(data []byte) (SelectedPaper, error) {
	m, err := decodeJSONObject(data)
	if err != nil {
		return SelectedPaper{}, err
	}
	main, err := requiredField[string](m, "selected_main", "a string")
	if err != nil {
		return SelectedPaper{}, err
	}
	zipSHA, err := requiredField[string](m, "zip_sha256", "a string")
	if err != nil {
		return SelectedPaper{}, err
	}
	id, hasID := m["id"].(string)
	draw, hasDraw := m["draw"].(int64)
	return SelectedPaper{ID: id, HasID: hasID, Draw: draw, HasDraw: hasDraw, SelectedMain: main, ZipSHA256: zipSHA}, nil
}

func decodeProbeReport(data []byte) (ProbeReport, error) {
	m, err := decodeJSONObject(data)
	if err != nil {
		return ProbeReport{}, err
	}
	results, err := requiredField[map[string]any](m, "results", "an object")
	if err != nil {
		return ProbeReport{}, err
	}
	id, hasID := m["id"].(string)
	draw, hasDraw := m["draw"].(int64)
	report := ProbeReport{ID: id, HasID: hasID, Draw: draw, HasDraw: hasDraw, Results: decodeStrategyResults(results)}
	report.Compatibility, err = readRows(m["compatibility"], func(row map[string]any) (CompatibilityEntry, error) {
		return CompatibilityEntry{Shim: ojson.ToS(row["shim"]), Cause: ojson.ToS(row["cause"])}, nil
	})
	if err != nil {
		return ProbeReport{}, err
	}
	report.IpeGraphics, err = readRows(m["ipe_graphics"], func(row map[string]any) (IpeGraphic, error) {
		return IpeGraphic{Path: ojson.ToS(row["path"]), How: ojson.ToS(row["how"])}, nil
	})
	if err != nil {
		return ProbeReport{}, err
	}
	report.HookFallbacks, err = readRows(m["hook_fallbacks"], decodeHookFallback)
	if err != nil {
		return ProbeReport{}, err
	}
	report.ReencodedInputs, err = readRows(m["reencoded_inputs"], decodeReencodedInput)
	if err != nil {
		return ProbeReport{}, err
	}
	if report.ReencodedInputs == nil {
		report.ReencodedInputs = []ReencodedInput{}
	}
	for _, value := range rawSlice(m["generated_fonts"]) {
		report.GeneratedFonts = append(report.GeneratedFonts, ojson.ToS(value))
	}
	return report, nil
}

func decodeStrategyResults(results map[string]any) map[string]StrategyResult {
	out := make(map[string]StrategyResult, len(results))
	for name, value := range results {
		entry, _ := value.(map[string]any)
		if entry == nil {
			continue
		}
		passes, hasPasses := entry["passes"].(int64)
		var errs []string
		if rawErrs, ok := entry["settling_errors"].([]any); ok {
			errs = make([]string, len(rawErrs))
			for i, err := range rawErrs {
				errs[i] = ojson.ToS(err)
			}
		}
		out[name] = StrategyResult{Passes: passes, HasPasses: hasPasses, SettlingErrors: errs}
	}
	return out
}

func decodeHookFallback(row map[string]any) (HookFallback, error) {
	lost, ok := row["lost"].([]any)
	if !ok {
		return HookFallback{}, failuref("expected an array, got %T", row["lost"])
	}
	entry := HookFallback{Class: ojson.ToS(row["class"]), Cause: ojson.ToS(row["cause"])}
	for _, value := range lost {
		entry.Lost = append(entry.Lost, ojson.ToS(value))
	}
	return entry, nil
}

func decodeReencodedInput(row map[string]any) (ReencodedInput, error) {
	return ReencodedInput{
		Path: ojson.ToS(row["path"]), Encoding: ojson.ToS(row["encoding"]),
		SHA256: ojson.ToS(row["sha256"]), ReencodedSHA: ojson.ToS(row["reencoded_sha256"]),
	}, nil
}

// readRows preserves the optional array rule of the probe report and requires
// every entry of a present array to be an object.
func readRows[T any](value any, decode func(map[string]any) (T, error)) ([]T, error) {
	var out []T
	for _, value := range rawSlice(value) {
		row, err := readObject(value)
		if err != nil {
			return nil, err
		}
		record, err := decode(row)
		if err != nil {
			return nil, err
		}
		out = append(out, record)
	}
	return out, nil
}

func rawSlice(v any) []any {
	list, _ := v.([]any)
	return list
}

func decodePassStage(data []byte) (PassStage, error) {
	m, err := decodeJSONObject(data)
	if err != nil {
		return PassStage{}, err
	}
	for _, key := range []string{"exit", "timeout", "signal"} {
		if _, exists := m[key]; !exists {
			return PassStage{}, missingKey(key)
		}
	}
	exit, hasExit := m["exit"].(int64)
	timeout, isBool := m["timeout"].(bool)
	return PassStage{
		Exit: exit, HasExit: hasExit, Timeout: timeout, HasTimeout: isBool,
		HasSignal: m["signal"] != nil, Settled: m["settled"] == true,
	}, nil
}

func verifyAuxState(prevBytes, finalBytes []byte) (map[string]string, error) {
	previous, err := decodeJSONValue(prevBytes)
	if err != nil {
		return nil, err
	}
	value, err := decodeJSONValue(finalBytes)
	if err != nil {
		return nil, err
	}
	final, isMap := value.(map[string]any)
	if !isMap || len(final) == 0 || !canonjson.Equal(previous, final) {
		return nil, failuref("Paper auxiliary state did not converge")
	}
	out := make(map[string]string, len(final))
	for name, sha := range final {
		out[name], _ = sha.(string)
	}
	return out, nil
}
