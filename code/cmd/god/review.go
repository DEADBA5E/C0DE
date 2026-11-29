package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/cockroachdb/errors"
)

const (
	notesRef     = "refs/notes/god-review"
	checklist    = "doc/review.md"
	contractDir  = "contract/"
	maxDiffBytes = 400 << 10
)

//go:embed review.md
var instructions string

//go:embed review.schema.json
var reviewSchema string

type finding struct {
	Severity string `json:"severity"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Message  string `json:"message"`
}

type approval struct {
	By     string    `json:"by"`
	At     time.Time `json:"at"`
	Commit string    `json:"commit"`
}

type note struct {
	Version  int       `json:"version"`
	Commit   string    `json:"commit"`
	Tree     string    `json:"tree"`
	Base     string    `json:"base"`
	Reviewer string    `json:"reviewer,omitempty"`
	CostUSD  float64   `json:"cost_usd,omitempty"`
	Summary  string    `json:"summary,omitempty"`
	Findings []finding `json:"findings"`
	Reviewed bool      `json:"reviewed"`
}

func (n *note) blocking() []finding {
	var out []finding
	for _, f := range n.Findings {
		if f.Severity == "blocking" {
			out = append(out, f)
		}
	}
	return out
}

func verify(n *note, contractChanged bool, approved *approval) error {
	switch {
	case n == nil || !n.Reviewed:
		return errors.New("not reviewed; run god review")
	case len(n.blocking()) != 0:
		return errors.Newf("review has %d blocking findings; fix them, commit, and run god review", len(n.blocking()))
	case contractChanged && approved == nil:
		return errors.New("contract/ changed and needs human approval; run god review approve")
	}
	return nil
}

func treeOf(sha string) (string, error) {
	return git("rev-parse", sha+"^{tree}")
}

func readObjectNote(object string, v any) (bool, error) {
	out, err := git("notes", "--ref="+notesRef, "show", object)
	if err != nil {
		return false, nil
	}
	if err := json.Unmarshal([]byte(out), v); err != nil {
		return false, errors.Wrapf(err, "parse note for %s", object)
	}
	return true, nil
}

func writeObjectNote(object string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = gitInput(string(data)+"\n", "notes", "--ref="+notesRef, "add", "-f", "-F", "-", object)
	return err
}

func readNote(tree string) (*note, error) {
	var n note
	ok, err := readObjectNote(tree, &n)
	if !ok {
		return nil, err
	}
	return &n, nil
}

func writeNote(n *note) error {
	return writeObjectNote(n.Tree, n)
}

func contractTree(sha string) (string, error) {
	tree, err := git("rev-parse", sha+":"+strings.TrimSuffix(contractDir, "/"))
	if err != nil {
		return emptyTree, nil
	}
	return tree, nil
}

func readApproval(sha string) (*approval, error) {
	tree, err := contractTree(sha)
	if err != nil {
		return nil, err
	}
	var a approval
	ok, err := readObjectNote(tree, &a)
	if !ok {
		return nil, err
	}
	return &a, nil
}

type reviewOptions struct {
	base  string
	model string
	force bool
}

func reviewCmd(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "approve":
			return approveCmd(args[1:])
		case "verify":
			return verifyCmd(args[1:])
		case "show":
			return showCmd(args[1:])
		}
	}
	flags := flag.NewFlagSet("review", flag.ContinueOnError)
	var opts reviewOptions
	flags.StringVar(&opts.base, "base", "", "base revision (default: merge base with origin/HEAD, origin/main or main)")
	flags.StringVar(&opts.model, "model", "", "reviewer model (default: the claude CLI default)")
	flags.BoolVar(&opts.force, "force", false, "review again even if this tree has a review")
	if err := flags.Parse(args); err != nil {
		return err
	}
	sha, n, err := review(revArg(flags.Args()), opts)
	if err != nil {
		return err
	}
	printReview(os.Stdout, n)
	return verifyCommit(sha, n.Base)
}

func revArg(args []string) string {
	if len(args) == 0 {
		return "HEAD"
	}
	return args[0]
}

func review(rev string, opts reviewOptions) (string, *note, error) {
	sha, err := resolve(rev)
	if err != nil {
		return "", nil, errors.Newf("unknown revision %q", rev)
	}
	base, err := reviewBase(sha, opts.base)
	if err != nil {
		return "", nil, err
	}
	tree, err := treeOf(sha)
	if err != nil {
		return "", nil, err
	}
	existing, err := readNote(tree)
	if err != nil {
		return "", nil, err
	}
	covered := existing != nil && existing.Reviewed && covers(existing.Base, base)
	if covered && !opts.force {
		fmt.Fprintf(os.Stderr, "god: tree %.12s already reviewed at commit %.12s\n", tree, existing.Commit)
		return sha, existing, nil
	}
	n, err := runReviewer(sha, base, opts.model)
	if err != nil {
		return "", nil, err
	}
	n.Tree = tree
	return sha, n, writeNote(n)
}

func reviewBase(sha, base string) (string, error) {
	if base == "" {
		return defaultBase(sha)
	}
	resolved, err := resolve(base)
	if err != nil {
		if base == emptyTree {
			return emptyTree, nil
		}
		return "", errors.Newf("unknown base %q", base)
	}
	if mergeBase, err := git("merge-base", resolved, sha); err == nil {
		return mergeBase, nil
	}
	return resolved, nil
}

func covers(reviewed, base string) bool {
	switch {
	case reviewed == emptyTree || reviewed == base:
		return true
	case base == emptyTree:
		return false
	}
	_, err := git("merge-base", "--is-ancestor", reviewed, base)
	return err == nil
}

func runReviewer(sha, base, model string) (*note, error) {
	diff, err := git("diff", "--stat", "--patch", base, sha)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(diff) == "" {
		return &note{Version: 1, Commit: sha, Base: base, Reviewed: true, Summary: "No changes."}, nil
	}
	root, err := gitRoot()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "god-review-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	worktree := filepath.Join(dir, "tree")
	if _, err := git("-C", root, "worktree", "add", "--detach", worktree, sha); err != nil {
		return nil, err
	}
	defer git("-C", root, "worktree", "remove", "--force", worktree)
	args := []string{"-p", "--output-format", "json", "--json-schema", reviewSchema, "--tools", "Read,Grep,Glob", "--permission-mode", "dontAsk", "--no-session-persistence", "--setting-sources", "user"}
	if model != "" {
		args = append(args, "--model", model)
	}
	fmt.Fprintf(os.Stderr, "god: reviewing %.12s against %.12s with claude\n", sha, base)
	cmd := exec.Command("claude", args...)
	cmd.Dir = worktree
	cmd.Env = append(os.Environ(), "GOD_REVIEW=1")
	questions, _ := git("show", sha+":"+checklist)
	messages, err := commitMessages(base, sha)
	if err != nil {
		return nil, err
	}
	cmd.Stdin = strings.NewReader(prompt(sha, base, questions, messages, diff))
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, errors.Wrap(err, "claude reviewer")
	}
	n, err := parseReviewer(out)
	if err != nil {
		return nil, err
	}
	n.Commit, n.Base = sha, base
	return n, nil
}

func commitMessages(base, sha string) (string, error) {
	revs := base + ".." + sha
	if base == emptyTree {
		revs = sha
	}
	return git("log", "--format=%B%n---", revs)
}

func prompt(sha, base, questions, messages, diff string) string {
	if len(diff) > maxDiffBytes {
		diff = diff[:maxDiffBytes] + "\n[diff truncated; read the changed files directly]\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Review commit %s against base %s. The working directory is a checkout of the commit.\n\n", sha, base)
	b.WriteString(instructions)
	if questions != "" {
		fmt.Fprintf(&b, "\n# Checklist (%s)\n\n%s\n", checklist, questions)
	}
	if messages != "" {
		fmt.Fprintf(&b, "\n# Commit messages\n\n```\n%s\n```\n", messages)
	}
	b.WriteString("\n\n# Diff\n\n```diff\n")
	b.WriteString(diff)
	b.WriteString("\n```\n")
	return b.String()
}

func parseReviewer(out []byte) (*note, error) {
	var result struct {
		IsError          bool    `json:"is_error"`
		Result           string  `json:"result"`
		TotalCostUSD     float64 `json:"total_cost_usd"`
		StructuredOutput *struct {
			Summary  string    `json:"summary"`
			Findings []finding `json:"findings"`
		} `json:"structured_output"`
		ModelUsage map[string]json.RawMessage `json:"modelUsage"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		return nil, errors.Wrap(err, "parse claude output")
	}
	if result.IsError || result.StructuredOutput == nil {
		return nil, errors.Newf("claude reviewer failed: %s", result.Result)
	}
	var models []string
	for model := range result.ModelUsage {
		models = append(models, model)
	}
	findings := result.StructuredOutput.Findings
	if findings == nil {
		findings = []finding{}
	}
	return &note{
		Version:  1,
		Reviewer: strings.Join(append([]string{"claude"}, models...), " "),
		CostUSD:  result.TotalCostUSD,
		Summary:  result.StructuredOutput.Summary,
		Findings: findings,
		Reviewed: true,
	}, nil
}

func printReview(w io.Writer, n *note) {
	fmt.Fprintf(w, "review %.12s (tree %.12s, base %.12s) by %s, $%.2f\n", n.Commit, n.Tree, n.Base, n.Reviewer, n.CostUSD)
	if n.Summary != "" {
		fmt.Fprintf(w, "\n%s\n", n.Summary)
	}
	for _, f := range n.Findings {
		fmt.Fprintf(w, "\n%s %s:%d\n  %s\n", f.Severity, f.File, f.Line, f.Message)
	}
}

func showCmd(args []string) error {
	sha, err := resolve(revArg(args))
	if err != nil {
		return errors.Newf("unknown revision %q", revArg(args))
	}
	tree, err := treeOf(sha)
	if err != nil {
		return err
	}
	n, err := readNote(tree)
	if err != nil {
		return err
	}
	if n == nil {
		return errors.Newf("no review for tree %.12s", tree)
	}
	printReview(os.Stdout, n)
	a, err := readApproval(sha)
	if err != nil || a == nil {
		return err
	}
	fmt.Printf("\ncontract approved by %s at %s (commit %.12s)\n", a.By, a.At.Format(time.RFC3339), a.Commit)
	return nil
}

func verifyCmd(args []string) error {
	flags := flag.NewFlagSet("review verify", flag.ContinueOnError)
	base := flags.String("base", "", "base revision (default: merge base with origin/HEAD, origin/main or main)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	sha, err := resolve(revArg(flags.Args()))
	if err != nil {
		return errors.Newf("unknown revision %q", revArg(flags.Args()))
	}
	return verifyCommit(sha, *base)
}

func verifyCommit(sha, base string) error {
	base, err := reviewBase(sha, base)
	if err != nil {
		return err
	}
	tree, err := treeOf(sha)
	if err != nil {
		return err
	}
	n, err := readNote(tree)
	if err != nil {
		return err
	}
	if n != nil && !covers(n.Base, base) {
		return errors.Newf("commit %.12s: review covers %.12s..%.12s, not %.12s..; run god review -base %.12s", sha, n.Base, sha, base, base)
	}
	contractChanged, err := changed(base, sha, contractDir)
	if err != nil {
		return err
	}
	approved, err := readApproval(sha)
	if err != nil {
		return err
	}
	return errors.Wrapf(verify(n, contractChanged, approved), "commit %.12s", sha)
}

func approveCmd(args []string) error {
	flags := flag.NewFlagSet("review approve", flag.ContinueOnError)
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
	diff, err := git("diff", base, sha, "--", contractDir)
	if err != nil {
		return err
	}
	if diff == "" {
		return errors.Newf("no contract changes between %.12s and %.12s", base, sha)
	}
	fmt.Println(diff)
	ok, err := confirm("Approve these contract changes? [y/N] ")
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("not approved")
	}
	tree, err := contractTree(sha)
	if err != nil {
		return err
	}
	name, _ := git("config", "user.name")
	email, _ := git("config", "user.email")
	return writeObjectNote(tree, approval{By: strings.TrimSpace(name + " <" + email + ">"), At: time.Now().UTC().Truncate(time.Second), Commit: sha})
}

func confirm(question string) (bool, error) {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return false, errors.New("approval needs a person at a terminal; run god review approve in your own shell")
	}
	defer tty.Close()
	fmt.Fprint(os.Stderr, question)
	answer, err := bufio.NewReader(tty).ReadString('\n')
	if err != nil && answer == "" {
		return false, errors.Wrap(err, "read answer")
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes", nil
}
