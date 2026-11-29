package main

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/cockroachdb/errors"
)

func pushCmd(args []string) error {
	remote, revs, err := pushTargets(args)
	if err != nil {
		return err
	}
	for _, rev := range revs {
		if _, _, err := review(rev, reviewOptions{}); err != nil {
			return err
		}
	}
	var before string
	if len(revs) != 0 {
		if before, err = pushNotes(remote); err != nil {
			return err
		}
	}
	fmt.Fprintln(os.Stderr, "+ git push", strings.Join(args, " "))
	cmd := exec.Command("git", append([]string{"push"}, args...)...)
	cmd.Env = append(os.Environ(), "GOD_PUSH=1")
	cmd.Stderr, cmd.Stdin, cmd.Stdout = os.Stderr, os.Stdin, stdout
	if err := cmd.Run(); err != nil {
		return err
	}
	if after, _ := git("rev-parse", "--verify", "--quiet", notesRef); len(revs) != 0 && after != before {
		_, err = pushNotes(remote)
	}
	return err
}

var pushValueFlags = map[string]bool{"--exec": true, "--push-option": true, "--receive-pack": true, "--repo": true, "-o": true}

func pushArgs(args []string) []string {
	var positional []string
	for i := 0; i < len(args); i++ {
		switch {
		case pushValueFlags[args[i]]:
			i++
		case !strings.HasPrefix(args[i], "-"):
			positional = append(positional, args[i])
		}
	}
	return positional
}

func pushTargets(args []string) (string, []string, error) {
	positional := pushArgs(args)
	var revs []string
	deleting := slices.Contains(args, "--delete") || slices.Contains(args, "-d")
	switch {
	case deleting:
	case len(positional) > 1:
		for _, refspec := range positional[1:] {
			if src, _, _ := strings.Cut(strings.TrimPrefix(refspec, "+"), ":"); src != "" {
				revs = append(revs, src)
			}
		}
	default:
		revs = []string{"HEAD"}
	}
	if len(positional) > 0 {
		return positional[0], revs, nil
	}
	branch, err := git("symbolic-ref", "--short", "HEAD")
	if err == nil {
		if remote, err := git("config", "branch."+branch+".remote"); err == nil && remote != "" {
			return remote, revs, nil
		}
	}
	if _, err := git("remote", "get-url", "origin"); err != nil {
		return "", nil, errors.New("no remote to push to; name one: god push <remote>")
	}
	return "origin", revs, nil
}

func pushNotes(remote string) (string, error) {
	refspec := notesRef + ":" + notesRef
	if _, err := git("push", "--no-verify", remote, refspec); err != nil {
		merged := notesRef + "-remote"
		if _, err := git("fetch", remote, "+"+notesRef+":"+merged); err != nil {
			return "", errors.Wrap(err, "push reviews")
		}
		if _, err := git("notes", "--ref="+notesRef, "merge", "-s", "ours", merged); err != nil {
			return "", errors.Wrap(err, "merge reviews")
		}
		if _, err := git("push", "--no-verify", remote, refspec); err != nil {
			return "", errors.Wrap(err, "push reviews")
		}
	}
	return git("rev-parse", notesRef)
}
