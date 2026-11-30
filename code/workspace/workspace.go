package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/cockroachdb/errors"
	"golang.org/x/mod/modfile"
)

func Root() (string, error) {
	for _, name := range []string{"GOWORK", "GOMOD"} {
		out, err := exec.Command("go", "env", name).Output()
		if err != nil {
			return "", errors.Wrapf(err, "go env %s", name)
		}
		if file := strings.TrimSpace(string(out)); file != "" && file != "off" && file != os.DevNull {
			return filepath.Dir(file), nil
		}
	}
	return "", errors.New("not in a Go module or workspace; run from inside the repository")
}

func Modules(root string) ([]string, error) {
	work, err := os.ReadFile(filepath.Join(root, "go.work"))
	if errors.Is(err, os.ErrNotExist) {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
			return nil, err
		}
		return []string{"."}, nil
	}
	if err != nil {
		return nil, err
	}
	parsed, err := modfile.ParseWork("go.work", work, nil)
	if err != nil {
		return nil, err
	}
	var modules []string
	for _, use := range parsed.Use {
		modules = append(modules, filepath.ToSlash(filepath.Clean(use.Path)))
	}
	if len(modules) == 0 {
		return nil, errors.New("workspace has no modules")
	}
	return modules, nil
}

func Inside(module string) bool {
	return !filepath.IsAbs(module) && module != ".." && !strings.HasPrefix(module, "../")
}

func Patterns(modules []string) []string {
	patterns := make([]string, len(modules))
	for i, module := range modules {
		patterns[i] = "./" + strings.TrimPrefix(module+"/...", "./")
	}
	return patterns
}

func Env(root string) string {
	if _, err := os.Stat(filepath.Join(root, "go.work")); err != nil {
		return "GOWORK=off"
	}
	return "GOWORK=" + filepath.Join(root, "go.work")
}
