package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
)

type versionInfo struct {
	Version  string `json:"version"`  // module version, or "dev" when "(devel)" or empty
	Commit   string `json:"commit"`   // vcs.revision, or "" if unknown
	Modified bool   `json:"modified"` // vcs.modified == "true"
	Go       string `json:"go"`       // runtime.Version() or bi.GoVersion
}

func versionFromBuildInfo(bi *debug.BuildInfo, ok bool) versionInfo {
	v := versionInfo{Version: "dev", Go: runtime.Version()}
	if !ok || bi == nil {
		return v
	}
	if bi.GoVersion != "" {
		v.Go = bi.GoVersion
	}
	if bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		v.Version = bi.Main.Version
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

func newVersionFlagSet() (*flag.FlagSet, *bool) {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	showJSON := fs.Bool("json", false, "print one line of JSON")
	return fs, showJSON
}

func runVersion(e env, args []string) error {
	fs, showJSON := newVersionFlagSet()
	for _, a := range args {
		if a == "--help" || a == "-h" || a == "-help" {
			fs.SetOutput(e.Stdout)
			_ = fs.Parse([]string{"--help"})
			return nil
		}
	}

	positional, err := parseInterspersed(fs, args)
	if err != nil {
		return usageErrorf("%v", err)
	}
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
