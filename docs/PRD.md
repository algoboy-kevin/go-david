# PRD: david v1.0.0

Draft for owner review, 2026-11-30. Target release: v1.0.0, the first release. Repository: `go-david`; binary: `david`.

## 1. Summary {#summary}

`david` is a standalone, installable command-line tool that manages a project's product knowledge (requirements, acceptance criteria, features, specs and supporting documents) as plain files inside the repository. Each item is one file in a strict, validated format. Its state lives in the item's own YAML. Free prose is allowed in exactly two places: an item's `summary` and its Markdown body.

The CLI is the core. Everything else (a desktop page, an agent tool, a hook) calls the CLI. It is a single static binary: no runtime, no database, no daemon.

## 2. Problem {#problem}

- **Agents read repositories; they do not query a store.** Product knowledge kept in a database, a tracker or a chat is not found by an agent that is not told where to look. In a four-run internal pilot an agent found a database-backed store without a hint in 2 of 4 runs and with a hint in 4 of 4.
- **Free-form specs cannot be checked.** Prose requirements drift: a feature is "done" in one file and "planned" in another, and nothing says which is true.
- **Authoring through a tool is slow and one-writer.** A CLI that writes every change makes parallel workers queue behind one store and makes a bulk adoption a long script. One file per item gives every worker its own write boundary and every change its own diff.
- **Status typed by hand disagrees with evidence.** A state is only worth trusting if the tool can check it against criteria, evidence and the work actually under way.

## 3. Users {#users}

| Role | Needs |
|---|---|
| Product owner (human) | Write and rule on requirements; see what is done, blocked and next; review changes as a diff. |
| Coding agent / subagent | Find what to build and how it is verified by reading files; know which files it may edit; get exact errors when a file is wrong. |
| Reviewer (human or agent) | Trace a change from commit to requirement to evidence, on the branch under review. |
| Tool builder | A stable `--json` surface to build a UI, a hook or an agent tool on. |

## 4. Goals {#goals}

1. The repository is the single source of truth: tracked files plus one small config directory. No database, no export or import step.
2. A subagent finds the product documents by reading the repository; the CLI is a shortcut, never a requirement.
3. One item, one file: one write boundary, one diff, one `git log`.
4. **A strict format.** Every field except `summary` and the body is typed, enumerated or length-limited; unknown fields are errors. The state of every item is a strict enumerated field in that item's own YAML.
5. `david check` verifies the states against the evidence: a state that the criteria, links or evidence do not support is reported with the file, the field and the fix.
6. A single installable binary with a compact, stable interface: one-line output by default, `--json` on every read verb, exit codes that mean something.
7. Every integration (UI, agent tool, editor, CI) goes through the CLI; there is no second code path that reads or writes the files.

## 5. Non-goals {#non-goals}

- Not a task tracker. Execution (cards, tickets) lives elsewhere; `david` reads a card list to compare it with states.
- Not a spec framework or a slash-command workflow. It manages files in a fixed model; it does not drive an agent.
- No database, no daemon, no hosting, no accounts. Git is the sharing layer.
- No write verbs beyond scaffolding a new item (`david new`, section 8). Editing an existing item is editing its file.
- Not a wiki: long reference material is a supporting document, and a document never holds status.
- No cross-repository references in 1.0.
- No language server or editor extension in 1.0. JSON Schemas ship so an editor with a YAML extension validates the files without `david`.

## 6. The model {#model}

A **workspace** is a repository with a `.david/` directory (proposed name; the design confirms it). `david` finds it by walking up from the current directory, as git finds `.git`.

| Kind | ID | File | Holds |
|---|---|---|---|
| Requirement | `R14` | `requirements/R14-<slug>.yaml` | one testable statement, priority, phase, state, links, and its acceptance criteria |
| Acceptance criterion | `R14.1` | nested in its requirement's file | one pass/fail check: text, state, evidence |
| Feature | `F8` | `features/F8-<slug>.md` | a capability and its boundary; dependencies; code paths |
| Spec | `S4` | `specs/S4-<slug>.md` | the contract something is built against |
| Document | `DOC5` | `supporting/DOC5-<slug>.md` | context, design, runbook, report, release notes |
| PRD | | `PRD.md` | the product requirements (a document of kind `prd`) |

Rules:

1. **One item, one file.** The filename is `<ID>-<slug>.<ext>`; the file repeats `id:` and the two must agree. The slug is cosmetic.
2. **Criteria live in the requirement's file** and are numbered `R14.1`, `R14.2`. There is never a file per criterion.
3. **Strict part, loose part.** An item file has a strict YAML part (the front-matter for Markdown items, the whole file for requirements) and, for Markdown items, a free body. Free prose is allowed only in `summary` and the body; every other field is validated by a JSON Schema shipped with `david`.
4. **States are stored in the file** as a strict enumeration (section 7).
5. **Links are fields written on the child** (a requirement names its features and specs, a spec names its requirements, a feature names what it needs). Reverse links are derived by `david`; there is no link table.
6. IDs are never reused or renumbered; a retired item stays, with a retired state.
7. Links between documents are relative paths, so they resolve in git, in a browser and in any viewer.
8. The docs root is configurable (default `docs`).

## 7. States {#states}

Every item carries a `state` in its own YAML. The enumerations are fixed per kind; the exact transition rules and gates are specified in the design, starting from these:

| Kind | States | Notes |
|---|---|---|
| Requirement | `draft`, `approved`, `in_progress`, `done`, `dropped` | `approved` needs a rationale and a linked feature; `in_progress` needs a spec and a criterion; `done` needs every criterion `passed` or `waived`; `dropped` needs a reason |
| Criterion | `not_run`, `passed`, `failed`, `waived` | `passed` and `waived` need evidence |
| Feature | `planned`, `in_progress`, `shipped`, `cut` | `shipped` needs every linked requirement `done`; `cut` needs a reason |
| Spec | `draft`, `approved`, `implemented`, `verified`, `superseded` | `approved` needs a linked requirement; `verified` needs its linked criteria to pass; `superseded` names its replacement |
| Document | `current`, `superseded` | a document never holds status of other items |

- **`david check` is the gate.** It reports any state the rest of the workspace does not support (for example a requirement `done` with a criterion `not_run`) with file, field and fix. `david` never silently rewrites a state.
- **Evidence.** A criterion is `passed` only with evidence in a fixed form, `"<quoted line>" -- <path>:<line>`, which `check` resolves in the file at a given git revision (`--rev`). An evidence level (`none`, `unit`, `integration`, `staging`, `production`) records how strong the proof is. A finished card is evidence, not proof; nothing reaches `verified` except through criteria with evidence.
- **Work under way.** `in_progress` is meant to hold only while work on the item is active. `david sync` compares the stored states with the cards it is given and reports mismatches (a card running on an item still `approved`; an item `in_progress` with no active card) as proposals. In 1.0 `sync` prints proposals and writes nothing (open decision D2).
- **Branch-aware.** Because states are files in git, "done on `main`" and "done on `development`" are different, answerable questions: `david check --rev main`.

## 8. Command line {#cli}

| Command | What it does | Writes |
|---|---|---|
| `david init` | Create `.david/` (config, schemas), the docs skeleton and the managed `AGENTS.md` block (section 10). Idempotent; refuses to overwrite items; `--dry-run` previews; `--no-agents-md` skips the block | config, skeleton, the block |
| `david new <R\|F\|S\|DOC> <title>` | Scaffold one new item from a template with the next free ID, in its initial state. The only verb that creates an item; every other edit is an edit to the file | one new file |
| `david validate [paths]` | Per file, no cross-file knowledge: parses, schema, enums, ID equals filename, nested criteria shape. Fast enough for an editor, a hook or an agent loop | nothing |
| `david check [--rev R] [--diff BASE]` | Whole workspace: references resolve, duplicate IDs, cycles, state gates, evidence resolves at the revision, thin summaries, orphans, the `AGENTS.md` block. `--diff BASE` lists item files changed since BASE and the cards that name them | nothing |
| `david sync [--cards FILE\|-]` | Compare stored states with the cards given; print what each card implies, proposed state moves and a reconcile block | nothing (D2) |
| `david list [KIND]`, `show REF`, `trace REF`, `next`, `graph` | Display: one line per item by default, detail on request; `list --phase vX`, `show --body --section H`, `graph --critical`, `list --next-id` | nothing |
| `david version`, `david completion` | | nothing |

- Every read verb takes `--json`. Output shapes are part of the public surface (section 12).
- `validate` and `check` exit non-zero on any error and name the file, the field and the fix.
- Capabilities of the earlier plugin implementation that help a product manager understand the situation (list, show, trace, next, graph, lint, evidence verification, PRD reference scan, sync reconcile) all remain; whether `lint`, `verify` and `scan-prd` stay as aliases or become options of `check` is a design decision.
- Install: `go install github.com/algoboy-kevin/go-david/cmd/david@latest` and release binaries for macOS and Linux (arm64 and amd64), so `david --help`, `david list`, `david init` work directly in a shell. A package-manager tap is open (D6).

## 9. Cards and other integrations {#cards}

- **Cards in.** `david` does not know any tracker. `david sync` and `check` accept a list of cards as JSON (`--cards FILE` or stdin): for each card an id, a board, a title, a status and a body. A card cites items with one header line in its body, `product: F3 R21`. Which card statuses count as active is configuration. A built-in reader for one specific tracker may exist as an optional adapter later (open decision D1).
- **Hermes plugin (UI only).** A plugin for the Hermes agent shows the workspace in a desktop page. It contains no product logic: it calls `david ... --json` for every read, and its create action calls `david new`. It lives in its own repository. Agent tools are thin wrappers over the same commands.
- **Any other consumer** (an editor task, a CI step, a pre-commit hook) uses the same CLI and the same `--json` shapes.

## 10. The managed AGENTS.md block {#agents}

`david init` writes one fixed block into the repository's `AGENTS.md`, between version-stamped markers, from a template compiled into the binary. A subagent that has only the repository and no other briefing can navigate the docs from that block alone.

- **Content.** Where the product files live (read the config first); the entity map and the filename and ID rules, including `R14.1`; file-only recipes (`ls`, `grep`, `cat`) for: what a requirement says, what verifies it, what depends on a feature, what is in a release; shortcuts with the CLI second and optional; what the agent may edit (default: no product file unless its card names the file); how to edit one correctly, with a minimal valid example per file type and `david validate` afterwards; which values it must never write; the evidence rule for `passed`; never create plan, progress or report files; when docs and code disagree, report, do not fix.
- **Size.** A numeric budget set in the design (starting point: no more than 4,000 characters).
- **Behaviour.** `init` creates `AGENTS.md` if absent; otherwise it inserts or refreshes only the text between the markers and never touches anything outside them. A hand-edited, damaged or read-only block is refused with a clear message; `--dry-run` previews; `--no-agents-md` skips. `check` reports a missing, outdated or edited block against the template hash.
- **Approval.** The person running `init` approves the write. When an agent runs it, it shows the dry run and waits for the owner's go.
- **Limit, stated plainly.** Not every agent loads `AGENTS.md` by itself; some delegated agents start without project instructions. The block is the floor for those that do. A one-line pointer in the agent's own instructions and the strict, self-describing file layout cover the rest, and `validate` and `check` give exact errors to an agent that has read nothing.

## 11. Requirements {#requirements}

Named here as pending requirement work; they become requirement files in the format above once the design is approved (this repository then holds its own product model).

1. When a command runs inside a repository, `david` shall find the workspace from the nearest ancestor holding `.david/` and shall create one only through `init`.
2. `david` shall read each item from exactly one file whose name starts with its ID.
3. When `validate` runs, `david` shall report every file that fails its schema with path, field and fix, and exit non-zero.
4. When `check` runs, `david` shall report unresolved references, duplicate IDs, dependency cycles and state-gate violations.
5. `david` shall store each item's state in that item's own YAML as a strict enumeration and shall never rewrite a state silently.
6. When `check --rev R` runs, `david` shall resolve each passed criterion's evidence quote in the file at revision R.
7. When `check --diff BASE` runs, `david` shall list item files changed since BASE and the cards that name them, and flag any that no card names.
8. When `sync` runs with a card list, `david` shall report each card's implied state for the items it cites and every mismatch with the stored state, and shall never propose `verified`.
9. When `new` runs, `david` shall write one file from the template with the next free ID in its initial state and shall refuse to overwrite.
10. Every read verb shall support `--json` with a documented, versioned shape.
11. `init` shall be idempotent, shall refuse to overwrite items, and shall write or refresh the `AGENTS.md` block between its markers without altering any text outside them.
12. `check` shall report an `AGENTS.md` block that is missing, outdated or differs from the template.
13. `david` shall ship one JSON Schema per file type, usable by a YAML-aware editor without `david`.
14. `david` shall run without a network, a database or a daemon, and shall open no file outside the workspace except a card file it is given.
15. The release shall provide binaries for macOS and Linux on arm64 and amd64, and `go install` shall work.
16. A fresh agent session given only the repository shall find the right requirement file without a hint (measured, section 13).
17. When the item files are edited by hand, `validate` shall accept any valid edit and reject an invalid one with an error that names the fix.

## 12. Compatibility {#compat}

- **Semver from 1.0.0.** The public surface is: the file formats and schemas, the verbs and their exit codes, the `--json` shapes, and the `AGENTS.md` markers. Adding an optional field or a check code is minor; removing or renaming anything, or changing an exit code, is major.
- **`schema_version`** in the workspace config is an integer; `david` refuses a workspace it is too old for and says which version to install.
- A workspace never needs `david` to be read: it is YAML and Markdown.

## 13. Success measures {#success}

- **Unhinted discovery.** Fresh agent sessions given only the repository and a task: the share that read the right requirement file before editing. Baseline in the internal pilot: 2 of 4. Target: 4 of 4, measured before the release.
- **Unbriefed navigation.** Fresh sessions with only the repository and the `AGENTS.md` block answer five fixed questions from files (what a named requirement says, what verifies it, what depends on a named feature, what is in a named release, which files may I edit for this card). Answer keys are written before the run.
- **One decision, one file.** Changing one item's state or evidence changes one file in `git diff`.
- **Speed.** `validate` and `check` wall-clock on a workspace of about 800 items is recorded at the release. No target is promised before it is measured.
- **No moving parts.** A test asserts that no command opens a database, starts a daemon or writes outside the workspace.
- **Strictness.** A corpus of invalid files (wrong enum, unknown field, bad ID, nested-criteria mistakes, YAML 1.1 traps such as an unquoted `no`) is rejected by `validate` with a fix in every message.

## 14. Risks {#risks}

| Risk | Mitigation |
|---|---|
| Stored states rot: hand-written state disagrees with the work | `check` gates every state against criteria, links and evidence; `sync` compares with live cards; a pre-commit hook and a close gate run both |
| No write-time guard: a bad edit is found at `validate`, not at the keystroke | Fast `validate`, exact messages, editor schemas, the `AGENTS.md` block with minimal valid examples |
| Agents write malformed YAML | Schemas, examples in the block, errors that name the fix |
| Parallel workers pick the same new ID on two branches | `new` allocates the next free ID across local branches; `check` reports duplicate IDs; criteria IDs are scoped to their requirement |
| Product text enters git and is published with the repository | `init` prints the remote's visibility; a content scan is recommended before any public push |
| An agent never loads the `AGENTS.md` block | The block is the floor, not the only channel (section 10); the file layout and `validate` work without it |
| Large bodies are read whole by agents | `show --body --section` slices a body by heading; a `large_body` check threshold is set after measuring |
| Drift between the schemas shipped to editors and the binary | Schemas are embedded in the binary and written by `init`; `check` warns when the workspace copy is older |

## 15. Prior art {#prior-art}

Read from project pages and READMEs, not code-reviewed. Spec-driven tools keep specs as files in the repository and review them in pull requests; `david` borrows ideas, not workflows.

| Idea | From | Used here |
|---|---|---|
| Specs reviewed as files in the PR | [github/spec-kit](https://github.com/github/spec-kit), [Fission-AI/OpenSpec](https://github.com/Fission-AI/OpenSpec), [bmad-code-org/BMAD-METHOD](https://github.com/bmad-code-org/BMAD-METHOD) | the whole model |
| Report requirements without code or tests, code without requirements | [Spreizu/wingman-spec](https://github.com/Spreizu/wingman-spec) (`drift`, `@spec` anchors) | `check --diff`, code paths on features |
| A criterion with a runnable check; evidence that goes stale | [shenli/codex-spec](https://github.com/shenli/codex-spec) | evidence resolved at a revision |
| Coverage proof: every requirement assigned | [liminal-ai/liminal-spec](https://github.com/liminal-ai/liminal-spec) | `check` coverage rules |

Not adopted: slash-command workflows, change-folder deltas, role personas.

## 16. Delivery slices {#slices}

| Slice | Contents |
|---|---|
| A | Loader, schemas, `validate`, display verbs, `--json` |
| B | `check`: state gates, evidence at a revision, `--diff` |
| C | `sync` with the cards contract |
| D | `init`, `new`, the `AGENTS.md` block |
| E | Release: binaries, install path, completion, versioning |
| F | The Hermes plugin (UI only) in its own repository, against the stable `--json` surface |

The technical design (module plan, libraries, exact schemas, test and parity strategy, build cards) is a separate document that precedes slice A.

## 17. Open decisions {#open}

Ruled by the owner (2026-11-30): the CLI is the core and everything calls it; the binary is `david` and installs on the path; every capability of the earlier plugin that helps a product manager stays; creation is scaffold-only (`david new`) and every other edit is a file edit; criteria are nested in the requirement's file; states are stored per item in strict YAML and only `summary` and the body are free; `init` provides the `AGENTS.md` block; the plugin is UI only.

| # | Decision | PM default |
|---|---|---|
| D1 | How cards reach `david` | A generic JSON cards input is the core contract; a built-in reader for one tracker is an optional adapter later |
| D2 | May `sync` write a state field | No in 1.0: proposals only |
| D3 | Name of the config directory | `.david/` |
| D4 | Migration from the earlier database-backed plugin | Out of the public core: a one-time converter in the plugin's repository emits files in this format, validated by `david validate` and `check` |
| D5 | `lint`, `verify`, `scan-prd`, `doc read` as aliases | Kept as thin aliases through 1.x, decided in the design |
| D6 | Distribution beyond `go install` and release binaries | A package-manager tap after the first release |
| D7 | License | MIT |

## 18. Provenance {#provenance}

Written 2026-11-30 from the owner's design direction and from the requirements of an earlier plugin implementation (database-backed, v0.1). Prior art was read from public project pages. Not yet reviewed by a second reader.
