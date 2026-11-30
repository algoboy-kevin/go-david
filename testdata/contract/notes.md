# Output-contract fixtures (GD-25)

Each `<verb>.json` is the exact one-line stdout of `david <verb> ... --json`
from the scenario in `cmd/david/contract_test.go`. The harness enumerates the
verbs from `newRootCmd()`, never from this directory or from a hand-written
verb list: a root verb without `--json`, a contract file or a scenario is a
test failure.

## Nested criteria and text equivalents

- A criterion is nested inside its requirement (`R14.1`), never in its own
  file (PRD section 6 rule 2). `list R` has no criterion line of its own: the
  count is `A:<passed>/<total>` and the criterion IDs are only in the JSON
  `items[].links.criteria` array. There is no single-line text form for the
  IDs, so the contract pins them in JSON.
- `trace R14 --json` carries a `nodes` array with a `criterion` node, its
  `evidence` child and an `evidence locations` section. The text form prints
  them as an indented tree (`golden/trace/nested.txt`), but a JSON consumer
  cannot reconstruct the depth from a single text line; the nested nodes are
  pinned here rather than flattened into text.
- `show R99 --json` is the finding case: `{"schema":1,"command":"show",
  "ok":false,"error":{...}}`. Its text counterpart is
  `golden/show/missing-ref.txt`. Finders that report arrays of findings
  (`check`, `validate`) have no `error` member; the shared header check still
  applies.

## Known deviations (not fixed here)

- `list --json` and `graph --json` marshal a map, so their fields are
  alphabetically ordered (`command` first, `schema` last) instead of the A8
  header order `schema, command, ok`. The shared builder in
  `internal/output/json.go` emits canonical order; replaying these two
  envelopes through it would move bytes in their recorded formats. The
  harness therefore checks their header with `output.CheckEnvelope` and
  skips byte-replay for them. Rewiring them needs edits to
  `internal/output/list.go` and `internal/output/graph.go`, which are outside
  this card's write roots.
- `version` has no text golden: its one-line text form carries build metadata
  (`david dev go1.26.5`). The harness checks its text shape and compares JSON
  after removing the volatile `version`, `commit`, `go` and `modified` fields;
  their presence and types are still asserted. Its normalized fixture has
  sorted keys, so byte-replay through the builder is skipped for version.
- The older `golden/list/list-R-json.txt` shows the reference corpus's flat
  `links.criteria` shape. It is format evidence, not a current CLI fixture;
  the current CLI contract is `contract/list.json` (nested criteria under
  `items[].links.criteria` and the same fields as the text line).
