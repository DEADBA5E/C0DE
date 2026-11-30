# DEAD TOOLS

Monorepo for Dead Guild experiments: a small tasks app (SQLite, an HTTP API, a todo page with a Claude agent) and `god`, the dev tool that checks it. See [doc/code.md](doc/code.md) for how the tooling works and why.

## Setup

Install Go (the version in `go.work` or newer) and, for the browser test, Chrome. Then from the repository root:

```sh
go install tool   # installs god; rerun after pulling changes to code/cmd/god
god hooks install # git hooks; Claude Code and Codex pick up theirs from the repo
god dev           # todo page and API on localhost:8080 (docs at /docs), rebuilt on save
```

god downloads its pinned helpers (gox, sqlc) to `bin/` on first use. The todo page's agent uses `ANTHROPIC_API_KEY` when set, otherwise your `ant auth login` session.

## Layout

- `db`: SQLite through sqlc. Add a migration to `db/migrations` ([goose](https://github.com/pressly/goose) format) and queries to `queries.sql`; `god fix` regenerates the Go code. Databases migrate on open.
- `tasks`: the task rules both the API and the page use.
- `api`: Huma handlers; the OpenAPI spec is generated from them. `GET /tasks` pages with `?limit=` and `?after=`.
- `cmd/server`: one HTTP server for the todo page and the API, sharing one task service so API changes show on open pages.
- `ui`: the todo page (Doors and `.gox` templates) with a neui chat. The agent adds, edits and deletes tasks on the page and asks before deleting.
- `contract`: the API spec, DB schema and test list, generated. Changes to it need a human approval.
- `code`: god and its analyzers.

## Commands

```sh
god dev             # run the server with live rebuilds
god vet             # analyzers, gofmt, and stale gox or sqlc output
god fix             # regenerate gox and sqlc output, apply fixes, gofmt
god test            # all tests, including the browser test
god test -short     # fast tests only; fails tests over 100ms
god contract generate
god review          # agent review of HEAD; pushing requires one
god push            # push reviews, then the branch; use instead of git push
god                 # every command
```

## Approving contract changes

Changes to `contract/` and the trust files (`.github/allowed_signers`, `.github/workflows`) need your signature, which an agent cannot make. Add your SSH public key to `.github/allowed_signers`, then:

```sh
git config god.approvalKey "ssh-ed25519 AAAA..."
git config god.approvalAgent "~/Library/Group Containers/2BUA8C4S2C.com.1password/t/agent.sock"
git config god.approvalHost <host>   # only if god runs on another machine than yours
god review signer -test              # check where the prompt appears
```

The key must ask you on every use (in 1Password, don't remember SSH key approvals). In a terminal, `god review approve` shows the diff and asks. From a coding agent, the agent runs `god review diff`, shows you the diff, and on your yes runs `god review approve -diff <id>`; you touch the prompt.
