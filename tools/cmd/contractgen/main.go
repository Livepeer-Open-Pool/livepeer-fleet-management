// Command contractgen writes the Go types and Zod schemas for the contracts in
// contracts/schemas. With -check it writes nothing and fails when the
// generated files are out of date. Run it from the repository root, as
// `make generate` and `make generate-check` do.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/contractgen"
)

func main() {
	check := flag.Bool("check", false, "report out-of-date generated files instead of writing them")
	schemas := flag.String("schemas", "contracts/schemas", "the folder of *.schema.json contracts")
	goFile := flag.String("go", "contracts/contracts.gen.go", "where the Go types go")
	zodFile := flag.String("zod", "web/packages/contracts/src/generated.ts", "where the Zod schemas go")
	flag.Parse()

	run := contractgen.Write
	if *check {
		run = contractgen.Check
	}
	if err := run(*schemas, *goFile, *zodFile); err != nil {
		fmt.Fprintln(os.Stderr, "contractgen:", err)
		os.Exit(1)
	}
}
