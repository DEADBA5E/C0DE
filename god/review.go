package god

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/DEADBA5E/C0DE/workspace"
	"github.com/cockroachdb/errors"
	"golang.org/x/mod/modfile"
)

const (
	checklist       = "doc/review.md"
	fetchedNotesRef = "refs/notes/god-review-remote"
	maxDiffBytes    = 400 << 10
	notesRef        = "refs/notes/god-review"
)

//go:embed checklist.md
var defaultChecklist string

//go:embed review.md
var instructions string

//go:embed review.schema.json
var reviewSchema string

type finding struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	Message  string `json:"message"`
	Severity string `json:"severity"`
}

type note struct {
	Base     string    `json:"base"`
	Commit   string    `json:"commit"`
	CostUSD  float64   `json:"cost_usd,omitempty"`
	Findings []finding `json:"findings"`
	Reviewed bool      `json:"reviewed"`
	Reviewer string    `json:"reviewer,omitempty"`
	Summary  string    `json:"summary,omitempty"`
	Tree     string    `json:"tree"`
	Version  int       `json:"version"`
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

func verify(n *note, approvalNeeded bool, approved *approval) error {
	switch {
	case n == nil || !n.Reviewed:
		return errors.New("not reviewed; run god review")
	case len(n.blocking()) != 0:
		return errors.Newf("review has %d blocking findings; fix them, commit, and run god review", len(n.blocking()))
	case approvalNeeded && approved == nil:
		return errors.New("contract/ or the trust files (.config/god.jsonc, .github/allowed_signers, .github/workflows) changed in ways that need human approval (anything but new tests in a contract/tests.txt); run god review approve")
	}
	return nil
}

func treeOf(sha string) (string, error) {
	return git("rev-parse", sha+"^{tree}")
}

func readObjectNote(object string, v any) (bool, error) {
	out, err := git("notes", "--ref="+notesRef, "show", object)
	if err != nil {
		if out, err = git("notes", "--ref="+fetchedNotesRef, "show", object); err != nil {
			return false, nil
		}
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

var trustPaths = []string{configFile, ".github/allowed_signers", ".github/workflows"}

func protectedPaths(base, sha string) ([]string, error) {
	dirs, err := contractDirs(base, sha)
	if err != nil {
		return nil, err
	}
	return append(slices.Clone(trustPaths), dirs...), nil
}

func contractDirs(base, sha string) ([]string, error) {
	dirs := map[string]bool{contractPath("."): true}
	for _, rev := range []string{base, sha} {
		modules, err := modulesAt(rev)
		if err != nil {
			return nil, err
		}
		for _, module := range modules {
			dirs[contractPath(module)] = true
		}
	}
	return slices.Sorted(maps.Keys(dirs)), nil
}

func modulesAt(rev string) ([]string, error) {
	listed, err := git("ls-tree", "--name-only", rev, "--", "go.work")
	if err != nil || listed == "" {
		return []string{"."}, err
	}
	data, err := git("show", rev+":go.work")
	if err != nil {
		return nil, err
	}
	parsed, err := modfile.ParseWork("go.work", []byte(data), nil)
	if err != nil {
		return nil, errors.Wrapf(err, "go.work at %.12s", rev)
	}
	modules := []string{"."}
	for _, use := range parsed.Use {
		if module := path.Clean(filepath.ToSlash(use.Path)); workspace.Inside(module) {
			modules = append(modules, module)
		}
	}
	return modules, nil
}

func contractTree(sha string, paths []string) (string, error) {
	listing, err := git(append([]string{"ls-tree", "-r", sha, "--"}, paths...)...)
	if err != nil {
		return "", err
	}
	return gitInput("god protected\n"+listing+"\n", "hash-object", "-w", "--stdin")
}

type reviewOptions struct {
	base     string
	force    bool
	model    string
	reviewer string
}

func reviewCmd(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "approve":
			return approveCmd(args[1:])
		case "diff":
			return diffCmd(args[1:])
		case "signer":
			return signerCmd(args[1:])
		case "verify":
			return verifyCmd(args[1:])
		case "show":
			return showCmd(args[1:])
		case "push":
			return reviewPushCmd(args[1:])
		}
	}
	flags := flag.NewFlagSet("review", flag.ContinueOnError)
	var opts reviewOptions
	flags.StringVar(&opts.base, "base", "", "base revision (default: merge base with origin/HEAD, origin/main or main)")
	flags.StringVar(&opts.reviewer, "reviewer", "", "review CLI: claude or codex (default: GOD_REVIEWER or claude)")
	flags.StringVar(&opts.model, "model", "", "reviewer model (default: the selected CLI default)")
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
	if opts.reviewer == "" {
		opts.reviewer = os.Getenv("GOD_REVIEWER")
	}
	switch opts.reviewer {
	case "":
		opts.reviewer = "claude"
	case "claude", "codex":
	default:
		return "", nil, errors.Newf("unknown reviewer %q (choose claude or codex)", opts.reviewer)
	}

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
	n, err := runReviewer(sha, base, opts.reviewer, opts.model)
	if err != nil {
		return "", nil, err
	}
	n.Tree = tree
	return sha, n, writeNote(n)
}

func baseTip(sha, base string) string {
	if base != "" {
		if resolved, err := resolve(base); err == nil {
			return resolved
		}
		return base
	}
	for _, candidate := range baseCandidates {
		if ref, err := resolve(candidate); err == nil {
			return ref
		}
	}
	merged, _ := defaultBase(sha)
	return merged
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

func runReviewer(sha, base, reviewer, model string) (*note, error) {
	diff, err := git("diff", "--stat", "--patch", base, sha)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(diff) == "" {
		return &note{Base: base, Commit: sha, Reviewed: true, Summary: "No changes.", Version: 1}, nil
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
	outputPath := filepath.Join(dir, "review.json")
	if reviewer == "codex" {
		schemaPath := filepath.Join(dir, "schema.json")
		if err := os.WriteFile(schemaPath, []byte(reviewSchema), 0600); err != nil {
			return nil, err
		}
		args = []string{"exec", "--sandbox", "read-only", "--ephemeral", "--output-schema", schemaPath, "--output-last-message", outputPath}
	}

	if model != "" {
		args = append(args, "--model", model)
	}
	fmt.Fprintf(os.Stderr, "god: reviewing %.12s against %.12s with %s\n", sha, base, reviewer)
	cmd := exec.Command(reviewer, args...)
	cmd.Dir = worktree
	cmd.Env = append(os.Environ(), "GOD_REVIEW=1")
	questions, source := defaultChecklist, "built into god"
	if custom, err := git("show", sha+":"+checklist); err == nil {
		questions, source = custom, checklist
	}
	messages, err := commitMessages(base, sha)
	if err != nil {
		return nil, err
	}
	cmd.Stdin = strings.NewReader(prompt(sha, base, source, questions, messages, diff))
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, errors.Wrapf(err, "%s reviewer", reviewer)
	}
	var n *note
	if reviewer == "codex" {
		out, err = os.ReadFile(outputPath)
		if err == nil {
			n, err = parseCodexReview(out, model)
		}
	} else {
		n, err = parseReviewer(out)
	}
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

func prompt(sha, base, source, questions, messages, diff string) string {
	if len(diff) > maxDiffBytes {
		diff = diff[:maxDiffBytes] + "\n[diff truncated; read the changed files directly]\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Review commit %s against base %s. The working directory is a checkout of the commit.\n\n", sha, base)
	b.WriteString(instructions)
	if questions != "" {
		fmt.Fprintf(&b, "\n# Checklist (%s)\n\n%s\n", source, questions)
	}
	if messages != "" {
		fmt.Fprintf(&b, "\n# Commit messages\n\n```\n%s\n```\n", messages)
	}
	b.WriteString("\n\n# Diff\n\n```diff\n")
	b.WriteString(diff)
	b.WriteString("\n```\n")
	return b.String()
}

func parseCodexReview(out []byte, model string) (*note, error) {
	var result struct {
		Findings []finding `json:"findings"`
		Summary  *string   `json:"summary"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		return nil, errors.Wrap(err, "parse codex output")
	}
	if result.Summary == nil || result.Findings == nil {
		return nil, errors.New("codex review missing summary or findings")
	}
	return &note{Findings: result.Findings, Reviewed: true, Reviewer: strings.TrimSpace("codex " + model), Summary: *result.Summary, Version: 1}, nil
}

func parseReviewer(out []byte) (*note, error) {
	var result struct {
		IsError          bool                       `json:"is_error"`
		ModelUsage       map[string]json.RawMessage `json:"modelUsage"`
		Result           string                     `json:"result"`
		StructuredOutput *struct {
			Findings []finding `json:"findings"`
			Summary  string    `json:"summary"`
		} `json:"structured_output"`
		TotalCostUSD float64 `json:"total_cost_usd"`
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
		CostUSD:  result.TotalCostUSD,
		Findings: findings,
		Reviewed: true,
		Reviewer: strings.Join(append([]string{"claude"}, models...), " "),
		Summary:  result.StructuredOutput.Summary,
		Version:  1,
	}, nil
}

func printReview(w io.Writer, n *note) {
	fmt.Fprintf(w, "review %.12s (tree %.12s, base %.12s) by %s", n.Commit, n.Tree, n.Base, n.Reviewer)
	if n.Reviewer != "codex" && !strings.HasPrefix(n.Reviewer, "codex ") {
		fmt.Fprintf(w, ", $%.2f", n.CostUSD)
	}
	fmt.Fprintln(w)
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
	paths, err := protectedPaths(n.Base, sha)
	if err != nil {
		return err
	}
	a, err := readApproval(sha, paths)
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
	tip := baseTip(sha, base)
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
	paths, err := protectedPaths(base, sha)
	if err != nil {
		return err
	}
	contractChanged, err := changed(base, sha, paths...)
	if err != nil {
		return err
	}
	var approved *approval
	needed := false
	if contractChanged {
		var why string
		if needed, why, err = needsApproval(base, sha, tip); err != nil {
			return err
		}
		switch {
		case needed:
			if approved, err = trustedApproval(sha, base, tip, paths); err != nil {
				return errors.Wrapf(err, "commit %.12s", sha)
			}
		default:
			if err := announceUnapproved(base, sha, why); err != nil {
				return err
			}
		}
	}
	return errors.Wrapf(verify(n, needed, approved), "commit %.12s", sha)
}
