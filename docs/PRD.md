---
id: DOC1
title: "david - product requirements"
kind: prd
state: current
summary: "Why david exists, the item model, states, the CLI surface, the workflow loop and the success measures"
links: []
body: ""
---

# PRD: david v1.0.0

Draft for owner review, 2026-11-30 (revision 2: adds the review queue, `next` actions, `doctor`, `status` and approval gates). Target release: v1.0.0, the first release. Repository: `go-david`; binary: `david`.

## 1. Summary {#summary}

`david` is a standalone, installable command-line tool that manages a project's product knowledge (requirements, acceptance criteria, features, specs, review items and supporting documents) as plain files inside the repository. Each item is one file in a strict, validated format, and its state lives in the item's own YAML. Free prose is allowed in exactly two places: an item's `summary` and its Markdown body.

It also gives an agent-driven workflow its three missing pieces: **where the project is** (states, evidence, `status`), **what to do next** (`next`, which respects dependencies and open decisions) and **where a human must decide** (review items, which are files, so decisions survive a change of session).

The CLI is the core. Everything else (a desktop page, an agent tool, a hook, CI) calls the CLI. It is a single static binary: no runtime, no database, no daemon, no network, and no language model.

## 2. Problem {#problem}

- **Agents read repositories; they do not query a store.** Product knowledge kept in a database, a tracker or a chat is not found by an agent that is not told where to look. In a four-run internal pilot an agent found a database-backed store without a hint in 2 of 4 runs and with a hint in 4 of 4.
- **Free-form specs cannot be checked.** Prose requirements drift: a feature is "done" in one file and "planned" in another, and nothing says which is true.
- **Decisions get lost between sessions.** A question the agent raised, an assumption it made or a ruling the owner gave lives in a chat or a card comment, and the next session starts without it. Agents also tend to assume rather than ask.
- **Agents do not know what to do next.** Re-reading the whole project each session is slow and inconsistent, and nothing stops an agent from starting work that depends on an undecided question.
- **Authoring through a tool is slow and one-writer.** A CLI that writes every change makes parallel workers queue behind one store. One file per item gives every worker its own write boundary and every change its own diff.
- **Status typed by hand disagrees with evidence.** A state is only worth trusting if the tool can check it against criteria, evidence and the work actually under way.

## 3. Users {#users}

| Role | Needs |
|---|---|
| Product owner (human) | Write and rule on requirements; see on one screen what is done, blocked, pending a decision and next; review changes as a diff. |
| Coding agent / subagent | Find what to build and how it is verified by reading files; know which files it may edit; know what to do next and when to stop and ask; get exact errors when a file is wrong. |
| Reviewer (human or agent) | Trace a change from commit to requirement to evidence, on the branch under review. |
| Tool builder | A stable `--json` surface to build a UI, a hook or an agent tool on. |

## 4. Goals {#goals}

1. The repository is the single source of truth: tracked files plus one small config directory. No database, no export or import step.
2. A subagent finds the product documents by reading the repository; the CLI is a shortcut, never a requirement.
3. One item, one file: one write boundary, one diff, one `git log`.
4. **A strict format.** Every field except `summary` and the body is typed, enumerated or length-limited; unknown fields are errors. The state of every item is a strict enumerated field in that item's own YAML.
5. `david check` verifies the states against the evidence: a state that the criteria, links or evidence do not support is reported with the file, the field and the fix.
6. **A human gate that survives sessions.** A decision, question, assumption, scope change, conflict or risk that needs a person is a review item: a file with options, a recommendation and a state. Work that depends on an undecided item is held back by `next` and flagged by `check`.
7. A single installable binary with a compact, stable interface: one-line output by default, `--json` on every read verb, exit codes that mean something.
8. Every integration (UI, agent tool, editor, CI) goes through the CLI; there is no second code path that reads or writes the files.
9. Deterministic only: every check is a rule the tool can run offline in CI. Semantic review (does this spec contradict that requirement) is the agent's job and its findings become review items.

## 5. Non-goals {#non-goals}

- Not a task tracker. Execution (cards, tickets, tasks) lives elsewhere; `david` reads a card list to compare it with states. There is no task kind.
- Not a spec framework or a slash-command workflow. It manages files in a fixed model and tells an agent the next step; it does not run an agent and calls no language model.
- No database, no daemon, no hosting, no accounts, no network. Git is the sharing layer.
- No hand-kept registry or central state file: the directory is the registry, and each item holds its own state.
- Not a wiki: long reference material is a supporting document, and a document never holds status.
- No cross-repository references in 1.0.
- No language server or editor extension in 1.0. JSON Schemas ship so an editor with a YAML extension validates the files without `david`.
- It cannot prove who edited a file. Approval of a review item is a recorded state, protected by git review, not by identity checks (section 8).

## 6. The model {#model}

A **workspace** is a repository with a `.david/` directory (proposed name; the design confirms it). `david` finds it by walking up from the current directory, as git finds `.git`.

| Kind | ID | File | Holds |
|---|---|---|---|
| Requirement | `R14` | `requirements/R14-<slug>.yaml` | one testable statement, priority, phase, state, links, and its acceptance criteria |
| Acceptance criterion | `R14.1` | nested in its requirement's file | one pass/fail check: text, state, evidence |
| Feature | `F8` | `features/F8-<slug>.md` | a capability and its boundary; dependencies; code paths |
| Spec | `S4` | `specs/S4-<slug>.md` | the contract something is built against |
| Review item | `REV14` | `reviews/REV14-<slug>.md` | a question, assumption, decision, scope change, conflict or risk that may need a person |
| Document | `DOC5` | `supporting/DOC5-<slug>.md` | context, design, runbook, report, release notes |
| PRD | | `PRD.md` | the product requirements (a document of kind `prd`) |

**What each kind is for** (the job split the tool enforces where a rule can):

| Kind | Answers | Boundary rule `check` can enforce |
|---|---|---|
| PRD | why, for whom, goals, non-goals | none (prose) |
| Requirement | what must the system do | links at least one feature from `approved`; has a criterion from `in_progress` |
| Feature | what is the deliverable unit | links at least one requirement; dependencies exist and are acyclic |
| Acceptance criterion | how do we prove it | `passed` needs evidence that resolves in the file |
| Spec | how will it be built | links at least one requirement; `approved` needs that requirement at `approved` or later (a spec cannot introduce scope on its own) |
| Review item | what needs a person | `approved` needs a decision, `rejected` a reason, `deferred` a revisit trigger |

Rules:

1. **One item, one file.** The filename is `<ID>-<slug>.<ext>`; the file repeats `id:` and the two must agree. The slug is cosmetic.
2. **Criteria live in the requirement's file** and are numbered `R14.1`, `R14.2`. There is never a file per criterion.
3. **Strict part, loose part.** An item file has a strict YAML part (the front-matter for Markdown items, the whole file for requirements) and, for Markdown items, a free body. Free prose is allowed only in `summary` and the body; every other field is validated by a JSON Schema shipped with `david`.
4. **States are stored in the file** as a strict enumeration (section 7).
5. **Links are fields written on the child** (a requirement names its features and specs, a spec names its requirements, a feature names what it needs, a review item names what it blocks). Reverse links are derived by `david`; there is no link table.
6. IDs are never reused or renumbered; a retired item stays, with a retired state.
7. Links between documents are relative paths, so they resolve in git, in a browser and in any viewer.
8. The docs root is configurable (default `docs`). `blocked: true` with a `blocked_reason` is a flag on requirements, features and specs, not a state.

## 7. States {#states}

Every item carries a `state` in its own YAML. The enumerations are fixed per kind; the exact transition rules and gates are specified in the design, starting from these:

| Kind | States | Notes |
|---|---|---|
| Requirement | `draft`, `approved`, `in_progress`, `done`, `dropped` | `approved` needs a rationale and a linked feature; `in_progress` needs a spec and a criterion; `done` needs every criterion `passed` or `waived`; `dropped` needs a reason |
| Criterion | `not_run`, `passed`, `failed`, `waived` | `passed` and `waived` need evidence |
| Feature | `planned`, `in_progress`, `shipped`, `cut` | `shipped` needs every linked requirement `done`; `cut` needs a reason |
| Spec | `draft`, `approved`, `implemented`, `verified`, `superseded` | `approved` needs a linked requirement at `approved` or later; `verified` needs its linked criteria to pass; `superseded` names its replacement |
| Review item | `pending`, `approved`, `rejected`, `deferred` | see section 8 |
| Document | `current`, `superseded` | a document never holds status of other items |

- **`david check` is the gate.** It reports any state the rest of the workspace does not support (for example a requirement `done` with a criterion `not_run`) with file, field and fix. `david` never silently rewrites a state.
- **Evidence.** A criterion is `passed` only with evidence in a fixed form, `"<quoted line>" -- <path>:<line>`, which `check` resolves in the file at a given git revision (`--rev`). An evidence level (`none`, `unit`, `integration`, `staging`, `production`) records how strong the proof is. A finished card is evidence, not proof; nothing reaches `verified` except through criteria with evidence.
- **Work under way.** `in_progress` is meant to hold only while work on the item is active. `david sync` compares the stored states with the cards it is given and reports mismatches as proposals. In 1.0 `sync` prints proposals and writes nothing (open decision D2).
- **Branch-aware.** Because states are files in git, "done on `main`" and "done on `development`" are different, answerable questions: `david check --rev main`.
- **Progress is computed, not typed.** Criteria passed over criteria total per requirement, requirements done over total per feature and per phase are calculated by `status`; nobody maintains a percentage.

## 8. Review items and approval gates {#reviews}

A review item records something a person may need to decide, so that the question and the answer are in the repository.

**Types:** `question`, `assumption`, `decision`, `scope_change`, `conflict`, `risk`.
**Fields (strict):** `id`, `title`, `type`, `severity` (`high`, `medium`, `low`), `state`, `requires_user_approval` (bool), `options` (list of `label` + `summary`), `recommendation` (an option label), `blocks` (item IDs that must not start while this is pending), `related` (item IDs), `decision` (the chosen option label or a one-line statement), `reason`, `revisit`, `superseded_by`. `summary` and the body carry the reasoning, impact and alternatives in free prose.

**States and gates:**

| Move | Needs |
|---|---|
| `pending` to `approved` | `decision` set |
| `pending` to `rejected` | `reason` set |
| `pending` to `deferred` | `revisit` set (a trigger or a date-free condition) |
| `deferred` to `pending` | none |
| `approved` and `rejected` | terminal; a later change is a new item that names it in `superseded_by` |

**Effects (deterministic):**

- While a review item with `requires_user_approval: true` is `pending`, every item in its `blocks` list is held back: `next` does not offer it, and `check` reports an error if such an item is `in_progress` or beyond.
- `david review` lists pending items by severity, with the recommendation and what each blocks. This is the owner's inbox.
- **Approval gates.** The workspace config can name transitions that need an approved review item before they count, for example a spec entering `approved`, or a feature entering `in_progress`. The item then carries `approval: REV14`, and `check` reports a gated state with no approved review behind it. Default: no gates (a light workflow); `init --gates strict` writes a preset.
- **When to raise one.** A shipped guide (section 12) tells an agent to raise a review item for scope changes, ambiguous or conflicting requirements, security or financial risk, breaking changes and decisions that cannot easily be reversed, and to decide routine choices itself and record them in the body.
- **Honest limit.** `david` cannot tell who edited a file. The approval is the state field in git: protect `reviews/` with code review (for example a code-owners rule), and `check --diff BASE` lists every review state that changed since BASE so the owner can see them in one place.

## 9. The workflow loop {#workflow}

The loop an agent (or a person) runs, every step optional but each one cheap:

```
david doctor     # is the workspace healthy; what does an existing repo lack
david status     # where is the project: counts, progress, pending reviews, problems
david review     # what needs a human; present it, do not decide it
david next       # what to do now, why, and which files to read
  ... do the work, edit files ...
david validate   # each file I touched
david check      # the workspace: links, states, evidence
```

**`david next`** returns one action (or a short ordered list) chosen by rule from the states, dependencies, priorities and open reviews. It is advice with reasons, never a lock. Output (also `--json`):

```
action: implement
item: F8 Feed reconnect   (requirement R14, spec S4 approved)
why: R14 is approved, S4 is approved, no pending review blocks it, F3 (needs) is shipped
read: docs/requirements/R14-reconnect-on-feed-drop.yaml docs/specs/S4-reconnect-contract.md
steps: <fixed text for this action>
requires_approval: false
blocked: R20 (held by REV3, pending, high)
```

| Situation | Action |
|---|---|
| a pending review that blocks the top candidate and needs approval | `user_review` (show it, do not decide) |
| requirement `draft` | `define` (statement, rationale, criteria, feature link) |
| requirement `approved`, no spec | `specify` |
| requirement and spec `approved`, no pending block | `implement` |
| requirement `in_progress`, a criterion `not_run` | `verify` |
| requirement `in_progress`, every criterion passed or waived | `close` |
| nothing eligible | `done` or `blocked` with the reasons |

The step text for each action is fixed in the binary; `next` calls no model. The exact table is part of the design.

**`david status`** prints the dashboard: counts by kind and state, progress per feature and per phase (computed), pending reviews by severity, the next action, and the number of `validate` and `check` problems.

## 10. Command line {#cli}

| Command | What it does | Writes |
|---|---|---|
| `david init` | Create `.david/` (config, schemas, guides), the docs skeleton and the managed `AGENTS.md` block (section 12). Idempotent; works in an existing repository and never moves or overwrites existing files; `--dry-run` previews; `--no-agents-md` skips the block; `--gates strict` writes the approval preset | config, skeleton, guides, the block |
| `david new <R\|F\|S\|REV\|DOC> <title>` | Scaffold one new item from a template with the next free ID, in its initial state, with the suggested sections for its kind. The only verb that creates an item; every other edit is an edit to the file (D8) | one new file |
| `david doctor` | Read-only health report: workspace found, schema version, docs root, `AGENTS.md` block state, unmanaged Markdown under the docs root with the front-matter each would need, duplicate IDs, git remote present. Guides adoption of an existing repository | nothing |
| `david validate [paths]` | Per file, no cross-file knowledge: parses, schema, enums, ID equals filename, nested criteria shape. Fast enough for an editor, a hook or an agent loop | nothing |
| `david check [--rev R] [--diff BASE]` | Whole workspace: references resolve, duplicate IDs, cycles, state gates, approval gates, blocked work, evidence resolves at the revision, thin summaries, orphans, the `AGENTS.md` block. `--diff BASE` lists item files and review states changed since BASE and the cards that name them | nothing |
| `david sync [--cards FILE\|-]` | Compare stored states with the cards given; print what each card implies, proposed state moves and a reconcile block | nothing (D2) |
| `david status` | The dashboard (section 9) | nothing |
| `david review [REF]` | The pending review items, or one in full | nothing |
| `david next [--json]` | The next action (section 9) | nothing |
| `david list [KIND]`, `show REF`, `trace REF`, `graph` | Display: one line per item by default, detail on request; `list --phase vX --state S`, `show --body --section H`, `trace` prints the tree requirement, feature, criteria, spec, code paths, evidence, `graph --critical`, `list --next-id` | nothing |
| `david version`, `david completion` | | nothing |

- Every read verb takes `--json` (versioned shapes). `validate` and `check` also take `--format github` so CI shows annotations on the files.
- `validate` and `check` exit non-zero on any error and name the file, the field and the fix.
- Capabilities of the earlier plugin implementation that help a product manager understand the situation (list, show, trace, next, graph, lint, evidence verification, PRD reference scan, sync reconcile) all remain; whether `lint`, `verify` and `scan-prd` stay as aliases or become options of `check` is a design decision.
- Install: `go install github.com/algoboy-kevin/go-david/cmd/david@latest` and release binaries for macOS and Linux (arm64 and amd64), so `david --help`, `david list`, `david init` work directly in a shell. A package-manager tap is open (D6).

## 11. Cards and other integrations {#cards}

- **Cards in.** `david` does not know any tracker. `david sync`, `next` and `check` accept a list of cards as JSON (`--cards FILE` or stdin): for each card an id, a board, a title, a status and a body. A card cites items with one header line in its body, `product: F3 R21`. Which card statuses count as active is configuration. A built-in reader for one specific tracker may exist as an optional adapter later (D1).
- **Hermes plugin (UI only).** A plugin for the Hermes agent shows the workspace in a desktop page. It contains no product logic: it calls `david ... --json` for every read, and its create action calls `david new`. Approving a review item from the page needs a write path through the CLI (D8). It lives in its own repository. Agent tools are thin wrappers over the same commands.
- **Any other consumer** (an editor task, a CI step, a pre-commit hook) uses the same CLI and the same `--json` shapes. A pre-commit hook file that runs `validate` on staged item files ships in `.david/hooks/` and is installed only on request.

## 12. The managed AGENTS.md block and the guides {#agents}

`david init` writes one fixed block into the repository's `AGENTS.md`, between version-stamped markers, from a template compiled into the binary. A subagent that has only the repository and no other briefing can navigate the docs from that block alone.

- **Content.** Where the product files live (read the config first); the entity map and the filename and ID rules, including `R14.1`; file-only recipes (`ls`, `grep`, `cat`) for: what a requirement says, what verifies it, what depends on a feature, what is in a release, what is pending a decision; shortcuts with the CLI second and optional (`doctor`, `status`, `review`, `next`); what the agent may edit (default: no product file unless its card names the file); how to edit one correctly, with a minimal valid example per file type and `david validate` afterwards; which values it must never write; the evidence rule for `passed`; **when to stop and raise a review item instead of choosing**; never create plan, progress or report files; when docs and code disagree, report, do not fix.
- **Size.** A numeric budget set in the design (starting point: no more than 4,000 characters).
- **Behaviour.** `init` creates `AGENTS.md` if absent; otherwise it inserts or refreshes only the text between the markers and never touches anything outside them. A hand-edited, damaged or read-only block is refused with a clear message; `--dry-run` previews; `--no-agents-md` skips. `check` reports a missing, outdated or edited block against the template hash.
- **Approval.** The person running `init` approves the write. When an agent runs it, it shows the dry run and waits for the owner's go.
- **Guides.** `init` also writes short guides under `.david/guides/`, from templates compiled into the binary, version-stamped like the block: `items.md` (what each kind is for, what belongs in a requirement versus a feature versus a spec, the templates), `reviews.md` (when to raise a review item and when to decide and record), `workflow.md` (the loop in section 9). The block never depends on them: it is self-sufficient and links to them for depth.
- **Limit, stated plainly.** Not every agent loads `AGENTS.md` by itself; some delegated agents start without project instructions. The block is the floor for those that do. A one-line pointer in the agent's own instructions and the strict, self-describing file layout cover the rest, and `validate` and `check` give exact errors to an agent that has read nothing.

## 13. Requirements {#requirements}

Named here as pending requirement work, with a priority (M must, S should, C could) so the owner can set the cut line for 1.0. They become requirement files in the format above once the design is approved (this repository then holds its own product model).

| # | Pri | Statement |
|---|---|---|
| 1 | M | When a command runs inside a repository, `david` shall find the workspace from the nearest ancestor holding `.david/` and shall create one only through `init`. |
| 2 | M | `david` shall read each item from exactly one file whose name starts with its ID. |
| 3 | M | When `validate` runs, `david` shall report every file that fails its schema with path, field and fix, and exit non-zero. |
| 4 | M | When `check` runs, `david` shall report unresolved references, duplicate IDs, dependency cycles and state-gate violations. |
| 5 | M | `david` shall store each item's state in that item's own YAML as a strict enumeration and shall never rewrite a state silently. |
| 6 | M | When `check --rev R` runs, `david` shall resolve each passed criterion's evidence quote in the file at revision R. |
| 7 | S | When `check --diff BASE` runs, `david` shall list item files and review states changed since BASE and the cards that name them, and flag any item file that no card names. |
| 8 | S | When `sync` runs with a card list, `david` shall report each card's implied state for the items it cites and every mismatch with the stored state, and shall never propose `verified`. |
| 9 | M | When `new` runs, `david` shall write one file from the template with the next free ID in its initial state and shall refuse to overwrite. |
| 10 | M | Every read verb shall support `--json` with a documented, versioned shape. |
| 11 | M | `init` shall be idempotent, shall work in a repository that already has files without moving or overwriting any, and shall write or refresh the `AGENTS.md` block between its markers without altering any text outside them. |
| 12 | S | `check` shall report an `AGENTS.md` block that is missing, outdated or differs from the template. |
| 13 | M | `david` shall ship one JSON Schema per file type, usable by a YAML-aware editor without `david`. |
| 14 | M | `david` shall run without a network, a database, a daemon or a language model, and shall open no file outside the workspace except a card file it is given. |
| 15 | M | The release shall provide binaries for macOS and Linux on arm64 and amd64, and `go install` shall work. |
| 16 | S | A fresh agent session given only the repository shall find the right requirement file without a hint (measured, section 15). |
| 17 | M | When item files are edited by hand, `validate` shall accept any valid edit and reject an invalid one with an error that names the fix. |
| 18 | M | `david` shall support review items with the fields, states and gates of section 8. |
| 19 | M | When `review` runs, `david` shall list pending review items by severity with their recommendation and what each blocks. |
| 20 | M | While a review item that requires approval is pending, `next` shall not offer the items it blocks and `check` shall report an error for any of them that is `in_progress` or beyond. |
| 21 | S | Where the workspace config names an approval gate, `check` shall report a gated state that has no approved review item behind it. |
| 22 | M | When `next` runs, `david` shall return one action chosen by rule, with the item, the reasons, the files to read and the fixed step text, and `--json` shall carry the same fields. |
| 23 | S | When `status` runs, `david` shall print counts by kind and state, computed progress, pending reviews and the problem counts. |
| 24 | S | When `doctor` runs, `david` shall report the workspace's health and list unmanaged Markdown under the docs root with the front-matter each would need, and shall write nothing. |
| 25 | C | `validate` and `check` shall support `--format github` annotations. |
| 26 | S | `init` shall write the guides under `.david/guides/` and `check` shall report an outdated guide. |
| 27 | C | `new` shall write the suggested sections for its kind, and the config may name sections a kind must contain, reported by `check` as warnings. |
| 28 | C | A pre-commit hook file shall ship and shall be installed only when requested. |
| 29 | S | `trace` shall print the tree from requirement to feature, criteria, spec, code paths and evidence locations. |
| 30 | S | A requirement, feature or spec may carry `blocked: true` with a reason, and `next` shall not offer it. |

## 14. Compatibility {#compat}

- **Semver from 1.0.0.** The public surface is: the file formats and schemas, the verbs and their exit codes, the `--json` shapes, and the `AGENTS.md` markers. Adding an optional field or a check code is minor; removing or renaming anything, or changing an exit code, is major.
- **`schema_version`** in the workspace config is an integer; `david` refuses a workspace it is too old for and says which version to install.
- A workspace never needs `david` to be read: it is YAML and Markdown.

## 15. Success measures {#success}

- **Unhinted discovery.** Fresh agent sessions given only the repository and a task: the share that read the right requirement file before editing. Baseline in the internal pilot: 2 of 4. Target: 4 of 4, measured before the release.
- **Unbriefed navigation.** Fresh sessions with only the repository and the `AGENTS.md` block answer five fixed questions from files (what a named requirement says, what verifies it, what depends on a named feature, what is in a named release, which files may I edit for this card). Answer keys are written before the run.
- **Ask instead of assume.** On a workspace with five seeded ambiguities (a vague requirement, two conflicting ones, an irreversible choice, a scope change), the share of cases where a fresh agent raises a review item instead of choosing silently. Target set after a baseline run; measured before the release.
- **`next` obeys the gates.** On seeded workspaces, `next` never offers an item held by a pending review, never offers an item whose needs are unmet, and always offers the highest-priority eligible one: 100% of seeded cases.
- **One decision, one file.** Changing one item's state or evidence changes one file in `git diff`.
- **Speed.** `validate`, `check` and `status` wall-clock on a workspace of about 800 items is recorded at the release. No target is promised before it is measured.
- **No moving parts.** A test asserts that no command opens a database, starts a daemon, uses the network or writes outside the workspace.
- **Strictness.** A corpus of invalid files (wrong enum, unknown field, bad ID, nested-criteria mistakes, YAML 1.1 traps such as an unquoted `no`) is rejected by `validate` with a fix in every message.

## 16. Risks {#risks}

| Risk | Mitigation |
|---|---|
| Stored states rot: hand-written state disagrees with the work | `check` gates every state against criteria, links and evidence; `sync` compares with live cards; a pre-commit hook and a close gate run both |
| No write-time guard: a bad edit is found at `validate`, not at the keystroke | Fast `validate`, exact messages, editor schemas, the block's minimal valid examples; a narrow state verb is proposed in D8 |
| Scope creep: this is a lot for a first release | Priorities in section 13; the slices in section 18 put the strict core first; the owner sets the 1.0 cut line |
| Approval cannot be tied to a person | Stated in section 8: approval is a state in git; protect `reviews/` by review; `check --diff` lists review changes |
| Agents flood the owner with review items, or never raise one | The guide sets the bar; severity ordering; the "ask instead of assume" measure; `status` shows the pending count |
| `next` becomes a rigid script an agent follows blindly | It returns reasons and may be overridden; it never writes; the action table is small and deterministic |
| Parallel workers pick the same new ID on two branches | `new` allocates the next free ID across local branches; `check` reports duplicate IDs; criteria IDs are scoped to their requirement |
| Product text enters git and is published with the repository | `init` and `doctor` print whether a remote exists; a content scan is recommended before any public push |
| An agent never loads the `AGENTS.md` block | The block is the floor, not the only channel (section 12); the file layout and `validate` work without it |
| Large bodies are read whole by agents | `show --body --section` slices a body by heading; a `large_body` check threshold is set after measuring |
| Drift between the schemas shipped to editors and the binary | Schemas are embedded in the binary and written by `init`; `check` warns when the workspace copy is older |

## 17. Prior art {#prior-art}

Read from project pages and READMEs, not code-reviewed. Spec-driven tools keep specs as files in the repository and review them in pull requests; `david` borrows ideas, not workflows.

| Idea | From | Used here |
|---|---|---|
| Specs reviewed as files in the PR | [github/spec-kit](https://github.com/github/spec-kit), [Fission-AI/OpenSpec](https://github.com/Fission-AI/OpenSpec), [bmad-code-org/BMAD-METHOD](https://github.com/bmad-code-org/BMAD-METHOD) | the whole model |
| Report requirements without code or tests, code without requirements | [Spreizu/wingman-spec](https://github.com/Spreizu/wingman-spec) (`drift`, `@spec` anchors) | `check --diff`, code paths on features |
| A criterion with a runnable check; evidence that goes stale | [shenli/codex-spec](https://github.com/shenli/codex-spec) | evidence resolved at a revision |
| Coverage proof: every requirement assigned | [liminal-ai/liminal-spec](https://github.com/liminal-ai/liminal-spec) | `check` coverage rules |
| Explicit open questions that block work | [luminik-io/alfred](https://github.com/luminik-io/alfred/blob/main/docs/SPECS_DRIVEN_DEVELOPMENT.md) | review items that block |
| A persistent human review queue, a next-action engine, a doctor command | agent-governance CLI proposals discussed with the owner | sections 8 and 9, `doctor` |

Not adopted: slash-command workflows, change-folder deltas, role personas, a task kind, central registry or state files, language-model checks inside the binary, forced multi-step methodology text in `AGENTS.md`.

## 18. Delivery slices {#slices}

| Slice | Contents |
|---|---|
| A | Loader, schemas, `validate`, display verbs, `--json` |
| B | `check`: state gates, evidence at a revision, `--diff`, `--format github` |
| C | Review items, gates, `review`, `next`, `status`, `blocked` |
| D | `init`, `new`, `doctor`, the `AGENTS.md` block, the guides, the hook file |
| E | `sync` with the cards contract |
| F | Release: binaries, install path, completion, versioning |
| G | The Hermes plugin (UI only) in its own repository, against the stable `--json` surface |

Slices A and B are the strict core; C is what makes the workflow safe for agents; the owner may move requirements marked S or C past 1.0 without changing the model. The technical design (module plan, libraries, exact schemas, the `next` action table, test and parity strategy, build cards) is a separate document that precedes slice A.

## 19. Open decisions {#open}

Ruled by the owner (2026-11-30): the CLI is the core and everything calls it; the binary is `david` and installs on the path; every capability of the earlier plugin that helps a product manager stays; creation is scaffold-only (`david new`) and every other edit is a file edit; criteria are nested in the requirement's file; states are stored per item in strict YAML and only `summary` and the body are free; `init` provides the `AGENTS.md` block; the plugin is UI only; anything that helps the workflow is in scope for the design (revision 2). The owner then delegated the remaining open calls to the product manager on the condition that they follow the correct design, not the cheapest implementation (D8, D10 and the check codes below); the 1 MiB file and 64 KiB front-matter caps and the 4,000-character block budget stand as designed.

| # | Decision | PM default |
|---|---|---|
| D1 | How cards reach `david` | A generic JSON cards input is the core contract; a built-in reader for one tracker is an optional adapter later |
| D2 | May `sync` write a state field | No in 1.0: proposals only |
| D3 | Name of the config directory | `.david/` |
| D4 | Migration from the earlier database-backed plugin | Out of the public core: a one-time converter in the plugin's repository emits files in this format, validated by `david validate` and `check` |
| D5 | `lint`, `verify`, `scan-prd`, `doc read` as aliases | **Ruled (implementation, 2026-11-30):** `lint` and `verify` ship as cobra aliases of `check`; `doc read REF` is `show REF --body`, not a command; `scan-prd` is deferred until the PRD scan exists, because an alias with no rule behind it reports nothing |
| D6 | Distribution beyond `go install` and release binaries | A package-manager tap after the first release |
| D7 | License | MIT |
| D8 | How the UI approves a review item or changes a state, since the plugin calls only the CLI | **Ruled (owner delegated the call, 2026-11-30): yes.** One narrow verb, `david set <REF> state=<value> [reason=...]`, edits only the strict state fields of one item, runs the gate and writes atomically. It relaxes the scaffold-only ruling for state fields only; no other field is ever written by it. Built last in 1.0 (task GD-29) |
| D9 | Review item ID prefix and where decisions are recorded | `REV`; an approved review item of type `decision` is the decision record, so there is no separate decision kind |
| D10 | 1.0 cut line | **Ruled (owner delegated the call, 2026-11-30):** requirements marked M and S are 1.0; requirements marked C (25, 27, 28) are 1.1 unless a task delivers them at no extra cost. Optional tasks in the build plan are 1.0 where they deliver an M or S requirement |

## 20. Provenance {#provenance}

Written 2026-11-30 from the owner's design direction and from the requirements of an earlier plugin implementation (database-backed, v0.1). Revision 2 adds the review queue, `next` actions, `doctor`, `status`, approval gates and guides after comparing an agent-governance CLI proposal with this PRD. Prior art was read from public project pages. Not yet reviewed by a second reader.
