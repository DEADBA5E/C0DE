package god

import (
	"bufio"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/cockroachdb/errors"
	"golang.org/x/term"
)

const (
	approvalNamespace = "god-contract"
	signersFile       = ".github/allowed_signers"
	testNamespace     = "god-test"
)

type approval struct {
	At        time.Time `json:"at"`
	By        string    `json:"by"`
	Commit    string    `json:"commit"`
	Contract  string    `json:"contract"`
	From      string    `json:"from"`
	Signature string    `json:"signature"`
}

func (a approval) payload() string {
	return fmt.Sprintf("god contract approval\ncontract %s\nfrom %s\nby %s\nat %s\n", a.Contract, a.From, a.By, a.At.UTC().Format(time.RFC3339))
}

func readApproval(sha string, paths []string) (*approval, error) {
	tree, err := contractTree(sha, paths)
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

func trustedApproval(sha, base, tip string, paths []string) (*approval, error) {
	a, err := readApproval(sha, paths)
	if err != nil || a == nil {
		return nil, err
	}
	tree, err := contractTree(sha, paths)
	if err != nil {
		return nil, err
	}
	from, err := contractTree(base, paths)
	if err != nil {
		return nil, err
	}
	switch {
	case a.Contract != tree || a.Signature == "":
		return nil, errors.New("contract approval is unsigned or for other contents; run god review approve")
	case a.From != from:
		return nil, errors.Newf("contract approval was for changes from another base (contract/ %.12s, not %.12s); run god review approve", a.From, from)
	}
	signers, err := git("show", tip+":"+signersFile)
	if err != nil {
		return nil, errors.Newf("the base has no %s to check the contract approval against", signersFile)
	}
	if err := verifySignature(signers, a.By, approvalNamespace, a.payload(), a.Signature); err != nil {
		return nil, errors.Wrapf(err, "contract approval by %s is not signed by an allowed signer in %s", a.By, signersFile)
	}
	return a, nil
}

func needsApproval(base, sha, tip string) (bool, string, error) {
	if tip == "" {
		return false, "approvals are off: no base branch", nil
	}
	listed, err := git("ls-tree", "--name-only", tip, "--", signersFile)
	if err != nil {
		return false, "", errors.Wrapf(err, "read %s from %.12s", signersFile, tip)
	}
	if listed == "" {
		return false, "approvals are off: the base has no " + signersFile, nil
	}
	dirs, err := contractDirs(base, sha)
	if err != nil {
		return false, "", err
	}
	diff, err := git(append([]string{"diff", "--name-only", "--no-renames", base, sha, "--"}, append(slices.Clone(trustPaths), dirs...)...)...)
	if err != nil {
		return false, "", err
	}
	files := strings.Split(diff, "\n")
	for _, file := range files {
		if path.Base(file) != "tests.txt" || !slices.Contains(dirs, path.Dir(file)) {
			return true, "", nil
		}
		before, err := fileAt(base, file)
		if err != nil {
			return false, "", err
		}
		after, err := fileAt(sha, file)
		if err != nil {
			return false, "", err
		}
		kept := testNames(after)
		for name := range testNames(before) {
			if !kept[name] {
				return true, "", nil
			}
		}
	}
	return false, "only new tests in " + strings.Join(files, ", "), nil
}

func fileAt(rev, file string) (string, error) {
	listed, err := git("ls-tree", "--name-only", rev, "--", file)
	if err != nil || listed == "" {
		return "", err
	}
	return git("show", rev+":"+file)
}

func testNames(contract string) map[string]bool {
	names := map[string]bool{}
	var path []string
	for line := range strings.Lines(contract) {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}
		depth := (len(line) - len(strings.TrimLeft(line, " "))) / 2
		path = append(path[:min(depth, len(path))], name)
		names[strings.Join(path, "\n")] = true
	}
	return names
}

func announceUnapproved(base, sha, why string) error {
	fmt.Fprintf(os.Stderr, "god: contract/ or the trust files changed at %.12s and need no approval: %s\n", sha, why)
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		return nil
	}
	fmt.Printf("::warning title=Contract changed::contract/ or the trust files changed without a human approval (%s); check the diff in the job summary\n", why)
	summary := os.Getenv("GITHUB_STEP_SUMMARY")
	if summary == "" {
		return nil
	}
	diff, err := protectedDiff("--no-color", base, sha)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(summary, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "## Contract changes\n\nNo human approval needed: %s.\n\n~~~~diff\n%s\n~~~~\n", why, diff)
	return err
}

func verifySignature(signers, principal, namespace, payload, signature string) error {
	dir, err := os.MkdirTemp("", "god-verify-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	signersPath, sigPath := filepath.Join(dir, "allowed_signers"), filepath.Join(dir, "approval.sig")
	if err := os.WriteFile(signersPath, []byte(signers+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(sigPath, []byte(signature), 0o600); err != nil {
		return err
	}
	cmd := exec.Command("ssh-keygen", "-Y", "verify", "-f", signersPath, "-I", principal, "-n", namespace, "-s", sigPath)
	cmd.Stdin = strings.NewReader(payload)
	if out, err := cmd.CombinedOutput(); err != nil {
		return errors.Newf("%s", strings.TrimSpace(string(out)))
	}
	return nil
}

func sign(a approval) (string, error) {
	return signPayload(approvalNamespace, a.payload())
}

func signPayload(namespace, payload string) (string, error) {
	key, _ := git("config", "god.approvalKey")
	if key == "" {
		return "", errors.Newf("no signing key; set git config god.approvalKey to your public key (or a key file) and add it to %s", signersFile)
	}
	agent, _ := git("config", "god.approvalAgent")
	if host, _ := git("config", "god.approvalHost"); host != "" {
		return remoteSign(host, key, agent, namespace, payload)
	}
	dir, err := os.MkdirTemp("", "god-sign-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	keyPath := expandHome(key)
	if _, err := os.Stat(keyPath); err != nil {
		keyPath = filepath.Join(dir, "key.pub")
		if err := os.WriteFile(keyPath, []byte(key+"\n"), 0o600); err != nil {
			return "", err
		}
	}
	payloadPath := filepath.Join(dir, "approval")
	if err := os.WriteFile(payloadPath, []byte(payload), 0o600); err != nil {
		return "", err
	}
	cmd := exec.Command("ssh-keygen", "-Y", "sign", "-f", keyPath, "-n", namespace, payloadPath)
	if agent != "" {
		cmd.Env = append(os.Environ(), "SSH_AUTH_SOCK="+expandHome(agent))
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", errors.Newf("sign approval: %s", strings.TrimSpace(string(out)))
	}
	signature, err := os.ReadFile(payloadPath + ".sig")
	return string(signature), err
}

func remoteSign(host, key, agent, namespace, payload string) (string, error) {
	socket := "${SSH_AUTH_SOCK}"
	if agent != "" {
		socket = remotePath(agent)
	}
	script := `f=$(mktemp) && printf '%s\n' ` + shellQuote(key) + ` > "$f" && SSH_AUTH_SOCK=` + socket + ` ssh-keygen -Y sign -q -f "$f" -n ` + shellQuote(namespace) + `; s=$?; rm -f "$f"; exit $s`
	if out, err := exec.Command("ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", host, "true").CombinedOutput(); err != nil {
		return "", errors.Newf("cannot reach %s to sign there, so no prompt was shown: %s", host, strings.TrimSpace(string(out)))
	}
	fmt.Fprintf(os.Stderr, "god: signing on %s; confirm the prompt there\n", host)
	cmd := exec.Command("ssh", host, script)
	cmd.Stdin = strings.NewReader(payload)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", errors.Newf("sign approval on %s: %s", host, strings.TrimSpace(stderr.String()))
	}
	if !strings.Contains(string(out), "BEGIN SSH SIGNATURE") {
		return "", errors.Newf("sign approval on %s: no signature returned", host)
	}
	return string(out), nil
}

func remotePath(path string) string {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return `"$HOME"/` + shellQuote(rest)
	}
	return shellQuote(path)
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func publicKey() string {
	key, _ := git("config", "god.approvalKey")
	for _, path := range []string{expandHome(key) + ".pub", expandHome(key)} {
		if data, err := os.ReadFile(path); err == nil && !strings.HasPrefix(string(data), "-----") {
			return strings.TrimSpace(string(data))
		}
	}
	return key
}

func allowedPrincipal(sha string) string {
	fields := strings.Fields(publicKey())
	if len(fields) < 2 {
		return ""
	}
	signers, _ := git("show", sha+":"+signersFile)
	return principalFor(signers, fields[1])
}

func signer(sha string) (string, error) {
	if principal := allowedPrincipal(sha); principal != "" {
		return principal, nil
	}
	email, err := git("config", "user.email")
	if err != nil || email == "" {
		return "", errors.Newf("set user.email, or add your key to %s", signersFile)
	}
	return email, nil
}

func principalFor(signers, key string) string {
	for _, line := range strings.Split(signers, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 && !strings.HasPrefix(fields[0], "#") && slices.Contains(fields[2:], key) {
			principal, _, _ := strings.Cut(fields[0], ",")
			return principal
		}
	}
	return ""
}

func expandHome(path string) string {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	return path
}

type pending struct {
	Base     string
	Commit   string
	Contract string
	Diff     string
	From     string
}

func (p pending) id() string {
	sum := sha256.Sum256([]byte("god approval\ncontract " + p.Contract + "\nfrom " + p.From + "\n" + p.Diff))
	return hex.EncodeToString(sum[:])
}

func protectedDiff(color, base, sha string) (string, error) {
	paths, err := protectedPaths(base, sha)
	if err != nil {
		return "", err
	}
	return git(append([]string{"diff", color, "--text", "--no-textconv", "--no-ext-diff", "--no-renames", "--full-index", base, sha, "--"}, paths...)...)
}

func pendingApproval(rev, baseFlag string) (pending, error) {
	sha, err := resolve(rev)
	if err != nil {
		return pending{}, errors.Newf("unknown revision %q", rev)
	}
	base, err := reviewBase(sha, baseFlag)
	if err != nil {
		return pending{}, err
	}
	needed, why, err := needsApproval(base, sha, baseTip(sha, baseFlag))
	if err != nil {
		return pending{}, err
	}
	if !needed {
		return pending{}, errNoApproval{why}
	}
	diff, err := protectedDiff("--no-color", base, sha)
	if err != nil {
		return pending{}, err
	}
	if diff == "" {
		return pending{}, errors.Newf("no changes to contract/ or the trust files between %.12s and %.12s", base, sha)
	}
	paths, err := protectedPaths(base, sha)
	if err != nil {
		return pending{}, err
	}
	contract, err := contractTree(sha, paths)
	if err != nil {
		return pending{}, err
	}
	from, err := contractTree(base, paths)
	if err != nil {
		return pending{}, err
	}
	return pending{Base: base, Commit: sha, Contract: contract, Diff: diff, From: from}, nil
}

type errNoApproval struct{ why string }

func (e errNoApproval) Error() string { return "no approval needed: " + e.why }

func noApprovalNeeded(err error) error {
	var none errNoApproval
	if errors.As(err, &none) {
		fmt.Println(none.Error())
		return nil
	}
	return err
}

func approvalFlags(name string) (*flag.FlagSet, *string) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	base := flags.String("base", "", "the pull request's target branch (default: origin/HEAD, origin/main or main)")
	return flags, base
}

func diffCmd(args []string) error {
	flags, base := approvalFlags("review diff")
	if err := flags.Parse(args); err != nil {
		return err
	}
	p, err := pendingApproval(revArg(flags.Args()), *base)
	if err != nil {
		return noApprovalNeeded(err)
	}
	root, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	path := filepath.Join(root, ".god", "approve", p.id()+".diff")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(p.Diff+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Printf("approval %s\ncommit %s\ncontract %s\nfrom %s\ndiff %s\n\nshow the diff to the approver; if they approve, run: god review approve -diff %s\n", p.id(), p.Commit, p.Contract, p.From, path, p.id())
	return nil
}

func approveCmd(args []string) error {
	flags, base := approvalFlags("review approve")
	shown := flags.String("diff", "", "the approval id god review diff printed, to approve without a terminal")
	if err := flags.Parse(args); err != nil {
		return err
	}
	p, err := pendingApproval(revArg(flags.Args()), *base)
	if err != nil {
		return noApprovalNeeded(err)
	}
	if err := confirmApproval(p, *shown); err != nil {
		return err
	}
	by, err := signer(p.Commit)
	if err != nil {
		return err
	}
	a := approval{At: time.Now().UTC().Truncate(time.Second), By: by, Commit: p.Commit, Contract: p.Contract, From: p.From}
	fmt.Fprintf(os.Stderr, "god: approving contract/ and trust files %.12s, changed from %.12s, at commit %.12s as %s\n", a.Contract, a.From, a.Commit, by)
	fmt.Fprintf(os.Stderr, "god: signing this statement; confirm with Touch ID or your SSH key:\n%s", a.payload())
	if a.Signature, err = sign(a); err != nil {
		return err
	}
	return writeObjectNote(a.Contract, a)
}

func confirmApproval(p pending, shown string) error {
	if shown != "" {
		if shown != p.id() {
			return errors.Newf("approval %s is not the current diff (now %s); run god review diff and show it again", shown, p.id())
		}
		return nil
	}
	diff := p.Diff
	if colorFlag(term.IsTerminal(int(os.Stdout.Fd()))) != "--no-color" {
		if colored, err := protectedDiff("--color=always", p.Base, p.Commit); err == nil {
			diff = colored
		}
	}
	fmt.Println(diff)
	ok, asked := confirm("Approve these contract changes? [y/N] ")
	switch {
	case !asked:
		return errors.New("no terminal to confirm on; run god review diff, show the diff to the approver, then god review approve -diff <approval>")
	case !ok:
		return errors.New("not approved")
	}
	return nil
}

func signerCmd(args []string) error {
	flags := flag.NewFlagSet("review signer", flag.ContinueOnError)
	add := flags.Bool("add", false, "add god.approvalKey to "+signersFile+", which turns on approvals once merged")
	try := flags.Bool("test", false, "sign a throwaway statement to check where the prompt appears")
	if err := flags.Parse(args); err != nil {
		return err
	}
	key := publicKey()
	if key == "" {
		return errors.Newf("no signing key; set git config god.approvalKey to your public key (or a key file) and add it to %s", signersFile)
	}
	if *add {
		return addSigner(key)
	}
	base := baseTip("HEAD", "")
	principal := "none: add the key to " + signersFile + " and merge it"
	if base == "" {
		principal = "unknown: no base branch to read " + signersFile + " from"
	} else if allowed := allowedPrincipal(base); allowed != "" {
		principal = allowed
	}
	fmt.Printf("key %s\nprincipal %s (%s at %.12s, which the gate checks)\nsigns %s\n", key, principal, signersFile, base, signingRoute())
	if !*try {
		return nil
	}
	fields := strings.Fields(key)
	if len(fields) < 2 {
		return errors.New("god.approvalKey is not a public key, or a key file with its .pub beside it")
	}
	payload := fmt.Sprintf("god signer test\nat %s\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintln(os.Stderr, "god: signing a test statement; confirm the prompt")
	signature, err := signPayload(testNamespace, payload)
	if err != nil {
		return err
	}
	if err := verifySignature("test "+fields[0]+" "+fields[1], "test", testNamespace, payload, signature); err != nil {
		return errors.Wrap(err, "the signature is not from god.approvalKey")
	}
	fmt.Println("test signature ok")
	return nil
}

func addSigner(key string) error {
	email, err := git("config", "user.email")
	if err != nil || email == "" {
		return errors.New("set git config user.email first; it names you in approvals")
	}
	fields := strings.Fields(key)
	if len(fields) < 2 {
		return errors.New("god.approvalKey is not a public key, or a key file with its .pub beside it")
	}
	root, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	path := filepath.Join(root, signersFile)
	current, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if principalFor(string(current), fields[1]) != "" {
		fmt.Printf("%s already lists this key\n", signersFile)
		return nil
	}
	updated, err := ensureLines(email + " namespaces=\"" + approvalNamespace + "\" " + fields[0] + " " + fields[1])(current)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, updated, 0o644); err != nil {
		return err
	}
	fmt.Printf("added your key to %s; commit it, and once it reaches the base branch, changes to contract/ beyond additions need a signed approval\n", signersFile)
	return nil
}

func signingRoute() string {
	agent, _ := git("config", "god.approvalAgent")
	host, _ := git("config", "god.approvalHost")
	switch {
	case host != "":
		return "on " + host + " over ssh, with agent " + cmp.Or(agent, "$SSH_AUTH_SOCK there")
	case agent != "":
		return "here, with agent " + agent
	case os.Getenv("SSH_AUTH_SOCK") != "":
		return "here, with agent $SSH_AUTH_SOCK (" + os.Getenv("SSH_AUTH_SOCK") + ")"
	}
	return "here, with the key file and no agent"
}

var confirm = func(question string) (ok, asked bool) {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return false, false
	}
	defer tty.Close()
	fmt.Fprint(os.Stderr, question)
	answer, _ := bufio.NewReader(tty).ReadString('\n')
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes", true
}

func colorFlag(terminal bool) string {
	if terminal && os.Getenv("NO_COLOR") == "" {
		return "--color=always"
	}
	return "--no-color"
}
