# DEAD C0DE

Tools for building software with coding agents, plus a small tasks app to try them on.

![An agent edits code, god vets, tests and reviews it, CI repeats the checks, and a human reads the contracts](doc/checks.svg)

## Motivation

Agents write code fast. Without help, humans either read every line or stop checking. These tools give agents fast feedback that always gives the same answer for the same code, so most mistakes get fixed before a person looks. Humans then review a few short contracts instead of the whole diff.

## How it works

`god` is one Go command that runs every check:

- **Vet**: `go vet`, gofmt and custom analyzers that enforce one style. Comments must start with `// !`, struct fields and literals are sorted, errors come from `cockroachdb/errors`, tests use the Test > group > case shape, and API and SQL names follow fixed rules. `god fix` applies the fixes it can.
- **Contracts**: each workspace module's `contract/` holds its generated test list, plus its API spec and database schema if it has them (here `app/contract/`), so a change to any of them stands out in review. A repo can require a human for contract changes beyond added tests: an approval signed with your SSH key, which an agent can't make, a GitHub code owner review, or both.
- **Hooks**: Claude Code and Codex run `god vet` after each edit, and fix, vet, fast tests and the contract check before they stop. Git runs the same checks on commit and the full tests on push.
- **Reviews**: a push needs an agent review of the pushed code, stored as a git note. CI checks that the review exists, that any needed approval is there and signed, and that commit messages follow the rules.

See [doc/code.md](doc/code.md) for details.

### Use it in another repo

```sh
go get -tool github.com/DEADBA5E/C0DE/cmd/god@latest
go install tool
god init          # hooks, agent settings, CI workflows, AGENTS.md section, .gitignore lines
```

`god vet` fails when those files drift from what god writes; rerun `god init` after upgrading god. Make `check` and `gate` required checks on your main branch. Contract approvals are off by default; turn them on with `god review signer -add`, or ask for a code owner review with `god init -owner @you` (see [Approvals](doc/code.md#approvals)). Loosen or turn off the commit message, contract and test budget checks in `.config/god.jsonc` (see [Configuration](doc/code.md#configuration)).

To add your own analyzers, build your own god and pin it instead:

```go
// cmd/god/main.go
package main

import (
	"example.com/app/lint"
	"github.com/DEADBA5E/C0DE/god"
)

func main() { god.Main(lint.Analyzer) }
```

Then run `go get -tool ./cmd/god` and `god init`. god rebuilds itself from that source on every run, so changes to your analyzers apply right away, and CI builds the same god.

### Commands

```sh
god dev             # run the server with live rebuilds
god vet             # analyzers, gofmt, and stale gox or sqlc output
god fix             # regenerate gox and sqlc output, apply fixes, gofmt
god test            # all tests, including the browser test
god test -short     # fast tests only; fails tests over the budget (1s per test by default)
god contract generate
god review          # agent review of HEAD; pushing requires one
god push            # push reviews, then the branch; use instead of git push
god                 # every command
```

## Development

Install Go (the version in `go.work` or newer) and, for the browser test, Chrome.

```sh
go install tool     # god, which rebuilds itself from cmd/god here
god hooks install
god dev             # the tasks app on localhost:8080 (API docs at /docs), rebuilt on save
god vet
god test
```

On first use, god downloads its pinned helpers (gox, sqlc) to `bin/`. The tasks app's agent uses `ANTHROPIC_API_KEY` if it's set, otherwise your `ant auth login` session.

## License

[MIT](LICENSE)
