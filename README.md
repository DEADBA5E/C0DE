# DEAD TOOLS

Monorepo for Dead Guild experiments. See [doc/code.md](doc/code.md) for how the tooling works and why.

## Setup

Install Go (the version in `go.work` or newer), then from the repository root:

```sh
go install tool   # installs god ("go dev"); rerun after changing code/cmd/god
god hooks install # git pre-commit and pre-push hooks
```

Ensure `$(go env GOPATH)/bin` is on your `PATH`. To approve contract changes, add your SSH public key to
`.github/allowed_signers` and point god at it (and, with 1Password, its agent):

```sh
git config god.approvalKey "ssh-ed25519 AAAA..."
git config god.approvalAgent "~/Library/Group Containers/2BUA8C4S2C.com.1password/t/agent.sock"
```

The key must ask you on every use (in 1Password, don't remember SSH key approvals), or an agent can sign for you. When god runs on another machine than the one you sit at, set `git config god.approvalHost <host>` to sign there over SSH, so the prompt appears in front of you.

## Tasks API

The root module holds the tasks API: `db` (SQLite through sqlc; edit `schema.sql` and `queries.sql`, then `go generate ./db`, which needs [sqlc](https://sqlc.dev)) and `api` (Huma handlers that generate the OpenAPI spec).

```sh
go run ./cmd/api -db tasks.db   # serve on localhost:8080; docs at /docs
```

The todo page with an agent next to it is `ui` (Doors and gox templates, with a neui chat on Claude Opus 5.5). The agent adds, edits and deletes tasks through the page, and asks before deleting. It uses `ANTHROPIC_API_KEY` when set, otherwise your `ant auth login` session.

```sh
go run ./cmd/ui   # serve on localhost:8090
```

Templates are `.gox` files. god downloads the pinned [gox](https://github.com/doors-dev/gox) release to `bin/` and checks its checksum; `god fix` formats templates and regenerates their `.x.go` files, and `god vet` fails when those are stale. The `.x.go` files are committed so `go build`, `go test` and `go run` work without gox.

There are no migrations yet: after changing `schema.sql`, delete `tasks.db` so it is recreated.

## Commands

```sh
god vet                    # standard and custom analyzers, and gofmt
god fix                    # apply custom suggested fixes, then gofmt
god test                   # run tests
god test -short            # fast tests only; fails any test over 100ms or package over 2s
god test -v -run TestSpec  # Go flags pass through unchanged
god test ./code/spec       # naming packages replaces the ./code/... default
god contract generate      # regenerate contract/; review and commit the diff
god contract check         # print a diff and exit 1 if contract/ is stale
god review                 # agent review of HEAD, stored in git notes; pre-push requires one
god review approve         # sign approval of contract/ changes; pre-push requires it when they change
god review show            # print the review of HEAD
god push                   # push reviews, then the branch; use instead of git push
god review push            # push reviews made after the branch, and rerun a failed gate
god commits                # check every commit message since main
god                        # list commands
```
