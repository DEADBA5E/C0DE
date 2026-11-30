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

	"github.com/DEADBA5E/tools/code/analyzers"
	"github.com/DEADBA5E/tools/code/workspace"
	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/analysis/multichecker"
	"golang.org/x/tools/go/analysis/unitchecker"
)

type command struct {
	run   func(args []string) error
	usage string
}

var commands = map[string]command{
	"commits":  {run: commitsCmd, usage: "commits [-base rev] [rev]  check every commit message since the base"},
	"contract": {run: contractCmd, usage: "contract generate|check  write contract/, or diff it and exit 1 if stale"},
	"dev":      {run: devCmd, usage: "dev [program flags]  run cmd/server (or the only command in cmd/) with the flags, rebuilding it on changes (air)"},
	"fix":      {run: fix, usage: "fix [analyzer flags] [packages]  apply custom suggested fixes, then gofmt"},
	"generate": {run: generate, usage: "generate  run the code generators the repo uses (gox templates, sqlc)"},
	"hook":     {run: hookCmd, usage: "hook <name> [args]  run a git, Claude Code or Codex hook"},
	"hooks":    {run: hooksCmd, usage: "hooks install  point git at .githooks (commit-msg, pre-commit, pre-push, prepare-commit-msg)"},
	"init":     {run: initCmd, usage: "init [-check]  write or update the git hooks, agent hook settings, CI workflows, AGENTS.md section and .gitignore lines god needs; -check reports drift"},
	"push":     {run: pushCmd, usage: "push [git push args]  push reviews, then git push (which runs the pre-push gate)"},
	"review":   {run: reviewCmd, usage: "review [-base rev] [-model m] [-force] [rev] | review show|verify|diff [rev] | review approve [-diff id] [rev] | review signer [-test] | review push [remote]  agent review stored in git notes"},
	"test":     {run: test, usage: "test [go test flags] [packages]  with -short, fail tests over 100ms or packages over 2s"},
	"vet":      {run: vet, usage: "vet [go vet flags] [packages]  standard and custom analyzers, and gofmt"},
}

var order = []string{"test", "vet", "fix", "generate", "dev", "contract", "review", "commits", "push", "init", "hooks", "hook"}

const analyzerEnv = "GOD_ANALYZER"

func main() {
	switch {
	case isVetTool(os.Args[1:]):
		unitchecker.Main(analyzers.All...)
	case os.Getenv(analyzerEnv) != "":
		multichecker.Main(analyzers.All...)
	}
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
	root, rootErr := workspace.Root()
	if rootErr == nil {
		if err := os.Chdir(root); err != nil {
			return err
		}
		var err error
		if modules, err = workspace.Modules("."); err != nil {
			return err
		}
		if _, built := os.LookupEnv(sourceEnv); built {
			os.Unsetenv(sourceEnv)
		} else if dir, err := sourceModule(modules); err != nil || dir != "" {
			return errors.CombineErrors(err, runSource(dir, args))
		}
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "-help" || args[0] == "--help" {
		usage(os.Stdout)
		return nil
	}
	cmd, ok := commands[args[0]]
	if !ok {
		usage(os.Stderr)
		return errors.Newf("unknown command %q", args[0])
	}
	if rootErr != nil {
		return rootErr
	}
	return cmd.run(args[1:])
}

const (
	selfModule = "github.com/DEADBA5E/tools/code"
	sourceEnv  = "GOD_SOURCE"
)

func sourceModule(modules []string) (string, error) {
	for _, dir := range modules {
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err != nil {
			return "", err
		}
		if modfile.ModulePath(data) == selfModule {
			return dir, nil
		}
	}
	return "", nil
}

// ! Run god from the workspace's own source so edits to the analyzers take effect without reinstalling.
func runSource(dir string, args []string) error {
	if dir == "" {
		return nil
	}
	tool := toolPath("god")
	if err := os.MkdirAll(filepath.Dir(tool), 0o755); err != nil {
		return err
	}
	temp := fmt.Sprintf("%s-%d", tool, os.Getpid())
	defer os.Remove(temp)
	build := exec.Command("go", "build", "-o", temp, "./"+filepath.ToSlash(filepath.Join(dir, "cmd", "god")))
	build.Stdout, build.Stderr = os.Stderr, os.Stderr
	if err := build.Run(); err != nil {
		return errors.Newf("build god from %s: %v", dir, err)
	}
	if err := os.Rename(temp, tool); err != nil {
		return err
	}
	cmd := exec.Command(tool, args...)
	cmd.Env = append(os.Environ(), sourceEnv+"=1")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: god <command> [arguments]")
	fmt.Fprintln(w)
	for _, name := range order {
		fmt.Fprintln(w, "  "+commands[name].usage)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Arguments are passed to the Go command unchanged. Packages default to every module in the workspace.")
}

var modules []string

func defaultPackages() []string { return workspace.Patterns(modules) }

func isVetTool(args []string) bool {
	if len(args) == 1 && (args[0] == "-V=full" || args[0] == "-flags") {
		return true
	}
	if len(args) == 0 || !strings.HasSuffix(args[len(args)-1], ".cfg") {
		return false
	}
	for _, arg := range args[:len(args)-1] {
		if !strings.HasPrefix(arg, "-") {
			return false
		}
	}
	return true
}

func test(args []string) error {
	if hasFlag(args, "short") && !hasFlag(args, "json") {
		return shortTest(args)
	}
	return goCmd(goArgs("test", nil, args, defaultPackages())...)
}

func vet(args []string) error {
	tool, err := os.Executable()
	if err != nil {
		return err
	}
	if err := goCmd(goArgs("vet", nil, args, defaultPackages())...); err != nil {
		return err
	}
	if err := goCmd(goArgs("vet", []string{"-vettool=" + tool}, args, defaultPackages())...); err != nil {
		return err
	}
	if err := gofmtCheck(); err != nil {
		return err
	}
	if err := goxCmd(true); err != nil {
		return err
	}
	if err := sqlcCmd(true); err != nil {
		return err
	}
	return initCheck()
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
	self, err := os.Executable()
	if err != nil {
		return err
	}
	packages := goArgs("", nil, args, defaultPackages())[1:]
	for range 5 {
		fmt.Fprintln(os.Stderr, "+ god analyzers -fix", strings.Join(packages, " "))
		cmd := exec.Command(self, append([]string{"-fix"}, packages...)...)
		cmd.Env = append(os.Environ(), analyzerEnv+"=fix")
		out, err := cmd.CombinedOutput()
		os.Stderr.Write(out)
		if err != nil {
			return errors.Wrap(err, "analyzers -fix")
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
		default:
			return out
		}
	}
	return append(out, fallback...)
}

var valueFlags = map[string]bool{"C": true, "asmflags": true, "bench": true, "benchtime": true, "blockprofile": true, "count": true, "covermode": true, "coverpkg": true, "coverprofile": true, "cpu": true, "cpuprofile": true, "exec": true, "fixtool": true, "fuzz": true, "fuzztime": true, "gccgoflags": true, "gcflags": true, "ldflags": true, "list": true, "memprofile": true, "mod": true, "modfile": true, "mutexprofile": true, "o": true, "outputdir": true, "overlay": true, "p": true, "parallel": true, "pgo": true, "pkgdir": true, "run": true, "shuffle": true, "skip": true, "tags": true, "timeout": true, "toolexec": true, "trace": true, "vet": true, "vettool": true}

func takesValue(arg string) bool {
	return valueFlags[strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")]
}

func toolPath(name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join("bin", name)
}

func goCmd(args ...string) error { return execCmd("go", args...) }

var stdout io.Writer = os.Stdout

var execCmd = func(name string, args ...string) error {
	fmt.Fprintln(os.Stderr, "+", strings.Join(append([]string{name}, args...), " "))
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, os.Stderr
	return cmd.Run()
}
