# david

A product-manager CLI for repositories worked on by AI coding agents (and by people).

`david` keeps a project's requirements, features, acceptance criteria and specs as plain files in the repository, in a strict, validated format, and gives you a small command line to create, check and read them. It is a single binary with no runtime and no database.

> **Status: pre-release, design phase.** There is no code yet. The product requirements are in [docs/PRD.md](docs/PRD.md). Nothing below is installable today; the commands shown are the planned interface.

## Why

Coding agents navigate a repository by reading its files. Product knowledge that lives in a database, a chat or a tracker is invisible to them, and prose specs with no fixed shape cannot be checked. `david` puts the product model where agents already look, makes the shape strict so a tool can validate it, and keeps the free prose to a summary and a body.

## Planned interface

```
david init                 # create the workspace config, schemas, docs skeleton and an AGENTS.md block
david new R "Reconnect on feed drop"   # scaffold one new item with the next free ID
david validate             # check each file against its schema
david check                # check the whole workspace: links, states, evidence
david sync --cards cards.json   # show what the cards imply for each item's state
david list R               # one line per requirement
david show R14             # one item in full
david trace R14            # everything connected to one item
david next                 # what can be worked on now
david graph                # the feature dependency graph
```

Install (planned): `go install github.com/algoboy-kevin/go-david/cmd/david@latest`, or a release binary for macOS and Linux.

## Documents

- [docs/PRD.md](docs/PRD.md): the product requirements for v1.0.0.

## License

MIT, see [LICENSE](LICENSE).
