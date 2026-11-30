# david

A product-manager CLI for repositories worked on by AI coding agents and people.

`david` keeps a project's requirements, features, specs, reviews and documents as plain YAML and Markdown files in the repository, validates them against JSON Schemas, and gives you a command line to create, check and read them. It tells an agent where the project is, what to do next, and where a human has to decide. It is one static binary with no runtime, no database, no network access and no language model.

## Why

Coding agents navigate a repository by reading its files. Product knowledge kept in a database, a chat or a tracker is invisible to them; prose specs with no fixed shape cannot be checked; and a decision made in one session is lost in the next. `david` puts the product model where agents already look, keeps the shape strict so a tool can validate it, and turns open decisions into review items that block the work depending on them.

## Install

Requires Go 1.26 or newer (the floor set by the `go` line in `go.mod`).

```sh
go install github.com/algoboy-kevin/go-david/cmd/david@latest
```

From a checkout, for a local binary:

```sh
make build              # writes ./david (GOFLAGS=-mod=readonly go build -o david ./cmd/david)
```

Release binaries for macOS and Linux on arm64 and amd64 are built by GoReleaser through `scripts/release.sh`. A local snapshot of all four targets needs `goreleaser` on your PATH:

```sh
scripts/release.sh --snapshot
```

No release has been tagged yet, so `@latest` has no release to resolve to until the first tag is cut.

## The 60-second path

```sh
david init                 # .david/ config and schemas, docs skeleton, guides, AGENTS.md block
# edit docs/requirements/R1-*.yaml: write the statement, a criterion and a feature link
david validate             # each file against its schema
david check                # links, duplicate IDs, cycles, state gates
david next                 # the one next action, why, and which files to read
```

`david new R "Reconnect on feed drop"` scaffolds the next free requirement ID. `init` never overwrites an existing file, and `--dry-run` previews what it would write.

## Commands

The table is taken from `david --help` and `david <verb> --help` for this build. Every verb also accepts `-h, --help`.

| Verb | What it does | Flags |
|---|---|---|
| `check` | check references, duplicate IDs and dependency cycles | `--diff`, `--format`, `--json`, `--rev`, `--strict` |
| `completion` | Generate the autocompletion script for the specified shell | (subcommands `bash`, `fish`, `powershell`, `zsh`) |
| `doctor` | report workspace health and unmanaged Markdown (read-only) | `--json` |
| `graph` | print the feature dependency graph | `--critical`, `--json` |
| `help` | Help about any command | |
| `hook` | manage the optional pre-commit hook | (subcommand `install`) |
| `init` | create the workspace skeleton and config | `--dry-run`, `--docs-root`, `--yes`, `--gates`, `--no-agents-md`, `--force-agents-md` |
| `list` | print one line per item | `--json`, `--next-id`, `--phase`, `--state` |
| `new` | scaffold one item with the next free ID | `--dry-run`, `--slug` |
| `next` | print the next action, why, which files to read and the fixed steps | `--json`, `--limit`, `--phase` |
| `review` | print pending reviews or one review's detail | `--json` |
| `set` | change one item's state in place, after the state gate passes | `--json` |
| `show` | print one item's detail or body | `--body`, `--json`, `--max-chars`, `--section` |
| `status` | print the dashboard: counts, progress, reviews, next action and problems | `--json` |
| `sync` | compare stored states with cards and print read-only proposals | `--cards`, `--json` |
| `trace` | print the connected tree for one item | `--json` |
| `validate` | check item files against their schema | `--format`, `--json` |
| `version` | print the version | `--json` |

`set` is not in the table. Its code is in the tree (GD-29), but the verb is not registered on the root command in this build, so `david set` reports an unknown command.

## Where the docs live

- [docs/PRD.md](docs/PRD.md): product requirements for v1.0.0.
- [skills/product-workflow/SKILL.md](skills/product-workflow/SKILL.md): the product workflow as an installable agent skill (init once, per version, per task).
- [docs/json-contract.md](docs/json-contract.md): the exact `--json` shape of every read verb, for a UI plugin or any other consumer.
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): package layout, library choices, state gates, commands and tests.
- [docs/adoption.md](docs/adoption.md): the adoption measurement protocol.
- `.david/guides/items.md`, `.david/guides/reviews.md`, `.david/guides/workflow.md`: written into your workspace by `david init`.
- [CONTRIBUTING.md](CONTRIBUTING.md): branches, pull-request rules, gates and Go conventions.
- [AGENTS.md](AGENTS.md): the short rules for AI coding agents working on this repository.

A workspace is plain YAML and Markdown: you can read, edit and review every file without `david` installed.

## License

MIT, see [LICENSE](LICENSE).
