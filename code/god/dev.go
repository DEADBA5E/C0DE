package god

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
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

func devCmd(args []string) error {
	tool, err := findTool(modules)
	if err != nil {
		return err
	}
	pkg, err := devCommand()
	if err != nil {
		return err
	}
	var exclude string
	if tool.local && tool.module != "." {
		exclude = tool.module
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
	cmd := exec.CommandContext(ctx, air, devArgs(self, pkg, exclude, args)...)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.WaitDelay = 10 * time.Second
	fmt.Fprintf(os.Stderr, "god: running %s, rebuilding on changes\n", pkg)
	if err := cmd.Run(); err != nil && ctx.Err() == nil {
		return errors.Wrap(err, "air")
	}
	return nil
}

func devCommand() (string, error) {
	if info, err := os.Stat(filepath.Join("cmd", "server")); err == nil && info.IsDir() {
		return "./cmd/server", nil
	}
	entries, err := os.ReadDir("cmd")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	var commands []string
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != "god" {
			commands = append(commands, "./cmd/"+entry.Name())
		}
	}
	if len(commands) != 1 {
		return "", errors.Newf("god dev runs cmd/server, or the only command in cmd/ besides god; found %d commands", len(commands))
	}
	return commands[0], nil
}

func devArgs(god, pkg, exclude string, args []string) []string {
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = shellQuote(arg)
	}
	excluded := "bin,testdata"
	if exclude != "" {
		excluded += "," + exclude
	}
	return []string{
		"-build.cmd", "go build -o bin/dev/app " + pkg,
		"-build.exclude_dir", excluded,
		"-build.exclude_regex", `_test\.go$`,
		"-build.exclude_unchanged", "true",
		"-build.full_bin", strings.TrimSpace("exec bin/dev/app " + strings.Join(quoted, " ")),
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
