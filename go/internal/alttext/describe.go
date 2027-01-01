package alttext

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/overload"
)

const (
	defaultDescribeURL   = "http://tqed:4000/v1/chat/completions"
	defaultMaxTokens     = 8000
	retryMaxTokens       = 12000
	defaultFirstEffort   = "low"
	retryReasoningEffort = "low"
	firstModelAttempts   = 3
	maxUploadBytes       = 4 * 1024 * 1024
	maxImageSide         = 2000
	maxGeometryLines     = 200
)

var defaultDescribeModels = []string{"lumen/qwen3.8-27b", "lumen/qwen3.8-flash", "lumen/muse-glimmer-30b"}

// DescribeConfig configures one call to the built-in OpenAI-compatible vision describer.
type DescribeConfig struct {
	Endpoint    string
	Key         string
	Models      []string
	FirstEffort string
	HTTPClient  *http.Client
	Log         io.Writer
}

// DescribeResult is the text returned by a vision model and which model answered.
type DescribeResult struct {
	Text          string
	AnsweredBy    string
	AttemptErrors []string
}

type describeAttempt struct {
	model     string
	attempt   int
	maxTokens int
	effort    string
}

// DescribeConfigFromEnv builds a DescribeConfig from RELATEX_DESCRIBER_* (and legacy
// DESCRIBE_FIGURE_* / LITELLM_KEY) environment variables and optional CLI overrides.
func DescribeConfigFromEnv(lookup func(string) string, modelOverride, effortOverride string) (DescribeConfig, error) {
	endpoint := firstNonEmpty(lookup("RELATEX_DESCRIBER_ENDPOINT"), lookup("DESCRIBE_FIGURE_URL"), defaultDescribeURL)
	models := resolveDescribeModels(lookup, modelOverride)
	effort := resolveFirstEffort(lookup, effortOverride)
	key, err := resolveDescribeKey(lookup)
	if err != nil {
		return DescribeConfig{}, err
	}
	return DescribeConfig{
		Endpoint:    endpoint,
		Key:         key,
		Models:      models,
		FirstEffort: effort,
		Log:         os.Stderr,
	}, nil
}

func resolveDescribeModels(lookup func(string) string, override string) []string {
	if s := strings.TrimSpace(override); s != "" {
		return []string{s}
	}
	if raw := strings.TrimSpace(lookup("RELATEX_DESCRIBER_MODELS")); raw != "" {
		var list []string
		for part := range strings.SplitSeq(raw, ",") {
			if s := strings.TrimSpace(part); s != "" {
				list = append(list, s)
			}
		}
		if len(list) > 0 {
			return list
		}
	}
	if first := strings.TrimSpace(lookup("DESCRIBE_FIGURE_MODEL")); first != "" {
		out := []string{first}
		for _, m := range defaultDescribeModels {
			if m != first {
				out = append(out, m)
			}
		}
		return out
	}
	return append([]string{}, defaultDescribeModels...)
}

func resolveFirstEffort(lookup func(string) string, override string) string {
	val := strings.TrimSpace(override)
	if val == "" {
		val = strings.TrimSpace(lookup("DESCRIBE_FIGURE_FIRST_EFFORT"))
	}
	if val == "" {
		return defaultFirstEffort
	}
	if val == "none" {
		return ""
	}
	return val
}

func resolveDescribeKey(lookup func(string) string) (string, error) {
	if file := strings.TrimSpace(lookup("RELATEX_DESCRIBER_KEY_FILE")); file != "" {
		return readPrivateKeyFile(file)
	}
	if key := strings.TrimSpace(lookup("LITELLM_KEY")); key != "" {
		return key, nil
	}
	return "", errors.New("no API key: set alt_text.key_file in relatex's configuration or LITELLM_KEY")
}

func readPrivateKeyFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("key file %s does not exist", path)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("key file %s may be read by others: chmod 600 %s", path, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	key := strings.TrimSpace(string(data))
	if key == "" {
		return "", fmt.Errorf("key file %s is empty", path)
	}
	return key, nil
}

// DescribeFigure sends prompt and imagePath to the configured OpenAI-compatible vision endpoint,
// retrying the first model on empty/truncated/error responses before falling back to later models.
func DescribeFigure(cfg DescribeConfig, prompt, imagePath string) (DescribeResult, error) {
	if len(cfg.Models) == 0 {
		return DescribeResult{}, errors.New("no models configured for alt describe")
	}
	content, err := buildMessageContent(prompt, imagePath, cfg.Log)
	if err != nil {
		return DescribeResult{}, err
	}
	return completeWithRetries(cfg, content, "described the figure")
}

// AskText sends prompt as one text-only user message to the configured OpenAI-compatible
// endpoint, with the same retries and model fallback as DescribeFigure.
func AskText(cfg DescribeConfig, prompt string) (DescribeResult, error) {
	if len(cfg.Models) == 0 {
		return DescribeResult{}, errors.New("no models configured for alt describe")
	}
	content := []any{map[string]any{"type": "text", "text": prompt}}
	return completeWithRetries(cfg, content, "answered")
}

// completeWithRetries runs the attempts and model fallback over one message content.
func completeWithRetries(cfg DescribeConfig, content []any, action string) (DescribeResult, error) {
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 300 * time.Second}
	}
	var errs []string
	for _, try := range buildAttempts(cfg.Models, cfg.FirstEffort) {
		ans, callErr := callVisionModel(client, cfg.Endpoint, cfg.Key, try, content)
		if callErr != nil {
			errs = append(errs, fmt.Sprintf("%s attempt %d: %s", try.model, try.attempt, truncateText(callErr.Error(), 200)))
			continue
		}
		if ans == "" {
			errs = append(errs, fmt.Sprintf("%s attempt %d: empty answer", try.model, try.attempt))
			continue
		}
		if cfg.Log != nil {
			_, _ = fmt.Fprintf(cfg.Log, "alt describe: answered by %s (attempt %d)\n", try.model, try.attempt)
		}
		return DescribeResult{Text: ans, AnsweredBy: try.model, AttemptErrors: errs}, nil
	}
	return DescribeResult{AttemptErrors: errs}, fmt.Errorf("no model %s (%s)", action, strings.Join(errs, "; "))
}

func buildAttempts(models []string, firstEffort string) []describeAttempt {
	first := models[0]
	tries := make([]describeAttempt, 0, firstModelAttempts+len(models)-1)
	for n := 1; n <= firstModelAttempts; n++ {
		if n == 1 {
			tries = append(tries, describeAttempt{model: first, attempt: n, maxTokens: defaultMaxTokens, effort: firstEffort})
		} else {
			tries = append(tries, describeAttempt{model: first, attempt: n, maxTokens: retryMaxTokens, effort: retryReasoningEffort})
		}
	}
	for _, m := range models[1:] {
		tries = append(tries, describeAttempt{model: m, attempt: 1, maxTokens: defaultMaxTokens})
	}
	return tries
}

func callVisionModel(client *http.Client, endpoint, key string, try describeAttempt, content []any) (string, error) {
	payload := map[string]any{
		"model":      try.model,
		"max_tokens": try.maxTokens,
		"messages":   []map[string]any{{"role": "user", "content": content}},
	}
	if try.effort != "" {
		payload["reasoning_effort"] = try.effort
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(truncateText(string(body), 120)))
	}
	return parseCompletionAnswer(body, try.maxTokens)
}

var errIncompleteAnswer = errors.New("model refused the request or returned an incomplete answer")

func parseCompletionAnswer(body []byte, maxTokens int) (string, error) {
	var parsed struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content   string            `json:"content"`
				Refusal   string            `json:"refusal"`
				ToolCalls []json.RawMessage `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", nil
	}
	choice := parsed.Choices[0]
	answer := strings.TrimSpace(choice.Message.Content)
	if choice.FinishReason == "length" {
		if answer == "" {
			return "", fmt.Errorf("empty answer: the reasoning used all %d tokens", maxTokens)
		}
		return "", fmt.Errorf("answer cut at the %d-token budget", maxTokens)
	}
	// Some compatible endpoints omit the finish reason. A refusal or
	// nonfinal completion can still contain apparently valid JSON.
	if choice.FinishReason != "" && choice.FinishReason != "stop" || choice.Message.Refusal != "" || len(choice.Message.ToolCalls) != 0 {
		return "", errIncompleteAnswer
	}
	return answer, nil
}

// PrepareDescribePrompt appends geometryPath when absent and caps the geometry block at 200 lines.
func PrepareDescribePrompt(prompt, geometryPath string) string {
	if geometryPath == "" || strings.Contains(prompt, "\nGeometry of the figure") {
		return capGeometryBlock(prompt)
	}
	data, err := os.ReadFile(geometryPath)
	if err != nil {
		return capGeometryBlock(prompt)
	}
	return prompt + "\nGeometry of the figure, read from its source (exact; trust it over the picture for counts, " +
		"labels and placement; x to the right, y up, 0-100; keep coordinates out of the description):\n" +
		capLines(string(data), maxGeometryLines) + "\n"
}

func capGeometryBlock(prompt string) string {
	head, rest, found := strings.Cut(prompt, "\nGeometry of the figure")
	if !found {
		return prompt
	}
	title, body, hasNewline := strings.Cut(rest, "\n")
	if !hasNewline {
		return prompt
	}
	block, tail, hasGap := strings.Cut(body, "\n\n")
	capped := strings.TrimSuffix(capLines(block, maxGeometryLines), "\n")
	if !hasGap {
		return head + "\nGeometry of the figure" + title + "\n" + capped
	}
	return head + "\nGeometry of the figure" + title + "\n" + capped + "\n\n" + tail
}

func capLines(text string, limit int) string {
	lines := strings.SplitAfter(text, "\n")
	if len(lines) <= limit {
		return text
	}
	return strings.Join(lines[:limit], "") + fmt.Sprintf("... (%d more geometry lines left out)\n", len(lines)-limit)
}

func buildMessageContent(prompt, imagePath string, log io.Writer) ([]any, error) {
	ext := strings.ToLower(filepath.Ext(imagePath))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".pdf", ".svg":
	default:
		return nil, fmt.Errorf("not a PNG, JPEG, PDF or SVG figure: %s", imagePath)
	}
	imgBytes, err := prepareUploadBytes(imagePath, ext, log)
	if err != nil {
		return nil, err
	}
	return visionPixels(prompt, imgBytes)
}

func visionContent(prompt, mime string, imgBytes []byte) []any {
	dataURL := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(imgBytes)
	return []any{
		map[string]any{"type": "text", "text": prompt},
		map[string]any{"type": "image_url", "image_url": map[string]any{"url": dataURL}},
	}
}

func prepareUploadBytes(imagePath, ext string, log io.Writer) ([]byte, error) {
	info, err := os.Stat(imagePath)
	if err != nil {
		return nil, err
	}
	if info.Size() <= maxUploadBytes && isPlainRaster(imagePath, ext) {
		return os.ReadFile(imagePath)
	}
	dir, err := os.MkdirTemp("", "relatex-describe-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	outExt := ".png"
	if ext == ".jpg" || ext == ".jpeg" {
		outExt = ".jpg"
	}
	out := filepath.Join(dir, "small"+outExt)
	err = convertUploadImage(imagePath, ext, out)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return nil, err
	}
	if log != nil {
		_, _ = fmt.Fprintf(log, "alt describe: prepared %s (%d bytes) within %d px, %d bytes\n",
			filepath.Base(imagePath), info.Size(), maxImageSide, len(data))
	}
	return data, nil
}

func isPlainRaster(path, ext string) bool {
	if ext == ".pdf" || ext == ".svg" {
		return false
	}
	out, err := overload.Command("identify", "-format", "%w %h %A", path+"[0]").CombinedOutput()
	if err != nil {
		return true
	}
	fields := strings.Fields(string(out))
	if len(fields) < 3 {
		return true
	}
	w, errW := strconv.Atoi(fields[0])
	h, errH := strconv.Atoi(fields[1])
	if errW != nil || errH != nil {
		return true
	}
	return w <= maxImageSide && h <= maxImageSide && fields[2] != "True" && fields[2] != "Blend"
}

func convertUploadImage(source, ext, out string) error {
	switch ext {
	case ".pdf":
		base := strings.TrimSuffix(out, filepath.Ext(out)) + "-render"
		if err := runTool("pdftocairo", "-png", "-singlefile", "-f", "1", "-l", "1", "-scale-to", strconv.Itoa(maxImageSide), source, base); err != nil {
			return err
		}
		if err := flattenRaster(base+".png", out); err != nil {
			return err
		}
	case ".svg":
		tmp := out + ".svg.png"
		if err := runTool("rsvg-convert", "--keep-aspect-ratio", "-w", strconv.Itoa(maxImageSide), "-b", "white", "-o", tmp, source); err != nil {
			return err
		}
		if err := flattenRaster(tmp, out); err != nil {
			return err
		}
	default:
		if err := flattenRaster(source, out); err != nil {
			return err
		}
	}
	return shrinkToBytes(out)
}

func flattenRaster(source, out string) error {
	magick, err := findMagick()
	if err != nil {
		return err
	}
	resize := fmt.Sprintf("%dx%d>", maxImageSide, maxImageSide)
	return runTool(magick, source+"[0]", "-background", "white", "-alpha", "remove", "-alpha", "off", "-resize", resize, out)
}

func shrinkToBytes(out string) error {
	magick, err := findMagick()
	if err != nil {
		return err
	}
	side := maxImageSide
	for side > 400 {
		info, statErr := os.Stat(out)
		if statErr != nil || info.Size() <= maxUploadBytes {
			return statErr
		}
		side = side * 3 / 4
		resize := fmt.Sprintf("%dx%d>", side, side)
		if err := runTool(magick, out, "-resize", resize, out); err != nil {
			return err
		}
	}
	return nil
}

func findMagick() (string, error) {
	for _, name := range []string{"magick", "convert"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errors.New("neither magick nor convert is installed")
}

func runTool(name string, args ...string) error {
	out, err := overload.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s failed: %s", name, strings.TrimSpace(truncateText(string(out), 200)))
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func truncateText(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return s[:limit]
}
