package main

import (
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cockroachdb/errors"
)

const (
	maxTitle      = 72
	maxBodyLine   = 72
	contractTrail = "Contract:"
	commitFormat  = `want:

  area[, area]: summary in lowercase, imperative, no period

  Optional body wrapped at 72 columns.

Write it like a user-facing release note: what changes for people using
the code and why, not how the code changed; the diff already shows that.

  Contract: why contract/ changed (required when it changes)

areas are changed package paths relative to code/ (such as spec or cmd/god), top-level directories (such as doc or contract), or all`
)

func area(file string) string {
	dir := path.Dir(file)
	if i := strings.Index(dir+"/", "/testdata/"); i >= 0 {
		dir = dir[:i]
	}
	switch {
	case dir == ".":
		return "all"
	case dir == "code":
		return "code"
	case strings.HasPrefix(dir, "code/"):
		return strings.TrimPrefix(dir, "code/")
	}
	return strings.SplitN(dir, "/", 2)[0]
}

func areas(files []string) []string {
	var out []string
	for _, file := range files {
		if a := area(file); !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	slices.Sort(out)
	return out
}

func cleanMessage(message string) []string {
	var lines []string
	for _, line := range strings.Split(message, "\n") {
		if strings.HasPrefix(line, "# ------------------------ >8 ------------------------") {
			break
		}
		if !strings.HasPrefix(line, "#") {
			lines = append(lines, strings.TrimRight(line, " \t"))
		}
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	return lines
}

func checkMessage(message string, files []string, amended ...string) error {
	lines := cleanMessage(message)
	if len(lines) == 0 {
		return errors.New("empty commit message")
	}
	title := lines[0]
	for _, prefix := range []string{"fixup! ", "squash! ", "amend! ", "Revert \"", "Merge "} {
		if strings.HasPrefix(title, prefix) {
			return nil
		}
	}
	var problems []string
	if n := utf8.RuneCountInString(title); n > maxTitle {
		problems = append(problems, fmt.Sprintf("title is %d characters; at most %d", n, maxTitle))
	}
	prefix, summary, ok := strings.Cut(title, ": ")
	allowed := append(areas(append(slices.Clone(files), amended...)), "all")
	if !ok || prefix == "" {
		problems = append(problems, "title must start with \"area: \"")
	} else {
		for _, a := range strings.Split(prefix, ", ") {
			if !slices.Contains(allowed, a) {
				problems = append(problems, fmt.Sprintf("area %q is not changed by this commit; changed: %s", a, strings.Join(allowed, ", ")))
			}
		}
		first, _ := utf8.DecodeRuneInString(summary)
		switch {
		case summary == "":
			problems = append(problems, "summary is empty")
		case unicode.IsUpper(first):
			problems = append(problems, "summary must start in lowercase")
		case strings.HasSuffix(summary, "."):
			problems = append(problems, "summary must not end with a period")
		}
	}
	if len(lines) > 1 && lines[1] != "" {
		problems = append(problems, "second line must be blank")
	}
	for i, line := range lines[1:] {
		if n := utf8.RuneCountInString(line); n > maxBodyLine && strings.Contains(line, " ") && !trailer(line) {
			problems = append(problems, fmt.Sprintf("line %d is %d characters; wrap at %d", i+2, n, maxBodyLine))
		}
	}
	if slices.ContainsFunc(files, func(f string) bool { return strings.HasPrefix(f, contractDir) }) {
		if !slices.ContainsFunc(lines[1:], func(l string) bool {
			return strings.HasPrefix(l, contractTrail) && strings.TrimSpace(strings.TrimPrefix(l, contractTrail)) != ""
		}) {
			problems = append(problems, "contract/ changed; add a \"Contract: why\" trailer")
		}
	}
	if len(problems) != 0 {
		return errors.Newf("commit message:\n  %s\n\n%s", strings.Join(problems, "\n  "), commitFormat)
	}
	return nil
}

func trailer(line string) bool {
	key, value, ok := strings.Cut(line, ": ")
	return ok && value != "" && !strings.Contains(key, " ")
}

func changedFiles(rev string) ([]string, error) {
	if _, err := resolve(rev); err != nil {
		return nil, nil
	}
	out, err := git("diff", "--cached", "--name-only", "--no-renames", rev)
	if err != nil || out == "" {
		return nil, err
	}
	return strings.Split(out, "\n"), nil
}

func stagedFiles() ([]string, error) {
	files, err := changedFiles("HEAD")
	if err != nil || len(files) != 0 {
		return files, err
	}
	return changedFiles("HEAD~1")
}

func amend(message string) (bool, error) {
	staged, err := changedFiles("HEAD")
	if err != nil || len(staged) == 0 {
		return err == nil, err
	}
	head, err := git("log", "-1", "--format=%s", "HEAD")
	if err != nil {
		return false, nil
	}
	lines := cleanMessage(message)
	return len(lines) > 0 && lines[0] == head, nil
}

func commitMsg(file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	files, err := stagedFiles()
	if err != nil {
		return err
	}
	amending, err := amend(string(data))
	if err != nil || !amending {
		return errors.CombineErrors(err, checkMessage(string(data), files))
	}
	amended, err := changedFiles("HEAD~1")
	if err != nil {
		return err
	}
	return checkMessage(string(data), files, amended...)
}

func prepareCommitMsg(file, source string) error {
	if source != "" {
		return nil
	}
	files, err := stagedFiles()
	if err != nil || len(files) == 0 {
		return err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return os.WriteFile(file, []byte(strings.Join(areas(files), ", ")+": \n"+string(data)), 0o644)
}
