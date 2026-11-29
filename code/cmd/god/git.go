package main

import (
	"bytes"
	"os/exec"
	"strings"

	"github.com/cockroachdb/errors"
)

const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

var baseCandidates = []string{"origin/HEAD", "origin/main", "main"}

func git(args ...string) (string, error) {
	return gitInput("", args...)
}

func gitInput(stdin string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", errors.Wrapf(err, "git %s: %s", strings.Join(args, " "), strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}

func gitRoot() (string, error) {
	return git("rev-parse", "--show-toplevel")
}

func resolve(rev string) (string, error) {
	return git("rev-parse", "--verify", "--quiet", rev+"^{commit}")
}

func defaultBase(sha string) (string, error) {
	for _, candidate := range baseCandidates {
		ref, err := resolve(candidate)
		if err != nil {
			continue
		}
		base, err := git("merge-base", ref, sha)
		if err == nil && base != sha {
			return base, nil
		}
	}
	if parent, err := resolve(sha + "~1"); err == nil {
		return parent, nil
	}
	return emptyTree, nil
}

func changed(base, sha string, paths ...string) (bool, error) {
	err := exec.Command("git", append([]string{"diff", "--quiet", base, sha, "--"}, paths...)...).Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return false, nil
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return true, nil
	}
	return false, errors.Wrap(err, "git diff")
}
