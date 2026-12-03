# david

A product-manager CLI for repositories worked on by AI coding agents and people.

`david` keeps a project's requirements, features, specs, reviews and documents as plain YAML and Markdown files in the repository, validates them against JSON Schemas, and gives you a command line to create, check and read them. It tells an agent where the project is, what to do next, and where a human has to decide. It is one static binary with no runtime, no database, no network access and no language model.

## Why

Coding agents navigate a repository by reading its files. Product knowledge kept in a database, a chat or a tracker is invisible to them; prose specs with no fixed shape cannot be checked; and a decision made in one session is lost in the next. `david` puts the product model where agents already look, keeps the shape strict so a tool can validate it, and turns open decisions into review items that block the work depending on them.

## Install

### 1. The install script (recommended)

```sh
sh scripts/install.sh                 # latest release, into the first writable PATH dir
sh scripts/install.sh --version 1.0.0 # a pinned release
sh scripts/install.sh --dest ~/bin    # somewhere specific
```

It downloads the archive for this OS and architecture, **verifies it against the release's `checksums.txt`**, installs the binary, and prints `david version`. Running it again is the update. `sh scripts/install.sh --help` lists the flags; if it reports that the destination is not on `PATH`, see [macOS: get `david` on your PATH](#macos-get-david-on-your-path).

### 2. Prebuilt archive, by hand

Each release publishes four archives and one checksum file:

```
david_1.0.0_darwin_arm64.tar.gz    david_1.0.0_linux_arm64.tar.gz
david_1.0.0_darwin_amd64.tar.gz    david_1.0.0_linux_amd64.tar.gz
checksums.txt
```

```sh
VERSION=1.0.0
OS=$(uname -s | tr '[:upper:]' '[:lower:]')     # darwin or linux
ARCH=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
BASE="https://github.com/algoboy-kevin/go-david/releases/download/v$VERSION"

curl -fsSLO "$BASE/david_${VERSION}_${OS}_${ARCH}.tar.gz"
curl -fsSLO "$BASE/checksums.txt"
shasum -a 256 -c checksums.txt --ignore-missing    # sha256sum -c on Linux
tar -xzf "david_${VERSION}_${OS}_${ARCH}.tar.gz"
sudo install -m 0755 david /usr/local/bin/david
david version
```

The binary is static (`CGO_ENABLED=0`), so it runs on a stock macOS or glibc Linux with nothing else installed.

### 3. Go toolchain

Requires Go 1.26 or newer (the floor set by the `go` line in `go.mod`).

```sh
go install github.com/algoboy-kevin/go-david/cmd/david@v1.0.0
```

`@latest` also works once a release is tagged. The binary lands in `$(go env GOPATH)/bin`; make sure that directory is on `PATH`.

### 4. From a checkout

```sh
git clone https://github.com/algoboy-kevin/go-david
cd go-david
make build          # writes ./david (GOFLAGS=-mod=readonly go build -o david ./cmd/david)
make test           # the gates CI runs: gofmt, vet, build, go test -race
```

### 5. Shell completion and the pre-commit hook (optional)

```sh
david completion zsh > "${fpath[1]}/_david"     # bash, zsh, fish, powershell
david hook install                              # refuse a commit that fails david check
```

`david version` prints `david v1.0.0 (<commit>) go1.26.5` — the commit is there so a bug report can name the exact build.

## macOS: get `david` on your PATH

`install.sh` puts the binary in a writable PATH directory when it can find one. If it cannot, or if you built from the repository yourself, this is the whole job — pick where the binary lives, then tell zsh about that directory.

**Build from the repository and install to `~/bin`:**

```sh
git clone https://github.com/algoboy-kevin/go-david
cd go-david
make build                                   # ./david in the checkout
mkdir -p ~/bin
install -m 0755 david ~/bin/david
```

**Add that directory to your shell.** macOS `zsh` reads `~/.zshrc` for every interactive shell:

```sh
echo 'export PATH="$HOME/bin:$PATH"' >> ~/.zshrc
source ~/.zshrc                              # or open a new terminal tab
which david                                  # /Users/you/bin/david
david version                                # david v1.0.0 (23c113e) go1.26.11
```

If you put the binary somewhere else, export that directory instead: `install.sh --dest ~/.local/bin` → `export PATH="$HOME/.local/bin:$PATH"`; `go install` → `export PATH="$(go env GOPATH)/bin:$PATH"`.

**`~/.zshrc` versus `~/.zshenv`.** `~/.zshrc` is read by *interactive* shells, which covers your terminal and every agent that starts one. Non-interactive `sh -c` runs, cron jobs, and GUI apps launched from Finder do not read it. If something still cannot find `david` after `source ~/.zshrc`, put the same `export PATH=...` line in `~/.zshenv` instead — zsh reads that file for every shell, interactive or not.

**Undo.** Remove the `export PATH` line from the file you added it to, then delete the binary (`rm ~/bin/david`). Nothing else is installed: no daemon, no config in `$HOME`, no completion file unless you asked for one.

## Updating

`david` has no network access at runtime and never updates itself. Ask it what you have, then install the newer release the same way you installed the first one:

```sh
david version                    # david v1.0.0 (23c113e) go1.26.11
sh scripts/install.sh            # the latest release, checksum-verified
```

If you installed with `go install`, update with the toolchain instead:

```sh
go install github.com/algoboy-kevin/go-david/cmd/david@latest
```

Pin a version when a project depends on exact behaviour: `--version 1.0.0` for the script, `@v1.0.0` for `go install`. Nothing in a workspace is tied to the binary version — `.david/config.yaml` carries `schema_version` for the on-disk shape, and `david check` reports `schema_version_unsupported` if a workspace needs a newer `david` than the one you are running.

## Quickstart: your first workspace

Run this inside the repository you want to describe. Nothing leaves the machine.

```sh
cd my-project
david init
```

`init` writes `.david/config.yaml`, `.david/schema/*.json`, `.david/guides/*.md`, empty `docs/{requirements,features,specs,reviews,supporting}/` and one managed block in `AGENTS.md`. It never overwrites a file that exists; `--dry-run` prints what it would do, `--no-agents-md` skips the block, and `--docs-root` moves the docs tree.

Then create your first requirement and read what it asks for:

```sh
david new R "Reconnect when the feed drops"
# created docs/requirements/R1-reconnect-when-the-feed-drops.yaml

david show R1
```

Edit the file — a requirement is a statement, a rationale and one or more criteria. Evidence is a **quoted line plus `file:line` at a named revision**; the word `passed` on its own is never evidence:

```yaml
statement: The client reconnects within 5 s when the feed drops.
rationale: A silent drop leaves the viewer on a frozen picture.
criteria:
  - id: R1.1
    text: reconnects within 5 s of a drop
    state: passed
    evidence_level: unit
    evidence: '"if r.attempts < 3 {" -- internal/feed/reconnect_test.go:48'
```

The evidence value is a YAML scalar that contains the double-quoted line, so single-quote the scalar (the JSON-escaped double-quoted form works too). A bare `if ...` value is free text: `david check` rejects it.

Now run the loop. This is the whole product:

```sh
david validate     # every file against its schema; each problem names the field and the fix
david check        # references, duplicate ids, cycles, state gates, evidence that does not resolve
david status       # counts per kind, progress per phase, pending reviews, the next action, problems
david next         # the one next action, why it is next, and which files to read
```

Exit codes are the same everywhere: **0** nothing to report, **1** findings (validate/check) or "not clean" (status), **2** a usage or configuration error. That makes every verb usable in CI without parsing text.

When the work is done, move the item on — `david set` is the only way a state changes, and it refuses a state the gates have not earned:

```sh
david set R1 state=approved
david set R1 state=done          # refused unless every criterion is passed or waived
```

Commit `.david/` and `docs/` with the code. That is the entire setup: a teammate or an agent clones the repository and has the same product model, with no service to reach.

## Day to day

Three moments, and nothing else:

| Moment | Command | What it settles |
|---|---|---|
| Once per repository | `david init` | the workspace, the schemas and the AGENTS.md block |
| Once per version | `david list --phase v1.1`, `david graph`, `david review` | which requirements belong to the release, what depends on what, which decisions are open |
| Every task | `david next` → edit files → `david validate` → `david check` → `david set` | one card, one state change, one decision recorded |

`david status --json` and `david next --json` are what an agent loop should call: the envelope carries the action, the reason, the files to read and the problems, in a shape documented in [docs/json-contract.md](docs/json-contract.md).

```sh
david status --json | jq -r '.next.action, .next.item'   # the same envelope as next, plus counts
david next --json | jq -r '.actions[0].steps'
david check --json --strict | jq '.findings[] | "\(.severity) \(.code) \(.ref)"'
```

Two rules that save time:

- **Read the files, not your memory.** `list`, `show` and `trace` are conveniences over `grep`; the YAML is the truth.
- **Never write `verified`.** It is derived by `david check` from the evidence, and `set` refuses it; the same holds for any state a gate decides.

Optional: `david sync --cards cards.json` compares the states in `.david` with an external card file and prints proposals — it is read-only and always reports `writes: 0`, so a tracker can be driven from the repository without giving david write access to it.

## Commands

The table is taken from `david --help` and `david <verb> --help` for this build. Every verb accepts `-h, --help`, and every read verb accepts `--json`.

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

`lint` and `verify` are historical spellings of `check`, kept as aliases for PRD D5; they take check's flags, print byte-identical output and do not appear in `--help`.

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
