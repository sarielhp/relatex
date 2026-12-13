package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sarielhp/clihelp"

	"github.com/sarielhp/relatex/internal/alttext"
	"github.com/sarielhp/relatex/internal/ojson"
)

func altDescribeSpec() commandSpec {
	var model, firstEffort string
	options := []clihelp.Option{
		textFlag("--model <name>", "Model name to try (overrides RELATEX_DESCRIBER_MODELS)", &model),
		textFlag("--first-effort <level>", "Reasoning effort for the first attempt (low, medium, high, or none)", &firstEffort),
	}
	return commandSpec{
		name:        "describe",
		description: "Describe one figure image via an OpenAI-compatible vision endpoint (reads prompt on stdin)",
		long: "Built-in figure describer used by relatex alt draft when alt_text.endpoint is configured.\n" +
			"Reads the prompt from standard input, sends the figure image (downscaled/flattened if needed) to\n" +
			"RELATEX_DESCRIBER_ENDPOINT using RELATEX_DESCRIBER_MODELS and RELATEX_DESCRIBER_KEY_FILE (or LITELLM_KEY),\n" +
			"records the answering model to RELATEX_DESCRIBER_MODEL_FILE, and prints the description on stdout.",
		usage:   Name + " alt describe [--model M] [--first-effort E] FIGURE",
		options: options,
		args:    clihelp.ExactArgs(1),
		run:     func(rest []string) ojson.Object { return runAltDescribe(rest[0], model, firstEffort) },
	}
}

func runAltDescribe(imagePath, model, firstEffort string) ojson.Object {
	cfg, err := alttext.DescribeConfigFromEnv(os.Getenv, model, firstEffort)
	if err != nil {
		failRuntime("alt describe: %v", err)
	}
	rawPrompt, err := io.ReadAll(os.Stdin)
	if err != nil {
		failRuntime("alt describe: reading prompt: %v", err)
	}
	prompt := alttext.PrepareDescribePrompt(string(rawPrompt), os.Getenv("RELATEX_FIGURE_GEOMETRY"))
	res, err := alttext.DescribeFigure(cfg, prompt, imagePath)
	if err != nil {
		failRuntime("alt describe: %v", err)
	}
	if modelFile := os.Getenv("RELATEX_DESCRIBER_MODEL_FILE"); modelFile != "" && res.AnsweredBy != "" {
		_ = os.WriteFile(modelFile, []byte(res.AnsweredBy+"\n"), 0o644)
	}
	if errFile := os.Getenv("DESCRIBE_FIGURE_ERRORS_FILE"); errFile != "" && len(res.AttemptErrors) > 0 {
		_ = os.WriteFile(errFile, []byte(strings.Join(res.AttemptErrors, "\n")+"\n"), 0o644)
	}
	summary = res.Text
	return ojson.Object{{"status", "success"}, {"model", res.AnsweredBy}}
}

// defaultDescribeCommand returns the built-in [self, "alt", "describe"] command when
// alt_text.command is unset but alt_text.endpoint is configured.
func defaultDescribeCommand(settings altSettings) []string {
	if len(settings.command) > 0 {
		return settings.command
	}
	if settings.endpoint == "" {
		return nil
	}
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return []string{Name, "alt", "describe"}
	}
	return []string{exe, "alt", "describe"}
}

func missingDescriberMessage() string {
	return fmt.Sprintf("No drafting command or endpoint: set alt_text.endpoint (and alt_text.key_file) or alt_text.command in %s (see the guide's Figure descriptions page)", globalConfigPath())
}
