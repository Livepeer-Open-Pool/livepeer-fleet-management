// Command fakeapp runs the stand-in app container of the local stack: it
// answers /healthz and echoes every other request as JSON.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/fakeapp"
)

func main() {
	listen := flag.String("listen", ":9000", "address to serve on")
	name := flag.String("name", "echo", "the app's name, repeated in every echo")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("component", "fakeapp", "app", *name)
	handler := fakeapp.Handler(*name)
	server := &http.Server{
		Addr:              *listen,
		ReadHeaderTimeout: 5 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handler.ServeHTTP(w, r)
			if r.URL.Path != "/healthz" {
				logger.Info("request", "event", "request", "method", r.Method, "path", r.URL.Path)
			}
		}),
	}
	logger.Info("listening", "event", "start", "listen", *listen)
	if err := server.ListenAndServe(); err != nil {
		logger.Error("stopped", "event", "stop", "error", err.Error())
		os.Exit(1)
	}
}
