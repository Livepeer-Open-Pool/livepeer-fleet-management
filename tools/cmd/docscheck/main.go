// Command docscheck checks the repository's knowledge base and prints each
// problem as file:line: rule: message. Run it from the repository root, as
// `make docs` does:
//
//	go run ./tools/cmd/docscheck .
package main

import (
	"fmt"
	"os"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/docscheck"
)

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	problems, err := docscheck.Check(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "docscheck:", err)
		os.Exit(2)
	}
	for _, p := range problems {
		fmt.Println(p)
	}
	if len(problems) > 0 {
		fmt.Fprintf(os.Stderr, "docscheck: %d problem(s)\n", len(problems))
		os.Exit(1)
	}
}
