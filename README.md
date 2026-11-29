# DEAD TOOLS

Monorepo for Dead Guild experiments. See [doc/code.md](doc/code.md) for how the tooling works and why.

## Setup

Install Go (the version in `go.work` or newer), then from the repository root:

```sh
go install tool   # installs god ("go dev"); rerun after changing code/cmd/god
god hooks install # git pre-commit and pre-push hooks
```

Ensure `$(go env GOPATH)/bin` is on your `PATH`.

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
god review approve         # approve contract/ changes; pre-push requires it when they change
god review show            # print the review of HEAD
god push                   # push reviews, then the branch; use instead of git push
god commits                # check every commit message since main
god                        # list commands
```
