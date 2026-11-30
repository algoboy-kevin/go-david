package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/algoboy-kevin/go-david/internal/ids"
	"github.com/algoboy-kevin/go-david/internal/template"
)

const initHelp = `david init - create the workspace skeleton, idempotently

usage: david init [--dry-run] [--docs-root PATH] [--yes] [--gates strict] [--no-agents-md]

  --dry-run        print what would be created or skipped; write nothing
  --docs-root PATH set docs_root in the config (default "docs")
  --yes            write without a terminal confirmation
  --gates strict    write approval_gates: [strict] into the config
  --no-agents-md    accepted but changes nothing yet: GD-20 owns the managed
                    AGENTS.md block, so this run never writes AGENTS.md or guides

Existing files and directories are never moved or overwritten: they are skipped.
When stdout is not a terminal and --yes is absent, init only previews.
`

// initStdoutIsTerminal answers whether the real stdout is a terminal. It is a
// variable so a test can substitute the answer and exercise both paths without
// a pty; all output still goes through the env.Stdout writer.
var initStdoutIsTerminal = func() bool {
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

type initFlags struct {
	dryRun     *bool
	docsRoot   *string
	yes        *bool
	gates      *string
	noAgentsMD *bool
}

func newInitFlagSet() (*flag.FlagSet, initFlags) {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs, initFlags{
		dryRun:     fs.Bool("dry-run", false, "print the plan without writing"),
		docsRoot:   fs.String("docs-root", "docs", "docs root written to the config"),
		yes:        fs.Bool("yes", false, "write without a terminal confirmation"),
		gates:      fs.String("gates", "", "approval-gate preset: strict"),
		noAgentsMD: fs.Bool("no-agents-md", false, "accepted; changes nothing yet (GD-20 owns the block)"),
	}
}

// runInitExit adapts init to the dispatcher's env. The parent registers this
// adapter in cli.go's verbs(); this file does not edit that list.
func runInitExit(e env, args []string) int { return runInit(args, e.Stdout, e.Stderr) }

func initUsage(stderr io.Writer, message, fix string) int {
	fmt.Fprintf(stderr, "david init: %s\n", message)
	fmt.Fprintf(stderr, "fix: %s\n", fix)
	return exitUsage
}

// initStep is one planned write. The plan is fully decided before anything is
// written, so a preview and a real run print exactly the same lines.
type initStep struct {
	path   string // repo-relative, slash separated
	isDir  bool
	create bool
	file   template.File // zero for a directory step
}

// runInit is the I/O half: it finds the repository, builds the pure skeleton,
// plans each write against the disk, honours the terminal/dry-run rule and then
// creates only the paths that do not exist yet.
func runInit(args []string, stdout, stderr io.Writer) int {
	fs, fl := newInitFlagSet()
	for _, a := range args {
		if a == "--help" || a == "-h" || a == "-help" {
			fmt.Fprint(stdout, initHelp)
			return exitOK
		}
	}
	if _, err := parseInterspersed(fs, args); err != nil {
		return initUsage(stderr, err.Error(), "use david init [--dry-run] [--docs-root PATH] [--yes] [--gates strict]")
	}
	_ = fl.noAgentsMD // accepted for compatibility; the managed block is GD-20.

	var gates []string
	switch *fl.gates {
	case "":
	case "strict":
		gates = []string{"strict"}
	default:
		return initUsage(stderr, fmt.Sprintf("unknown --gates value %q", *fl.gates), "use --gates strict, or omit the flag")
	}
	docsRoot := *fl.docsRoot
	if docsRoot == "" {
		docsRoot = "docs"
	}

	src, err := NewSource(".")
	if err != nil {
		return initUsage(stderr, err.Error(), "run david init inside a git repository")
	}
	root := "."
	if fsrc, ok := src.(*fsSource); ok && fsrc.root != "" {
		root = fsrc.root
	}

	base := filepath.Base(root)
	cfg := template.SkeletonConfig{
		Slug:          ids.Slug(base),
		Name:          initTitleCase(strings.ReplaceAll(base, "-", " ")),
		DocsRoot:      docsRoot,
		ReleaseBranch: "main",
		AgentsMD:      "AGENTS.md",
		Gates:         gates,
		Statuses:      map[string]string{"todo": "active", "in_progress": "active"},
		Phases:        nil,
	}

	plan := initPlan(root, template.Skeleton(cfg), template.Dirs(cfg.DocsRoot))
	for _, step := range plan {
		label := step.path
		if step.isDir {
			label += "/"
		}
		if step.create {
			fmt.Fprintf(stdout, "create  %s\n", label)
		} else {
			fmt.Fprintf(stdout, "skip  %s\n", label)
		}
	}

	if *fl.dryRun || (!*fl.yes && !initStdoutIsTerminal()) {
		if !*fl.dryRun {
			fmt.Fprintln(stdout, "fix: re-run with --yes to write")
		}
		return exitOK
	}

	created, skipped := 0, 0
	for _, step := range plan {
		if !step.create {
			skipped++
			continue
		}
		target := filepath.Join(root, filepath.FromSlash(step.path))
		if step.isDir {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return initUsage(stderr, fmt.Sprintf("create %s: %v", step.path, err), "check that the repository is writable")
			}
		} else {
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return initUsage(stderr, fmt.Sprintf("create %s: %v", filepath.Dir(step.path), err), "check that the repository is writable")
			}
			if err := atomicCreate(target, step.file.Data); err != nil {
				if errors.Is(err, os.ErrExist) {
					// A path appeared between the plan and the write: leave it alone.
					skipped++
					continue
				}
				return initUsage(stderr, fmt.Sprintf("create %s: %v", step.path, err), "check that the repository is writable")
			}
			if err := os.Chmod(target, step.file.Mode); err != nil {
				return initUsage(stderr, fmt.Sprintf("chmod %s: %v", step.path, err), "check that the repository is writable")
			}
		}
		created++
	}
	// The summary is printed on every run, including a no-op second run: a
	// script that calls init always gets one machine-readable status line, and
	// "init: 0 created, N skipped" is the honest answer to "did anything happen".
	fmt.Fprintf(stdout, "init: %d created, %d skipped\n", created, skipped)
	return exitOK
}

// initPlan decides create versus skip for every candidate path using Lstat, so
// a symlink or a non-regular entry counts as existing and is never replaced.
func initPlan(root string, files []template.File, dirs []string) []initStep {
	steps := make([]initStep, 0, len(files)+len(dirs))
	for _, f := range files {
		_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(f.Path)))
		steps = append(steps, initStep{path: f.Path, create: errors.Is(err, os.ErrNotExist), file: f})
	}
	for _, d := range dirs {
		_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(d)))
		steps = append(steps, initStep{path: d, isDir: true, create: errors.Is(err, os.ErrNotExist)})
	}
	return steps
}

// initTitleCase upper-cases the first rune of each whitespace-separated word.
func initTitleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		r := []rune(w)
		if len(r) == 0 {
			continue
		}
		words[i] = string(unicode.ToUpper(r[0])) + string(r[1:])
	}
	return strings.Join(words, " ")
}
