package cli

// setTagging records --tag-on (true) or --tag-off (false); giving both is a usage error.
func (f *convertFlags) setTagging(on bool) {
	if f.given.tagging != nil && *f.given.tagging != on {
		failRuntime("--tag-on and --tag-off exclude each other")
	}
	f.given.tagging = new(on)
}

// taggingOff is whether the builds switch the document's own tagging off: --tag-off, or run as
// rlx without --tag-on (author decision 2026-12-20: tagging makes LuaLaTeX several times slower).
func taggingOff(options *convertOptions) bool {
	if options.tagging != nil {
		return !*options.tagging
	}
	return Name == "rlx"
}

// setTagging records relatex synctex's --tag-on (true) or --tag-off (false).
func (request *synctexRequest) setTagging(on bool) {
	if request.tagging != nil && *request.tagging != on {
		failRuntime("--tag-on and --tag-off exclude each other")
	}
	request.tagging = new(on)
}
