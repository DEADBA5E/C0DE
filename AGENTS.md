# AGENTS

<!-- god -->
Write idiomatic Go.

Write self-documenting code. Don't add verbose code comments or additional documentation.

Comments are rejected by `god vet`. When a comment is truly necessary, prefix it with `// !`.

Commit titles are `area: summary`, where area is a changed package path (enforced by the commit-msg hook). Write commit messages like user-facing release notes: what changes for people using the code and why, not a description of the code changes, which the diff already shows.

Push with `god push`, not `git push`, so reviews reach CI.

When a change needs a human approval, run `god review diff`, show the user the saved diff and its approval id, and ask; only on their yes run `god review approve -diff <id>`, which prompts them to touch their key.
<!-- /god -->
