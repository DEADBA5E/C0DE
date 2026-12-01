package god

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/DEADBA5E/C0DE/spec"
	"github.com/DEADBA5E/C0DE/workspace"
	"github.com/cockroachdb/errors"
	"golang.org/x/tools/txtar"
)

func contractCmd(args []string) error {
	if len(args) != 1 || (args[0] != "generate" && args[0] != "check") {
		return errors.New("usage: god contract generate|check")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if !cfg.Contracts.Enabled {
		fmt.Fprintf(os.Stderr, "god: contracts are off in %s\n", configFile)
		return nil
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	return writeContracts(root, args[0] == "check")
}

func contractPath(module string) string { return path.Join(module, "contract") }

func generateContracts(root string) (map[string]map[string][]byte, error) {
	tests, err := spec.GenerateContracts(root)
	if err != nil {
		return nil, err
	}
	contracts := map[string]map[string][]byte{}
	for module, data := range tests {
		contracts[module] = map[string][]byte{"tests.txt": data}
		if err := moduleContracts(root, module, contracts[module]); err != nil {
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

func writeContracts(root string, diff bool) error {
	generated, err := generateContracts(root)
	if err != nil {
		return errors.Wrap(err, "contract")
	}
	var stale bool
	for _, module := range slices.Sorted(maps.Keys(generated)) {
		moduleStale, err := writeModuleContracts(contractPath(module), generated[module], diff)
		if err != nil {
			return err
		}
		stale = stale || moduleStale
	}
	if stale {
		return exitCode(1)
	}
	return nil
}

func writeModuleContracts(dir string, contracts map[string][]byte, diff bool) (bool, error) {
	names := slices.Sorted(maps.Keys(contracts))
	orphans, err := orphaned(dir, contracts)
	if err != nil {
		return false, err
	}
	if !diff {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return false, err
		}
		for _, file := range names {
			if err := write(filepath.Join(dir, file), contracts[file], 0o644); err != nil {
				return false, err
			}
		}
		for _, orphan := range orphans {
			if err := os.Remove(orphan); err != nil {
				return false, err
			}
		}
		return false, nil
	}
	var stale bool
	for _, orphan := range orphans {
		fmt.Fprintf(os.Stderr, "contract: %s is no longer generated; run god contract generate to remove it\n", orphan)
		stale = true
	}
	for _, file := range names {
		patch, err := spec.DiffContract(filepath.Join(dir, file), contracts[file])
		if err != nil {
			return false, err
		}
		if patch != nil {
			stdout.Write(patch)
			fmt.Fprintf(os.Stderr, "contract: %s is stale; run god contract generate and review the diff\n", filepath.Join(dir, file))
			stale = true
		}
	}
	return stale, nil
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
