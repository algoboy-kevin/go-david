# david v1.0.0 — architecture and task decomposition

**Verdict (design only).** A stdlib-`flag` CLI with pure inner packages is feasible with two runtime dependencies (`go.yaml.in/yaml/v3`, and `github.com/rogpeppe/go-internal/testscript` for tests only). The design is cut into 34 tasks; every PRD requirement 1–30 is assigned. No product code exists, so nothing here is claimed to compile.

**Scope and public-content statement.** This document and `tasks.json` are written for a public repository. They contain no private project names, no home-directory paths, no card keys and no private tool names. The only personal-looking string is the module path `github.com/algoboy-kevin/go-david`, which the PRD itself fixes. All examples use the PRD's own IDs (R14, F8, S4, REV3, DOC5) or synthetic data. [READ: PRD sections 6, 13, 19]

**Evidence marks.** `[PROBED]` = a command I ran in scratch and whose real output is quoted here; `[READ]` = a file or public page I read; `[UNVERIFIED]` = not checked, and where a number would go I write `UNKNOWN`. Design choices are labelled "Choice"/"Rejected"/"Cost"; they are not measurements.

**Binding inputs.** PRD revision 2 sections 6–13 and 19; `CONTRIBUTING.md` and `AGENTS.md` in the repository; an earlier Python-shaped reference implementation used for file formats only; Go 1.26.5 on darwin/arm64 `[PROBED: go version go1.26.5 darwin/arm64]`.

---

## A1. Module path, Go version, layout

**Choice.** Module `github.com/algoboy-kevin/go-david` `[READ: PRD section 10 install line]`; `go 1.26` directive `[PROBED: the installed toolchain is go1.26.5; a hello binary built with it under `CGO_ENABLED=0` produced a working static binary]`. Support policy: build on the current stable minor and permit the immediately preceding minor; the owner has not fixed a formal window, so the exact dropped-version date is `UNKNOWN` `[UNVERIFIED]`. Layout below; the rule is that parsing, schema validation, state gates, `next` and `status` are pure — they take bytes or values and a `Source` interface, and never call `os`, `net`, `time.Now`, `os/exec` or `os.Stdout`. Only `cmd/david` performs file, git and stdout I/O. Packages that need workspace contents receive them through `internal/source.Source`, implemented in `cmd/david`. No package-level mutable state `[READ: CONTRIBUTING.md lines 63–72]`.

**GD-37 amendment (dependency policy).** The owner ruled that a framework is preferred for surface layers whenever one helps: the CLI verb surface now uses `spf13/cobra` (A2). The stdlib-first rule still binds `internal/**` — pure packages stay dependency-free except for the YAML decoder already ruled in A3. Add a dependency when it removes a whole hand-written surface layer, not for a small helper.

Package ownership (one line each; gate commands name these exact import paths):

- `cmd/david` — dispatcher, flag parsing, per-verb I/O, git execution, stdout/stderr, exit codes, TTY checks and atomic writes.
- `internal/model` — Go types for requirement (with nested criteria), feature, spec, review item, document, PRD, config, cards and the `Problem` value.
- `internal/yamlio` — pure front-matter split, UTF-8/BOM/CRLF/NUL/size checks, strict Node decode, bans on aliases and ambiguous plain scalars.
- `internal/schema` — `go:embed` of one Draft 2020-12 JSON Schema per file type; schema-as-bytes for `init`; drift test data.
- `internal/validate` — pure per-file validation: enums, ID forms, ID-versus-filename, nested criteria, problem collection and fix text.
- `internal/source` — read-only `Source` interface (`List`, `Read`) supplied by the command layer; no concrete I/O.
- `internal/workspace` — pure workspace graph over `Source`: references, duplicate IDs, cycles, orphans, diff findings.
- `internal/gates` — pure state-transition tables, approval-gate evaluation and the evidence resolver.
- `internal/next` — pure rule-ordered action engine with fixed step text.
- `internal/status` — pure counts, computed progress and dashboard lines.
- `internal/cards` — pure cards JSON parser, `product:` header-line parser and status-to-active mapping.
- `internal/block` — pure managed-block planner (text in, text out, diff out).
- `internal/template` — embedded item templates, block text and guides; no writes.
- `internal/output` — pure compact-line and versioned-JSON formatters.
- `internal/ids` — pure next-free-ID allocation given a list of branch names and a `Source`.

**Rejected.** A `go 1.27` directive: that toolchain is not installed here, so no gate could be run `[PROBED]`. A single `main.go`: it cannot satisfy the pure-logic rule or the table-driven test requirement `[READ: CONTRIBUTING.md line 69]`. Letting `internal/*` call `os` directly: unit tests would need a filesystem and the "no file outside the workspace" assertion becomes harder to prove `[UNVERIFIED, design judgement]`.

**Evidence.** `go version go1.26.5 darwin/arm64` `[PROBED]`. Four `CGO_ENABLED=0 GOOS/GOARCH` cross-builds succeeded `[PROBED; quoted in A14]`. Branch, PR, static-binary and pure-logic rules `[READ: CONTRIBUTING.md lines 5–39, 63–72; AGENTS.md lines 9–25]`.

**Cost.** Fifteen packages and a `Source` indirection add plumbing; every new verb needs a thin command-layer adapter. Whether this split stays near 400 changed lines per task is `UNVERIFIED` until the tasks are implemented.

---

## A2. CLI framework

**Choice (GD-37, supersedes the pre-ruling text below).** `github.com/spf13/cobra` v1.10.2 with `github.com/spf13/pflag` v1.0.9 owns the CLI verb surface: command registration, flag parsing (interspersed, `--` terminator, negative values), help/usage screens and shell completion. One `newRootCmd(stdout, stderr)` binds every command to the injected writers; `Execute` receives the args explicitly and `SilenceErrors`/`SilenceUsage` are set so cobra prints nothing we have not chosen. A single `exitCode(err)` maps cobra and `*cliError` errors to A8's 0/1/2. Flag names, compact/JSON bytes and every golden are unchanged; only the help/usage screens are cobra's now.

**Rejected.** Keeping the hand-written dispatcher and `parseInterspersed` (reversed by the owner ruling: "always use a framework if possible"); `urfave/cli/v3` v3.14.0, whose measured 3,283,522-byte hello binary was larger than cobra's and whose completion is opt-in. The historical measurements that motivated the original choice are quoted below for provenance, not as the current decision.

**Evidence (historical, pre-ruling).** Three identical hello programs, `CGO_ENABLED=0 go build -p 1 -ldflags="-s -w"` `[PROBED]`:

```
 1742306  bin-flaghello
 2556274  bin-cobrahello
 3283522  bin-urfavehello
```

```
cobra --help:
Available Commands:
  completion  Generate the autocompletion script for the specified shell
  greet
  help        Help about any command
```

The GD-39 audit measured 8 modules after cobra against 2 before (+3 runtime modules); GD-37 re-measured the same count and verified `git diff --stat testdata/` is empty.

**Cost.** Three extra runtime modules; cobra's help text replaces the pinned hand-written screens. A small token-normalization adapter preserves the old single-dash long flag spelling (`-json` → `--json`) without a second parser; pflag does all parsing. Bare negative-number positionals are no longer accepted (no verb takes one).

---

## A3. YAML

**Choice.** `go.yaml.in/yaml/v3` v3.0.6 `[PROBED: `go get ...@latest` resolved this version]`, decoded with `KnownFields(true)`, preceded by a pure `yaml.Node` walk that rejects (a) alias nodes or non-empty anchors, (b) plain scalars whose value is a YAML-1.1 boolean word (`yes`, `no`, `on`, `off`, `y`, `n`) in a typed field, and (c) plain decimal scalars such as `1.10` where a string field is expected. Duplicate keys, unknown fields, tabs and non-mapping roots are already rejected by the library. The maintained fork is from the YAML organisation `[READ: github.com/yaml/go-yaml, titled "The YAML org maintained fork of ..."]`.

**Rejected.** `goccy/go-yaml` v1.19.2 `[PROBED]`: it correctly rejected unquoted `no` into a bool field, but silently changed `phase: 1.10` into the string `"1.1"` — a data-corruption failure for a release name. Its release is dated 2026-01-08 `[READ: github.com/goccy/go-yaml/releases]`. `gopkg.in/yaml.v3` v3.0.1: the repository is archived by its owner `[PROBED: GitHub repo page contains "This repository was archived by the owner"]`; its fork is the maintained path.

**Evidence.** Eight trap files, one table, two libraries `[PROBED]` (rows are trap filenames, columns are libraries):

```
TRAP                    | go.yaml.in/yaml/v3                       | goccy/go-yaml
----------------------------------------------------------------------------------------------------------------
01-unknown-field.yaml   | REJECTED: line 3: field statment not found in type main.Req | REJECTED: [3:1] unknown field "statment"
02-duplicate-key.yaml   | REJECTED: line 2: mapping key "id" already defined at line 1 | REJECTED: [2:1] mapping key "id" already defined at [1:1]
03-unquoted-no.yaml     | ACCEPTED                                 | REJECTED: cannot unmarshal string into Go struct field Req.Blocked of type bool
04-tab-indent.yaml      | REJECTED: found character that cannot start any token | REJECTED: [4:1] found character '\t' that cannot start any token
05-anchor-alias.yaml    | ACCEPTED                                 | ACCEPTED
06-unquoted-1.10.yaml   | ACCEPTED  phase="1.10"                   | ACCEPTED  phase="1.1"
07-date-like.yaml       | ACCEPTED  phase="2026-11-30"             | ACCEPTED  phase="2026-11-30"
08-top-level-list.yaml  | REJECTED: cannot unmarshal !!seq into main.Req | REJECTED: sequence was used where mapping is expected
```

The `ACCEPTED` cells in the chosen column are the gaps the Node pre-pass closes `[DESIGN, not yet implemented]`. Draft 2020-12 conformance of the shipped schemas was not run: `UNKNOWN` `[UNVERIFIED]`.

**Cost.** A Node walk runs before every typed decode, and the reserved-word list must be kept identical in the decoder and the schemas. Editors that use the schema but not `david` will still accept the traps we reject in code; the schema cannot express "no anchors" `[DESIGN]`.

---

## A4. Schemas and validation, one source of truth

**Choice.** Hand-written Draft 2020-12 JSON Schema files, one per file type, embedded with `go:embed` and written unchanged into `.david/schema/` by `init`. Runtime validation is typed Go in `internal/validate`; a build-time drift test reads the embedded schema JSON and compares its `required`, `enum`, `pattern` and `additionalProperties` entries with the Go tables. There is no runtime JSON-Schema library dependency.

**Rejected.** Go structs as the source with schemas generated: a generator plus a JSON-Schema-aware library would be needed, and generated schemas are harder for an editor user to read `[UNVERIFIED, design judgement]`. A Go validator library: adds a dependency and still needs the shipped schema files, so it does not remove the drift problem `[UNVERIFIED]`.

**Evidence.** A scratch Go program with an embedded schema, a typed `Requirement` struct and a drift check produced `[PROBED]`:

```
schema drift check: OK: schema status enum == Go status enum (5 values)
-- valid/R14-reconnect.yaml : loaded id=R14 status=approved criteria=1
   (no problems)
-- invalid/R14-bad.yaml : loaded id=R14 status=finished criteria=2
   invalid/R14-bad.yaml: criteria.0.evidence: R15.1 is passed with no evidence | fix: add evidence: '"quoted line" -- path:line'
   invalid/R14-bad.yaml: criteria.0.id: "R15.1" is not nested under R14 | fix: name criteria R14.<n>
   invalid/R14-bad.yaml: status: value "finished" not allowed | fix: use one of draft, approved, in_progress, done, dropped
```

An earlier run of the same validator on a copy containing an unknown field produced `invalid/R14-bad.yaml: (yaml): ... line 7: field statment not found in type main.Requirement | fix: fix the YAML syntax or remove the unknown field` `[PROBED]`. The schema file parsed as JSON `[PROBED]`; Draft 2020-12 conformance was not checked: `UNKNOWN` `[UNVERIFIED]`.

**Cost.** Two representations must be maintained, and the drift test only protects the fields it compares. Adding a new field requires editing the schema, the Go struct and the test in the same task; task GD-4 owns all three.
---

## A5. Item model and loader

**Choice.** Six kinds with these Go structs in `internal/model`: `Requirement{ID, Title, Statement, Rationale, Priority, Phase, Status, StatusReason, SupersededBy, Features, Needs, Blocked, BlockedReason, Criteria, Body}`; `Criterion{ID, Text, Status, Evidence, EvidenceLevel}` nested in its requirement; `Feature{ID, Title, Layer, Status, StatusReason, Needs, OptionalNeeds, Specs, Requirements, Paths, Blocked, BlockedReason, Body}`; `Spec{ID, Title, Summary, Status, SupersededBy, Requirements, Needs, Paths, Blocked, BlockedReason, Body}`; `ReviewItem{ID, Title, Type, Severity, State, RequiresUserApproval, Options, Recommendation, Blocks, Related, Decision, Reason, Revisit, SupersededBy, Summary, Body}`; `Document{ID, Title, Kind, Summary, Status, Links, SupersededBy, Body}` with `PRD.md` the same shape at a fixed path; `Config{SchemaVersion, Slug, Name, DocsRoot, ReleaseBranch, ActiveCardStatuses, ApprovalGates, Phases, AgentsMD}`. IDs match `R<n>`, `R<n>.<m>`, `F<n>`, `S<n>`, `REV<n>`, `DOC<n>` with `n,m >= 1` and no leading zero; states are the strict enumerations of PRD section 7 `[READ: PRD sections 6–8]`. Front matter: first line exactly `---` (optional BOM before it), closing line exactly `---`; the body is kept byte for byte after the newline following the closing marker. Requirements and config are whole-file YAML; the other five kinds are front matter plus Markdown. Limits chosen: 1 MiB per file, 64 KiB front matter; bytes are checked for UTF-8 validity, a leading BOM is stripped, CRLF is preserved in the body, and NUL is rejected `[DESIGN; not measured, so the cost at the cap is `UNKNOWN`]`. The filename stem must equal the ID or start with `<ID>-`; `PRD.md` is the single exemption. One `Problem{Path, Field, Message, Fix}` value is returned for every issue found in a pass; loading never fails on the first issue unless the bytes cannot be decoded at all `[DESIGN; the same shape is PROBED in A4]`.

**Rejected.** A single union struct with nullable fields for all kinds: it makes the schema drift test and the per-kind enumerations much harder to keep exact `[UNVERIFIED, design judgement]`. Deriving states from cards or criteria: the PRD explicitly stores states in each item's YAML and forbids silent rewrites `[READ: PRD sections 5, 7]`.

**Evidence.** Field shapes follow the earlier file-format reference `[READ: prototype file formats 3.1–3.8 and the example requirement/feature/spec files]`; PRD section 8 fixes the review fields `[READ]`; the problem shape was exercised with nested criteria `[PROBED: A4 output]`.

**Cost.** Wide structs with many optional pointers; every new field must be added to the struct, schema, templates and drift test together.

---

## A6. Reading files at a git revision

**Choice.** Shell out to the installed `git`: `git ls-tree -r --name-only <rev>` to enumerate, then one `git cat-file --batch` process fed `HEAD:<path>` / `<rev>:<path>` object names. `check --rev R` and `check --diff BASE` use this source; the working tree uses direct reads. If `git` is absent, or the revision is unknown, the command exits **2** with the fix `install git or omit --rev/--diff`; there is no silent working-tree fallback. Object names must use the `<rev>:<path>` form, not a bare path `[PROBED: a bare path made `git cat-file --batch` answer `missing` during the probe]`.

**Rejected.** `go-git` v5: `go get github.com/go-git/go-git/v5@latest` resolved v5.19.3 and pulled **50 modules** into `go list -m all` `[PROBED]`, against one process spawn for the chosen approach. A pure-Go reader would also duplicate git object and pack parsing, which this CLI does not need. Shelling out per file instead of `--batch`: 800 process spawns instead of one `[DESIGN]`.

**Evidence.** Scratch repo with 800 tiny YAML files, 110,076 bytes total, read through one `git cat-file --batch` from Go, three warm runs `[PROBED]`:

```
files read: 800
bytes read: 110076
elapsed_ms: 369.330
files read: 800
bytes read: 110076
elapsed_ms: 337.912
files read: 800
bytes read: 110076
elapsed_ms: 342.631
```

End-to-end `check --rev` latency includes decoding and gates and was not measured: `UNKNOWN` `[UNVERIFIED]`.

**Cost.** `git` is a runtime prerequisite for two verbs only; process output must be parsed carefully (`io.ReadFull`, not `Reader.Read` — a short read broke the first probe `[PROBED]`). Shallow clones and unusual object formats are `UNVERIFIED`.

---

## A7. State gates and `check` rules

**Choice.** All rules are pure functions in `internal/gates` and `internal/workspace`, returning `Finding{Code, Severity, Ref, File, Field, Message, Fix}`. Every finding has a stable code; the table below is the 1.0 vocabulary. Severity is `error` or `warning`; `check` exits 1 on any error, 0 otherwise, and 2 if it cannot run.

| Gate (kind: state) | Entry condition | Finding code if unmet |
|---|---|---|
| R: `approved` | `rationale` non-empty, and at least one linked feature — in a workspace with **no features at all**, at least one criterion instead | `state_gate_unmet` |
| R: `in_progress` | at least one linked `S` in `approved` or later (waived in a workspace with no features) and at least one criterion | `state_gate_unmet` |
| R: `done` | every criterion `passed` or `waived` | `state_gate_unmet` |
| R: `dropped` | `status_reason` non-empty | `state_gate_unmet` |
| C: `passed`, `waived` | `evidence` in the fixed form and resolving at the revision | `evidence_unresolved` |
| C: evidence present but not quoted form | — | `evidence_free_text` (warning) |
| F: `shipped` | every linked requirement `done` | `state_gate_unmet` |
| F: `cut` | `status_reason` non-empty | `state_gate_unmet` |
| S: `approved` | at least one linked requirement `approved`, plus approval gate if configured | `state_gate_unmet`, `approval_gate_unmet` |
| S: `verified` | every linked criterion of the linked requirements `passed` or `waived` | `state_gate_unmet` |
| S: `superseded` | `superseded_by` set and resolvable | `state_gate_unmet` |
| REV: `approved` | `decision` set | `review_gate_unmet` |
| REV: `rejected` | `reason` set | `review_gate_unmet` |
| REV: `deferred` | `revisit` set | `review_gate_unmet` |
| DOC: `superseded` | `superseded_by` set and resolvable | `state_gate_unmet` |
| Any of R/F/S with `blocked: true` | `blocked_reason` non-empty | `state_gate_unmet` |
| Any item in `blocks` of a pending `requires_user_approval` review, at `in_progress` or beyond | none | `blocked_work` (error) |
| Any configured gated transition without an approved review | none | `approval_gate_unmet` |

**The no-features shape.** A workspace may hold requirements and no features: david's own repository is one (GD-45). A feature link there has no target, and an approved-spec gate has nothing to describe, so both gates would make the shape a dead end — the dogfood stopped at its first approval with `features: approved requires at least one linked feature` and no way to satisfy it. In that shape `approved` rests on the rationale and one criterion, and `in_progress` on the criteria alone. The feature-bearing rules are unchanged and are pinned by the same test (`TestNoFeatureWorkspaceGatesOnCriteria`): a workspace with any feature still demands the link.

**Gate spelling.** `approval_gates` names transitions as `<kind>-<state>` with a long or single-letter kind (`spec-approved`, `S-approved`, `feature-in_progress`, `F-in_progress`), or `strict`, which expands to `spec-approved` and `feature-in_progress` — the two transitions PRD section 8 gives as examples. The item names its approval with `approval: REV14`, and only an APPROVED review satisfies the gate: a pending or rejected review behind that ref, a missing review, or a review that merely lists the item in `blocks`/`related` all leave it unmet. A name that does not parse is reported as `approval_gate_unmet` naming the token, so a config typo cannot silently disable a gate.

Other stable codes: `duplicate_id` (error), `unresolved_ref` (error), `dependency_cycle` (error), `orphan_spec` / `orphan_doc` (warning; there is no `orphan_requirement`: a workspace may hold requirements with no features by design - GD-45 dogfoods exactly that shape, so warning on all 30 would be noise no one can act on), `thin_summary` (warning), `no_criteria` (warning), `schema_version_unsupported` (error), `agents_block_missing` / `agents_block_outdated` (warning), `agents_block_edited` / `agents_block_damaged` (error), `guide_outdated` (warning), `unnamed_change` (error, only under `--diff`), `criterion_edited_to_pass` (error, only under `--diff`), `card_without_ref` / `completed_without_review` (warning). Fix text is part of the code table, not generated prose `[DESIGN]`.

Evidence resolver rule: parse `^"(.+)" -- ([^:]+):([1-9][0-9]*)$`; resolve `<path>` relative to the workspace root, reject absolute paths and any `..` segment, read that exact line at the given revision, and require the trimmed line to equal the quoted text (case-sensitive). No minimum quote length is imposed in 1.0; whether a minimum is wanted is `UNVERIFIED`. A finished card is never accepted as evidence `[READ: PRD section 7]`.

`check` also covers the AGENTS.md block states of A11 and the `schema_version` gate of PRD section 14 `[READ]`.

**Rejected.** One generic `invalid_state` code: the PRD requires the file, field and fix, and stable codes are needed for CI annotation filters `[READ: PRD sections 10, 13 requirement 3]`. Computing states instead of storing them: explicitly ruled out by revision 2 `[READ: PRD section 19]`.

**Evidence.** PRD sections 6–8 and requirement 4 `[READ]`; stable code shapes follow the reference check output `[READ: golden lint text, format only]`. The gate functions are implemented in `internal/gates` and `internal/workspace` and covered by table-driven tests that name the expected code, ref and field for every row above.

**Cost.** A large, central code table that must be versioned as public surface (PRD section 14); adding a code is minor, renaming one is major.

---

## A8. Commands and output

**Choice.** Exact surface below. Compact text is one line per item, two spaces between columns, stable order (kind, ID). `--json` on every read verb returns `{"schema":1,"command":"<verb>","ok":true,...}`; a finding result returns `{"schema":1,"command":"<verb>","ok":false,"error":{"code":"...","message":"...","fix":"..."}}`. JSON findings go to stdout so a consumer can parse them; "cannot run" diagnostics go to stderr. `--help` exits 0 on stdout; bad flags exit 2 on stderr.

**Envelope enforcement.** The envelope is defined once in `internal/output` (`BuildEnvelope` for new verbs, `CheckEnvelope`/`DecodeEnvelope`/`ValidateFinding` for tests) and the contract harness applies it to every verb's real `--json` output, enumerating the verbs from the root command so a verb added later cannot be born outside the contract. The verbs that shipped before the builder keep their hand-built envelopes: they marshal a `map`, whose keys encoding/json sorts alphabetically (`command` before `schema`), while the builder writes `schema` first. Key order carries no meaning in JSON, but the recorded bytes are what the golden files pin, so reordering a public `--json` surface for a cosmetic gain is not a 1.0 refactor — new verbs go through the builder, the older ones are held to the same shape by the harness.

| Command | Flags |
|---|---|
| `init` | `--dry-run`, `--no-agents-md`, `--gates strict`, `--docs-root PATH`, `--yes`, `--force-agents-md` |
| `new <R\|F\|S\|REV\|DOC> <title>` | `--slug SLUG` |
| `doctor` | `--json` |
| `validate [paths...]` | `--json`, `--format github` |
| `check` | `--rev REF`, `--diff BASE`, `--json`, `--format github`, `--strict` |
| `sync` | `--cards FILE\|-`, `--json` |
| `status` | `--json` |
| `review [REF]` | `--json` |
| `next` | `--json`, `--limit N`, `--phase P` |
| `list [KIND]` | `--phase P`, `--state S`, `--next-id`, `--json` |
| `show REF` | `--body`, `--section H`, `--max-chars N`, `--json` |
| `trace REF` | `--json` |
| `graph` | `--critical`, `--json` |
| `version` | `--json` |
| `completion` | `bash\|zsh\|fish` |

Aliases kept through 1.x `[READ: PRD D5]`: `lint` and `verify` are cobra `Aliases` on `check`, so they take the same flags, produce byte-identical stdout and the same exit codes, and cannot drift from the command they name.

**One finding stream.** `check` renders the finding stream and `status` counts it, so it is built once, in `cmd/david/findings.go` (`assembleFindings`): index, refs, cycles, state gates, approval gates, required sections, guide drift, evidence and the AGENTS.md block. A gate wired into `check.go` instead of the assembler is a bug waiting for its symptom - the two verbs disagreed twice that way before GD-46, and `TestCheckAndStatusAgreeOnProblemCounts` now fails the moment they disagree again. `doc read REF` is deliberately not a command: it is documented as `show REF --body`, and a wrapper would duplicate `show`'s section handling for no gain. `scan-prd` is **not shipped in 1.0**: the PRD scan it would run (every requirements row in `docs/PRD.md` mapping to an `R#`, and every `R#` appearing in a row) does not exist, and an alias to nothing is worse than no alias. The earlier revision of this paragraph named the flags `--only lint`, `--evidence` and `--prd-refs`; none of those flags was ever implemented, which is why the claim is replaced rather than extended.

Exit codes: **0** success (warnings allowed); **1** one or more errors or a refusal (`validate`, `check`, `new` overwrite, an approval-gated write); **2** cannot run (workspace not found, unsupported `schema_version`, unreadable config or card file, `git` missing for `--rev`/`--diff`, bad flags). `next` always exits 0 because it is advice `[DESIGN]`.

Compact formats, using only PRD examples, adapted from the reference corpus `[READ: golden list.txt, list-F.txt, list-S.txt, list-DOC.txt, lint.txt, next.txt, graph.txt; FORMAT ONLY]`:

```
R14  draft  must  v0.2  Reconnect on feed drop  F:8  S:4  A:0/1
F8  planned  core  -  Feed reconnect  needs F:3  R:14  S:4
S4  approved  Reconnect contract  R:14  F:8
DOC5  design  current  Feed incident report  links R14,F8
REV3  pending  high  Scope change  blocks R20
error   duplicate_id   R14  docs/requirements/R14-a.yaml, docs/requirements/R14-b.yaml
check: 0 errors, 2 warnings
```

The reference `list A` (one line per criterion) is superseded: criteria are nested and appear under `show R14` `[READ: PRD section 6 rule 2]`. `graph` emits Mermaid `graph LR` with one node and one edge per line; `--critical` emits `critical path (N): F1 -> F2 -> ...`. `trace REF` prints requirement, feature, criteria, spec, code paths and evidence locations as an indented tree. `show REF --body --section H` slices a Markdown body by heading, fence-aware, bounded by `--max-chars`. The fixed step texts are in the action table below.

`next` rule order and tie-breaks: (1) a pending review that requires approval and blocks the top candidate forces `user_review`; (2) among eligible items, priority `must` > `should` > `could`; (3) then lowest numeric ID; (4) then situation rules in table order. Inputs are item states, links, `needs`, priority, phase, `blocked` and review states `[READ: PRD section 9]`. When the workspace contains no features at all, a draft requirement is ready on statement, rationale and one criterion instead of a feature link; with any feature present the rule below is unchanged `[GD-44]`.

| Situation | Action | Fixed step text |
|---|---|---|
| pending approval review blocks top candidate | `user_review` | Read docs/reviews/REV3-*.md; decide; record the decision and edit the state; run david validate and david check. |
| R `draft` | `define` | Write the statement, rationale, one criterion and a feature link in docs/requirements/R14-*.yaml; run david validate <file>. |
| R `approved`, no spec | `specify` | Write docs/specs/S4-*.md with requirements: [R14] and the contract body; run david validate <file>. |
| R and S `approved`, no block | `implement` | Implement S4; add tests; set criteria to passed with evidence only when checks pass; run david validate and david check. |
| R `in_progress`, a criterion `not_run` | `verify` | Run the checks for each not_run criterion; record evidence; run david validate and david check. |
| R `in_progress`, all criteria passed or waived | `close` | Set R14 state to done only when every criterion is passed or waived; run david check. |
| nothing eligible | `done` or `blocked` | All eligible items are done; review david status. / Resolve the listed pending reviews or dependency gaps. |

For a workspace with no features, `define` uses the flat step text `Write the statement, rationale and one criterion in docs/requirements/R14-*.yaml; run david validate <file>.` instead; the text in the table above stays byte-identical whenever any feature exists `[GD-44]`.

`status` prints counts by kind and state, computed progress per feature and per phase, pending reviews by severity, the next action and the validate/check problem counts `[READ: PRD section 9]`. `review` prints pending items by severity with recommendation and what each blocks `[READ: PRD section 8]`. `doctor` is read-only: workspace found, schema version, docs root, block state, unmanaged Markdown with the front matter each would need, duplicate IDs, git remote present `[READ: PRD section 10]`.

TTY rule for `init`: if stdin or stdout is not a terminal and `--yes` is absent, every write becomes a preview and the tool prints `preview: not a terminal; re-run with --yes after the owner's approval`; an agent running `init` therefore previews first `[READ: PRD section 12; refined in A11]`.

**Rejected.** Framework-provided help and error formatting: does not control exit codes or the `schema: 1` envelope. Free-form prose in action step text: PRD section 9 requires fixed text in the binary `[READ]`.

**Evidence.** Flag lists and verb list `[READ: PRD section 10]`; compact formats `[READ: reference golden files, format only]`; stdlib `flag` choice `[PROBED: A2]`. No command has been implemented, so byte-for-byte parity is `UNKNOWN` `[UNVERIFIED]`.

**Cost.** Every verb needs golden text and JSON tests, and the action table is public surface: changing a step text is a minor version change.
---

## A9. Cards contract

**Choice.** `--cards FILE|-` accepts one JSON object: `{"schema":1,"cards":[{"id":"c1","board":"board-a","title":"Reconnect","status":"running","body":"...\nproduct: F3 R21\n..."}]}`. Unknown top-level keys are rejected. A card *names* an item only through one header line in its body whose first token is `product:` followed by whitespace-separated IDs; the parser accepts `R<n>`, `R<n>.<m>`, `F<n>`, `S<n>`, `REV<n>`, `DOC<n>`, ignores other tokens, and refuses a second `product:` line. Card status is mapped to active/inactive by `active_card_statuses` in `.david/config.yaml`, a map from tracker status to the word `active` or `inactive` (`init` writes `in_progress: "active"` and `todo: "active"`); the mapping is configurable because trackers differ `[READ: PRD section 11 and D1]`. A config with no map treats a `running` status as active.

`sync` prints proposals only and writes nothing `[READ: PRD D2]`. Exact compact output, using synthetic data:

```
cards: 4 (3 cite an item)
R14  approved -> in_progress  c1 (running)
F8   planned  -> in_progress  c1
reconcile: 1 stored state newer than its card; 0 cards cite unknown items
sync: 2 proposals, 0 writes
```

`verified` is never proposed by any rule: a card can move an item to `in_progress` or `done`-candidate states only, and `check` remains the gate for `verified` `[READ: PRD requirements 8, 6]`. `next` and `check --diff` consume the same parsed card list.

**Rejected.** A built-in reader for one tracker as the core contract: PRD D1 rules a generic JSON input is the core and an adapter is optional later `[READ]`. Writing states from `sync`: D2 says no in 1.0 `[READ]`.

**Evidence.** PRD sections 7, 11, 19 and requirements 7–8 `[READ]`; reconcile-block shape follows the reference output `[READ: golden sync/lint formats, format only]`. No parser has been run: `UNKNOWN` `[UNVERIFIED]`.

**Cost.** The status-to-active map is user configuration that must be documented and versioned; a tracker change can silently alter proposals if the map is edited.

---

## A10. `new`, IDs and templates

**Choice.** `new <kind> <title>` writes exactly one file from an embedded template. Slug rule: lowercase, each run of non-alphanumerics becomes `-`, trim leading/trailing `-`, cut at 48 characters on a word boundary, `untitled` if empty `[DESIGN, copied from the reference emitter's rule; READ]`. Templates carry the suggested sections per kind; the config may name sections a kind must contain, reported by `check` as warnings `[READ: PRD requirement 27]`. Next-free-ID allocation: collect IDs from the working tree, `HEAD`, and every local branch (`git for-each-ref --format='%(refname:short)' refs/heads/`, then `git ls-tree -r --name-only <branch>` per branch), take `max(n)+1`; IDs are never reused, so a retired item still reserves its number `[READ: PRD section 6 rule 6 and risk table]`. A brief that names an exact ID is honoured only if that ID is free. Refusals: empty title, unknown kind, ID already present in any scanned source, target path exists, slug resolves outside `docs_root`, or a required section missing from the config. Atomic creation: write to a temporary file in the target directory, `fsync`, then `rename` with no-clobber semantics; a failed create leaves no file. Similar-ID collisions on two branches are caught by `check`'s `duplicate_id`, not by git add/add unless slugs also match `[READ: earlier design's ID-correction note, format/rule only]`.

**Rejected.** A central counter file: PRD forbids a registry or central state file `[READ: PRD section 5]`. Allocating from the working tree alone: two branches can pick the same ID `[READ: PRD risk table]`.

**Evidence.** PRD section 10 `new`, requirement 9 and section 13 requirement 27 `[READ]`; the slug rule and the per-branch scan rationale `[READ: reference design sections 6.1 and emitter]`; per-branch `ls-tree` timing from that source is not reproduced here, so the cost is `UNKNOWN` `[UNVERIFIED]`.

**Cost.** One `git ls-tree` per local branch on every `new`; large numbers of branches make this slower, and the number was not measured.

---

## A11. `init`, the managed AGENTS.md block and guides

**Choice.** `init` creates `.david/config.yaml`, `.david/schema/*.json`, `.david/guides/*.md`, the docs skeleton and one managed block in the repository's `AGENTS.md`. It is idempotent and never moves or overwrites a file outside the managed block `[READ: PRD section 10, requirement 11]`. Marker format (prefix renamed for this project):

```
<!-- david:begin template=1 sha256=<16 lowercase hex> -->
...managed text...
<!-- david:end -->
```

`sha256` is the first 16 hex characters of SHA-256 over the inner text normalised to LF with exactly one final newline `[READ: same rule in the reference planner]`. States: `absent`, `ok`, `edited` (hash differs from the marker), `outdated` (hash matches an older template number), `damaged` (not exactly one begin and one end, or end before begin). Marker lines inside fenced code blocks are ignored. Byte budget: **4,000 characters** for the block `[DESIGN; the PRD's starting point, section 12]`; the reference block was 3,457 characters `[READ]`.

Port the reference case set into a Go table (the source describes it as 21 cases; the labelled subcases are listed here, so the exact count is `UNVERIFIED`) `[READ]`: absent; second run idempotent (bytes equal, mtime untouched); existing file without markers (with and without a trailing newline); refresh with an older template while text outside markers stays byte-identical; hand-edited block refused with the file untouched; hand-edited block with `--force-agents-md` refreshed; three damaged variants (begin only, two blocks, end before begin); marker text quoted inside a code fence ignored; CRLF plus BOM preserved; symlink inside the repository written through; symlink to an outside file refused; dangling symlink refused; read-only file (0444) refused; `--dry-run` on an existing file and on an absent file writes nothing; `AGENTS.override.md` presence produces a note; lower-case `agents.md` edited in place without creating a second file; four `check` states; rendered block size.

Behaviour for every situation: `created` when `AGENTS.md` is absent; `appended` when there are no markers (every byte above stays identical); `unchanged` when the block is current (mtime untouched); `refused-edited` and `refused-damaged` with a diff and no write; `refreshed` for an intact outdated block; `refused-symlink`; `refused-readonly`; `--no-agents-md` skips the whole step. Writes go through a temporary file, mode preserved, then an atomic rename. If stdin or stdout is not a terminal and `--yes` is absent, `init` previews all writes and writes nothing; an agent running `init` therefore previews first `[READ: PRD section 12; mechanism adapted from the reference design]`. Guides `items.md`, `reviews.md` and `workflow.md` are embedded, version-stamped and written only when absent; `check` reports `guide_outdated` against their hash `[READ: PRD requirement 26]`. Drift is an existing guide whose body differs — an ABSENT guide is not drift, because a workspace created before the guides shipped cannot be told apart from one where a guide was deleted, and warning about files the user never had is noise on every pre-1.0 repository. Telling those two cases apart needs a workspace-level adoption marker; until there is one, a deleted guide is a `doctor`/repair question, not a `check` failure. `check` reports `agents_block_missing` (warning, also when the file is absent), `agents_block_outdated` (warning), `agents_block_edited` (error, with a diff) and `agents_block_damaged` (error) `[READ]`.

**Rejected.** Rewriting the whole `AGENTS.md` from a template: it would destroy repository-local instructions `[READ: PRD section 12 says only text between markers is touched]`. Hashing the whole file instead of the inner text: any edit outside the markers would be misreported as an edited block `[DESIGN]`.

**Evidence.** PRD sections 10 and 12, requirements 11, 12, 26 `[READ]`; marker algorithm, size and case labels `[READ: reference planner and test source]`. The Go port has not been run, so its behaviour on the 21-ish cases is `UNKNOWN` `[UNVERIFIED]`. The reference prototype ran those cases in Python; that result is reported here as READ, not PROBED, because it was not reproduced in this task.

**Cost.** The planner is the most delicate pure component: line endings, BOM, symlinks and code fences all need tests. Keeping the block under 4,000 characters constrains new recipes.
---

## A12. Testing

**Choice.** Table-driven unit tests for every pure package; golden-file tests for the text and JSON output of every command (separate golden directory per command); CLI tests with `github.com/rogpeppe/go-internal/testscript`, using script files under `testdata/script/`; one stdlib `os/exec` test that asserts no command opens a network socket, starts a daemon, opens a database or writes outside the workspace; `go test -fuzz=FuzzLoad` for `internal/yamlio`; `-race` in the standard gate set. Seeded workspaces: one fixture set with five ambiguities for the "ask instead of assume" measure, one with a pending high-severity review blocking a `must` requirement, one with unmet `needs`, and one generated 800-item workspace. A new test is proven discriminating by breaking the code under test, observing red, then restoring `[READ: CONTRIBUTING.md lines 71 and 71-72; PRD section 15]`.

**Rejected.** Stdlib `os/exec` for every CLI case: it needs hand-written fixture setup and teardown for each invocation. `testscript` is maintained: v1.16.0 dated **2026-07-01** `[READ: proxy.golang.org @latest]`. Keeping `testscript` out of the module in favour of a bespoke harness: more test code to maintain `[UNVERIFIED, design judgement]`.

**Evidence.** Release dates `[READ]`; gate commands `[READ: CONTRIBUTING.md lines 50–61]`; the 800-item generator and load timing `[PROBED: A13]`. No test suite exists yet: `UNKNOWN` `[UNVERIFIED]`.

**Cost.** A test-only dependency and golden files that must be updated deliberately whenever public output changes; the no-side-effects test needs care not to flag the card file the user explicitly passes.

---

## A13. Performance and robustness

**Choice.** One process loads and validates a workspace; no daemon or cache is trusted. The working-tree loader reads files under `docs_root` only; `--rev` reads through git. Path safety: `docs_root` and every stored path must be repo-relative with no `..` segment and no leading `/`; symlinked item files are refused; file size is capped at 1 MiB and front matter at 64 KiB; NUL bytes and non-UTF-8 bytes are rejected; a BOM is stripped; CRLF is preserved in bodies. Writes (`new`, `init`) go through a same-directory temporary file, mode preservation, `fsync` and atomic rename; no command opens a file outside the workspace except a card file supplied on the command line `[READ: PRD requirement 14]`. No network call exists anywhere in the binary `[DESIGN]`.

**Rejected.** Trusting a derived cache for display verbs: it becomes a second source of truth `[READ: earlier design's stated cost, format/rule only]`. Following symlinks for item files: a link could escape the workspace `[DESIGN]`.

**Evidence.** 800 synthetic items generated in scratch and loaded plus validated in one Go process with the chosen library, three warm runs `[PROBED]`:

```
files=800 loaded=800 problems=0 elapsed_ms=101.904
files=800 loaded=800 problems=0 elapsed_ms=67.188
files=800 loaded=800 problems=0 elapsed_ms=48.554
```

The same tree read as 800 git blobs `[PROBED: A6]`; file creation of the 800 files took 0.122 s `[PROBED]`. These numbers are machine-specific and were taken with `GOMAXPROCS=2`, `-p 1` and a warm file cache; performance on another machine is `UNVERIFIED`. Cold-cache timing is `UNKNOWN`.

**Cost.** Strict caps can reject a legitimately large document; the limit is a design choice and may need an escape hatch after release. Refusing symlinks costs workflows that link shared documents.

---

## A14. Release and install

**Choice.** `go install github.com/algoboy-kevin/go-david/cmd/david@latest` works from a single module with no private dependencies `[READ: PRD section 10]`. Version comes from `debug.ReadBuildInfo` (`vcs.revision`, `vcs.modified`); a `-ldflags -X` fallback supplies a version for builds without VCS metadata `[DESIGN]`. GoReleaser v2 is the release path: `.goreleaser.yaml` owns the four targets (`CGO_ENABLED=0`, `-ldflags "-s -w" -X main.linkerVersion={{.Version}}`), the archives and `checksums.txt`, and `scripts/release.sh` is a thin wrapper that resolves and execs it (refusing with a fix line when it is absent) so the build settings exist in exactly one place. Shell completion is generated by `david completion <shell>` (A2) and needs no framework.

**Rejected.** A hand-rolled cross-compile loop in `release.sh` (the original choice, reversed by the owner ruling: "always use a framework if possible" — the same ruling that adopted cobra in A2). Writing `GOOS`/`GOARCH` pairs by hand re-implements archiving, checksums and version stamping in shell, and the shell copy is the one nobody tests. Reconsidered and adopted 2026-11-30 with GoReleaser v2.20.3 `[PROBED: goreleaser check + release --snapshot --clean produced darwin_amd64, darwin_arm64, linux_amd64, linux_arm64, four archives and checksums.txt]`.

**Evidence.** Cross-compiles of the scratch hello binary, `CGO_ENABLED=0`, `-ldflags="-s -w"` `[PROBED]`:

```
 1790160  cross-darwin-amd64
 1742306  cross-darwin-arm64
 1675426  cross-linux-amd64
 1638562  cross-linux-arm64
```

`file` reported the two Linux binaries as `statically linked` ELF and the two macOS binaries as Mach-O arm64 and x86_64 `[PROBED]`. The release script itself has not been run against the real module: `UNKNOWN` `[UNVERIFIED]`.

**Cost.** A hand-written script must be kept in step with the version stamping and checksum layout; no automatic changelog. Continuous integration, branch protection and release automation were originally listed as deferred tasks in `tasks.json`; release automation is now designed below.

**Release automation (GD-34).** Releases are **tag-driven**: pushing a `v*` tag runs `.github/workflows/release.yml`, which checks the config (`goreleaser check`) and then runs `goreleaser release --clean` through `goreleaser/goreleaser-action@v6`, attaching the four archives and `checksums.txt` to the GitHub release. No long-lived secret is required — only the ephemeral `GITHUB_TOKEN` with `contents: write`, granted to that workflow alone (`gates.yml` keeps `contents: read`). A `workflow_dispatch` run builds the same targets in `--snapshot --clean` mode and uploads the archives plus checksums as a run artifact, so the pipeline can be proven without cutting a tag. **Signing, notarisation, a Homebrew tap and package-manager publishing remain out of scope for 1.0.**

---

## Task decomposition and requirement coverage

`tasks.json` is one JSON array of 34 tasks in dependency order. Task 1 is the bootstrap; every other code task depends on it. Write roots are exclusive unless a dependency path exists between the two tasks. S and C requirements are in their own tasks, marked `optional: true`; M requirements are in non-optional tasks. D8's narrow `set` verb is task GD-29, `optional: true`, so the owner can cut it. CI, branch protection and release automation are GD-32–GD-34, `deferred: true`.

| Req | Task(s) | Req | Task(s) | Req | Task(s) |
|---|---|---|---|---|---|
| 1 | GD-6 | 11 | GD-19, GD-20 | 21 | GD-17 |
| 2 | GD-3 | 12 | GD-20 | 22 | GD-16 |
| 3 | GD-5 | 13 | GD-4 | 23 | GD-18 |
| 4 | GD-11, GD-12 | 14 | GD-6, GD-26 | 24 | GD-23 |
| 5 | GD-2, GD-12 | 15 | GD-27 | 25 | GD-14 |
| 6 | GD-13 | 16 | GD-31 | 26 | GD-21 |
| 7 | GD-14 | 17 | GD-5 | 27 | GD-22 |
| 8 | GD-24 | 18 | GD-15 | 28 | GD-28 |
| 9 | GD-22 | 19 | GD-15 | 29 | GD-10 |
| 10 | GD-25, GD-30 | 20 | GD-16 | 30 | GD-17 |

Deviations from the requirements or repository documents (proposals only; no repository file was edited):

1. PRD section 10 calls the config directory a proposed name; this design confirms `.david/` as ruled in D3.
2. PRD D5 leaves aliases to the design; this design keeps `lint` and `verify` as cobra aliases of `check`, documents `doc read REF` as `show REF --body`, and leaves `scan-prd` unshipped until the PRD scan exists (A8).
3. The PRD's 4,000-character block budget is kept; the reference prototype's block was smaller, so a new recipe may fit only if another is shortened.
4. GoReleaser's documentation site could not be read under the network allowance; the choice to defer it is therefore based on the GitHub repository only.

**Not proven.** That this design compiles (no product code exists); that any library choice survives a real full build; that the task sizes are right; that performance holds on another machine or with a cold cache; that the Go port of the block cases reproduces the prototype's results; that the shipped schemas are valid Draft 2020-12; that byte-for-byte parity with the reference formats can be achieved.


---

## Review corrections (binding)

These corrections were made after an independent review and override the sections above where they differ.

1. **Field name is `state`, not `status`.** PRD section 7 stores a `state` in every item. Everywhere this document writes `status`, `Status`, `StatusReason` or `status_reason` as an item field (A5, A7, A4's probe output), read `state`, `State`, `StateReason` and `state_reason`. Card statuses (A9) keep the name `status` because they belong to the tracker. The A4 probe output is quoted as run and still shows the earlier spelling.
2. **Flags after positionals.** Go's standard `flag` stops parsing at the first positional argument, so `david show R14 --body` would silently treat `--body` as an argument `[PROBED: a scratch FlagSet printed body=false args=["R14" "--body"]]`. A2 therefore includes a small argument splitter that lets flags appear before or after positionals; it is part of the bootstrap task and has its own test.
3. **Go support policy.** The module declares `go 1.26`, so the minimum supported toolchain is Go 1.26. The "preceding minor" wording in A1 is dropped.
4. **Reading a revision (A6).** Enumerate with `git ls-tree -r <rev>` (it lists blob SHAs) and feed the SHAs to one `git cat-file --batch`. Re-measured on the same 800-file repository `[PROBED]`: by SHA 185 ms, by `<rev>:<path>` 403 ms (single runs, warm, machine-specific).
5. **`testscript` version.** The latest release is v1.16.0 (2026-07-01) `[READ: proxy.golang.org]`; the A12 dates are superseded.
6. **Optional tasks.** The output-contract harness does not depend on optional verb tasks; each optional verb adds its own golden case when it lands. State gates, review gates and approval gates are wired into `check` by their own tasks, in dependency order.
7. **Check codes outside the PRD.** `unnamed_change`, `criterion_edited_to_pass`, `card_without_ref` and `completed_without_review` come from the earlier design, not from the PRD. Ruled: they ship in 1.0 as **warnings**, never errors, because the PRD only asks `check` to flag them (requirement 7) and a warning does not fail CI. `criterion_edited_to_pass` reports a criterion that became `passed` in the diff with no evidence line added in the same diff.
