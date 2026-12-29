// contract-validator is the CI / pre-flight check for the Krateo blueprint
// contract: it validates a blueprint Helm chart (or a plain values file)
// against the versioned contract schema. It accepts blueprintContract (v2) or
// the legacy serviceContract (v1, deprecated, read-only), never both.
//
// Usage:
//
//	contract-validator [-f extra-values.yaml]... <chart-dir | values.yaml>
//
// Exit codes: 0 = conformant, 1 = non-conformant, 2 = usage/IO error.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/krateo-platformops/blueprint-contract-spec/internal/validator"
)

type multiFlag []string

func (m *multiFlag) String() string { return fmt.Sprint(*m) }
func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

func main() {
	var extra multiFlag
	flag.Var(&extra, "f", "extra values file merged over the chart values (repeatable, later files win)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: %s [-f extra-values.yaml]... <chart-dir | values.yaml>\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	target := flag.Arg(0)

	info, err := os.Stat(target)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
	var res *validator.Result
	if info.IsDir() {
		res, err = validator.ValidateChart(target, extra)
	} else {
		res, err = validator.ValidateValuesFile(target, extra)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}

	for _, w := range res.Warnings {
		fmt.Fprintf(os.Stderr, "⚠ warning: %s\n", w)
	}

	if !res.Valid() {
		fmt.Printf("✗ %s does not conform to the Krateo blueprint contract (%d error(s)):\n", res.Subject, len(res.Errors))
		for _, e := range res.Errors {
			fmt.Printf("  - %s\n", e)
		}
		os.Exit(1)
	}
	fmt.Printf("✓ %s conforms to the Krateo blueprint contract (version %s)\n", res.Subject, res.Version)
}
