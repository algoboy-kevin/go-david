---
id: F1
title: "CI acceptance gate: one verdict per phase"
layer: "cli"
state: shipped
needs: []
optional_needs: []
specs: ["S1"]
requirements: ["R34", "R35"]
paths: ["cmd/david/gate.go", "cmd/david/gate_test.go", "cmd/david/sync.go", "cmd/david/cli.go"]
blocked: false
body: |
  ## Outcome

  One command answers whether a release phase is accepted, locally and in CI, with a
  process exit code and named findings. A repository can no longer be green in CI
  while the release it is shipping has no registered acceptance, and consumers stop
  writing wrappers that parse david's text output.

  ## Boundary

  `gate` is a reader. It does not reconcile cards, set state, or write any file; it
  composes the existing model, validate, check and card-reconcile code paths. It does
  not replace `check` (model errors) or `status` (the dashboard), and it does not
  decide policy beyond the two modes in S1. The go-james wrapper is deleted once the
  verb lands; nothing in go-james' history is rewritten.
---

