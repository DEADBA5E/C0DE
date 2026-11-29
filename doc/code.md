# Code

An efficient and reliable software factory needs tools and processes for the agents and humans involved.

Humans need an easy way to review contract changes without reading / writing all code. This is best accomplished by "manifests" that document the shape of the API, database, and tests.

The agents need fast and deterministic feedback and validation about the code they write, and the system they are changing. This is best accomplished with deterministic hooks after code changes

- `go vet && go fix` after code changes
- `go test -short` after small harness turns
- `go test` before commit and push

`god hook` runs these: Claude Code runs `god vet` after edits and `fix`, `vet`, `test -short` and `contract check` before stopping (`.claude/settings.json`). Git runs the same checks on commit, and on push runs `go test`, then requires an agent review (`god review`) of each pushed tree against [review.md](review.md). Reviews are git notes on the tree in `refs/notes/god-review`, pushed alongside the branch. A change to `contract/` also needs a human `god review approve`, which covers the approved contents across later commits. CI (`.github/workflows/check.yml`) repeats vet, the contract check and short tests on every pull request, and fails unless the head commit has a passing review and any needed approval. Notes can be written by anyone with push access, so these gates catch mistakes and skipped steps, not a determined bypass.

## Humans

### Specs

Review changes to the manifests for:

- API
- DB
- Specs

These are the contracts / invariants for the system. When the shape changes human review is required. A common thing to catch is an agent modifying the database schema when it should be working within the existing one.

### Vets

Add custom checkers as static rules. These are the contracts for the code.

## Agents

### Vets

We use the go analysis framework to implement custom vetters:

- Consistent errors package: `errs` requires `github.com/cockroachdb/errors`, rejecting `errors`, `github.com/pkg/errors`, `golang.org/x/xerrors` and `fmt.Errorf`. `go fix` rewrites the `errors` and `pkg/errors` imports.
- Consistent test spec structure
- No comments: `comment` rejects every comment not prefixed `// !`, marking the rare comment that explains something code can't. Directives (`//go:build`, `//go:generate`, `//export`, `//line`) and generated files are exempt.
- Lexigraphical sorting

### Specs

We follow idiomatic Go's table driven tests with required conventions for Test -> Group -> Cases.

```go
func TestTest(t *testing.T) {
	t.Run("map", func(t *testing.T) {
		for name, want := range map[string]int{"one": 1, "two": 2} {
			t.Run(name, func(t *testing.T) { _ = want })
		}
	})

	t.Run("slice", func(t *testing.T) {
		tests := []struct {
			name string
			in   int
			out  string
		}{
			{name: "one", in: 1, out: "1"},
			{name: "two", in: 2, out: "2"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) { _ = tt.in })
		}
	})
}
```

Slow tests or groups opt out of `go test -short` with `if testing.Short() { t.Skip(reason) }` as their first statement, and are marked `[slow]` in the tests manifest. `god test -short` fails any test over 100ms or package over 2s.
