# Changelog

All notable changes to this project are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Each entry cites the go-david board card that shipped it.

## [Unreleased]

Nothing yet.

## [1.2.0] - 2026-12-03

The acceptance verdict: one command answers whether a release phase is accepted, and the repository's own CI uses it.

### Added

- `gate --phase <version> [--mode merge|dispatch] [--cards <file|->] [--strict] [--no-waived] [--json] [--format text|github]`: exit 0 accepted, 1 findings, 2 cannot run, one finding per failed assertion; merge demands every criterion passed or waived, dispatch demands a registered phase and cited candidate cards (GD-58, #77).
- `sync --cards` reads the bare array `hermes kanban list --json` emits as well as the schema:1 object, and `--gate` returns 1 when an active candidate card cites no product item (GD-58, #77).
- CI: `gates.yml` runs `david gate --phase <phase>` for a wave PR into `development` only; a card PR into a wave branch keeps the code gates and gets no verdict (GD-58).

### Fixed

- `validate --format github` prints annotations only; the text footer is gone, matching `check` (R25).
- R25.1 and R25.2 (`validate`/`check --format github`) are proven; they shipped in v1.0.0 while the store recorded them as v1.1.0 (GD-58).
- R3.2's citation was rebased to `cmd/david/validate_test.go:69` after the new validate test shifted it (GD-58).

### Changed

- R31–R35 are `done` and F1 `shipped`; the store no longer records shipped work as draft (GD-58).

### Known limitations

- The measured acceptance deferred from 1.0.0 (PRD §15: unhinted discovery, unbriefed navigation, ask-instead-of-assume, speed) is still not run; it moves to 1.3 and remains GD-43.
- `scan-prd` (PRD D5) is still not shipped.
- `gate` cannot see that a unit test injects a runner; it sees text and level only.

## [1.1.0] - 2026-12-03

The evidence workflow release: recording a criterion, moving a citation and checking the declared level are now first-class operations. It also carries the gate-consistency fixes planned as v1.0.1 (never tagged); `development` held them unreleased until this cut.

### Added

- `pass REF --evidence LINE --path FILE:LINE [--level] [--json] [--dry-run]`: writes a criterion's state, evidence and level in the canonical form, and refuses a quote that does not resolve at that line (GD-55, #71).
- `evidence rebase REF [--to FILE:LINE] [--all] [--dry-run] [--json]`: moves a citation only when asked; `check` now names the line a moved quote occupies (GD-56, #72).
- `check` reports `evidence_level_none` as an error for a passed or waived criterion that declares `none`, and `evidence_level_low` as a warning for a passed verb-facing criterion proven at `unit` (GD-57, #73).

### Fixed

- `validate` reports a Markdown item whose front matter has no closing `---`, instead of passing it while `set` refuses it (GD-49, #64).
- An approved spec no longer blocks its requirement from `in_progress`; `next` and `set` agree (GD-50, #65).
- `status` warns when HEAD is behind its upstream and names the revision its counts describe (GD-51, #66).
- `agents_md: none` records a deliberately absent managed block, so `check --strict` can pass (GD-52, #67).
- `sync --help` documents the cards JSON schema and the `product:` line (GD-53, #68).
- README and the items guide show the evidence scalar `check` actually accepts (GD-54, #69).

### Changed

- A spec at `approved` accepts a linked requirement at `approved`, `in_progress` or `done`; PRD §6 and §7 now say "at approved or later" (GD-50).
- `pass` trims leading and trailing whitespace from `--evidence`, the same comparison `check` uses (GD-55).
- `evidence_level_low` is scoped to passed or waived criteria, and `writes` is out of the verb lexicon (GD-57).

### Known limitations

- The measured acceptance deferred from 1.0.0 (PRD §15: unhinted discovery, unbriefed navigation, ask-instead-of-assume, speed) is **still not run**; it moves to 1.2 and remains GD-43.
- `scan-prd` (PRD D5) is still not shipped.
- The evidence-level warning cannot see that a unit test injects a runner; it sees text and level only.

## [1.0.0] - 2026-11-30

The first release. One static binary, no runtime, no network access: the product model is YAML and Markdown in the repository, validated against embedded JSON Schemas.

### Known limitations (deferred acceptance)

The functional requirements are delivered and tested; the PRD's *measured* acceptance is deferred to 1.1 by the owner's rule that acceptance is deferred per version, recorded here rather than dropped:

- **Unhinted discovery** (PRD 15): pilot baseline 2 of 4, target 4 of 4 - **not run**.
- **Unbriefed navigation** (PRD 15): the five fixed questions and their answer keys are defined in `docs/adoption.md`; **no run**.
- **Ask instead of assume** (PRD 15): the five-ambiguity seeded workspace **does not exist yet**, so no baseline.
- **Speed** (PRD 15): `validate`, `check` and `status` wall-clock on ~800 items **not recorded**; A13 measured the loader, not the verbs.

`scan-prd` (the PRD row ↔ `R#` scan behind PRD D5) is not shipped in 1.0: the rule does not exist yet, and an alias with nothing behind it reports nothing. It is the first candidate for 1.1, once dogfooding shows whether the mapping drifts.

### Added

- `set` verb: change one item's state in place, gate-checked and atomic, `--json` supported (GD-29).
- `david` binary bootstrap: module, dispatcher and `version` command (GD-1).
- Item model, state enumerations and problem values (GD-2).
- Strict YAML and front-matter loader (GD-3).
- Embedded JSON Schemas and schema drift test (GD-4).
- `validate` command with golden output (GD-5).
- Workspace discovery and config (GD-6).
- `list` verb: compact output and JSON envelope (GD-7).
- `show` verb: shared item loader and body sections (GD-8).
- `graph` verb: feature dependency graph, critical path and JSON envelope (GD-9).
- `trace` verb: connected tree, evidence locations and JSON envelope (GD-10).
- `check` verb: references, duplicate IDs and dependency cycles (GD-11).
- State gate table (GD-12).
- Evidence resolver and `check --rev` (GD-13).
- `check --diff` with `criterion_edited_to_pass` and `--format github` (GD-14).
- Review items and the `review` verb (GD-15).
- `next` action engine (GD-16).
- Approval gates and blocked items (GD-17).
- Optional approval reference on requirement, feature and spec (GD-17).
- `status` dashboard (GD-18).
- `init` skeleton and config (GD-19).
- Managed `AGENTS.md` block written by `init` (GD-20).
- Workspace guides `items.md`, `reviews.md`, `workflow.md` and guide drift reporting (GD-21).
- `new` verb with embedded templates and next free ID (GD-22).
- `doctor` verb: read-only workspace health report (GD-23).
- `sync` verb and the cards contract (GD-24).
- Output contract: golden harness and JSON shapes (GD-25).
- Completion test and no-moving-parts test (GD-26).
- Release script and version stamping through GoReleaser (GD-27).
- `hook install` writes the optional pre-commit hook on request (GD-28).
- Adoption measurement protocol in `docs/adoption.md` (GD-31).
- `check` reports the `agents_block_*` codes (GD-36).
- `lint` and `verify` as cobra aliases of `check`; `doc read REF` documented as `show REF --body` (GD-42).
- `next` gives flat advice in a workspace with no features instead of asking for a feature link that cannot exist (GD-44).
- Dogfooding: this repository is a david workspace - 30 requirement items from PRD section 13, with evidence pointing at the tests that prove them (GD-45).
- README (install, quickstart, day to day, `--json` recipes) and this changelog (GD-41).

### Changed

- The verb surface uses cobra; the hand-written dispatcher and flag parser were removed (GD-37).
- Config is decoded with yaml.v3; the hand-written config parser was removed (GD-38).

### Fixed

- `list` renders an empty layer or kind column as a dash (GD-35).
- `status` and `check` could disagree about the same workspace: both now count one shared finding stream (GD-46).
- A workspace with no features could not approve a requirement (`approved requires at least one linked feature`, with no feature to link); approval there rests on the rationale and a criterion (GD-47).
- Release archives are named after the product (`david_1.0.0_linux_arm64.tar.gz`), not the repository.
