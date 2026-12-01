package god

import (
	"flag"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/DEADBA5E/C0DE/rnc"
	"github.com/cockroachdb/errors"
)

func commitFormat(cfg commitConfig) string {
	title, body := "summary", "Optional body."
	if cfg.Areas {
		title = "area[, area]: summary in lowercase, imperative, no period"
	}
	if cfg.Width > 0 {
		body = fmt.Sprintf("Optional body wrapped at %d columns.", cfg.Width)
	}
	text := fmt.Sprintf(`want:

  %s

  %s

Write it like a user-facing release note: what changes for people using
the code and why, not how the code changed; the diff already shows that.`, title, body)
	if cfg.Areas {
		text += "\n\nareas are changed package paths, relative to their module when it is not at the root (such as spec or cmd/god), top-level directories (such as doc or contract), or all"
	}
	if cfg.style != nil {
		text += fmt.Sprintf("\n\nas markdown with the title as an h1, the message must match commits.style in %s: %s", configFile, cfg.Style)
	}
	return text
}

func area(file string) string {
	dir := path.Dir(file)
	if i := strings.Index(dir+"/", "/testdata/"); i >= 0 {
		dir = dir[:i]
	}
	if dir == "." {
		return "all"
	}
	nested := slices.DeleteFunc(slices.Clone(modules), func(module string) bool { return module == "." })
	slices.SortFunc(nested, func(a, b string) int { return len(b) - len(a) })
	for _, module := range nested {
		if dir == module {
			return module
		}
		if inside, ok := strings.CutPrefix(dir, module+"/"); ok {
			return inside
		}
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

func checkMessage(message string, files []string, cfg commitConfig) error {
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
	if n := utf8.RuneCountInString(title); cfg.Width > 0 && n > cfg.Width {
		problems = append(problems, fmt.Sprintf("title is %d characters; at most %d", n, cfg.Width))
	}
	if cfg.Areas {
		problems = append(problems, titleProblems(title, files)...)
	}
	if len(lines) > 1 && lines[1] != "" {
		problems = append(problems, "second line must be blank")
	}
	for i, line := range lines[1:] {
		if n := utf8.RuneCountInString(line); cfg.Width > 0 && n > cfg.Width && strings.Contains(line, " ") && !trailer(line) {
			problems = append(problems, fmt.Sprintf("line %d is %d characters; wrap at %d", i+2, n, cfg.Width))
		}
	}
	if cfg.style != nil {
		doc := "# " + title + "\n\n" + strings.Join(lines[1:], "\n")
		if err := rnc.Match([]byte(doc), cfg.style); err != nil {
			problems = append(problems, "structure: "+err.Error())
		}
	}
	if len(problems) != 0 {
		return errors.Newf("commit message:\n  %s\n\n%s", strings.Join(problems, "\n  "), commitFormat(cfg))
	}
	return nil
}

func titleProblems(title string, files []string) []string {
	var problems []string
	prefix, summary, ok := strings.Cut(title, ": ")
	if !ok || prefix == "" {
		return []string{"title must start with \"area: \""}
	}
	allowed := append(areas(files), "all")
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
	return problems
}

func trailer(line string) bool {
	key, value, ok := strings.Cut(line, ": ")
	return ok && value != "" && !strings.Contains(key, " ")
}

func changedFiles(rev string) ([]string, error) {
	if _, err := resolve(rev); err != nil && rev != emptyTree {
		return nil, nil
	}
	out, err := git("diff", "--cached", "--name-only", "--no-renames", rev)
	if err != nil || out == "" {
		return nil, err
	}
	return strings.Split(out, "\n"), nil
}

func stagedFiles() ([]string, error) {
	if _, err := resolve("HEAD"); err != nil {
		return changedFiles(emptyTree)
	}
	files, err := changedFiles("HEAD")
	if err != nil || len(files) != 0 {
		return files, err
	}
	return changedFiles("HEAD~1")
}

func amendMarker() (string, error) {
	return git("rev-parse", "--git-path", "GOD_AMEND")
}

var commitValueFlags = map[string]bool{"--author": true, "--cleanup": true, "--date": true, "--file": true, "--fixup": true, "--message": true, "--pathspec-from-file": true, "--reedit-message": true, "--reuse-message": true, "--squash": true, "--template": true, "--trailer": true}

func valueFlag(name string) bool {
	if commitValueFlags[name] {
		return true
	}
	matches := 0
	for flag := range commitValueFlags {
		if len(name) >= len("--am") && strings.HasPrefix(flag, name) {
			matches++
		}
	}
	return matches == 1
}

func markAmend(source, sha string, args []string) bool {
	if args == nil {
		return source == "commit" && sha == "HEAD"
	}
	value := false
	for _, arg := range args[min(len(args), 2):] {
		switch {
		case value:
			value = false
		case arg == "--":
			return false
		case strings.HasPrefix(arg, "--"):
			name, _, inline := strings.Cut(arg, "=")
			if len(name) >= len("--am") && strings.HasPrefix("--amend", name) {
				return true
			}
			value = !inline && valueFlag(name)
		case strings.HasPrefix(arg, "-") && len(arg) > 1:
			if i := strings.IndexAny(arg[1:], "CFcmt"); i >= 0 {
				value = i == len(arg)-2
			}
		}
	}
	return false
}

func amend(message string) (bool, error) {
	marker, err := amendMarker()
	if err != nil {
		return false, err
	}
	if _, err := os.Stat(marker); err == nil {
		return true, os.Remove(marker)
	}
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
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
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
		return errors.CombineErrors(err, checkMessage(string(data), files, cfg.Commits))
	}
	amended, err := changedFiles("HEAD~1")
	if err != nil {
		return err
	}
	return checkMessage(string(data), append(files, amended...), cfg.Commits)
}

func prepareCommitMsg(file, source, sha string) error {
	marker, err := amendMarker()
	if err != nil {
		return err
	}
	if err := os.Remove(marker); err != nil && !os.IsNotExist(err) {
		return err
	}
	if markAmend(source, sha, processArgs(os.Getppid())) {
		return os.WriteFile(marker, nil, 0o644)
	}
	if source != "" {
		return nil
	}
	cfg, err := loadConfig()
	if err != nil || !cfg.Commits.Areas {
		return err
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

func commitsCmd(args []string) error {
	flags := flag.NewFlagSet("commits", flag.ContinueOnError)
	baseFlag := flags.String("base", "", "base revision (default: merge base with origin/HEAD, origin/main or main)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	sha, err := resolve(revArg(flags.Args()))
	if err != nil {
		return errors.Newf("unknown revision %q", revArg(flags.Args()))
	}
	base, err := reviewBase(sha, *baseFlag)
	if err != nil {
		return err
	}
	cfg, err := loadConfigAt(baseTip(sha, *baseFlag))
	if err != nil {
		return err
	}
	revs := base + ".." + sha
	if base == emptyTree {
		revs = sha
	}
	out, err := git("rev-list", "--no-merges", "--reverse", revs)
	if err != nil || out == "" {
		return err
	}
	var failed []string
	for _, commit := range strings.Split(out, "\n") {
		logged, err := git("log", "-1", "--format=%an%x00%B", commit)
		if err != nil {
			return err
		}
		author, message, _ := strings.Cut(logged, "\x00")
		if slices.Contains(cfg.Commits.SkipAuthors, author) {
			continue
		}
		files, err := git("diff-tree", "-z", "--root", "--no-commit-id", "--name-only", "--no-renames", "-r", commit)
		if err != nil {
			return err
		}
		if err := checkMessage(message, strings.FieldsFunc(files, func(r rune) bool { return r == 0 }), cfg.Commits); err != nil {
			title, _, _ := strings.Cut(message, "\n")
			failed = append(failed, fmt.Sprintf("%.12s %s\n%v", commit, title, err))
		}
	}
	if len(failed) != 0 {
		return errors.Newf("%d of the commits in %s fail the commit message check:\n\n%s", len(failed), revs, strings.Join(failed, "\n\n"))
	}
	return nil
}
