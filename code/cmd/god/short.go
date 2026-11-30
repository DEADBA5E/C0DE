package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/cockroachdb/errors"
)

const (
	packageBudget = 2 * time.Second
	testBudget    = 100 * time.Millisecond
)

type testEvent struct {
	Action  string
	Elapsed float64
	Output  string
	Package string
	Test    string
}

func hasFlag(args []string, name string) bool {
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		arg = strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
		if arg == name || arg == name+"=true" {
			return true
		}
	}
	return false
}

func shortTest(args []string) error {
	args = goArgs("test", []string{"-json"}, args, defaultPackages())
	fmt.Fprintln(os.Stderr, "+ go", strings.Join(args, " "))
	cmd := exec.Command("go", args...)
	cmd.Stdin, cmd.Stderr = os.Stdin, os.Stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	slow, reportErr := report(pipe, stdout, hasFlag(args, "v"))
	io.Copy(io.Discard, pipe)
	if err := cmd.Wait(); err != nil {
		return err
	}
	if reportErr != nil {
		return reportErr
	}
	if len(slow) != 0 {
		return errors.Newf("over the -short budget (%v per test, %v per package); guard slow tests or groups with if testing.Short() { t.Skip(reason) }:\n  %s", testBudget, packageBudget, strings.Join(slow, "\n  "))
	}
	return nil
}

func report(r io.Reader, w io.Writer, verbose bool) ([]string, error) {
	var slow []string
	buffered := map[string][]string{}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var e testEvent
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			fmt.Fprintln(w, scanner.Text())
			continue
		}
		key := e.Package + " " + e.Test
		switch e.Action {
		case "build-output":
			io.WriteString(w, e.Output)
		case "output":
			switch {
			case verbose:
				io.WriteString(w, e.Output)
			case e.Test == "":
				if strings.HasPrefix(e.Output, "FAIL") {
					flush(w, buffered, e.Package+" ")
				}
				if e.Output != "PASS\n" {
					io.WriteString(w, e.Output)
				}
			default:
				buffered[key] = append(buffered[key], e.Output)
			}
		case "fail":
			if !verbose {
				io.WriteString(w, strings.Join(buffered[key], ""))
			}
			fallthrough
		case "pass":
			delete(buffered, key)
			if over(e) {
				slow = append(slow, fmt.Sprintf("%s %.2fs", strings.TrimSpace(key), e.Elapsed))
			}
		case "skip":
			delete(buffered, key)
		}
	}
	flush(w, buffered, "")
	slices.Sort(slow)
	return slow, scanner.Err()
}

func flush(w io.Writer, buffered map[string][]string, prefix string) {
	var keys []string
	for key := range buffered {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	for _, key := range keys {
		io.WriteString(w, strings.Join(buffered[key], ""))
		delete(buffered, key)
	}
}

func over(e testEvent) bool {
	elapsed := time.Duration(e.Elapsed * float64(time.Second))
	switch {
	case e.Test == "":
		return elapsed > packageBudget
	case !strings.Contains(e.Test, "/"):
		return elapsed > testBudget
	}
	return false
}
