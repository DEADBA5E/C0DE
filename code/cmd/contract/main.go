package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"dead/code/spec"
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
	return map[string][]byte{"tests.txt": tests}, nil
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
	if !diff {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fail(err)
		}
		for _, name := range names {
			if err := write(filepath.Join(dir, name), contracts[name]); err != nil {
				return fail(err)
			}
		}
		return 0
	}
	status := 0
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
