package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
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
	args = withUpstream(args, remote)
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

func withUpstream(args []string, remote string) []string {
	positional := pushArgs(args)
	branch, _ := git("symbolic-ref", "--short", "HEAD")
	if len(positional) > 1 || branch == "" || slices.ContainsFunc(args, func(arg string) bool { return refspecFlags[arg] || strings.HasPrefix(arg, "--repo") }) {
		return args
	}
	for _, key := range []string{"branch." + branch + ".merge", "branch." + branch + ".pushRemote", "remote.pushDefault"} {
		if value, _ := git("config", key); value != "" {
			return args
		}
	}
	out := append([]string{"-u"}, args...)
	if len(positional) == 0 {
		out = append(out, remote)
	}
	return append(out, "HEAD")
}

var refspecFlags = map[string]bool{"--all": true, "--branches": true, "--delete": true, "--mirror": true, "--tags": true, "-d": true}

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
	branch, _ := git("symbolic-ref", "--short", "HEAD")
	for _, key := range []string{"branch." + branch + ".pushRemote", "remote.pushDefault", "branch." + branch + ".remote"} {
		if remote, err := git("config", key); err == nil && remote != "" {
			return remote, revs, nil
		}
	}
	if _, err := git("remote", "get-url", "origin"); err != nil {
		return "", nil, errors.New("no remote to push to; name one: god push <remote>")
	}
	return "origin", revs, nil
}

var runID = regexp.MustCompile(`/runs/(\d+)`)

func reviewPushCmd(args []string) error {
	remote, _, err := pushTargets(args)
	if err != nil {
		return err
	}
	if _, err := pushNotes(remote); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "god: reviews pushed to %s\n", remote)
	return rerunGate()
}

func rerunGate() error {
	out, err := exec.Command("gh", "pr", "checks", "--json", "name,state,link").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "god: re-run the pull request's gate check to pick up the new reviews")
		return nil
	}
	var checks []struct {
		Link  string `json:"link"`
		Name  string `json:"name"`
		State string `json:"state"`
	}
	if err := json.Unmarshal(out, &checks); err != nil {
		return errors.Wrap(err, "parse gh pr checks")
	}
	for _, check := range checks {
		match := runID.FindStringSubmatch(check.Link)
		if check.Name != "gate" || check.State != "FAILURE" || match == nil {
			continue
		}
		fmt.Fprintln(os.Stderr, "+ gh run rerun", match[1], "--failed")
		if out, err := exec.Command("gh", "run", "rerun", match[1], "--failed").CombinedOutput(); err != nil {
			return errors.Newf("rerun gate: %s", strings.TrimSpace(string(out)))
		}
		return nil
	}
	return nil
}

func pushNotes(remote string) (string, error) {
	refspec := notesRef + ":" + notesRef
	if _, err := git("push", "--no-verify", remote, refspec); err != nil {
		merged := fetchedNotesRef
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
