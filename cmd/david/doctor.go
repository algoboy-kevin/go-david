package main

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/block"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// doctorFlags is the single set of options doctor parses from pflag (A8).
type doctorFlags struct {
	showJSON *bool
}

// bindDoctorFlags binds `david doctor [--json]` to pflag.
func bindDoctorFlags(fs *pflag.FlagSet) *doctorFlags {
	return &doctorFlags{
		showJSON: bindBool(fs, "json", false, "print one schema:1 JSON object"),
	}
}

const doctorFlagFix = "pass --json"

func newDoctorCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "report workspace health and unmanaged Markdown (read-only)",
		Long: "doctor reports the workspace it found, its schema version and docs\n" +
			"root, the managed AGENTS.md block state and whether a git remote is\n" +
			"present. It lists Markdown under the docs root with no front-matter id\n" +
			"together with the id such a file would need, and duplicate ids from\n" +
			"the workspace index. It is read-only: it writes no file, ever.",
		Example: "  david doctor\n" +
			"  david doctor --json",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("doctor", doctorFlagFix))
	fl := bindDoctorFlags(cmd.Flags())
	cmd.RunE = verbRun("doctor", func(_ *cobra.Command, positional []string) int {
		return runDoctorBody(fl, positional, cmd.OutOrStdout(), cmd.ErrOrStderr(), gitRemotePresent)
	})
	return cmd
}

// runDoctor is the injectable I/O entry point. The parent registers
// newDoctorCmd() in cli.go; runDoctorExit is its env-based adapter.
func runDoctor(args []string, stdout, stderr io.Writer) int {
	return executeCommand(newDoctorCmd(), args, stdout, stderr)
}

func runDoctorExit(e env, args []string) int { return runDoctor(args, e.Stdout, e.Stderr) }

// gitRemotePresent asks local git for configured remotes. It reads git config
// only: no fetch, no network and no write. A git that is missing or refuses
// the query answers "no" rather than making doctor fail.
func gitRemotePresent(dir string) bool {
	cmd := exec.Command("git", "remote")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) != "" {
			return true
		}
	}
	return false
}

// runDoctorBody is the only I/O in this verb. It reads the workspace through
// the injected source and hands every rule to the pure workspace package.
// Exit codes follow A8: 0 a report, 2 cannot run.
func runDoctorBody(fl *doctorFlags, positional []string, stdout, stderr io.Writer, remote func(string) bool) int {
	if len(positional) != 0 {
		fmt.Fprintf(stderr, "david doctor: takes no arguments, got %d\nfix: run david doctor with flags only\n", len(positional))
		return exitUsage
	}

	src, err := NewSource(".")
	if err != nil {
		fmt.Fprintf(stderr, "david doctor: %v\nfix: run david doctor inside a git repository\n", err)
		return exitUsage
	}
	ws, err := workspace.Find(src, ".")
	if err != nil {
		var cfgErr *workspace.ConfigError
		if errors.As(err, &cfgErr) {
			for _, p := range cfgErr.Problems {
				fmt.Fprintln(stderr, p.String())
			}
			fmt.Fprintln(stderr, "fix: correct .david/config.yaml, then run david doctor again")
			return exitUsage
		}
		fmt.Fprintf(stderr, "david doctor: %v\nfix: run david init in this repository\n", err)
		return exitUsage
	}

	// The managed block state is a pure Locate over the injected file bytes.
	agents := ws.Config.AgentsMD
	if agents == "" {
		agents = "AGENTS.md"
	}
	if ws.Root != "." && ws.Root != "" {
		agents = path.Join(ws.Root, agents)
	}
	state := block.StateAbsent
	if ws.Config.AgentsMD != "none" {
		if data, err := src.Read(agents); err == nil {
			state, _ = block.Locate(data)
		}
	}

	hasRemote := remote != nil && remote(".")

	// A front-matter-less Markdown file may not decode as an item, so doctor
	// tolerates load problems: its job is to list those files, not to refuse
	// the whole report. The index still uses the shared loader for every item
	// that does decode, so duplicate ids come from the same source as check.
	items, _ := loadItems(src)
	paths, err := src.List()
	if err != nil {
		fmt.Fprintf(stderr, "david doctor: list workspace: %v\nfix: check the workspace is readable\n", err)
		return exitUsage
	}
	idx, _ := workspace.BuildIndex(buildRefItems(items, itemFiles(paths)))

	report, err := workspace.Doctor(src, ws, idx, string(state), hasRemote)
	if err != nil {
		fmt.Fprintf(stderr, "david doctor: %v\nfix: check the workspace is readable\n", err)
		return exitUsage
	}

	if *fl.showJSON {
		b, err := workspace.RenderDoctorJSON(report)
		if err != nil {
			fmt.Fprintf(stderr, "david doctor: render json: %v\n", err)
			return exitUsage
		}
		fmt.Fprintf(stdout, "%s\n", b)
	} else {
		fmt.Fprint(stdout, workspace.RenderDoctorText(report))
	}
	return exitOK
}
