package main

import _ "embed"

//go:embed index.html
var indexHTML string

//go:embed guide.html
var guideHTML string

//go:embed a11y.html
var a11yHTML string
