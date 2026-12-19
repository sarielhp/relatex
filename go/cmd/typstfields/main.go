// Command typstfields maps the field coupling of the Typst writer in go/internal/typstsource.
//
// It parses the package's non-test Go files, finds the exporter struct (the receiver type with
// the most methods), and reports for every function and method the exporter fields it reads and
// writes, its in-package callees and callers, per-file field counts, and per-unit coupling from
// tools/typst_fields_units.json: exporter fields (owned and shared), calls to other units' exporter
// methods (calls_out), uses of other units' package-level identifiers (uses_out) and the other
// units' uses of this unit's identifiers (used_by).
// The reports live in plans/status/typst-fields.json and plans/status/typst-fields.md; the
// shrink-only ratchet baseline lives in tools/typst_fields_baseline.json.
//
// Paths are relative to go/ when run through tools/typst_fields:
//
//	typstfields --write            write the JSON and Markdown reports
//	typstfields --check            fail if fields, file counts or unresolved receivers grew over the baseline
//	typstfields --write-baseline   write the ratchet baseline
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "typstfields:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("typstfields", flag.ContinueOnError)
	source := flags.String("source", "internal/typstsource", "directory with the Typst writer Go sources")
	jsonPath := flags.String("json", "../plans/status/typst-fields.json", "JSON report path")
	mdPath := flags.String("md", "../plans/status/typst-fields.md", "Markdown report path")
	baselinePath := flags.String("baseline", "../tools/typst_fields_baseline.json", "ratchet baseline path")
	unitsPath := flags.String("units", "../tools/typst_fields_units.json", "unit file-group config path")
	write := flags.Bool("write", false, "write the JSON and Markdown reports")
	check := flags.Bool("check", false, "check the shrink-only field ratchet")
	writeBaseline := flags.Bool("write-baseline", false, "write the ratchet baseline")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	if !*write && !*check && !*writeBaseline {
		flags.Usage()
		return errors.New("one of --write, --check or --write-baseline is required")
	}
	result, err := analyze(*source, *unitsPath)
	if err != nil {
		return err
	}
	if *write {
		if err := writeReports(result, *jsonPath, *mdPath); err != nil {
			return err
		}
	}
	if *writeBaseline {
		if err := writeBaselineFile(result, *baselinePath); err != nil {
			return err
		}
	}
	if *check {
		if err := checkRatchet(result, *baselinePath); err != nil {
			return err
		}
		fmt.Printf("typst_fields: ok (%s: %d fields, %d files)\n", result.Exporter, len(result.Fields), len(result.Files))
	}
	return nil
}
