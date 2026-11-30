package main

import (
	"encoding/json"
	"fmt"
	"runtime"
	"runtime/debug"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type versionInfo struct {
	Version  string `json:"version"`  // module version, or "dev" when "(devel)" or empty
	Commit   string `json:"commit"`   // vcs.revision, or "" if unknown
	Modified bool   `json:"modified"` // vcs.modified == "true"
	Go       string `json:"go"`       // runtime.Version() or bi.GoVersion
}

// linkerVersion is set by the linker for release builds, e.g.
// -ldflags "-X main.linkerVersion=v1.0.0". It is the fallback used only when
// debug.BuildInfo reports "(devel)" (a build without a module version tag).
// It is the one package-level var the no-package-var rule accepts: the linker sets it.
var linkerVersion string

func versionFromBuildInfo(bi *debug.BuildInfo, ok bool) versionInfo {
	v := versionInfo{Version: "dev", Go: runtime.Version()}
	if !ok || bi == nil {
		if linkerVersion != "" {
			v.Version = linkerVersion
		}
		return v
	}
	if bi.GoVersion != "" {
		v.Go = bi.GoVersion
	}
	if bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		v.Version = bi.Main.Version
	} else if linkerVersion != "" {
		v.Version = linkerVersion
	}
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			v.Commit = s.Value
		case "vcs.modified":
			v.Modified = s.Value == "true"
		}
	}
	return v
}

func (v versionInfo) text() string {
	s := "david " + v.Version
	if v.Commit != "" {
		commit := v.Commit
		if len(commit) > 7 {
			commit = commit[:7]
		}
		s += " (" + commit
		if v.Modified {
			s += ", modified"
		}
		s += ")"
	}
	return s + " " + v.Go
}

// versionJSON fixes the field order of the public --json envelope.
type versionJSON struct {
	Schema   int    `json:"schema"`
	Command  string `json:"command"`
	OK       bool   `json:"ok"`
	Version  string `json:"version"`
	Commit   string `json:"commit"`
	Modified bool   `json:"modified"`
	Go       string `json:"go"`
}

// versionFlags is the single set of options version parses from pflag.
type versionFlags struct{ showJSON *bool }

// bindVersionFlags binds `david version [--json]` (A8) to pflag.
func bindVersionFlags(fs *pflag.FlagSet) *versionFlags {
	return &versionFlags{showJSON: bindBool(fs, "json", false, "print one line of JSON")}
}

func newVersionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "version",
		Short:         "print the version",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("version", ""))
	fl := bindVersionFlags(cmd.Flags())
	cmd.RunE = verbRunErr("version", func(c *cobra.Command, positional []string) error {
		return runVersionBody(fl, env{Stdout: c.OutOrStdout(), Stderr: c.ErrOrStderr()}, positional)
	})
	return cmd
}

func runVersion(e env, args []string) error {
	code := executeCommand(newVersionCmd(), args, e.Stdout, e.Stderr)
	if code == exitOK {
		return nil
	}
	return &exitStatus{code: code}
}

func runVersionBody(fl *versionFlags, e env, positional []string) error {
	showJSON := fl.showJSON
	if len(positional) > 0 {
		return usageErrorf("version takes no arguments")
	}

	bi, ok := debug.ReadBuildInfo()
	v := versionFromBuildInfo(bi, ok)
	if *showJSON {
		b, err := json.Marshal(versionJSON{
			Schema:   1,
			Command:  "version",
			OK:       true,
			Version:  v.Version,
			Commit:   v.Commit,
			Modified: v.Modified,
			Go:       v.Go,
		})
		if err != nil {
			return err
		}
		fmt.Fprintf(e.Stdout, "%s\n", b)
		return nil
	}
	fmt.Fprintln(e.Stdout, v.text())
	return nil
}
