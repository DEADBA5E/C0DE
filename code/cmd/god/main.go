package main

import (
	"fmt"
	"github.com/cockroachdb/errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

var defaultPackages = []string{"./code/..."}

type command struct {
	usage string
	run   func(args []string) error
}

var commands = map[string]command{
	"build":    {"build [go build flags]  compile the custom analyzer to bin/", build},
	"test":     {"test [go test flags] [packages]  with -short, fail tests over 100ms or packages over 2s", test},
	"vet":      {"vet [go vet flags] [packages]  standard and custom analyzers", vet},
	"fix":      {"fix [go fix flags] [packages]  apply custom suggested fixes", fix},
	"contract": {"contract generate|check [go build flags]  write contract/, or diff it and exit 1 if stale", contractCmd},
	"review":   {"review [-base rev] [-model m] [-force] [rev] | review show|verify|approve [rev]  agent review stored in git notes", reviewCmd},
	"hooks":    {"hooks install  point git at .githooks (commit-msg, pre-commit, pre-push, prepare-commit-msg)", hooksCmd},
	"hook":     {"hook <name> [args]  run a git or Claude Code hook", hookCmd},
}

var order = []string{"build", "test", "vet", "fix", "contract", "review", "hooks", "hook"}

func main() {
	if err := run(os.Args[1:]); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			os.Exit(exit.ExitCode())
		}
		var code exitCode
		if errors.As(err, &code) {
			os.Exit(int(code))
		}
		fmt.Fprintln(os.Stderr, "god:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "-help" || args[0] == "--help" {
		usage(os.Stdout)
		return nil
	}
	cmd, ok := commands[args[0]]
	if !ok {
		usage(os.Stderr)
		return errors.Newf("unknown command %q", args[0])
	}
	root, err := workspaceRoot()
	if err != nil {
		return err
	}
	if err := os.Chdir(root); err != nil {
		return err
	}
	return cmd.run(args[1:])
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: god <command> [arguments]")
	fmt.Fprintln(w)
	for _, name := range order {
		fmt.Fprintln(w, "  "+commands[name].usage)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Arguments are passed to the Go command unchanged. Packages default to", strings.Join(defaultPackages, " "))
}

func build(args []string) error {
	return buildTool("deadcode", args)
}

func buildTool(name string, args []string) error {
	if err := os.MkdirAll("bin", 0o755); err != nil {
		return err
	}
	return goCmd(append(append([]string{"build", "-o", toolPath(name)}, args...), "./code/cmd/"+name)...)
}

func test(args []string) error {
	if hasFlag(args, "short") && !hasFlag(args, "json") {
		return shortTest(args)
	}
	return goCmd(goArgs("test", nil, args, defaultPackages)...)
}

func vet(args []string) error {
	tool, err := analyzer()
	if err != nil {
		return err
	}
	if err := goCmd(goArgs("vet", nil, args, defaultPackages)...); err != nil {
		return err
	}
	return goCmd(goArgs("vet", []string{"-vettool=" + tool}, args, defaultPackages)...)
}

func fix(args []string) error {
	tool, err := analyzer()
	if err != nil {
		return err
	}
	return goCmd(goArgs("fix", []string{"-fixtool=" + tool}, args, defaultPackages)...)
}

// ! Run the built binary, not go run, which reports every failure as exit status 1.
func contractCmd(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: god contract generate|check [go build flags]")
	}
	var program []string
	switch args[0] {
	case "generate":
	case "check":
		program = []string{"-diff"}
	default:
		return errors.Newf("unknown contract command %q; want generate or check", args[0])
	}
	if err := buildTool("contract", args[1:]); err != nil {
		return err
	}
	return execCmd(toolPath("contract"), program...)
}

// ! No forwarded flags: command flags such as -run are invalid for go build.
func analyzer() (string, error) {
	if err := build(nil); err != nil {
		return "", err
	}
	return filepath.Abs(toolPath("deadcode"))
}

func goArgs(command string, defaults, args, fallback []string) []string {
	out := append([]string{command}, defaults...)
	out = append(out, args...)
	for _, arg := range args {
		if isPackage(arg) {
			return out
		}
	}
	return append(out, fallback...)
}

func isPackage(arg string) bool {
	return arg == "." || arg == ".." || strings.HasPrefix(arg, "./") || strings.HasPrefix(arg, "../") || strings.HasPrefix(arg, "dead/")
}

func toolPath(name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join("bin", name)
}

func workspaceRoot() (string, error) {
	out, err := exec.Command("go", "env", "GOWORK").Output()
	if err != nil {
		return "", errors.Wrap(err, "go env GOWORK")
	}
	work := strings.TrimSpace(string(out))
	if work == "" || work == "off" {
		return "", errors.New("not in a Go workspace; run from inside the repository")
	}
	return filepath.Dir(work), nil
}

func goCmd(args ...string) error { return execCmd("go", args...) }

var stdout io.Writer = os.Stdout

var execCmd = func(name string, args ...string) error {
	fmt.Fprintln(os.Stderr, "+", strings.Join(append([]string{name}, args...), " "))
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, os.Stderr
	return cmd.Run()
}
