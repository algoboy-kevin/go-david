---
name: product-workflow
description: "Use when running a product through david: init once, per version, per task."
version: 1.0.0
author: go-david
license: MIT
metadata:
  hermes:
    tags: [product-management, requirements, acceptance, david, workflow]
---

# The david product workflow

A workflow for a person or an agent running a software product on top of `david`. It is deliberately
small: `david` owns the product's durable truth, your tracker owns work coordination, git owns history,
CI owns "the build is green". **One owner per fact** — a fact written in two places will diverge, and
acceptance is the fact that diverges first.

## When to Use

- Adopting `david` in a repository (initialization).
- Starting or cutting a version: feature release, patch release.
- Finishing one task / one pull request.

Not for: choosing what to build, which is a product decision, not a tooling one.

## Who owns what

| fact | owner | survives |
|---|---|---|
| what must be true, and what proves it (requirements, criteria, evidence, states) | `david` files, in git | forever |
| who does which slice, write roots, PR review, gates | your tracker (kanban, Jira, a sheet) | until the card closes |
| what changed and when | git | forever |
| the build and tests are green | CI | per run |
| why we chose this | review items (`REV#`), decision records | forever |

A card may **reference** acceptance (`flips R14.1`); it must never restate the "shall". A restatement
is a second truth and it will drift.

---

## 1. Initialization — once per repository

| step | command | what it establishes |
|---|---|---|
| create the workspace | `david init` | `.david/config.yaml`, schemas, `docs/{requirements,features,specs,reviews,supporting}/`, the managed `AGENTS.md` block, the three guides. It does not create `PRD.md` |
| write the PRD | your editor, at `docs/PRD.md` | the narrative: why, for whom, goals, non-goals |
| turn the requirements table into items | `david new R "<title>"` once per requirement, then fill `phase` and the criteria | **the conversion that makes everything else work**: each "shall" becomes a criterion with evidence |
| baseline | `david validate && david check && david status` | a clean point to measure drift from |

Keep `phase` on every requirement: it is the only version field in the model, and it is what makes
"what ships in v1.1" a query instead of a document edit.

## 2. Per version — at the start, and at the cut

**Planning (once per version):**

| step | command | why |
|---|---|---|
| add scope | `david new R …` with `phase: v1.1` | new requirements get the version they belong to |
| amend scope | edit the file; a removal is `state: dropped` plus `superseded_by` | IDs are never reused or renumbered |
| check the model holds | `david check` | an `approved` requirement without rationale, links or criteria is refused here, not at delivery |
| pick the first thing | `david next` | advisory: one action, why, files to read, fixed steps |

**Cut (once):**

| step | command | why |
|---|---|---|
| progress | `david status` | what this version contains, computed |
| evidence audit | `david check` | a `passed` criterion needs evidence that resolves — this is the release gate |
| health | `david doctor` | unmanaged Markdown, duplicate IDs, stale guides |
| freeze | `git tag v1.1.0`; bump the PRD revision line; one release-note `DOC` | the frozen PRD is `git show v1.1.0:docs/PRD.md`; do not copy it |
| defer honestly | put unmeasured acceptance in the CHANGELOG as known limitations, and open a card targeted at the next version | a deferral nobody can read is a silent drop |

**Patch releases** follow the same loop plus one rule: a bug is either **wrong evidence** (fix the
criterion's evidence and state) or **new behaviour** (amend the criterion, or add one). A fix that
touches neither leaves no record of what was accepted, which is how silent regressions begin.

## 3. Per task — almost nothing

| step | command | frequency |
|---|---|---|
| cite what it flips | `product: R21` in the card body | every card, free |
| prove the edited file is legal | `david validate <file>` | every card that touched an item file |
| move the state it earned | `david set R21 state=in_progress` (or `done`, once criteria pass with evidence) | only when the card changed a state |
| confirm nothing else broke | `david check` | every card, or in CI |

`status` and `next` are **not** per-task tools. They are for deciding, not for reporting.

---

## Rules that keep this small

- **No `F#` or `S#` per task.** Create a feature when a dependency ordering genuinely exists or
  several requirements ship together; create a spec when a contract is negotiated. Never as filing.
- **No `R#` for an internal refactor.** Unchanged behaviour means the card and its tests are the
  whole record.
- **A criterion that cannot be met becomes a review item**, not a quiet edit.
- **One command per task, one pass per version.** If a step produces no decision, delete the step.
- **Measured acceptance (agent trials, wall-clock) belongs to the version loop**, recorded once in a
  measurements document, `UNKNOWN` until someone runs it. Never invent a number to close a measure.

## Where the detail lives

- `docs/ARCHITECTURE.md` — the design and the decisions behind each rule (A1–A14).
- `docs/PRD.md` — requirements, states, the workflow loop, success measures.
- `docs/json-contract.md` — the exact `--json` shape of every read verb.
- `docs/adoption.md` — how to measure whether this workflow actually helps an agent.
