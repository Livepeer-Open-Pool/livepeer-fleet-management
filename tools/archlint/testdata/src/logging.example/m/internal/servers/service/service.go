package service

import (
	"fmt"
	"io"
	"log" // want `logging: the log package writes unstructured lines`
	"log/slog"
)

func work(w io.Writer, logger *slog.Logger) error {
	fmt.Println("hello")                 // want `logging: fmt.Println writes unstructured output`
	fmt.Printf("%d\n", 1)                // want `logging: fmt.Printf writes unstructured output`
	_ = fmt.Sprintf("%d", 1)             // building a string is fine
	fmt.Fprintf(w, "ok")                 // writing a response is fine
	logger.Info("ok", "server_id", "s1") // the injected logger is the way
	slog.Info("global")                  // want `logging: slog.Info logs through the global logger`
	_ = slog.Default()                   // want `logging: slog.Default logs through the global logger`
	println("x")                         // want `logging: println writes unstructured output`
	log.Print("x")
	return fmt.Errorf("wrapped: %w", io.EOF)
}
