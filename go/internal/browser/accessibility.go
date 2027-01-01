package browser

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/reportclone"
)

// AxeVersion is the axe-core release vendored as lib/relatex/axe.min.js (recorded in axe.json). The
// injected file must report it, so a swapped file fails.
const AxeVersion = "4.14.0"

// AxeTags are the axe-core rules run: WCAG 2.0, 2.1 and 2.2, levels A and AA (decision 080).
var AxeTags = []string{"wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"}

// Budget one run by DOM size. A timeout leaves accessibility unmeasured.
const (
	axeBase         = 300 * time.Second
	axeBaseElements = 5000
	axeStep         = 5000
	axeGrowth       = 30 * time.Second
	axeCap          = 30 * time.Minute
)

// axeLimitFor is the limit of one axe run on a page of elements elements: axeBase, plus axeGrowth
// for each axeStep elements beyond axeBaseElements, capped at axeCap.
func axeLimitFor(elements int) time.Duration {
	limit := axeBase
	if elements > axeBaseElements {
		limit += time.Duration((elements-axeBaseElements+axeStep-1)/axeStep) * axeGrowth
	}
	return min(limit, axeCap)
}

// axeNodes is how many violating elements a rule keeps in the report; its count keeps them all.
const axeNodes = 50

// axeFailure is how much of axe's failure summary a node keeps.
const axeFailure = 500

// ReflowViolationID is the rule id emitted when a page overflows horizontally at 320px (WCAG 1.4.10).
const ReflowViolationID = "reflow-320px"

// reflowViewport is the 320px CSS viewport required by WCAG 1.4.10 Reflow (equivalent to 1280px at 400% zoom).
var reflowViewport = ojson.Object{{"width", int64(320)}, {"height", int64(1000)}, {"deviceScaleFactor", int64(1)}, {"mobile", false}}

// reflowScript measures whether the page overflows horizontally past the viewport width (+1px rounding slack).
const reflowScript = `(async () => {
  await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
  const scrollWidth = Math.ceil(document.documentElement.scrollWidth);
  const innerWidth = Math.ceil(window.innerWidth);
  return JSON.stringify({scrollWidth, innerWidth, overflow: scrollWidth > innerWidth + 1});
})()`

// reflowLimit bounds one reflow measurement so a stalled frame never hangs the accessibility pass.
const reflowLimit = 15 * time.Second

// axeScript runs axe on the whole page and returns its violations as JSON, in the report's shape.
//
// label-content-name-mismatch drops a text node axe takes for an icon ligature. It draws the node's first UTF-16
// unit alone, so every letter beyond U+FFFF (a formula's italic letter) looks like one. pixelThreshold 2 (no drawing
// differs by more than all its pixels) drops fewer letters: more of the visible text is compared.
var axeScript = `(async () => {
  axe.configure({checks: [{id: 'label-content-name-mismatch', options: {pixelThreshold: 2, occurrenceThreshold: 3}}]});
  const result = await axe.run(document, {runOnly: {type: 'tag', values: %s}, resultTypes: ['violations']});
  return JSON.stringify(result.violations.map(v => ({id: v.id, impact: v.impact, tags: v.tags, help: v.help,
    count: v.nodes.length,
    nodes: v.nodes.slice(0, %d).map(n => ({target: n.target, failure: (n.failureSummary || '').slice(0, %d)}))})));
})()`

// themes are the page's two themes in the order axe checks them: the light one the checks force
// (the PDF's paint), then the dark one, each chosen as the theme toggle chooses it. Colour contrast differs.
var themes = []struct{ name, expression string }{
	{"light", "document.documentElement.setAttribute('data-theme', 'light')"},
	{"dark", "document.documentElement.setAttribute('data-theme', 'dark')"},
}

// Measurement keeps axe's JSON violations verbatim. Only split books combine their counts and nodes.
// A non-nil Reason means axe could not measure the page.
type Measurement struct {
	Tags   []string
	Themes map[string][]any
	Pages  int64
	Reason *string
}

func unmeasured(reason string) Measurement { return Measurement{Reason: &reason} }

// Record returns the axe evidence in the form consumed by the accessibility report.
func (m Measurement) Record() map[string]any {
	if m.Reason != nil {
		return map[string]any{"status": "unmeasured", "reason": *m.Reason}
	}
	results := map[string]any{}
	for theme, violations := range m.Themes {
		results[theme] = reportclone.Clone(violations, nil)
	}
	out := map[string]any{"axe": AxeVersion, "tags": canonjson.Strings(m.Tags), "themes": results}
	if m.Pages != 0 {
		out["pages"] = m.Pages
	}
	return out
}
func (c *checker) measureAccessibility() Measurement {
	c.browser.page("Runtime.evaluate", ojson.Object{{"expression", script(c.resourceRoot, "axe.min.js")}})
	if version, _ := c.browser.evaluate("typeof axe === 'object' ? axe.version : null").(string); version != AxeVersion {
		fail("Injected axe-core is %q, not the vendored %s", version, AxeVersion)
	}
	result := Measurement{Tags: slices.Clone(AxeTags), Themes: map[string][]any{}}
	elements, _ := numberOf(c.browser.evaluate("document.getElementsByTagName('*').length"))
	limit := axeLimitFor(int(elements))
	for _, theme := range themes {
		c.browser.page("Runtime.evaluate", ojson.Object{{"expression", theme.expression}})
		violations, err := c.axeRun(limit)
		if err != nil {
			return unmeasured(fmt.Sprintf("axe-core in the %s theme: %v", theme.name, err))
		}
		result.Themes[theme.name] = violations
	}
	if err := c.measureReflow(&result); err != nil {
		return unmeasured(err.Error())
	}
	return result
}

// measureReflow checks WCAG 1.4.10 (Reflow) at 320px viewport width across both themes, always restoring viewport.
func (c *checker) measureReflow(result *Measurement) error {
	c.browser.page("Emulation.setDeviceMetricsOverride", reflowViewport)
	defer c.browser.page("Emulation.setDeviceMetricsOverride", viewport)
	for _, theme := range themes {
		c.browser.page("Runtime.evaluate", ojson.Object{{"expression", theme.expression}})
		violation, err := c.reflowCheck()
		if err != nil {
			return fmt.Errorf("320px reflow check in the %s theme: %w", theme.name, err)
		}
		if violation != nil {
			result.Themes[theme.name] = append(result.Themes[theme.name], violation)
		}
	}
	return nil
}

// reflowCheck evaluates horizontal overflow at the current viewport and returns a violation record if it overflows.
func (c *checker) reflowCheck() (map[string]any, error) {
	response, err := c.browser.commandWithin(c.browser.session, "Runtime.evaluate",
		ojson.Object{{"expression", reflowScript}, {"awaitPromise", true}, {"returnByValue", true}}, reflowLimit)
	if errors.Is(err, errTimedOut) {
		return nil, fmt.Errorf("no result within %s", reflowLimit)
	}
	refuse(err)
	raw, err := evaluatedValue(response)
	if err != nil {
		return nil, err
	}
	text, ok := raw.(string)
	if !ok {
		return nil, errors.New("reflow check returned no JSON")
	}
	value, err := ojson.Decode(strings.NewReader(text))
	if err != nil {
		return nil, err
	}
	measured, ok := ojson.Plain(value).(map[string]any)
	if !ok {
		return nil, errors.New("reflow result is not an object")
	}
	overflow, _ := measured["overflow"].(bool)
	if !overflow {
		return nil, nil
	}
	scrollWidth, _ := numberOf(measured["scrollWidth"])
	innerWidth, _ := numberOf(measured["innerWidth"])
	return reflowViolation(int64(scrollWidth), int64(innerWidth)), nil
}

// reflowViolation builds an axe-compatible violation record for horizontal overflow at 320px.
func reflowViolation(scrollWidth, innerWidth int64) map[string]any {
	return map[string]any{
		"id":     ReflowViolationID,
		"impact": "serious",
		"tags":   []any{"wcag21aa", "wcag1410"},
		"help":   "Page content must reflow at 320px viewport width without horizontal scrolling",
		"count":  int64(1),
		"nodes": []any{
			map[string]any{
				"target":  []any{"html"},
				"failure": fmt.Sprintf("Document scrollWidth (%dpx) exceeds viewport innerWidth (%dpx) at 320px reflow width", scrollWidth, innerWidth),
			},
		},
	}
}

// axeRun awaits the JavaScript promise within the page-specific deadline.
func (c *checker) axeRun(limit time.Duration) ([]any, error) {
	quoted := `["` + strings.Join(AxeTags, `","`) + `"]`
	expression := fmt.Sprintf(axeScript, quoted, axeNodes, axeFailure)
	response, err := c.browser.commandWithin(c.browser.session, "Runtime.evaluate",
		ojson.Object{{"expression", expression}, {"awaitPromise", true}, {"returnByValue", true}}, limit)
	if errors.Is(err, errTimedOut) {
		return nil, fmt.Errorf("no result within %s", limit)
	}
	refuse(err)
	raw, err := evaluatedValue(response)
	if err != nil {
		return nil, err
	}
	text, ok := raw.(string)
	if !ok {
		return nil, errors.New("axe-core returned no JSON")
	}
	value, err := ojson.Decode(strings.NewReader(text))
	if err != nil {
		return nil, err
	}
	violations, ok := ojson.Plain(value).([]any)
	if !ok {
		return nil, errors.New("axe-core violations are not a list")
	}
	return violations, nil
}
