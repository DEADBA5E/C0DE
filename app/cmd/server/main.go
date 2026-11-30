package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/DEADBA5E/C0DE/app/db"
	"github.com/DEADBA5E/C0DE/app/ui"
	"neui.dev/nekit"
	"neui.dev/provider/claude"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "listen address")
	dsn := flag.String("db", "tasks.db", "SQLite database path")
	threads := flag.String("threads", "threads.db", "SQLite database path for chat threads")
	flag.Parse()
	if err := run(*addr, *dsn, *threads); err != nil {
		fmt.Fprintln(os.Stderr, "server:", err)
		os.Exit(1)
	}
}

func run(addr, dsn, threadsDSN string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	conn, err := db.Open(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close()
	threadsDB, err := db.Connect(threadsDSN)
	if err != nil {
		return err
	}
	defer threadsDB.Close()
	threads, err := nekit.NewSQLiteMessages(threadsDB)
	if err != nil {
		return err
	}
	provider, err := claude.New(claude.Conf{Model: claude.Opus55}, append(auth(), claude.WithEffort(claude.EffortLow))...)
	if err != nil {
		return err
	}
	server := &http.Server{Addr: addr, Handler: ui.Handler(db.New(conn), threads, provider), ReadHeaderTimeout: 10 * time.Second}
	served := make(chan error, 1)
	go func() { served <- server.ListenAndServe() }()
	slog.Info("serving", "page", "http://"+addr, "docs", "http://"+addr+"/docs")
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return server.Shutdown(shutdown)
}
