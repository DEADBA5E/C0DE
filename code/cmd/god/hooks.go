package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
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
		return errors.New("usage: god hook commit-msg|pre-commit|pre-push|prepare-commit-msg|claude-edit|claude-stop")
	}
	if os.Getenv("GOD_REVIEW") != "" {
		return nil
	}
	switch args[0] {
	case "pre-commit":
		return checks(vetAll, shortTests, contractCheck)
	case "commit-msg":
		if len(args) < 2 {
			return errors.New("usage: god hook commit-msg <file>")
		}
		return commitMsg(args[1])
	case "prepare-commit-msg":
		if len(args) < 2 {
			return errors.New("usage: god hook prepare-commit-msg <file> [source [sha]]")
		}
		return prepareCommitMsg(args[1], argAt(args, 2))
	case "pre-push":
		if len(args) < 2 {
			return errors.New("usage: god hook pre-push <remote> [url]")
		}
		return prePush(args[1], os.Stdin)
	case "claude-edit":
		return claudeEdit(os.Stdin)
	case "claude-stop":
		return claudeStop(os.Stdin)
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
		opts := reviewOptions{}
		if strings.Trim(p.remoteSHA, "0") != "" {
			if base, err := git("merge-base", p.remoteSHA, p.localSHA); err == nil && base != p.localSHA {
				opts.base = base
			}
		}
		_, n, err := review(p.localSHA, opts)
		if err != nil {
			return err
		}
		printReview(os.Stderr, n)
		if err := verifyCommit(p.localSHA, opts.base); err != nil {
			return err
		}
	}
	pushNotes(remote)
	return nil
}

func pushNotes(remote string) {
	refspec := notesRef + ":" + notesRef
	if _, err := git("push", "--no-verify", remote, refspec); err == nil {
		return
	}
	merged := notesRef + "-remote"
	_, err := git("fetch", remote, "+"+notesRef+":"+merged)
	if err == nil {
		_, err = git("notes", "--ref="+notesRef, "merge", "-s", "ours", merged)
	}
	if err == nil {
		_, err = git("push", "--no-verify", remote, refspec)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "god: warning: reviews not pushed to %s: %v\n", remote, err)
	}
}

func claudeEdit(stdin io.Reader) error {
	var input struct {
		ToolInput struct {
			FilePath string `json:"file_path"`
		} `json:"tool_input"`
	}
	if err := json.NewDecoder(stdin).Decode(&input); err != nil {
		return err
	}
	if !strings.HasSuffix(input.ToolInput.FilePath, ".go") {
		return nil
	}
	return toAgent(vetAll)
}

func claudeStop(stdin io.Reader) error {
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
