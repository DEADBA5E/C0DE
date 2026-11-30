package god

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cockroachdb/errors"
)

var (
	//go:embed scaffold/agents.md
	agentsSection string
	//go:embed scaffold/check.yml
	checkWorkflow string
	//go:embed scaffold/gate.yml
	gateWorkflow string
)

const (
	agentsEnd      = "<!-- /god -->"
	agentsStart    = "<!-- god -->"
	codeOwnersFile = ".github/CODEOWNERS"
)

type scaffoldFile struct {
	mode os.FileMode
	path string
	want func(current []byte) ([]byte, error)
}

func scaffold() ([]scaffoldFile, error) {
	tool, err := findTool(modules)
	if err != nil {
		return nil, err
	}
	gate := strings.ReplaceAll(gateWorkflow, defaultTool, tool.pkg)
	goVersionFile := "go.mod"
	if _, err := os.Stat("go.work"); err == nil {
		goVersionFile = "go.work"
	}
	files := []scaffoldFile{
		{path: ".claude/settings.json", want: agentHooks("Edit|Write|MultiEdit")},
		{path: ".codex/hooks.json", want: agentHooks("^apply_patch$")},
		{path: ".github/workflows/check.yml", want: fixed(strings.ReplaceAll(checkWorkflow, "GO_VERSION_FILE", goVersionFile))},
		{path: ".github/workflows/gate.yml", want: fixed(strings.ReplaceAll(gate, "GO_VERSION_FILE", goVersionFile))},
		{path: ".gitignore", want: ensureLines("/.god/", "/bin/")},
		{path: "AGENTS.md", want: agentsFile},
	}
	for _, name := range gitHooks {
		files = append(files, scaffoldFile{mode: 0o755, path: filepath.Join(hooksDir, name), want: fixed(shim(name))})
	}
	return files, nil
}

func initCmd(args []string) error {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	check := flags.Bool("check", false, "report files that differ from what god init writes, and exit 1 if any do")
	owner := flags.String("owner", "", "GitHub user or team (@name or @org/team) to add as code owner of each module's contract/ and .github/ in .github/CODEOWNERS")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *check {
		return initCheck()
	}
	files, err := scaffold()
	if err != nil {
		return err
	}
	if *owner != "" {
		if !strings.HasPrefix(*owner, "@") {
			return errors.Newf("-owner %q: want @user or @org/team", *owner)
		}
		files = append(files, scaffoldFile{path: codeOwnersFile, want: addOwner(*owner, ownedPaths(modules)...)})
	}
	for _, file := range files {
		current, want, err := file.contents()
		if err != nil {
			return err
		}
		if bytes.Equal(current, want) && file.modeOK() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(file.path), 0o755); err != nil {
			return err
		}
		mode := file.mode
		if mode == 0 {
			mode = 0o644
		}
		if err := write(file.path, want, mode); err != nil {
			return err
		}
		fmt.Println("wrote", file.path)
	}
	return hooksCmd([]string{"install"})
}

func initCheck() error {
	files, err := scaffold()
	if err != nil {
		return err
	}
	var stale []string
	for _, file := range files {
		current, want, err := file.contents()
		if err != nil {
			return err
		}
		if !bytes.Equal(current, want) || !file.modeOK() {
			stale = append(stale, file.path)
		}
	}
	if len(stale) != 0 {
		return errors.Newf("differs from god init; run god init and review the changes:\n  %s", strings.Join(stale, "\n  "))
	}
	return nil
}

func (f scaffoldFile) contents() ([]byte, []byte, error) {
	current, err := os.ReadFile(f.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	want, err := f.want(current)
	return current, want, errors.Wrap(err, f.path)
}

func (f scaffoldFile) modeOK() bool {
	if f.mode == 0 {
		return true
	}
	info, err := os.Stat(f.path)
	return err == nil && info.Mode().Perm()&0o100 != 0
}

func fixed(content string) func([]byte) ([]byte, error) {
	return func([]byte) ([]byte, error) { return []byte(content), nil }
}

func agentsFile(current []byte) ([]byte, error) {
	text := string(current)
	start, end := strings.Index(text, agentsStart), strings.Index(text, agentsEnd)
	switch {
	case start >= 0 && end > start:
		return []byte(text[:start] + agentsSection + strings.TrimPrefix(text[end+len(agentsEnd):], "\n")), nil
	case len(current) == 0:
		return []byte("# AGENTS\n\n" + agentsSection), nil
	}
	return []byte(strings.TrimRight(text, "\n") + "\n\n" + agentsSection), nil
}

func ensureLines(lines ...string) func([]byte) ([]byte, error) {
	return func(current []byte) ([]byte, error) {
		text := string(current)
		existing := strings.Split(text, "\n")
		for _, line := range lines {
			if slices.Contains(existing, line) {
				continue
			}
			if text != "" && !strings.HasSuffix(text, "\n") {
				text += "\n"
			}
			text += line + "\n"
		}
		return []byte(text), nil
	}
}

func ownedPaths(modules []string) []string {
	paths := []string{"/.github/"}
	for _, module := range modules {
		paths = append(paths, "/"+contractPath(module)+"/")
	}
	return paths
}

func addOwner(owner string, paths ...string) func([]byte) ([]byte, error) {
	return func(current []byte) ([]byte, error) {
		lines := strings.Split(strings.TrimSuffix(string(current), "\n"), "\n")
		if len(current) == 0 {
			lines = nil
		}
		for _, path := range paths {
			i := slices.IndexFunc(lines, func(line string) bool {
				fields := strings.Fields(line)
				return len(fields) > 0 && fields[0] == path
			})
			switch {
			case i < 0:
				lines = append(lines, path+" "+owner)
			case !slices.Contains(strings.Fields(lines[i]), owner):
				lines[i] += " " + owner
			}
		}
		return []byte(strings.Join(lines, "\n") + "\n"), nil
	}
}

func agentHooks(editMatcher string) func([]byte) ([]byte, error) {
	wanted := map[string]map[string]any{
		"PostToolUse": {"hooks": []any{map[string]any{"command": "god hook agent-edit", "timeout": 120, "type": "command"}}, "matcher": editMatcher},
		"Stop":        {"hooks": []any{map[string]any{"command": "god hook agent-stop", "timeout": 600, "type": "command"}}},
	}
	return func(current []byte) ([]byte, error) {
		settings := map[string]any{}
		if len(current) != 0 {
			if err := json.Unmarshal(current, &settings); err != nil {
				return nil, err
			}
		}
		hooks, _ := settings["hooks"].(map[string]any)
		if hooks == nil {
			hooks = map[string]any{}
		}
		changed := false
		for _, event := range []string{"PostToolUse", "Stop"} {
			entries, _ := hooks[event].([]any)
			command := wanted[event]["hooks"].([]any)[0].(map[string]any)["command"]
			if !slices.ContainsFunc(entries, func(entry any) bool { return runsCommand(entry, command) }) {
				hooks[event] = append(entries, wanted[event])
				changed = true
			}
		}
		if !changed {
			return current, nil
		}
		settings["hooks"] = hooks
		out, err := json.MarshalIndent(settings, "", "  ")
		return append(out, '\n'), err
	}
}

func runsCommand(entry, command any) bool {
	fields, _ := entry.(map[string]any)
	hooks, _ := fields["hooks"].([]any)
	return slices.ContainsFunc(hooks, func(hook any) bool {
		fields, _ := hook.(map[string]any)
		return fields["command"] == command
	})
}
