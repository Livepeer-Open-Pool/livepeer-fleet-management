// Command fakeapp runs the stand-in app container of the local stack: it
// answers /healthz and echoes every other request as JSON.
package main

import (
	"crypto/tls"
	"crypto/x509"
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
	ca := flag.String("ca", "", "a PEM file of certificates to trust the node's public address by")
	caPEM := flag.String("ca-pem", "", "those certificates as PEM text, for an app nothing can mount a file into: one an agent runs from its desired state")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("component", "fakeapp", "app", *name)
	client := http.DefaultClient
	if *ca != "" || *caPEM != "" {
		pem := []byte(*caPEM)
		var err error
		if *ca != "" {
			pem, err = os.ReadFile(*ca)
		}
		pool := x509.NewCertPool()
		if err != nil || !pool.AppendCertsFromPEM(pem) {
			logger.Error("no certificate to trust", "event", "stop", "ca", *ca, "error", err)
			os.Exit(2)
		}
		client = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	}
	handler := fakeapp.NewHandler(*name, client)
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
