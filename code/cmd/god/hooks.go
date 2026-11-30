package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/cockroachdb/errors"
)

const hooksDir = ".githooks"

var gitHooks = []string{"commit-msg", "pre-commit", "pre-push", "prepare-commit-msg"}

type exitCode int

func (c exitCode) Error() string { return fmt.Sprintf("exit status %d", int(c)) }

func hooksCmd(args []string) error {
	if len(args) != 1 || args[0] != "install" {
		return errors.New("usage: god hooks install")
	}
	root, err := gitRoot()
	if err != nil {
		return err
	}
	for _, name := range gitHooks {
		path := filepath.Join(root, hooksDir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(shim(name)), 0o755); err != nil {
			return err
		}
	}
	if _, err := git("-C", root, "config", "core.hooksPath", hooksDir); err != nil {
		return err
	}
	refspec := "+" + notesRef + ":" + fetchedNotesRef
	if remote, err := git("-C", root, "remote"); err == nil && strings.Contains("\n"+remote+"\n", "\norigin\n") {
		fetches, _ := git("-C", root, "config", "--get-all", "remote.origin.fetch")
		if !strings.Contains(fetches, refspec) {
			if _, err := git("-C", root, "config", "--add", "remote.origin.fetch", refspec); err != nil {
				return err
			}
		}
		fmt.Println("git fetch now also fetches reviews into", fetchedNotesRef)
	}
	fmt.Printf("git hooks installed: %s (%s)\n", hooksDir, strings.Join(gitHooks, ", "))
	return nil
}

func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

func shim(name string) string {
	return "#!/bin/sh\nexec god hook " + name + " \"$@\"\n"
}

func hookCmd(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: god hook commit-msg|pre-commit|pre-push|prepare-commit-msg|agent-edit|agent-stop")
	}
	if os.Getenv("GOD_REVIEW") != "" {
		return nil
	}
	switch args[0] {
	case "pre-commit":
		return staged(func() error { return checks(vetAll, shortTests, contractCheck) })
	case "commit-msg":
		if len(args) < 2 {
			return errors.New("usage: god hook commit-msg <file>")
		}
		return commitMsg(args[1])
	case "prepare-commit-msg":
		if len(args) < 2 {
			return errors.New("usage: god hook prepare-commit-msg <file> [source [sha]]")
		}
		return prepareCommitMsg(args[1], argAt(args, 2), argAt(args, 3))
	case "pre-push":
		if len(args) < 2 {
			return errors.New("usage: god hook pre-push <remote> [url]")
		}
		return prePush(args[1], os.Stdin)
	case "agent-edit":
		return agentEdit(os.Stdin)
	case "agent-stop":
		return agentStop(os.Stdin)
	}
	return errors.Newf("unknown hook %q", args[0])
}

func vetAll() error        { return vet(nil) }
func shortTests() error    { return test([]string{"-short"}) }
func fullTests() error     { return test(nil) }
func contractCheck() error { return contractCmd([]string{"check"}) }
func fixAll() error        { return fix(nil) }

func checks(steps ...func() error) error {
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func staged(step func() error) error {
	status, err := git("status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return err
	}
	if !unstaged(status) {
		return step()
	}
	dir, err := os.MkdirTemp("", "god-staged-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if _, err := git("checkout-index", "--all", "--prefix="+dir+"/"); err != nil {
		return err
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	if err := os.Chdir(dir); err != nil {
		return err
	}
	defer os.Chdir(wd)
	fmt.Fprintln(os.Stderr, "god: checking the staged snapshot in", dir)
	return step()
}

func unstaged(status string) bool {
	for _, line := range strings.Split(status, "\n") {
		if len(line) >= 2 && (line[1] != ' ' || line[:2] == "??") {
			return true
		}
	}
	return false
}

type push struct {
	localRef, localSHA, remoteRef, remoteSHA string
}

const zeroSHA = "0000000000000000000000000000000000000000"

func parsePush(r io.Reader) ([]push, error) {
	var pushes []push
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 4 {
			return nil, errors.Newf("unexpected pre-push line %q", scanner.Text())
		}
		p := push{fields[0], fields[1], fields[2], fields[3]}
		if strings.Trim(p.localSHA, "0") == "" || strings.HasPrefix(p.localRef, "refs/notes/") {
			continue
		}
		pushes = append(pushes, p)
	}
	return pushes, scanner.Err()
}

func prePush(remote string, stdin io.Reader) error {
	pushes, err := parsePush(stdin)
	if err != nil || len(pushes) == 0 {
		return err
	}
	if err := fullTests(); err != nil {
		return err
	}
	for _, p := range pushes {
		_, n, err := review(p.localSHA, reviewOptions{})
		if err != nil {
			return err
		}
		printReview(os.Stderr, n)
		if err := verifyCommit(p.localSHA, ""); err != nil {
			return err
		}
	}
	if os.Getenv("GOD_PUSH") == "" {
		fmt.Fprintf(os.Stderr, "god: reviews are not pushed by git push; use god push, or git push %s %s, so CI can verify them\n", remote, notesRef)
	}
	return nil
}

var patchFile = regexp.MustCompile(`(?m)^\*\*\* (?:Add File|Update File|Move to): (.+)$`)

func editedPaths(stdin io.Reader) ([]string, error) {
	var input struct {
		ToolInput struct {
			Command  string `json:"command"`
			FilePath string `json:"file_path"`
		} `json:"tool_input"`
	}
	if err := json.NewDecoder(stdin).Decode(&input); err != nil {
		return nil, err
	}
	var paths []string
	if input.ToolInput.FilePath != "" {
		paths = append(paths, input.ToolInput.FilePath)
	}
	for _, match := range patchFile.FindAllStringSubmatch(input.ToolInput.Command, -1) {
		paths = append(paths, strings.TrimSpace(match[1]))
	}
	return paths, nil
}

func agentEdit(stdin io.Reader) error {
	paths, err := editedPaths(stdin)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(paths, func(path string) bool { return slices.Contains([]string{".go", ".gox", ".sql"}, filepath.Ext(path)) }) {
		return nil
	}
	return toAgent(vetAll)
}

func agentStop(stdin io.Reader) error {
	var input struct {
		StopHookActive bool `json:"stop_hook_active"`
	}
	if err := json.NewDecoder(stdin).Decode(&input); err != nil {
		return err
	}
	err := toAgent(func() error { return checks(fixAll, vetAll, shortTests, contractCheck) })
	if err != nil && input.StopHookActive {
		fmt.Fprintln(os.Stderr, "god: checks still failing after a retry; stopping so a human can look")
		return nil
	}
	return err
}

func toAgent(step func() error) error {
	saved := stdout
	stdout = os.Stderr
	defer func() { stdout = saved }()
	if err := step(); err != nil {
		fmt.Fprintln(os.Stderr, "god:", err)
		return exitCode(2)
	}
	return nil
}
