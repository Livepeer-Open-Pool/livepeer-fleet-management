// Command fleet is the operator's fleet CLI: the Control API from a terminal.
//
//	fleet [-api URL] [-token-file PATH] [--json] <command>
//
// The API's address comes from -api or FLEET_API_URL. The operator's token
// comes from FLEET_TOKEN or from a file, -token-file or
// ~/.config/fleet/token: never from a flag, where other users could read it.
// "fleet help" lists the commands.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/cli/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/cli/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	api, tokenFile, rest := options(os.Args[1:])
	if len(rest) == 0 || rest[0] == "help" || rest[0] == "-h" || rest[0] == "--help" {
		fmt.Fprint(os.Stdout, runtime.Usage)
		return
	}
	token, err := readToken(tokenFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fleet:", err)
		os.Exit(2)
	}
	client, err := store.NewClient(api, token, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fleet: give the Control API's address with -api or FLEET_API_URL:", err)
		os.Exit(2)
	}
	os.Exit(runtime.Run(ctx, rest, runtime.Env{Out: os.Stdout, Err: os.Stderr, Client: client, ReadFile: os.ReadFile}))
}

// options takes -api and -token-file from among the arguments, wherever they
// are, and returns the rest for the command.
func options(args []string) (api, tokenFile string, rest []string) {
	api = os.Getenv("FLEET_API_URL")
	for i := 0; i < len(args); i++ {
		name, value, inline := strings.Cut(strings.TrimLeft(args[i], "-"), "=")
		if !strings.HasPrefix(args[i], "-") || (name != "api" && name != "token-file") {
			rest = append(rest, args[i])
			continue
		}
		if !inline && i+1 < len(args) {
			i++
			value = args[i]
		}
		if name == "api" {
			api = value
		} else {
			tokenFile = value
		}
	}
	return api, tokenFile, rest
}

// readToken reads the operator's token: FLEET_TOKEN, or the token file.
func readToken(path string) (string, error) {
	if token := strings.TrimSpace(os.Getenv("FLEET_TOKEN")); token != "" && path == "" {
		return token, nil
	}
	if path == "" {
		home, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, "fleet", "token")
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("no operator token: put it in %s, or in FLEET_TOKEN", path)
	}
	if err != nil {
		return "", err
	}
	if token := strings.TrimSpace(string(data)); token != "" {
		return token, nil
	}
	return "", fmt.Errorf("the token file %s is empty", path)
}
