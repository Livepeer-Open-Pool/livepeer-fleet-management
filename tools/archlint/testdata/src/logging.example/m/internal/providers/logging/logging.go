// Providers set up logging, so they may use slog's package-level functions.
package logging

import (
	"fmt"
	"log/slog"
	"os"
)

func Setup() *slog.Logger {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	slog.SetDefault(logger)
	slog.Info("logging ready")
	fmt.Println("still unstructured") // want `logging: fmt.Println writes unstructured output`
	return logger
}
