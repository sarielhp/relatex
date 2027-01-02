package cli

// convertOptions is the typed set of options for convert, replay, and synctex runs.
// Pointer fields distinguish unset options from explicit zero/false values.
type convertOptions struct {
	engine        string
	output        *string
	product       *string
	work          *string
	main          *string
	cache         *string
	resume        *string
	origin        string // the author's input, when a resumed run reads the snapshot kept from it
	allowFallback *string
	webReport     *string
	synctex       *string
	split         *string
	workMode      *string
	jobs          *int64
	layout        *bool
	synchronize   *bool
	sourceFonts   *bool
	foldSteps     *bool // the setting fold_steps
	openFormulas  *bool // the setting open_formulas
	compileTypst  *bool
	verifyBrowser *bool
	layoutViewer  *bool
	accessible    *bool
	tagging       *bool // --tag-on true, --tag-off false; nil: off as rlx, on as relatex
	authorMath    *bool
	publish       *bool
	hermetic      *bool
	report        *bool
	productsOnly  bool
	ui            bool
	formats       []string
	formatsSet    bool
	extraFormats  []string
	force         []string
	forceSet      bool
	mainIgnore    []string
	mainIgnoreSet bool
	// descriptionMacros comes from the configuration alone.
	descriptionMacros []string
}

func strVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func boolVal(p *bool) bool {
	if p == nil {
		return false
	}
	return *p
}

func copyStrings(src []string) []string {
	if src == nil {
		return nil
	}
	out := make([]string, len(src))
	copy(out, src)
	return out
}

func copyPtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// applyOverlay copies every explicitly set field from src onto dst.
func (dst *convertOptions) applyOverlay(src *convertOptions) {
	if src == nil {
		return
	}
	if src.engine != "" {
		dst.engine = src.engine
	}
	dst.overlayStrings(src)
	dst.overlayBools(src)
	if src.jobs != nil {
		dst.jobs = copyPtr(src.jobs)
	}
	if src.formatsSet {
		dst.formats, dst.formatsSet = copyStrings(src.formats), true
	}
	if len(src.extraFormats) > 0 {
		dst.extraFormats = copyStrings(src.extraFormats)
	}
	if src.forceSet {
		dst.force, dst.forceSet = copyStrings(src.force), true
	}
	if src.mainIgnoreSet {
		dst.mainIgnore, dst.mainIgnoreSet = copyStrings(src.mainIgnore), true
	}
}

func (dst *convertOptions) overlayStrings(src *convertOptions) {
	if src.output != nil {
		dst.output = copyPtr(src.output)
	}
	if src.product != nil {
		dst.product = copyPtr(src.product)
	}
	if src.work != nil {
		dst.work = copyPtr(src.work)
	}
	if src.main != nil {
		dst.main = copyPtr(src.main)
	}
	if src.cache != nil {
		dst.cache = copyPtr(src.cache)
	}
	if src.resume != nil {
		dst.resume = copyPtr(src.resume)
	}
	if src.allowFallback != nil {
		dst.allowFallback = copyPtr(src.allowFallback)
	}
	if src.webReport != nil {
		dst.webReport = copyPtr(src.webReport)
	}
	if src.synctex != nil {
		dst.synctex = copyPtr(src.synctex)
	}
	if src.split != nil {
		dst.split = copyPtr(src.split)
	}
	if src.workMode != nil {
		dst.workMode = copyPtr(src.workMode)
	}
}

// overlayPage takes the options of the delivered web page.
func (dst *convertOptions) overlayPage(src *convertOptions) {
	if src.foldSteps != nil {
		dst.foldSteps = copyPtr(src.foldSteps)
	}
	if src.openFormulas != nil {
		dst.openFormulas = copyPtr(src.openFormulas)
	}
}

func (dst *convertOptions) overlayBools(src *convertOptions) {
	dst.overlayPage(src)
	if src.layout != nil {
		dst.layout = copyPtr(src.layout)
	}
	if src.synchronize != nil {
		dst.synchronize = copyPtr(src.synchronize)
	}
	if src.sourceFonts != nil {
		dst.sourceFonts = copyPtr(src.sourceFonts)
	}
	if src.compileTypst != nil {
		dst.compileTypst = copyPtr(src.compileTypst)
	}
	if src.verifyBrowser != nil {
		dst.verifyBrowser = copyPtr(src.verifyBrowser)
	}
	if src.layoutViewer != nil {
		dst.layoutViewer = copyPtr(src.layoutViewer)
	}
	if src.accessible != nil {
		dst.accessible = copyPtr(src.accessible)
	}
	if src.tagging != nil {
		dst.tagging = copyPtr(src.tagging)
	}
	if src.authorMath != nil {
		dst.authorMath = copyPtr(src.authorMath)
	}
	if src.publish != nil {
		dst.publish = copyPtr(src.publish)
	}
	if src.hermetic != nil {
		dst.hermetic = copyPtr(src.hermetic)
	}
	if src.report != nil {
		dst.report = copyPtr(src.report)
	}
	if src.productsOnly {
		dst.productsOnly = true
	}
	if src.ui {
		dst.ui = true
	}
}

func (dst *convertOptions) setByKey(key string, value string) {
	switch key {
	case "output":
		dst.output = new(value)
	case "product":
		dst.product = new(value)
	case "work":
		dst.work = new(value)
	case "main":
		dst.main = new(value)
	case "engine":
		dst.engine = value
	case "cache":
		dst.cache = new(value)
	case "resume":
		dst.resume = new(value)
	case "web_report":
		dst.webReport = new(value)
	case "synctex":
		dst.synctex = new(value)
	case "split":
		dst.split = new(value)
	case "allow_fallback":
		dst.allowFallback = new(value)
	}
}

func (dst *convertOptions) applyResumedKey(key string, value any) {
	if value == nil {
		return
	}
	switch key {
	case "formats":
		dst.formats, dst.formatsSet = textList(value), true
	case "jobs":
		if n, ok := value.(int64); ok {
			dst.jobs = new(n)
		}
	case "main_ignore":
		dst.mainIgnore, dst.mainIgnoreSet = textList(value), true
	case "allow_fallback":
		if s, ok := value.(string); ok {
			dst.allowFallback = new(s)
		}
	case "synctex":
		if s, ok := value.(string); ok {
			dst.synctex = new(s)
		}
	case "web_report":
		if s, ok := value.(string); ok {
			dst.webReport = new(s)
		}
	case "split":
		if s, ok := value.(string); ok {
			dst.split = new(s)
		}
	default:
		dst.applyResumedBool(key, value)
	}
}

func (dst *convertOptions) applyResumedBool(key string, value any) {
	b, ok := value.(bool)
	if !ok {
		return
	}
	switch key {
	case "layout":
		dst.layout = new(b)
	case "synchronize":
		dst.synchronize = new(b)
	case "source_fonts":
		dst.sourceFonts = new(b)
	case "compile_typst":
		dst.compileTypst = new(b)
	case "verify_browser":
		dst.verifyBrowser = new(b)
	case "layout_viewer":
		dst.layoutViewer = new(b)
	case "author_math":
		dst.authorMath = new(b)
	case "accessible":
		dst.accessible = new(b)
	}
}
