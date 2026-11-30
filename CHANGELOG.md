# Changelog

All notable changes to this project are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Each entry cites the go-david board card that shipped it.

## [Unreleased]

### Added

- README.md and CHANGELOG.md for the 1.0 release (GD-41).

## [1.0.0]

No release date: no tag exists yet. The entries below are the content of `development` up to this release.

### Known limitations (deferred acceptance)

The functional requirements are delivered and tested; the PRD's *measured* acceptance is deferred to 1.1 by the owner's rule that acceptance is deferred per version, recorded here rather than dropped:

- **Unhinted discovery** (PRD 15): pilot baseline 2 of 4, target 4 of 4 - **not run**.
- **Unbriefed navigation** (PRD 15): the five fixed questions and their answer keys are defined in `docs/adoption.md`; **no run**.
- **Ask instead of assume** (PRD 15): the five-ambiguity seeded workspace **does not exist yet**, so no baseline.
- **Speed** (PRD 15): `validate`, `check` and `status` wall-clock on ~800 items **not recorded**; A13 measured the loader, not the verbs.

Also deferred to 1.1: the `D5` aliases (`lint`, `verify`, `scan-prd`, `doc read`, GD-42) and the `next` readiness rule for a workspace with no features (GD-44).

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

### Changed

- The verb surface uses cobra; the hand-written dispatcher and flag parser were removed (GD-37).
- Config is decoded with yaml.v3; the hand-written config parser was removed (GD-38).

### Fixed

- `list` renders an empty layer or kind column as a dash (GD-35).
