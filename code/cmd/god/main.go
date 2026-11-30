package main

import (
	"fmt"
	"github.com/cockroachdb/errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

var defaultPackages = []string{"./...", "./code/..."}

type command struct {
	run   func(args []string) error
	usage string
}

var commands = map[string]command{
	"build":    {run: build, usage: "build [go build flags]  compile the custom analyzer to bin/"},
	"commits":  {run: commitsCmd, usage: "commits [-base rev] [rev]  check every commit message since the base"},
	"contract": {run: contractCmd, usage: "contract generate|check [go build flags]  write contract/, or diff it and exit 1 if stale"},
	"dev":      {run: devCmd, usage: "dev [-addr localhost:8080] [-db tasks.db]  run the server (todo page and API), rebuilding it on changes (air)"},
	"fix":      {run: fix, usage: "fix [analyzer flags] [packages]  apply custom suggested fixes, then gofmt"},
	"generate": {run: generate, usage: "generate  regenerate gox templates and sqlc code"},
	"hook":     {run: hookCmd, usage: "hook <name> [args]  run a git, Claude Code or Codex hook"},
	"hooks":    {run: hooksCmd, usage: "hooks install  point git at .githooks (commit-msg, pre-commit, pre-push, prepare-commit-msg)"},
	"push":     {run: pushCmd, usage: "push [git push args]  push reviews, then git push (which runs the pre-push gate)"},
	"review":   {run: reviewCmd, usage: "review [-base rev] [-model m] [-force] [rev] | review show|verify|diff [rev] | review approve [-diff id] [rev] | review signer [-test] | review push [remote]  agent review stored in git notes"},
	"test":     {run: test, usage: "test [go test flags] [packages]  with -short, fail tests over 100ms or packages over 2s"},
	"vet":      {run: vet, usage: "vet [go vet flags] [packages]  standard and custom analyzers, and gofmt"},
}

var order = []string{"build", "test", "vet", "fix", "generate", "dev", "contract", "review", "commits", "push", "hooks", "hook"}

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
	if err := goCmd(goArgs("vet", []string{"-vettool=" + tool}, args, defaultPackages)...); err != nil {
		return err
	}
	if err := gofmtCheck(); err != nil {
		return err
	}
	if err := goxCmd(true); err != nil {
		return err
	}
	return sqlcCmd(true)
}

func goFiles() ([]string, error) {
	return sourceFiles(func(path string) bool {
		return strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, goxGenerated)
	})
}

func goxFiles() ([]string, error) {
	return sourceFiles(func(path string) bool { return strings.HasSuffix(path, ".gox") })
}

func sourceFiles(keep func(path string) bool) ([]string, error) {
	var files []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && path != "." && (d.Name() == "testdata" || d.Name() == "bin" || strings.HasPrefix(d.Name(), ".")):
			return filepath.SkipDir
		case !d.IsDir() && keep(path):
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

const goxGenerated = ".x.go"

func goxCmd(check bool) error {
	files, err := goxFiles()
	if err != nil || len(files) == 0 {
		return err
	}
	gox, err := goxRelease.path()
	if err != nil {
		return err
	}
	fmtArgs, genArgs := []string{"fmt", "-no-go"}, []string{"gen"}
	if check {
		fmtArgs, genArgs = append(fmtArgs, "-check"), append(genArgs, "-check")
	}
	if err := execCmd(gox, append(fmtArgs, files...)...); err != nil {
		return errors.Wrap(err, "gox fmt; run god fix")
	}
	return errors.Wrap(execCmd(gox, append(genArgs, files...)...), "gox gen; run god fix")
}

func sqlcCmd(check bool) error {
	configs, err := sourceFiles(func(path string) bool { return filepath.Base(path) == "sqlc.yaml" })
	if err != nil || len(configs) == 0 {
		return err
	}
	sqlc, err := sqlcRelease.path()
	if err != nil {
		return err
	}
	action := "generate"
	if check {
		action = "diff"
	}
	for _, config := range configs {
		if err := execCmd(sqlc, action, "-f", config); err != nil {
			return errors.Wrapf(err, "sqlc %s %s; run god fix", action, config)
		}
	}
	return nil
}

func gofmtCheck() error {
	files, err := goFiles()
	if err != nil {
		return err
	}
	out, err := exec.Command("gofmt", append([]string{"-l"}, files...)...).Output()
	if err != nil {
		return errors.Wrap(err, "gofmt")
	}
	if files := strings.Fields(string(out)); len(files) != 0 {
		return errors.Newf("not gofmt-formatted; run god fix:\n  %s", strings.Join(files, "\n  "))
	}
	return nil
}

func fix(args []string) error {
	if err := generate(nil); err != nil {
		return err
	}
	if err := buildTool("deadfix", nil); err != nil {
		return err
	}
	packages := goArgs("", nil, args, defaultPackages)[1:]
	for range 5 {
		fmt.Fprintln(os.Stderr, "+", toolPath("deadfix"), "-fix", strings.Join(packages, " "))
		out, err := exec.Command(toolPath("deadfix"), append([]string{"-fix"}, packages...)...).CombinedOutput()
		os.Stderr.Write(out)
		if err != nil {
			return errors.Wrap(err, "deadfix")
		}
		if !strings.Contains(string(out), "Re-run") {
			break
		}
	}
	files, err := goFiles()
	if err != nil {
		return err
	}
	return execCmd("gofmt", append([]string{"-l", "-w"}, files...)...)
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
	value := false
	for _, arg := range args {
		switch {
		case value:
			value = false
		case strings.HasPrefix(arg, "-"):
			value = takesValue(arg)
		case isPackage(arg):
			return out
		}
	}
	return append(out, fallback...)
}

var valueFlags = map[string]bool{"C": true, "asmflags": true, "bench": true, "benchtime": true, "blockprofile": true, "count": true, "covermode": true, "coverpkg": true, "coverprofile": true, "cpu": true, "cpuprofile": true, "exec": true, "fixtool": true, "fuzz": true, "fuzztime": true, "gccgoflags": true, "gcflags": true, "ldflags": true, "list": true, "memprofile": true, "mod": true, "modfile": true, "mutexprofile": true, "o": true, "outputdir": true, "overlay": true, "p": true, "parallel": true, "pgo": true, "pkgdir": true, "run": true, "shuffle": true, "skip": true, "tags": true, "timeout": true, "toolexec": true, "trace": true, "vettool": true}

func takesValue(arg string) bool {
	return valueFlags[strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")]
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
