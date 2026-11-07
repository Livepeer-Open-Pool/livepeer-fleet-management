// Command devseed puts the local stack's fixture (its deployments and
// servers) into fleet control and writes each server's credential to the
// state folder, for its agent. dev/up.sh and the contract test run it.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/devseed"
)

func main() {
	control := flag.String("control", "", "fleet control's URL")
	state := flag.String("state", "dev/.state", "the folder the credentials are written to")
	fakeapp := flag.String("fakeapp-image", "", "the fake app's image, pinned by digest, for gpu-3 to run")
	flag.Parse()
	token := os.Getenv("LFM_API_TOKEN") // not a flag: it is a secret
	if *control == "" || token == "" {
		fmt.Fprintln(os.Stderr, "devseed: give -control, and the operator's token in LFM_API_TOKEN")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := devseed.Seed(ctx, &http.Client{Timeout: 10 * time.Second}, *control, token, *state, *fakeapp); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
