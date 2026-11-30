package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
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

func trustedApproval(sha, base, tip string) (*approval, error) {
	a, err := readApproval(sha)
	if err != nil || a == nil {
		return nil, err
	}
	tree, err := contractTree(sha)
	if err != nil {
		return nil, err
	}
	from, err := contractTree(base)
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
		if os.Getenv("GOD_BOOTSTRAP_SIGNERS") == "" {
			return nil, errors.Newf("the base has no %s to check the contract approval against; set GOD_BOOTSTRAP_SIGNERS=1 to trust this change's own signers once", signersFile)
		}
		if signers, err = git("show", sha+":"+signersFile); err != nil {
			return nil, errors.Newf("no %s to check the contract approval against", signersFile)
		}
		fmt.Fprintf(os.Stderr, "god: warning: trusting %s from this change because GOD_BOOTSTRAP_SIGNERS is set\n", signersFile)
	}
	if err := verifySignature(signers, *a); err != nil {
		return nil, errors.Wrapf(err, "contract approval by %s is not signed by an allowed signer in %s", a.By, signersFile)
	}
	return a, nil
}

func verifySignature(signers string, a approval) error {
	dir, err := os.MkdirTemp("", "god-verify-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	signersPath, sigPath := filepath.Join(dir, "allowed_signers"), filepath.Join(dir, "approval.sig")
	if err := os.WriteFile(signersPath, []byte(signers+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(sigPath, []byte(a.Signature), 0o600); err != nil {
		return err
	}
	cmd := exec.Command("ssh-keygen", "-Y", "verify", "-f", signersPath, "-I", a.By, "-n", approvalNamespace, "-s", sigPath)
	cmd.Stdin = strings.NewReader(a.payload())
	if out, err := cmd.CombinedOutput(); err != nil {
		return errors.Newf("%s", strings.TrimSpace(string(out)))
	}
	return nil
}

func sign(a approval) (string, error) {
	key, _ := git("config", "god.approvalKey")
	if key == "" {
		return "", errors.Newf("no signing key; set git config god.approvalKey to your public key (or a key file) and add it to %s", signersFile)
	}
	agent, _ := git("config", "god.approvalAgent")
	if host, _ := git("config", "god.approvalHost"); host != "" {
		return remoteSign(host, key, agent, a.payload())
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
	if err := os.WriteFile(payloadPath, []byte(a.payload()), 0o600); err != nil {
		return "", err
	}
	cmd := exec.Command("ssh-keygen", "-Y", "sign", "-f", keyPath, "-n", approvalNamespace, payloadPath)
	if agent != "" {
		cmd.Env = append(os.Environ(), "SSH_AUTH_SOCK="+expandHome(agent))
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", errors.Newf("sign approval: %s", strings.TrimSpace(string(out)))
	}
	signature, err := os.ReadFile(payloadPath + ".sig")
	return string(signature), err
}

func remoteSign(host, key, agent, payload string) (string, error) {
	socket := "${SSH_AUTH_SOCK}"
	if agent != "" {
		socket = remotePath(agent)
	}
	script := `f=$(mktemp) && printf '%s\n' ` + shellQuote(key) + ` > "$f" && SSH_AUTH_SOCK=` + socket + ` ssh-keygen -Y sign -q -f "$f" -n ` + approvalNamespace + `; s=$?; rm -f "$f"; exit $s`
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

func signer(sha string) (string, error) {
	key, _ := git("config", "god.approvalKey")
	for _, path := range []string{expandHome(key) + ".pub", expandHome(key)} {
		if data, err := os.ReadFile(path); err == nil && !strings.HasPrefix(string(data), "-----") {
			key = string(data)
			break
		}
	}
	if fields := strings.Fields(key); len(fields) >= 2 {
		signers, _ := git("show", sha+":"+signersFile)
		if principal := principalFor(signers, fields[1]); principal != "" {
			return principal, nil
		}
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

func approveCmd(args []string) error {
	flags := flag.NewFlagSet("review approve", flag.ContinueOnError)
	baseFlag := flags.String("base", "", "the pull request's target branch (default: origin/HEAD, origin/main or main)")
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
	diff, err := git(append([]string{"diff", colorFlag(term.IsTerminal(int(os.Stdout.Fd()))), base, sha, "--"}, protectedPaths...)...)
	if err != nil {
		return err
	}
	if diff == "" {
		return errors.Newf("no changes to contract/ or the trust files between %.12s and %.12s", base, sha)
	}
	fmt.Println(diff)
	if ok, asked := confirm("Approve these contract changes? [y/N] "); asked && !ok {
		return errors.New("not approved")
	}
	tree, err := contractTree(sha)
	if err != nil {
		return err
	}
	by, err := signer(sha)
	if err != nil {
		return err
	}
	from, err := contractTree(base)
	if err != nil {
		return err
	}
	a := approval{At: time.Now().UTC().Truncate(time.Second), By: by, Commit: sha, Contract: tree, From: from}
	fmt.Fprintf(os.Stderr, "god: approving contract/ and trust files %.12s, changed from %.12s, at commit %.12s as %s\n", tree, from, sha, by)
	fmt.Fprintf(os.Stderr, "god: signing this statement; confirm with Touch ID or your SSH key:\n%s", a.payload())
	if a.Signature, err = sign(a); err != nil {
		return err
	}
	return writeObjectNote(tree, a)
}

func confirm(question string) (ok, asked bool) {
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
