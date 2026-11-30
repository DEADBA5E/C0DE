package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"dead/code/spec"
	"github.com/cockroachdb/errors"
	"golang.org/x/mod/modfile"
	"golang.org/x/tools/txtar"
)

func main() {
	dir := flag.String("dir", "contract", "contract directory")
	diff := flag.Bool("diff", false, "print a diff instead of writing; exit 1 if any contract is stale")
	flag.Parse()
	os.Exit(run(*dir, *diff))
}

func generate(root string) (map[string][]byte, error) {
	tests, err := spec.GenerateContract(root)
	if err != nil {
		return nil, err
	}
	contracts := map[string][]byte{"tests.txt": tests}
	modules, err := workspaceModules(root)
	if err != nil {
		return nil, err
	}
	for _, module := range modules {
		if err := moduleContracts(root, module, contracts); err != nil {
			return nil, err
		}
	}
	return contracts, nil
}

func workspaceModules(root string) ([]string, error) {
	work, err := os.ReadFile(filepath.Join(root, "go.work"))
	if err != nil {
		return nil, err
	}
	parsed, err := modfile.ParseWork("go.work", work, nil)
	if err != nil {
		return nil, err
	}
	var modules []string
	for _, use := range parsed.Use {
		if module := filepath.Clean(use.Path); module != "code" {
			modules = append(modules, module)
		}
	}
	return modules, nil
}

func moduleContracts(root, module string, contracts map[string][]byte) error {
	pkg := "./" + filepath.ToSlash(filepath.Join(module, "cmd", "contract"))
	if _, err := os.Stat(filepath.Join(root, pkg)); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	var stderr bytes.Buffer
	cmd := exec.Command("go", "run", pkg)
	cmd.Dir, cmd.Env, cmd.Stderr = root, append(os.Environ(), "GOFLAGS=", "GOWORK="+filepath.Join(root, "go.work")), &stderr
	out, err := cmd.Output()
	if err != nil {
		return errors.Wrapf(err, "go run %s: %s", pkg, stderr.String())
	}
	for _, file := range txtar.Parse(out).Files {
		if _, ok := contracts[file.Name]; ok {
			return errors.Newf("%s: contract %s is generated twice", pkg, file.Name)
		}
		contracts[file.Name] = file.Data
	}
	return nil
}

func run(dir string, diff bool) int {
	root, err := os.Getwd()
	if err != nil {
		return fail(err)
	}
	contracts, err := generate(root)
	if err != nil {
		return fail(err)
	}
	names := make([]string, 0, len(contracts))
	for name := range contracts {
		names = append(names, name)
	}
	slices.Sort(names)
	orphans, err := orphaned(dir, contracts)
	if err != nil {
		return fail(err)
	}
	if !diff {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fail(err)
		}
		for _, name := range names {
			if err := write(filepath.Join(dir, name), contracts[name]); err != nil {
				return fail(err)
			}
		}
		for _, path := range orphans {
			if err := os.Remove(path); err != nil {
				return fail(err)
			}
		}
		return 0
	}
	status := 0
	for _, path := range orphans {
		fmt.Fprintf(os.Stderr, "contract: %s is no longer generated; run god contract generate to remove it\n", path)
		status = 1
	}
	for _, name := range names {
		path := filepath.Join(dir, name)
		patch, err := spec.DiffContract(path, contracts[name])
		if err != nil {
			return fail(err)
		}
		if patch != nil {
			os.Stdout.Write(patch)
			fmt.Fprintf(os.Stderr, "contract: %s is stale; run god contract generate and review the diff\n", path)
			status = 1
		}
	}
	return status
}

func orphaned(dir string, contracts map[string][]byte) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var orphans []string
	for _, entry := range entries {
		if _, ok := contracts[entry.Name()]; !ok && !entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			orphans = append(orphans, filepath.Join(dir, entry.Name()))
		}
	}
	return orphans, nil
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "contract:", err)
	return 2
}

// ! Rename a complete temporary file so a failure never truncates a contract.
func write(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err = file.Chmod(0o644); err != nil {
		file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
