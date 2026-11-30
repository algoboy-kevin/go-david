# Changelog

All notable changes to this project are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Each entry cites the go-david board card that shipped it.

## [Unreleased]

Nothing yet.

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
