// Command devenv writes this worktree's settings for the local stack to
// dev/.state/env, once: its Compose project name, its block of local ports,
// its runner bootstrap secret and its agent's credential; and, beside them,
// the local relay's TLS certificate. Later runs keep what is there.
// dev/up.sh runs it.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/devenv"
)

func main() {
	root := flag.String("root", ".", "the worktree's root")
	file := flag.String("file", "dev/.state/env", "where the settings are kept, relative to the root")
	flag.Parse()

	absRoot, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "devenv:", err)
		os.Exit(1)
	}
	path := filepath.Join(absRoot, *file)
	if _, err := devenv.LoadOrAllocate(path, absRoot, devenv.PortFree); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// Beside the settings: the local relay's certificate for QUIC.
	if err := devenv.EnsureRelayTLS(filepath.Dir(path)); err != nil {
		fmt.Fprintln(os.Stderr, "devenv:", err)
		os.Exit(1)
	}
}
