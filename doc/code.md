# Code

An efficient and reliable software factory needs tools and processes for the agents and humans involved.

Humans need an easy way to review contract changes without reading / writing all code. This is best accomplished by "contracts" that document the shape of the API, database, and tests.

The agents need fast and deterministic feedback and validation about the code they write, and the system they are changing. This is best accomplished with deterministic hooks after code changes

- `go vet && go fix` after code changes
- `go test -short` after small harness turns
- `go test` before commit and push

`god hook` runs these: Claude Code and Codex run `god vet` after edits to Go, gox or SQL files and `fix`, `vet`, `test -short` and `contract check` before stopping (`.claude/settings.json`, `.codex/hooks.json`; Codex asks you to trust a project's hooks once, in `/hooks`). Git runs the same checks on the staged snapshot at commit, and on push runs `go test`, then requires an agent review (`god review`) of each pushed tree against the review checklist ([built into god](../god/checklist.md); a repo can replace it with its own `doc/review.md`). Reviews are git notes on the tree in `refs/notes/god-review`; `god push` pushes them before the branch so CI can find them. When the repo has `.github/allowed_signers`, a change to a module's `contract/`, `.config/god.jsonc`, `.github/allowed_signers` or `.github/workflows/` that does more than add tests to `contract/tests.txt` also needs a human `god review approve` (see [Approvals](#approvals)): it signs the approved contents with your SSH key (a Touch ID prompt with 1Password), so an agent cannot approve for you, and the approval covers those contents across later commits. Signatures are checked against `.github/allowed_signers` from the base revision. The `gate` workflow runs from the base branch (`pull_request_target`) with a god built from the base, and never runs the change's code, so a change can neither add its own approver nor weaken the check. The Touch ID prompt does not show what is signed: `god review approve` prints the contract diff and the hash of the contents it signs, so check them before you touch. Without a terminal, such as from a coding agent, `god review diff` saves the diff to `.god/approve/<approval>.diff` for the harness to show you, and `god review approve -diff <approval>` signs only if the diff is still the one you saw; the pull request's `contract/` diff on GitHub is an independent view of the same change. Only touch the prompt right after you asked for an approval. Any SSH agent that confirms each use works (1Password, Secretive, a YubiKey with touch required); one that signs silently would let an agent approve. Set `god.approvalKey`, plus `god.approvalAgent` for a non-default agent socket or `god.approvalHost` to sign on another machine over SSH, and run `god review signer -test` to check where the prompt appears. An approval covers those contents changed from that base, so rebasing onto a base with different contracts needs a new approval. Notes pushed after the branch, such as a maintainer's approval, need `god review push`, which also reruns a failed `gate`. `god hooks install` makes `git fetch` bring in others' reviews, so a tree someone already reviewed is not reviewed again. CI repeats vet, the contract check and every test, including the slow and browser ones, on each pull request (`check.yml`). The `gate` workflow (`gate.yml`) checks every commit message and fails unless the head commit has a passing review and any needed approval; make both required checks on `main`. Review notes can be written by anyone with push access, so the review gate catches mistakes and skipped steps, not a determined bypass; contract approvals are signed. CI reads notes only from this repository, so a maintainer reviews, approves and pushes the notes for a pull request from a fork.

## Configuration

A repo can loosen or turn off checks in `.config/god.jsonc` (JSON with comments and trailing commas). Without the file, or for any key it leaves out, god uses these defaults:

```jsonc
{
  "commits": {
    "areas": true,
    "skipAuthors": ["dependabot[bot]", "renovate[bot]"],
    "style": "",
    "width": 72
  },
  "contracts": {
    "enabled": true
  },
  "test": {
    "budget": "1s",
    "packageBudget": "10s"
  }
}
```

- `commits.areas`: titles start with the changed areas, then a lowercase summary without a period.
- `commits.skipAuthors`: the gate skips the message check for commits by these author names. Anyone can set a commit's author name, so this only relaxes the message check, never the review gate.
- `commits.style`: a [RELAX NG compact](https://relaxng.org/compact-tutorial-20030326.html)-style schema for the message as markdown, with the title as an `h1`. `start = h1, list+, paragraph?` asks for a bullet list after the title and allows one closing paragraph, such as trailers. Names are `h1` to `h6`, `heading`, `paragraph`, `list`, `codeblock`, `blockquote`, `table`, `thematicbreak`, `definitionlist` and `footnotelist`; combine them with `,`, `|`, `?`, `*`, `+` and parentheses. Git drops message lines that start with `#`, so only the title is a heading. Empty means any body.
- `commits.width`: the longest title and body line; `0` turns the limit off.
- `contracts.enabled`: `false` makes `god contract generate` and `check` do nothing.
- `test.budget` and `test.packageBudget`: the `god test -short` limits per top-level test and per package; `"0"` turns one off.

The `gate` reads the commit settings from the base branch, so a pull request cannot loosen its own commit message check. The hooks and `check.yml` use the change's own file, so with approvals on, the file is a trust file and changing it needs an approval.

## Humans

### Specs

Review changes to the contracts for:

- API
- DB
- Specs

Each workspace module gets its own `contract/` directory with `tests.txt`, the inventory of its tests. A module can add contracts with a `cmd/contract` command that prints them as a txtar archive: the `app` module writes `api.yaml` (the OpenAPI spec Huma derives from the handlers) and `db.sql` (the schema SQLite builds) to `app/contract/`. Every module listed in `go.work` on the base or the change is protected, so dropping a module from the workspace does not unprotect its contracts.

These are the contracts / invariants for the system. When the shape changes human review is required. A common thing to catch is an agent modifying the database schema when it should be working within the existing one.

### Approvals

Approvals are off until a repo has `.github/allowed_signers` on its base branch. With them off, the gate still passes contract changes but flags them with a warning and puts the contract diff in the job summary, and the agent review still sees them.

To require a human, add your SSH public key and merge it:

```sh
git config god.approvalKey "ssh-ed25519 AAAA..."
git config god.approvalAgent "~/Library/Group Containers/2BUA8C4S2C.com.1password/t/agent.sock"
git config god.approvalHost <host>   # only if god runs on another machine than yours
god review signer -add               # adds your key to .github/allowed_signers
god review signer -test              # check where the prompt appears
```

From then on, changes to `contract/` and the trust files (`.config/god.jsonc`, `.github/allowed_signers`, `.github/workflows`) need your signature, which an agent cannot make. Changes that only add tests to the modules' `contract/tests.txt`, keeping every existing test name, approve themselves; removing or renaming tests, any change to `contract/api.yaml` or `contract/db.sql` and any change to the trust files need you. Removing `.github/allowed_signers` is itself a trust file change, so turning approvals off needs an approval too.

The key must ask you on every use (in 1Password, don't remember SSH key approvals). In a terminal, `god review approve` shows the diff and asks. From a coding agent, the agent runs `god review diff`, shows you the diff, and on your yes runs `god review approve -diff <id>`; you touch the prompt. Both say so when no approval is needed.

For a lighter check without keys, ask for a GitHub review instead: `god init -owner @you` (or `@org/team`) adds each module's `contract/` and `.github/` to `.github/CODEOWNERS`; then turn on "Require review from Code Owners" in the branch protection for `main`. Approvals and code owners work alone or together.

### Vets

Add custom checkers as static rules. These are the contracts for the code. A repo adds its own by building its own god with `god.Main(analyzers...)` and pinning it as the `tool` (see the README).

## Agents

### Vets

We use the go analysis framework to implement custom vetters:

- API names: `apitypes` requires Huma request bodies to be named types ending in `In` (`CreateTaskIn`) and response bodies named types ending in `Out` or nothing (`Task`), since those names become the OpenAPI schema names. Anonymous bodies and `Input`, `Output`, `Request`, `Response` or `Body` suffixes are rejected.
- Consistent errors package: `errs` requires `github.com/cockroachdb/errors`, rejecting `errors`, `github.com/pkg/errors`, `golang.org/x/xerrors` and `fmt.Errorf`. `go fix` rewrites the `errors` and `pkg/errors` imports.
- Consistent test spec structure
- No comments: `comment` rejects every comment not prefixed `// !`, marking the rare comment that explains something code can't. A bare `//` that gofmt puts between a `// !` comment and a directive is allowed. Directives (`//go:build`, `//go:generate`, `//export`, `//line`) and generated files, including gox `.x.go` output, are exempt.
- SQL schemas: `schema` checks the `.sql` files a package embeds, including those in embedded directories. `CREATE TABLE` columns must be sorted by name, with table constraints after them, so generated structs come out sorted too. Columns ending in `_at` must be `DATETIME`, and time columns must be `DATETIME` named `*_at`. sqlc maps `DATETIME` to `db.Time`, which stores UTC RFC3339 text at millisecond precision (`2026-11-29T12:00:00.000Z`), the format SQLite's `strftime('%Y-%m-%dT%H:%M:%fZ')` writes, so stored times sort as text. Put `// ! schema: <reason>` above a `//go:embed` to skip the files it embeds, such as a frozen schema that other tools already write.
- Lexicographical sorting: `sorted` requires sorted struct fields (embedded first), interface methods, keyed struct and map literals, and package-level `const` and `var` blocks. `god fix` sorts them, except structs with positional literals or field tags, elements that call functions, and blocks using `iota`, where order can matter. Put `// ! unsorted: <reason>` on or above anything whose order matters to exempt it. Sorting other structs still changes their reflection order. `god vet` also requires gofmt formatting.

### Specs

We follow idiomatic Go's table driven tests with required conventions for Test -> Group -> Cases.

```go
func TestItoa(t *testing.T) {
	t.Run("map", func(t *testing.T) {
		for want, in := range map[string]int{"0": 0, "42": 42, "-7": -7} {
			t.Run(want, func(t *testing.T) {
				if got := strconv.Itoa(in); got != want {
					t.Fatalf("Itoa(%d) = %q; want %q", in, got, want)
				}
			})
		}
	})

	t.Run("slice", func(t *testing.T) {
		tests := []struct {
			name string
			in   int
			want string
		}{
			{name: "zero", in: 0, want: "0"},
			{name: "negative", in: -7, want: "-7"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if got := strconv.Itoa(tc.in); got != tc.want {
					t.Fatalf("Itoa(%d) = %q; want %q", tc.in, got, tc.want)
				}
			})
		}
	})
}
```

A group with only one case can skip the table and run the case in its own body; the tests contract lists it as a group with no cases.

Slow tests or groups opt out of `go test -short` with `if testing.Short() { t.Skip(reason) }` as their first statement, and are marked `[slow]` in the tests contract. `god test -short` fails any test over 1s or package over 10s, unless [configured](#configuration) otherwise.
