package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/sarielhp/relatex/internal/alttext"
	"github.com/sarielhp/relatex/internal/ojson"
)

// defaultMathModel is the model math drafting asks unless math_meanings.models says otherwise
// (decision 207: DeepSeek at high effort).
const defaultMathModel = "lumen/deepseek-v4.1-flash-1214"

// mathMeaningsSettings reads the math_meanings section of the global configuration, falling back
// to alt_text for every unset key and to defaultMathModel when neither sets models.
func mathMeaningsSettings(settings ojson.Object) describerSettings {
	altSection, _ := settings.Get("alt_text").(ojson.Object)
	mathSection, _ := settings.Get("math_meanings").(ojson.Object)
	alt := readDescriberSettings(altSection)
	math := readDescriberSettings(mathSection)
	result := describerSettings{endpoint: math.endpoint, models: math.models, keyFile: math.keyFile, section: "math_meanings"}
	if result.endpoint == "" {
		result.endpoint = alt.endpoint
	}
	if len(result.models) == 0 {
		result.models = alt.models
	}
	if result.keyFile == "" {
		result.keyFile = alt.keyFile
	}
	if len(result.models) == 0 {
		result.models = []string{defaultMathModel}
	}
	return result
}

// describerLookup looks a variable up in the settings' RELATEX_DESCRIBER_* environment first,
// then in the process environment.
func describerLookup(settings describerSettings) func(string) string {
	values := map[string]string{}
	for _, entry := range settings.environment() {
		if name, value, ok := strings.Cut(entry, "="); ok {
			values[name] = value
		}
	}
	return func(name string) string {
		if value, ok := values[name]; ok {
			return value
		}
		return os.Getenv(name)
	}
}

// missingMathDescriberMessage names the settings that supply math drafting's endpoint and key.
func missingMathDescriberMessage() string {
	return fmt.Sprintf("No math drafting endpoint or key: set math_meanings.endpoint (or alt_text.endpoint) "+
		"and math_meanings.key_file (or alt_text.key_file or LITELLM_KEY) in %s", globalConfigPath())
}

// mathDescribeConfig builds the model configuration for math drafting from the merged settings
// and the environment, at high first-attempt effort.
func mathDescribeConfig(settings ojson.Object, modelOverride string) (alttext.DescribeConfig, error) {
	lookup := describerLookup(mathMeaningsSettings(settings))
	if lookup("RELATEX_DESCRIBER_ENDPOINT") == "" && lookup("DESCRIBE_FIGURE_URL") == "" {
		return alttext.DescribeConfig{}, fmt.Errorf("%s", missingMathDescriberMessage())
	}
	cfg, err := alttext.DescribeConfigFromEnv(lookup, modelOverride, "high")
	if err != nil {
		return alttext.DescribeConfig{}, fmt.Errorf("%s", missingMathDescriberMessage())
	}
	cfg.FirstEffort = "high"
	return cfg, nil
}
