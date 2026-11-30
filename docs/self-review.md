# Self-review: david on its own repository (GD-45)

Workspace initialised with `david init --yes --no-agents-md` (16 files created, 0 skipped). `AGENTS.md` was not touched. The four verbs below were run with the binary built from this branch (`go build -o /tmp/david-dogfood ./cmd/david`). Output is verbatim; `exit=` is the process exit code.

## Verbatim output

```
$ david validate
docs/PRD.md: yaml: line 3: mapping values are not allowed in this context | fix: fix the YAML syntax: yaml: line 3: mapping values are not allowed in this context
32 files, 1 problems
david validate: 1 of 32 files failed validation
fix: fix each listed problem and run david validate again
exit=1

$ david check
warning  agents_block_missing  AGENTS.md  no managed david block found  run david init to add the managed block to AGENTS.md
check: 0 errors, 1 warnings
exit=0

$ david status
workspace: .
counts:
  R  draft=9  approved=0  in_progress=0  done=21  dropped=0  total=30
  F  planned=0  in_progress=0  shipped=0  cut=0  total=0
  S  draft=0  approved=0  implemented=0  verified=0  superseded=0  total=0
  REV  pending=0  approved=0  rejected=0  deferred=0  total=0
  DOC  current=0  superseded=0  total=0
  C  not_run=13  passed=50  failed=0  waived=0  total=63
progress:
  requirement R1  A:1/2
  requirement R2  A:2/2
  requirement R3  A:2/2
  requirement R4  A:4/4
  requirement R5  A:2/2
  requirement R6  A:1/1
  requirement R7  A:1/3
  requirement R8  A:2/2
  requirement R9  A:2/2
  requirement R10  A:2/3
  requirement R11  A:3/3
  requirement R12  A:1/1
  requirement R13  A:1/2
  requirement R14  A:0/2
  requirement R15  A:0/2
  requirement R16  A:0/1
  requirement R17  A:2/2
  requirement R18  A:3/3
  requirement R19  A:2/2
  requirement R20  A:2/2
  requirement R21  A:1/1
  requirement R22  A:3/3
  requirement R23  A:2/2
  requirement R24  A:2/2
  requirement R25  A:0/2
  requirement R26  A:2/2
  requirement R27  A:2/2
  requirement R28  A:2/2
  requirement R29  A:2/2
  requirement R30  A:1/2
  phase v1.0.0  R:19/27
  phase v1.1.0  R:2/3
reviews:
  high=0  medium=0  low=0
  -
next: define  R1 Find the workspace from the nearest ancestor   (state draft, priority must, phase v1.0.0)  R1 is draft, a statement, rationale and criterion are needed, no pending review blocks it.
validate: 1 problems
check: 0 errors, 0 warnings
exit=0

$ david next
action: define
item: R1 Find the workspace from the nearest ancestor   (state draft, priority must, phase v1.0.0)
why: R1 is draft, a statement, rationale and criterion are needed, no pending review blocks it.
read: docs/requirements/R1-find-the-workspace-from-the-nearest-ancestor.yaml
steps: Write the statement, rationale and one criterion in docs/requirements/R1-*.yaml; run david validate docs/requirements/R1-find-the-workspace-from-the-nearest-ancestor.yaml.
requires_approval: false
blocked: -
exit=0
```

## Requirement state

- 30 requirement files: `docs/requirements/R1..R30`.
- 21 rows `done`, 9 rows `draft` (R1, R7, R10, R13, R14, R15, R16, R25, R30).
- 50 criteria `passed` with evidence, 13 `not_run` with empty evidence.
- `passed` evidence is a quoted exact line of a Go test declaration, `"<line>" -- path:line`, which `check` resolves against the working tree. The card's `path:TestName` form is not accepted by the tool (see below).

## What surprised me, and which findings are real

1. **`validate` with no arguments fails on `docs/PRD.md` (exit 1). Real.** The bare form scans every item-like file in the workspace, including the PRD, which has no front matter. The PRD is a document of kind `prd`, so this is either a missing exclusion or a `prd` schema that expects front matter the PRD does not carry. Left as is: the PRD is out of the write roots.
2. **`validate <dir>` is rejected (exit 2).** It wants file paths; a glob (`docs/requirements/*.yaml`) works and reports `30 files, 0 problems`. Expected behaviour, recorded for the card's wording.
3. **`status` and `check` disagree. Real.** `check` reports `warning agents_block_missing AGENTS.md` and `check: 0 errors, 1 warnings`. `status` prints `check: 0 errors, 0 warnings`. The AGENTS.md block finding is not counted in `status`. Reproduced by running both verbs on the same tree.
4. **No `orphan_requirement` warnings appear.** The brief expected them because `features: []` everywhere. `check` emits none. Not confirmed as a defect: I did not find the rule's exact trigger in the source, so I have not claimed it is wrong.
5. **Generated `slug` and `name` are wrong for this repository. Real.** `.david/config.yaml` has `slug: "gd-45"` and `name: "GD 45"`, derived from the worktree directory name, not the repository (`go-david`). The brief forbids editing generated config, so it is left as generated; the owner should decide the slug.
6. **Evidence form differs from the card. Deviation.** The card asks for `path:TestName`. The tool requires `"<exact quoted line>" -- path:line`. I cited the test's `func` declaration line. A bare test name would not resolve.
7. **Config `phases: []` but requirements carry phases.** Not an error; `status` still reports `phase v1.0.0 R:19/27` and `phase v1.1.0 R:2/3`. Noted only.

## Not proven (kept as `not_run`)

- R1.2 creation only through `init`; R7.2 and R7.3 (cards named in the diff, unnamed files flagged); R10.3 documented `--json` shape (a `docs/json-contract.md` exists but no test ties it to the clause); R13.2 usable by a YAML editor without david; R14.1 and R14.2 (no network / no out-of-workspace file, not asserted by a test on the binary); R15.1 and R15.2 (release binaries and `go install` are CI and release concerns); R16.1 (a measured agent-discovery study, not a test); R25.1 and R25.2 (`--format github` on `check` outside `--diff`, and on `validate`, have no direct test: the only github test is for `check --diff`); R30.2 (`next` ignores blocked features and specs, no test).

## Gates

- `gofmt -l .`: no output (empty).
- `go build ./...`: exit 0.
- `go test -p 1 -count=1 ./cmd/david/`: `ok  github.com/algoboy-kevin/go-david/cmd/david  7.777s`.
