package main

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/DEADBA5E/tools/code/spec"
	"github.com/DEADBA5E/tools/code/workspace"
	"github.com/cockroachdb/errors"
	"golang.org/x/tools/txtar"
)

func contractCmd(args []string) error {
	if len(args) != 1 || (args[0] != "generate" && args[0] != "check") {
		return errors.New("usage: god contract generate|check")
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	return writeContracts(root, contractDir, args[0] == "check")
}

func generateContracts(root string) (map[string][]byte, error) {
	tests, err := spec.GenerateContract(root)
	if err != nil {
		return nil, err
	}
	contracts := map[string][]byte{"tests.txt": tests}
	modules, err := workspace.Modules(root)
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

func moduleContracts(root, module string, contracts map[string][]byte) error {
	pkg := "./" + filepath.ToSlash(filepath.Join(module, "cmd", "contract"))
	if _, err := os.Stat(filepath.Join(root, pkg)); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	var stderr bytes.Buffer
	cmd := exec.Command("go", "run", pkg)
	cmd.Dir, cmd.Env, cmd.Stderr = root, append(os.Environ(), "GOFLAGS=", workspace.Env(root)), &stderr
	out, err := cmd.Output()
	if err != nil {
		return errors.Newf("go run %s: %v: %s", pkg, err, stderr.String())
	}
	for _, file := range txtar.Parse(out).Files {
		if _, ok := contracts[file.Name]; ok {
			return errors.Newf("%s: contract %s is generated twice", pkg, file.Name)
		}
		contracts[file.Name] = file.Data
	}
	return nil
}

func writeContracts(root, dir string, diff bool) error {
	contracts, err := generateContracts(root)
	if err != nil {
		return errors.Wrap(err, "contract")
	}
	names := slices.Sorted(maps.Keys(contracts))
	orphans, err := orphaned(dir, contracts)
	if err != nil {
		return err
	}
	if !diff {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		for _, name := range names {
			if err := write(filepath.Join(dir, name), contracts[name], 0o644); err != nil {
				return err
			}
		}
		for _, path := range orphans {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
		return nil
	}
	var stale bool
	for _, path := range orphans {
		fmt.Fprintf(os.Stderr, "contract: %s is no longer generated; run god contract generate to remove it\n", path)
		stale = true
	}
	for _, name := range names {
		path := filepath.Join(dir, name)
		patch, err := spec.DiffContract(path, contracts[name])
		if err != nil {
			return err
		}
		if patch != nil {
			stdout.Write(patch)
			fmt.Fprintf(os.Stderr, "contract: %s is stale; run god contract generate and review the diff\n", path)
			stale = true
		}
	}
	if stale {
		return exitCode(1)
	}
	return nil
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
