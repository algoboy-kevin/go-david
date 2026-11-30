# david

A product-manager CLI for repositories worked on by AI coding agents (and by people).

`david` keeps a project's requirements, features, acceptance criteria, specs and review items as plain files in the repository, in a strict, validated format, and gives you a small command line to create, check and read them. It tells an agent where the project is, what to do next, and where a human has to decide. It is a single binary with no runtime, no database and no language model.

> **Status: v1.0.0 in development.** `david validate`, `david list` and `david show` work today; the rest of the interface below is planned and lands slice by slice. The product requirements are in [docs/PRD.md](docs/PRD.md). No release binary is published yet.

## Why

Coding agents navigate a repository by reading its files. Product knowledge that lives in a database, a chat or a tracker is invisible to them, prose specs with no fixed shape cannot be checked, and a decision made in one session is lost in the next. `david` puts the product model where agents already look, makes the shape strict so a tool can validate it, keeps free prose to a summary and a body, and makes open decisions files that block the work that depends on them.

## Planned interface

```
david init                      # workspace config, schemas, docs skeleton, guides and an AGENTS.md block
david doctor                    # is the workspace healthy; what does an existing repo lack
david new R "Reconnect on feed drop"   # scaffold one new item with the next free ID
david validate                  # check each file against its schema
david check                     # check the whole workspace: links, states, evidence, blocked work
david status                    # where the project is: counts, progress, pending decisions
david review                    # what needs a human decision
david next                      # what to do now, why, and which files to read (--json for agents)
david sync --cards cards.json   # show what the cards imply for each item's state
david list R                    # one line per requirement
david show R14                  # one item in full
david trace R14                 # everything connected to one item
david graph                     # the feature dependency graph
```

Install (planned): `go install github.com/algoboy-kevin/go-david/cmd/david@latest`, or a release binary for macOS and Linux.

## Documents

- [docs/PRD.md](docs/PRD.md): the product requirements for v1.0.0.
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): how `david` is built: package layout, library choices with probes, state gates, commands and tests.
- [CONTRIBUTING.md](CONTRIBUTING.md): branches, the pull-request rule, gates and Go conventions.
- [AGENTS.md](AGENTS.md): the short rules for AI coding agents.

## License

MIT, see [LICENSE](LICENSE).
