package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/cockroachdb/errors"
)

var airRelease = release{
	binary: "air",
	sha256: map[string]string{
		"darwin_amd64": "a6eccc0afea79497d74edb2f0fc603fd518ac9825a83e487d9e419ee5786035c",
		"darwin_arm64": "377e3f6ad87dc27a1fe665a78229c619188cf70d05ddc24d62ba065ee0824934",
		"linux_amd64":  "c8cc405210e557e2681275688ce700441eac53db9fb42bb58764874ee9aa783d",
		"linux_arm64":  "3b138e3cc01c6f1f077f555baa1db45215c02f1aa57db8ab0b5b082a76a45743",
	},
	url: func(platform string) string {
		return "https://github.com/air-verse/air/releases/download/v1.67.4/air_1.67.4_" + platform + ".tar.gz"
	},
	version: "v1.67.4",
}

type devOptions struct {
	addr string
	db   string
}

func devCmd(args []string) error {
	flags := flag.NewFlagSet("dev", flag.ContinueOnError)
	var opts devOptions
	flags.StringVar(&opts.addr, "addr", "localhost:8080", "listen address")
	flags.StringVar(&opts.db, "db", "tasks.db", "SQLite database path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	air, err := airRelease.path()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cmd := exec.CommandContext(ctx, air, devArgs(self, opts)...)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.WaitDelay = 10 * time.Second
	fmt.Fprintf(os.Stderr, "god: todo page on http://%s, API docs on http://%s/docs; rebuilding on changes\n", opts.addr, opts.addr)
	if err := cmd.Run(); err != nil && ctx.Err() == nil {
		return errors.Wrap(err, "air")
	}
	return nil
}

func devArgs(god string, opts devOptions) []string {
	return []string{
		"-build.cmd", "go build -o bin/dev/server ./cmd/server",
		"-build.exclude_dir", "bin,code,testdata",
		"-build.exclude_regex", `_test\.go$`,
		"-build.exclude_unchanged", "true",
		"-build.full_bin", "exec bin/dev/server -addr " + shellQuote(opts.addr) + " -db " + shellQuote(opts.db),
		"-build.include_ext", "go,gox,sql,yaml",
		"-build.pre_cmd", shellQuote(god) + " generate",
		"-build.send_interrupt", "true",
		"-tmp_dir", "bin/dev",
	}
}

func generate([]string) error {
	if err := goxCmd(false); err != nil {
		return err
	}
	return sqlcCmd(false)
}
