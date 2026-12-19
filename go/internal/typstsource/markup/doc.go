// Package markup holds the Typst writer's package-level helpers that several constructs use (decision 204): span
// and markup helpers that need no writer state. It is a leaf: it imports nothing of the writer but the other leaf
// packages, so every construct package and the driver may use it.
package markup
