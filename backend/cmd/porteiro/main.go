// The porteiro is the box every app's internet goes through (ADR 051): a
// proxy that lets out only the sites the app may use and records each
// access, a relay to the database, and the Ziv's guarded way in.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	dir := env("PORTEIRO_DIR", "/porteiro")
	cfg := config{
		Dir:       dir,
		ProxyAddr: ":3128",
		DBAddr:    ":5433",
		EntryAddr: ":3130",
		DBTarget:  env("PORTEIRO_DB", "host.containers.internal:5433"),
		TokenFile: env("PORTEIRO_TOKEN_FILE", filepath.Join(dir, "token")),
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg); err != nil {
		log.Fatal(err)
	}
}
