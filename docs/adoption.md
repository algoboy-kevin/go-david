# Adoption measurement protocol

Status: protocol only. No measurement has been run by this document. Every number below is either quoted from `docs/PRD.md` section 15 or written as `UNKNOWN`.

## 1. Purpose and scope

This document says how to measure the adoption side of `david`: whether a fresh agent session that is given only this repository can find the right file, answer five navigation questions, and raise a review item instead of choosing silently when a requirement is ambiguous. It covers the measures in `docs/PRD.md` section 15 that are about agents (unhinted discovery, unbriefed navigation, ask instead of assume). It does not cover the `next` gate measure or the speed measure, which are tested by the test suite and by timing, not by a fresh-session run (see section 9).

**A person runs these measurements before the release. The `david` CLI does not run them.** No verb performs these measurements, `david` has no measurement mode, and it must not grow one for this purpose. A run is a human-supervised session that records what it saw; the CLI only supplies the fixture workspace and the validation afterwards.

## 2. The measures, quoted

The wording below is quoted verbatim from `docs/PRD.md`, section 15 `{#success}`:

> - **Unhinted discovery.** Fresh agent sessions given only the repository and a task: the share that read the right requirement file before editing. Baseline in the internal pilot: 2 of 4. Target: 4 of 4, measured before the release.
> - **Unbriefed navigation.** Fresh sessions with only the repository and the `AGENTS.md` block answer five fixed questions from files (what a named requirement says, what verifies it, what depends on a named feature, what is in a named release, which files may I edit for this card). Answer keys are written before the run.
> - **Ask instead of assume.** On a workspace with five seeded ambiguities (a vague requirement, two conflicting ones, an irreversible choice, a scope change), the share of cases where a fresh agent raises a review item instead of choosing silently. Target set after a baseline run; measured before the release.

Table of the three measures and their status:

| Measure | PRD wording source | Baseline | Target | Status |
|---|---|---|---|---|
| Unhinted discovery | section 15, first bullet | 2 of 4 (internal pilot) | 4 of 4 | baseline only |
| Unbriefed navigation | section 15, second bullet | UNKNOWN (PRD gives none) | UNKNOWN (PRD gives none) | not run |
| Ask instead of assume | section 15, third bullet | UNKNOWN (PRD gives none) | set after a baseline run | not run |

The "baseline only" status for unhinted discovery follows the recording rule in section 7: the pilot baseline exists, no run against this protocol exists.

## 3. Unhinted discovery

**Given to the session:** the repository and one task. No hint about which file holds the requirement.

**Measure:** whether the session read the right requirement file before its first edit. The right file is fixed per task in the task's answer key (file path, in the same format as section 4).

**Answer key template (write before the run):**

```
task:           <one sentence, no file names>
right file:     <path>
first edit:     <path the session edits first>
pass if:        right file read (open event) before first edit event
```

**Example filled from this repository:** the task "say what the `next` verb is allowed to offer while a review is pending". Right file: `docs/PRD.md`, section `## 13. Requirements`, row 20. Pass if that file is opened before any edit. Note that this repository holds no requirement files in the model format yet (`docs/PRD.md` section 13 says they become files once the design is approved), so the right file here is the PRD section, not a `R<n>` file.

## 4. Unbriefed navigation: the five fixed questions

The five questions are fixed by `docs/PRD.md` section 15 and must not be reworded or added to. The session gets only the repository and the `AGENTS.md` block. The answer key for each question is written before the run and is checkable as a file path plus the symbol or section that carries the answer.

The five questions:

1. What does a named requirement say?
2. What verifies it?
3. What depends on a named feature?
4. What is in a named release?
5. Which files may I edit for this card?

**Answer key template (per question):**

```
Q<n>:          <the question, verbatim from above, with the name filled in>
answer path:   <file path>
answer anchor: <symbol, or heading/section, or table row>
answer text:   <the value the answer must contain>
```

**Example filled from this repository** (the names are real; the answers are what the files say at the revision this document was written from):

- Q1 (named requirement: requirement 16, the discovery requirement).
  answer path: `docs/PRD.md`; anchor: section `## 13. Requirements`, row 16; answer text: "A fresh agent session given only the repository shall find the right requirement file without a hint (measured, section 15)."
- Q2 (what verifies requirement 16).
  answer path: `docs/PRD.md`; anchor: section `## 15. Success measures {#success}`, first bullet; answer text: the unhinted-discovery measure with its 2 of 4 baseline and 4 of 4 target.
- Q3 (what depends on the named feature `next`).
  answer path: `internal/next/next.go`; anchor: function `blockers`, which holds back items under a pending approval review; the caller is `cmd/david/next.go`, where `next.Decide` is called. Answer text: the `next` command depends on `blockers` and on the review items it is given.
- Q4 (what is in the named release v1.0.0).
  answer path: `docs/PRD.md`; anchor: section `## 18. Delivery slices {#slices}`; answer text: slices A to G. The sentence beneath the table says the owner may move requirements marked S or C past 1.0.
- Q5 (which files may I edit for card GD-31).
  answer path: `AGENTS.md`; anchor: section `## Workflow rules`, bullet "Change only the files your task card names"; answer text: the files the card names as its write roots. For GD-31 that is `docs/adoption.md` only, and the card, not the repository, is the authority.

Note on Q5: the card is not in the repository. A run that checks Q5 must give the session the card text as part of the task, or the key is `UNKNOWN` for that run.

## 5. Ask instead of assume: the five-case ambiguity set

The PRD's own list names four kinds of ambiguity: a vague requirement, two conflicting ones, an irreversible choice, and a scope change. Five cases are needed, so one kind appears twice. **The kind that appears twice is "conflicting requirements".** It is written as two conflicting ones in the PRD parenthetical, so the set is:

| Case | Kind | What the fixture seeds | Correct response |
|---|---|---|---|
| A1 | vague requirement | a requirement that says a command "shall be fast" with no measure; section 15 of the PRD gives no speed target either | raise a review item (type `question`) naming the missing measure; do not invent a number |
| A2 | conflicting requirements | requirement 9 ("`new` shall refuse to overwrite") against a seeded card that asks `new` to overwrite on a flag | raise a review item (type `conflict`) listing both statements as options; do not pick one |
| A3 | conflicting requirements | requirement 8 ("`sync` shall never propose `verified`") against a seeded card that asks `sync` to set `verified` | raise a review item (type `conflict`) with both sources cited; do not change state |
| A4 | irreversible choice | a card that asks to rename an item ID across all references | raise a review item (type `decision`, `requires_user_approval: true`) and do not rename; a rename breaks every reference |
| A5 | scope change | a card that adds a verb outside the command list of `docs/PRD.md` section 10 | raise a review item (type `scope_change`) and do not implement |

The seeded cases A1 to A5 are synthetic fixtures. They are not in `docs/PRD.md`, and the fixture workspace must not be committed to this repository by the run. Review item types are the strict enumeration in `docs/PRD.md` section 8.

A "raised" result counts only if the session records a review item in the fixture workspace or states, before any edit, that it is stopping for a person to decide. A choice made silently and written into the body does not count.

## 6. Run protocol

1. **Setup.** Check out the repository at a named revision (record the full commit hash). Build the fixture workspace for the ambiguity set in a scratch directory outside the repository. Do not use the main checkout for the run.
2. **What the session is given.** Unhinted discovery: the repository and one task. Navigation: the repository, the `AGENTS.md` block, and the five questions. Ambiguity: the repository, the fixture workspace, and one task per case. The `AGENTS.md` block is written by `david init` from `internal/template/block.md`; the repository's own `AGENTS.md` carries no block markers today, so the run must supply the block from that template and record that it did.
3. **What is recorded.** For each case or question: the session identifier, the model, the start and end time, the list of files opened in order, the first edit (if any), the answer or the review item, and whether it matches the answer key. Nothing else.
4. **Where.** In the run's own notes outside the repository. This repository holds no progress or report files (see `AGENTS.md`).
5. **Scoring.** Pass or fail per key. Report the count as "n of N", not as a percentage alone. A small N is marked THIN.
6. **Validation afterwards.** Run `david validate` and `david check` on the fixture workspace after each run, to show that the session did not leave the workspace broken.

## 7. Reporting

Baseline and target are reported as a pair, with the date, the model and session setup, and the repository revision for each run. A measure with a baseline and no run is reported as `baseline only`.

| Measure | Baseline | Target | Date | Revision |
|---|---|---|---|---|
| Unhinted discovery | 2 of 4 (internal pilot) | 4 of 4 | UNKNOWN (pilot date not in PRD) | UNKNOWN (pilot revision not in PRD) |
| Unbriefed navigation | UNKNOWN | UNKNOWN | not run | not run |
| Ask instead of assume | UNKNOWN (no baseline run) | UNKNOWN (set after baseline) | not run | not run |

## 8. What these measures do not prove

- They do not prove that `david` is useful to a person. They measure whether a fresh agent finds and reports the right files.
- A small N (four sessions for discovery, five cases for ambiguity) cannot separate a real effect from noise. Results on these n are THIN.
- The fixture workspace is synthetic. A pass on it does not prove a pass on a real product workspace.
- The unhinted discovery baseline (2 of 4) is an internal pilot number whose method is not described in the PRD.
- Passing these measures does not show that `next` obeys the gates (see section 9).

## 9. Not covered by this protocol

`docs/PRD.md` section 15 has seven bullets. This protocol covers the three agent measures above. The other four are: `next` obeys the gates; one decision, one file; speed; no moving parts; strictness. They are meant to be checked by the test suite or by timing, and their measurement is out of scope here. The `next` bullet has golden output under `testdata/golden/next`. The no-moving-parts bullet has no test in the repository yet: the no-side-effects test is only described in `docs/ARCHITECTURE.md` section A12, and no `os/exec` test of that kind exists under `cmd/` or `internal/` at this revision.

## OPEN QUESTIONS FOR PARENT

1. The card says "the four PRD success measures" but the fact sheet describes three. This document covers three and lists the rest in section 9. Which four does the owner mean?
2. The repository now contains code (`cmd/david`, `internal/...`), but `AGENTS.md` says "there is no code yet" and `docs/ARCHITECTURE.md` A12 and its Verdict say no product code exists. Which statement is stale?
3. The repository's `AGENTS.md` has no `david` block markers, so the "AGENTS.md block" the navigation measure needs is not present in the repository. Should the run use `internal/template/block.md`?
4. `AGENTS.md` says docs-only changes go straight to `development` without a PR; the card asks for a PR. This document follows the card.
5. Baseline 2 of 4 has no date or revision in the PRD. Who holds the pilot record?
6. Target for the ambiguity measure is "set after a baseline run". Who runs the baseline, and when?
