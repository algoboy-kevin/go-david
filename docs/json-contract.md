# david --json contract

This document is the exact shape of every read verb's `--json` output at
schema version 1. It is written for a tool builder (the UI plugin, a CI step,
a script) who needs to parse `david` output without reading the Go source.

Every example below is the real output of the built binary on a fixture
workspace made of synthetic IDs (`R14`, `R20`, `F1`–`F4`, `F8`, `S4`), run
from the recorded scenarios in `cmd/david/contract_test.go`. Each example
names the pinned file it matches byte for byte in `testdata/contract/`. The
verb list is the root command's list (`david --help`), not this document's.

Where a verb's shape is not pinned by any recorded file, the example says
so and the fields are taken from the struct definition, with the file and
line given.

## 1. Envelope

Every read verb prints exactly one JSON object followed by a newline on
stdout. The first three members are the same for every verb:

| Member | Type | Meaning |
|---|---|---|
| `schema` | integer | Always `1` at this version (`internal/output/json.go`, `SchemaVersion`). |
| `command` | string | The verb name, e.g. `"list"`, `"trace"`. |
| `ok` | boolean | `true` on success. `false` when the verb reports a finding and carries an `error` member (section 2). |

The rest of the object is the verb's payload (section 3). The envelope
rules are binding from A8 (`docs/ARCHITECTURE.md`, A8 "Envelope enforcement").

Member order is documented as the A8 header order (`schema`, `command`,
`ok`) only where it is pinned; see section 5 for the two verbs whose
recorded bytes sort keys alphabetically. Key order carries no meaning in
JSON; a consumer must read members by name.

The `schema` member is an integer, not a string: `"schema":1`. A consumer
should refuse an envelope whose `schema` is not `1`.

Indented for reading, the header of a real `version --json` run (the
recorded bytes are one line, see section 4.12):

```json
{
  "schema": 1,
  "command": "version",
  "ok": true,
  ...
}
```

## 2. Error shape

A verb that reports a finding (for example an unresolved reference) exits
with status 1 and prints, on stdout:

```json
{"schema":1,"command":"<verb>","ok":false,"error":{"code":"<code>","message":"<message>","fix":"<fix>"}}
```

| Member | Type | Meaning |
|---|---|---|
| `error.code` | string | Stable machine code, e.g. `unresolved_ref`. Codes are public surface. |
| `error.message` | string | Human sentence that names the file, field or ref. |
| `error.fix` | string | What the user runs or edits to resolve it. |

`error` is present only when `ok` is `false`. The verbs that use this form
are `show`, `review REF`, `trace`, and `graph` (its failure branch).

Verbs that report a list of findings (`check`, `validate`) carry a
`findings` or `results` array instead of an `error` member. Each finding
has its own `code`, `message` and `fix`; `check` findings also carry
`severity`, `ref`, `file` and `field` (section 4.1). `validate` results
carry a `problems` array of `{path, field, message, fix}` objects
(`internal/model/model.go`, `Problem`).

"Cannot run" diagnostics (workspace not found, unsupported
`schema_version`, unreadable config, bad flags) go to **stderr** and exit
2. They produce no JSON on stdout (A8).

## 3. Exit codes

| Code | Meaning |
|---|---|
| 0 | Success. Warnings are allowed. |
| 1 | One or more errors, or a refusal. For a read verb, this is the `ok:false` finding case. |
| 2 | Cannot run: no workspace, unsupported `schema_version`, unreadable config or card file, bad flags. |

Exit codes are part of the public surface (section 6). Observed on this
build: `show R99 --json` exits 1; `review R14 --json` (no such review item)
exits 1; `next --json` exits 0 always (advice).

## 4. Read verbs

The verbs below are the root command's read verbs that accept `--json`:
`check`, `doctor`, `graph`, `list`, `next`, `review`, `show`, `status`,
`sync`, `trace`, `validate`, `version`. `init`, `new` and `hook` write and
have no JSON contract (`cmd/david/contract_test.go`, `nonReadVerbs`).

Types below are JSON types. `[]` means array; `?` means the member may be
absent (`omitempty`) or null.

### 4.1 `check`

Source of the envelope: `cmd/david/check.go:448` (`checkEnvelope`);
finding: `cmd/david/check.go:438` (`checkFinding`).

| Member | Type | Notes |
|---|---|---|
| `errors` | integer | Count of findings with severity error. |
| `warnings` | integer | Count of findings with severity warning. |
| `findings` | `[]` of finding | Empty array when clean. |

Finding object: `code` (string), `severity` (string), `ref` (string),
`file` (string), `field` (string), `message` (string), `fix` (string).

Example (`testdata/contract/check.json`, scenario: empty workspace with a
current AGENTS.md block):

```json
{"schema":1,"command":"check","ok":true,"errors":0,"warnings":0,"findings":[]}
```

### 4.2 `doctor`

Source: `internal/workspace/doctor.go:219` (`doctorJSON`), with
`doctorUnmanagedJSON` (line 233) and `doctorDuplicateJSON` (line 240).

| Member | Type | Notes |
|---|---|---|
| `workspace_found` | boolean | |
| `root` | string | Relative root, `"."` in the fixture. |
| `schema_version` | integer | From the workspace config. |
| `docs_root` | string | |
| `agents_block` | string | Block state, e.g. `"ok"`. |
| `git_remote` | boolean | |
| `unmanaged` | `[]` of `{path, id, kind, front_matter}` | Unmanaged Markdown under the docs root. |
| `duplicates` | `[]` of `{id, files}` | `files` is `[]` of string. |

Example (`testdata/contract/doctor.json`, scenario: empty workspace):

```json
{"schema":1,"command":"doctor","ok":true,"workspace_found":true,"root":".","schema_version":1,"docs_root":"docs","agents_block":"ok","git_remote":false,"unmanaged":[],"duplicates":[]}
```

### 4.3 `graph`

Source: `cmd/david/graph.go:117` (`graphEnvelope`, failure branch) and
`internal/output/graph.go:308–324` (the success payload, built as a map).

| Member | Type | Notes |
|---|---|---|
| `nodes` | `[]` of `{ref, title, needs, optional_needs}` | `needs` and `optional_needs` are `[]` of integer: the numeric part of each dependency's ref (`F1` appears as `1`), not the ref string. |
| `edges` | `[]` of `{from, to}` | Both string refs. |
| `critical_path` | `[]` of string | Refs in order. |

Example (`testdata/contract/graph.json`, scenario: four features F1–F4 with
F2 and F3 depending on F1 and F4 on F2 and F3):

```json
{"command":"graph","critical_path":["F1","F2","F4"],"edges":[{"from":"F1","to":"F2"},{"from":"F1","to":"F3"},{"from":"F2","to":"F4"},{"from":"F3","to":"F4"}],"nodes":[{"needs":[],"optional_needs":[],"ref":"F1","title":"Projects and store"},{"needs":[1],"optional_needs":[],"ref":"F2","title":"Entities and validation"},{"needs":[1],"optional_needs":[],"ref":"F3","title":"Links and feature graph"},{"needs":[2,3],"optional_needs":[],"ref":"F4","title":"Trace, next, lint and PRD scan"}],"ok":true,"schema":1}
```

Note the key order: this verb marshals a map, so its keys sort
alphabetically and `schema` comes last (section 5).

### 4.4 `list`

Source: `internal/output/list.go` (the envelope is a map, line 589; each item
is a map built at line 437).

Envelope:

| Member | Type | Notes |
|---|---|---|
| `kind` | string | The kind asked for, e.g. `"R"`. |
| `count` | integer | Number of items. |
| `project` | string or null | |
| `items` | `[]` of item | |

Item (the same keys for every kind):

| Member | Type | Notes |
|---|---|---|
| `id` | integer | Numeric part of the ref. The ref itself is `ref`. |
| `ref` | string | e.g. `"R14"`. |
| `kind` | string | e.g. `"requirement"`. |
| `title` | string | |
| `statement` | string | |
| `rationale` | string | |
| `status` | string | Requirement state, e.g. `"draft"`. |
| `status_reason` | string or null | |
| `priority` | string | e.g. `"must"`. |
| `phase` | string | `""` when unset. |
| `blocked` | integer | `0` or `1`. |
| `blocked_reason` | string or null | |
| `body_chars` | integer | |
| `hypothesis_ref` | string or null | |
| `legacy` | integer | |
| `project` | string or null | |
| `notes` | string or null | |
| `origin` | string or null | |
| `prd_ref` | string or null | |
| `superseded_by` | string or null | |
| `updated_at` | string or null | |
| `links` | object | See below. |

`links` for a requirement: `criteria` (`[]` of integer: the numeric part of
each criterion ID, so `R14.1` appears as `14`), `criteria_passed` (integer),
`criteria_total` (integer), `features` (`[]` integer), `specs` (`[]` integer).

Example (`testdata/contract/list.json`, scenario: `list R` with R14 and
R20):

```json
{"command":"list","count":2,"items":[{"blocked":0,"blocked_reason":null,"body_chars":0,"hypothesis_ref":null,"id":14,"kind":"requirement","legacy":0,"links":{"criteria":[14],"criteria_passed":0,"criteria_total":1,"features":[8],"specs":[4]},"notes":null,"origin":null,"phase":"v0.2","prd_ref":null,"priority":"must","project":null,"rationale":"A dropped feed silently stops updates.","ref":"R14","statement":"The client reconnects when the socket drops.","status":"draft","status_reason":null,"superseded_by":null,"title":"Reconnect on feed drop","updated_at":null},{"blocked":0,"blocked_reason":null,"body_chars":0,"hypothesis_ref":null,"id":20,"kind":"requirement","legacy":0,"links":{"criteria":[20,20],"criteria_passed":2,"criteria_total":2,"features":[],"specs":[]},"notes":null,"origin":null,"phase":"","prd_ref":null,"priority":"should","project":null,"rationale":"Second rationale.","ref":"R20","statement":"Second statement.","status":"approved","status_reason":null,"superseded_by":null,"title":"Second requirement","updated_at":null}],"kind":"R","ok":true,"project":null,"schema":1}
```

`links.criteria` for R20 is `[20,20]` because R20 has two criteria (R20.1
and R20.2) and the recorded output carries the numeric part of each. That
is the recorded behaviour; a consumer that needs the criterion refs should
treat the array as a count-like list until the verb is changed (section 6
and the open question in section 7).

### 4.5 `next`

Source: `internal/next/next.go:76` (`Envelope`) and `Result` at line 63.

| Member | Type | Notes |
|---|---|---|
| `limit` | integer | |
| `count` | integer | |
| `actions` | `[]` of action | |
| `action`, `item`, `why`, `read`, `steps`, `requires_approval`, `blocked` | the first action | Repeated at top level as the `Result` fields. |

Action object: `action` (string), `item` (string), `why` (string), `read`
(`[]` string), `steps` (string), `requires_approval` (boolean), `blocked`
(`[]` string).

Example (`testdata/contract/next.json`, scenario: empty workspace):

```json
{"schema":1,"command":"next","ok":true,"limit":1,"count":1,"actions":[{"action":"done","item":"-","why":"All eligible items are done; no eligible requirement remains.","read":[],"steps":"All eligible items are done; review david status.","requires_approval":false,"blocked":[]}],"action":"done","item":"-","why":"All eligible items are done; no eligible requirement remains.","read":[],"steps":"All eligible items are done; review david status.","requires_approval":false,"blocked":[]}
```

### 4.6 `review`

Source: `cmd/david/review.go:285` (`reviewQueueEnvelope`, list form),
`:293` (`reviewDetailEnvelope`, `review REF` form), `:307`
(`reviewErrorEnvelope`), item at `:229`.

List form:

| Member | Type | Notes |
|---|---|---|
| `count` | integer | |
| `items` | `[]` of review item | |

Review item (`reviewJSONItem`, `review.go:229`):

| Member | Type | Notes |
|---|---|---|
| `id` | string | e.g. `"REV3"`. |
| `title` | string | |
| `type` | string | |
| `severity` | string | |
| `state` | string | |
| `requires_user_approval` | boolean | |
| `options` | `[]` of `{label, summary}` | |
| `recommendation` | string | |
| `blocks` | `[]` string | |
| `related` | `[]` string | |
| `summary` | string | |
| `decision`, `reason`, `revisit`, `superseded_by`, `needs`, `blocked_by` | optional | Omitted when empty (`omitempty`). |

`review REF --json` uses the detail form: `ref` (string) and `item` (the
review item). Only the error branch of that form is pinned (below); the
success detail form has **no recorded example** in `testdata/contract/`.

Example, list form (`testdata/contract/review.json`, scenario: empty
workspace):

```json
{"schema":1,"command":"review","ok":true,"count":0,"items":[]}
```

Example, `review R14 --json` on the same empty workspace, from a live run of
the built binary (exit 1). The reviewed ref does not exist, so the finding
has no item:

```json
{"schema":1,"command":"review","ok":false,"error":{"code":"unresolved_ref","message":"unresolved ref \"R14\": no such review item","fix":"run david list REV to see valid ids"}}
```

### 4.7 `show`

Source: `cmd/david/show.go:142` (`showEnvelope`), item at `:134`, error at
`:127`.

| Member | Type | Notes |
|---|---|---|
| `ref` | string | Omitted on the error branch. |
| `item` | `{kind, id, title, state}` | Omitted on the error branch. `kind` is the kind letter (`"R"`), `id` the ref (`"R14"`). |
| `body` | string | Present only with `--body` (`omitempty`). Not exemplified below. |
| `error` | `{code, message, fix}` | Present only when `ok` is `false`. |

Example, the failure case (`testdata/contract/show.json`, scenario:
`show R99` on an empty workspace; exit 1):

```json
{"schema":1,"command":"show","ok":false,"error":{"code":"unresolved_ref","message":"unresolved ref \"R99\": no such item","fix":"run david list to see valid ids"}}
```

Example, the success case (no recorded file; live run of the built binary on
the trace fixture, `show R14 --json`, exit 0):

```json
{"schema":1,"command":"show","ok":true,"ref":"R14","item":{"kind":"R","id":"R14","title":"Reconnect on feed drop","state":"draft"}}
```

### 4.8 `status`

Source: `internal/status/status.go:484` (`jsonReport`), with
`KindCounts` (line 44), `jsonProgress` (496), `jsonReviews` (502),
`PendingReview` (81), `Problems` (90).

| Member | Type | Notes |
|---|---|---|
| `workspace` | string | |
| `counts` | `[]` of `{kind, total, states}` | `states` is `[]` of `{state, count}`, in fixed order per kind. |
| `progress` | object | See below. |
| `reviews` | `{pending, items}` | `pending` is `[]` of `{severity, count}`; `items` is `[]` of `{id, severity, blocks}`. |
| `next` | action object | The same shape as `next` (section 4.5), without `count`/`limit`. |
| `problems` | `{validate, check_errors, check_warnings, unknown}` | Counts are integer or `null`; `unknown` names any count that could not be computed without I/O. |

`progress`: `requirements` is `[]` of `{ref, passed, total}`; `features` is
`[]` of `{ref, done, total}`; `phases` is `[]` of `{phase, done, total}`.

Example (`testdata/contract/status.json`, scenario: empty workspace; the
`counts` array lists every kind R, F, S, REV, DOC, C with all states zero):

```json
{"schema":1,"command":"status","ok":true,"workspace":".","counts":[{"kind":"R","total":0,"states":[{"state":"draft","count":0},{"state":"approved","count":0},{"state":"in_progress","count":0},{"state":"done","count":0},{"state":"dropped","count":0}]},{"kind":"F","total":0,"states":[{"state":"planned","count":0},{"state":"in_progress","count":0},{"state":"shipped","count":0},{"state":"cut","count":0}]},{"kind":"S","total":0,"states":[{"state":"draft","count":0},{"state":"approved","count":0},{"state":"implemented","count":0},{"state":"verified","count":0},{"state":"superseded","count":0}]},{"kind":"REV","total":0,"states":[{"state":"pending","count":0},{"state":"approved","count":0},{"state":"rejected","count":0},{"state":"deferred","count":0}]},{"kind":"DOC","total":0,"states":[{"state":"current","count":0},{"state":"superseded","count":0}]},{"kind":"C","total":0,"states":[{"state":"not_run","count":0},{"state":"passed","count":0},{"state":"failed","count":0},{"state":"waived","count":0}]}],"progress":{"requirements":[],"features":[],"phases":[{"phase":"v0.1","done":0,"total":0}]},"reviews":{"pending":[{"severity":"high","count":0},{"severity":"medium","count":0},{"severity":"low","count":0}],"items":[]},"next":{"action":"done","item":"-","why":"All eligible items are done; no eligible requirement remains.","read":[],"steps":"All eligible items are done; review david status.","requires_approval":false,"blocked":[]},"problems":{"validate":0,"check_errors":0,"check_warnings":0,"unknown":[]}}
```

### 4.9 `sync`

Source: `internal/cards/cards.go:425` (`jsonReport`), with `jsonCard` (411),
`ItemLine` (177), `Proposal` (198), `jsonReconcile` (420); failure form
`jsonFailure` (467).

| Member | Type | Notes |
|---|---|---|
| `cards` | integer | Number of cards read from `--cards`. |
| `citing_items` | integer | |
| `card_states` | `[]` of `{id, status, active, implied, refs, cites}` | `implied` and `refs` are `[]` of string; `cites` is boolean. |
| `items` | `[]` of `{ref, stored, implied, card, card_status, result}` | `result` is the next-action shape (section 4.5). |
| `proposals` | `[]` of `{ref, from, to, card, card_status}` | Proposed state moves. Read-only. |
| `reconcile` | `{stored_state_newer, cards_cite_unknown_items}` | Integers. |
| `writes` | integer | Always `0` for this read-only verb. |

Example (`testdata/contract/sync.json`, scenario: `sync --cards -` with an
empty card list on stdin):

```json
{"schema":1,"command":"sync","ok":true,"cards":0,"citing_items":0,"card_states":[],"items":[],"proposals":[],"reconcile":{"stored_state_newer":0,"cards_cite_unknown_items":0},"writes":0}
```

Only the empty case is pinned. The non-empty element shapes above come from
the struct definitions, not from a recorded run.

### 4.10 `trace`

Source: `internal/output/trace.go:216` (`traceEnvelope`), node at `:208`,
evidence at `:41`.

| Member | Type | Notes |
|---|---|---|
| `ref` | string | The ref traced. |
| `nodes` | `[]` of node | Print order, depth-first. |
| `evidence` | `[]` of `{path, line}` | Every evidence location on the way. |

Node: `depth` (integer), `kind` (string), `ref` (string), `state` (string,
`""` when none), `title` (string).

Node kinds seen in the recorded example: `R`, `F`, `section`, `criterion`,
`evidence`, `S`, `path`, `location`. `section` nodes are headings
(`criteria`, `paths`, `evidence locations`); their `state` is `""`.
`criterion` is nested at depth 2 under its requirement, and its `evidence`
child is at depth 3. A consumer rebuilds the tree from `depth`.

Example (`testdata/contract/trace.json`, scenario: R14 with criterion R14.1,
feature F8, spec S4, and one evidence line at `internal/net/reconnect.go:41`):

```json
{"schema":1,"command":"trace","ok":true,"ref":"R14","nodes":[{"depth":0,"kind":"R","ref":"R14","state":"draft","title":"Reconnect on feed drop"},{"depth":1,"kind":"F","ref":"F8","state":"planned","title":"Feed reconnect"},{"depth":1,"kind":"section","ref":"criteria","state":"","title":"criteria:"},{"depth":2,"kind":"criterion","ref":"R14.1","state":"passed","title":"Reconnect within 5s"},{"depth":3,"kind":"evidence","ref":"internal/net/reconnect.go","state":"","title":"\"x\" -- internal/net/reconnect.go:41"},{"depth":1,"kind":"S","ref":"S4","state":"approved","title":"Reconnect contract"},{"depth":1,"kind":"section","ref":"paths","state":"","title":"paths:"},{"depth":2,"kind":"path","ref":"internal/net/reconnect.go","state":"","title":"internal/net/reconnect.go"},{"depth":1,"kind":"section","ref":"evidence locations","state":"","title":"evidence locations:"},{"depth":2,"kind":"location","ref":"internal/net/reconnect.go","state":"41","title":"internal/net/reconnect.go:41"}],"evidence":[{"path":"internal/net/reconnect.go","line":41}]}
```

The failure form (`ok:false` with `error`, `omitempty`) is `traceFailureEnvelope`
(`cmd/david/trace.go:102`). Not pinned by a recorded file.

### 4.11 `validate`

Source: `internal/validate/validate.go:152` (`jsonEnvelope`), result at `:146`.

| Member | Type | Notes |
|---|---|---|
| `files` | integer | Files checked. |
| `problems` | integer | Total problems across all files. |
| `results` | `[]` of `{path, problems}` | `problems` is `[]` of `{path, field, message, fix}`. |

Example (`testdata/contract/validate.json`, scenario: `validate
docs/requirements/R14-ok.yaml`, one valid requirement):

```json
{"schema":1,"command":"validate","ok":true,"files":1,"problems":0,"results":[{"path":"docs/requirements/R14-ok.yaml","problems":[]}]}
```

### 4.12 `version`

Source: `cmd/david/version.go:70` (`versionJSON`, a struct, so its keys are in
declaration order).

| Member | Type | Notes |
|---|---|---|
| `version` | string | `"dev"` in a development build. |
| `commit` | string | `""` in a development build. |
| `modified` | boolean | |
| `go` | string | The Go toolchain version, e.g. `"go1.26.5"`. |

Example (`testdata/contract/version.json`, scenario: `version --json`). The
recorded values come from a development build. A consumer must not rely on
their values; the contract is the presence and type of each member.

```json
{"schema":1,"command":"version","ok":true,"version":"dev","commit":"","modified":false,"go":"go1.26.5"}
```

## 5. Key order

Key order carries no meaning in JSON, and a consumer must not depend on it.
It is pinned only because the golden bytes pin it.

- The shared builder, `internal/output/json.go` `BuildEnvelope`, writes
  `schema`, `command`, `ok` first, then the payload in the order given.
- `list` and `graph` marshal maps (`internal/output/list.go:589`,
  `internal/output/graph.go:324`). Go's `encoding/json` sorts map keys, so
  their recorded bytes have `command` first and `schema` last. Their
  recorded bytes are pinned as they are.
- The other verbs marshal structs, so their keys follow the declaration
  order of the struct, which is `schema`, `command`, `ok` first.
- `version` is a struct (`cmd/david/version.go:70`) and is schema-first in
  its recorded bytes. The test harness normalizes `version` before comparing
  (`cmd/david/contract_test.go`, `normalizeVersion`), and that normalization
  is what sorts the keys. See section 7.

Reordering a public `--json` surface for a cosmetic gain is not a 1.0
refactor (A8). Rewiring `list` and `graph` through the builder would move
their recorded bytes and needs edits outside this document's scope
(`testdata/contract/notes.md`).

## 6. Compatibility rule

From PRD section 14 (`docs/PRD.md`, "Compatibility"):

> **Semver from 1.0.0.** The public surface is: the file formats and
> schemas, the verbs and their exit codes, the `--json` shapes, and the
> `AGENTS.md` markers. Adding an optional field or a check code is minor;
> removing or renaming anything, or changing an exit code, is major.

In practice, for this document:

- **Minor (1.x.0):** adding an optional member to a verb's payload, adding a
  new check or finding code, adding a verb.
- **Major (2.0.0):** removing or renaming any member, changing a member's
  type, changing a verb's exit code, changing `schema` from `1`, changing
  an error `code` string.
- **Patch:** changes that alter no member name, type, exit code or code
  string.

A consumer should ignore members it does not know and must reject an
envelope whose `schema` is not `1`.

## 7. Open points

These are facts the document records but that a tool builder should know.

1. **`links.criteria` holds numeric parts, and repeats them.** In
   `list R --json`, R20's two criteria appear as `[20,20]` (section 4.4).
   The criterion refs are only in `trace --json` (the `criterion` nodes).
   Whether `list` should carry the refs is open.
2. **Map-ordered verbs.** `list` and `graph` (section 5) are pinned in
   alphabetical key order. This is recorded, not a bug to fix in a patch.
3. **Unpinned shapes.** `review REF --json` (success), `show --body`,
   `trace` failure form and the non-empty `sync` element shapes have no
   recorded file. Their shapes in sections 4.6, 4.7, 4.9 and 4.10 come from
   the struct definitions.
4. **`set` is not on the root.** `cmd/david/set.go` defines `newSetCmd`
   with a `--json` flag, and `set_test.go` exists, but `newRootCmd`
   (`cmd/david/cli.go:220`) does not register it, so `david set` exits 2
   with `unknown command`. `set` writes and is outside this document, but
   a builder should know the verb is not yet on the surface.
