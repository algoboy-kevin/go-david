# AGENTS.md

Instructions for AI coding agents working in this repository. The full rules are in [CONTRIBUTING.md](CONTRIBUTING.md); this file is the short version. The product requirements are in [docs/PRD.md](docs/PRD.md).

## What this repository is

`david` is a product-manager CLI written in Go. It is pre-release: the design is being written and there is no code yet. Do not invent requirements; if the PRD does not say it, it is not required. When the PRD is ambiguous or two parts conflict, stop and report it; do not pick silently.

## Workflow rules (read before touching anything)

- **Docs-only changes** (`docs/**`, root `*.md`, `LICENSE`) go straight to the `development` branch.
- **Code changes** (anything else, including `go.mod`, schemas and templates) need a pull request into `development`: one PR per task, from a branch `gd/GD-<n>-<slug>`.
- Never push to `main`. Never push code directly to `development`. Never use `--no-verify`.
- Change only the files your task card names (its write roots). Do not do tempting adjacent cleanups; note them in your report.
- Do not commit, push or open a PR unless your card says you may. By default the parent reviews your work and does the git steps.
- Do not create plan, progress or report files in the repository. Your report is your final message or goes on your card.
- Commit message and PR title: `type(scope): summary (GD-<n>)`.

## Go rules (short)

- Standard library first; every new dependency is justified in the PR (purpose, licence, last release, why the standard library is not enough).
- Do not depend on any other personal or private repository. Copy a small helper instead.
- No network, database, daemon or language model at runtime; static binary (`CGO_ENABLED=0`).
- Pure logic in packages with no I/O; no package-level mutable state; wrap errors with context; user-facing errors name the file, the field and the fix.
- Table-driven tests; prove a new test is discriminating by breaking the code under test.

## Gates (all must pass before a PR)

```
gofmt -l .
go vet ./...
go build ./...
go test -race ./...
```

Never loosen an assertion, skip a test or edit a gate to get green. A failing gate is a finding: report the real output.

## When you are unsure

Report instead of improvising: a false premise in your card, a gate you cannot satisfy, a path outside your write roots, or a conflict between the card and the PRD.
