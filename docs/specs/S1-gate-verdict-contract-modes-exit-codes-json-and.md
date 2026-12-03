---
id: S1
title: "Gate verdict contract: modes, exit codes, JSON and annotations"
summary: "`gate --phase` returns one verdict per release phase: merge mode demands every criterion passed or waived, dispatch mode demands registered requirements and cited cards. Exit 0/1/2, schema:1 JSON, GitHub annotations, no writes."
state: draft
requirements: ["R34", "R35"]
needs: []
paths: ["cmd/david/gate.go", "cmd/david/sync.go"]
blocked: false
body: |
  ## Contract

  ### Invocation

      david gate --phase <version> [--mode merge|dispatch] [--cards <file|->]
                 [--strict] [--no-waived] [--json] [--format text|github]

  `--phase` is required and matches a requirement's `phase` field exactly
  (case-sensitive). Missing `--phase` or an unknown `--mode` is exit 2.

  ### Modes

  **merge** (default) — the release verdict. Accepted when all hold:

  1. at least one requirement has this phase;
  2. every such requirement has at least one criterion;
  3. every criterion is `passed`, or `waived` unless `--no-waived` is given;
  4. `validate` reports 0 problems;
  5. `check` reports 0 errors (with `--strict`, 0 warnings too).

  **dispatch** — the pre-work verdict, requires `--cards` (or is exit 2):

  1. at least one requirement has this phase;
  2. `validate` reports 0 problems and `check` 0 errors (as above);
  3. every candidate card cites at least one `F#`/`R#`;
  4. every cited ref exists in the model;
  5. every cited `R#` has at least one criterion.

  Criterion state is deliberately not consulted in dispatch mode: the work has not
  started, and demanding passed criteria there would make the first wave fail by
  design.

  ### Candidate cards

  Read from the file, or stdin for `-`. Both the bare array
  `[{"id","status","body"}]` (what `hermes kanban list --json` emits) and the
  schema:1 object `{"schema":1,"cards":[...]}` are accepted. A card is a candidate
  when its status is active by the same rule `sync` uses: the
  `active_card_statuses` mapping in `.david/config.yaml`, defaulting to `running`
  when the mapping is absent. A card the board reports under another status is not
  a candidate and is not counted.

  ### Findings

  One finding per failed assertion, never one per run:

  | code | ref | when |
  |---|---|---|
  | `gate_no_requirements` | phase | no requirement has the phase |
  | `gate_no_criteria` | R# | a phase requirement has no criteria |
  | `gate_criterion_not_passed` | R#.# | a criterion is `not_run`, `failed` or `dropped` |
  | `gate_waived` | R#.# | a criterion is `waived` and `--no-waived` was given |
  | `gate_validate_problem` | file:line or file | `validate` reported a problem |
  | `gate_check_error` | R# or path | `check` reported an error |
  | `gate_card_uncited` | card id | a candidate card has no `product:` citation |
  | `gate_card_unknown_ref` | card id | a card cites a ref the model does not know |
  | `gate_card_ref_without_criteria` | card id | a card cites an `R#` with no criteria |

  Text output matches the other verbs: `<ref>: <message>` plus a `fix:` line when
  there is a fix. The summary line is `gate: accepted` or `gate: not accepted (N
  findings)`.

  ### Exit codes

  - `0` accepted
  - `1` not accepted (findings exist)
  - `2` cannot run: usage, unknown mode, unreadable cards file, no workspace

  ### JSON

  Schema 1, one object:

      {"schema":1,"phase":"1.3.0","mode":"merge","accepted":false,
       "counts":{"requirements":6,"criteria_total":31,"criteria_passed":26,
                 "criteria_waived":0,"criteria_not_passed":5,
                 "cards_total":11,"cards_cited":11},
       "findings":[{"code":"gate_criterion_not_passed","ref":"R32.2",
                    "message":"...","fix":"..."}]}

  `findings` is empty when accepted. Field order and the exit code do not depend on
  `--format`.

  ### GitHub annotations

  With `--format github`, each finding is one annotation on stdout:

      ::error file=docs/requirements/R32-....yaml::R32.2 criterion is not_run; fix: ...

  The file is the item's own file; no line is emitted because the model does not
  track a criterion's line. Card findings have no file:

      ::error::GD-58 candidate card cites no product item

  ### Composition

  `gate` must call the internal model, validate, gates and cards code paths. It must
  not execute `david` and must not parse david's text output — that is the wrapper it
  replaces. It is read-only: no `set`, no `sync` write, no file outside the workspace.
  The verb is registered as read-only in the harness so the no-write tests cover it.
---

