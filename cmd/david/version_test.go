package main

import (
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

func TestVersionFromBuildInfo(t *testing.T) {
	const revision = "3f9a1c2b4d5e6f708192a3b4c5d6e7f8091a2b3c" // 40 chars
	tests := []struct {
		name         string
		bi           *debug.BuildInfo
		ok           bool
		wantVersion  string
		wantCommit   string
		wantModified bool
		wantGo       string
		wantText     string
	}{
		{
			name:        "no build info",
			bi:          nil,
			ok:          false,
			wantVersion: "dev",
			wantGo:      runtime.Version(),
			wantText:    "david dev " + runtime.Version(),
		},
		{
			name:        "devel version",
			bi:          &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}, GoVersion: "go1.26.5"},
			ok:          true,
			wantVersion: "dev",
			wantGo:      "go1.26.5",
			wantText:    "david dev go1.26.5",
		},
		{
			name:        "empty version",
			bi:          &debug.BuildInfo{Main: debug.Module{Version: ""}, GoVersion: "go1.26.5"},
			ok:          true,
			wantVersion: "dev",
			wantGo:      "go1.26.5",
			wantText:    "david dev go1.26.5",
		},
		{
			name:        "real version",
			bi:          &debug.BuildInfo{Main: debug.Module{Version: "v0.1.0"}, GoVersion: "go1.26.5"},
			ok:          true,
			wantVersion: "v0.1.0",
			wantGo:      "go1.26.5",
			wantText:    "david v0.1.0 go1.26.5",
		},
		{
			name: "revision and modified",
			bi: &debug.BuildInfo{
				Main:      debug.Module{Version: "(devel)"},
				GoVersion: "go1.26.5",
				Settings: []debug.BuildSetting{
					{Key: "vcs.revision", Value: revision},
					{Key: "vcs.modified", Value: "true"},
				},
			},
			ok:           true,
			wantVersion:  "dev",
			wantCommit:   revision,
			wantModified: true,
			wantGo:       "go1.26.5",
			wantText:     "david dev (3f9a1c2, modified) go1.26.5",
		},
		{
			name: "no revision",
			bi: &debug.BuildInfo{
				Main:      debug.Module{Version: "(devel)"},
				GoVersion: "go1.26.5",
				Settings: []debug.BuildSetting{
					{Key: "vcs.modified", Value: "false"},
				},
			},
			ok:          true,
			wantVersion: "dev",
			wantGo:      "go1.26.5",
			wantText:    "david dev go1.26.5",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := versionFromBuildInfo(tc.bi, tc.ok)
			if got.Version != tc.wantVersion {
				t.Fatalf("Version = %q, want %q", got.Version, tc.wantVersion)
			}
			if got.Commit != tc.wantCommit {
				t.Fatalf("Commit = %q, want %q", got.Commit, tc.wantCommit)
			}
			if got.Modified != tc.wantModified {
				t.Fatalf("Modified = %v, want %v", got.Modified, tc.wantModified)
			}
			if got.Go != tc.wantGo {
				t.Fatalf("Go = %q, want %q", got.Go, tc.wantGo)
			}
			if text := got.text(); text != tc.wantText {
				t.Fatalf("text() = %q, want %q", text, tc.wantText)
			}
			if tc.wantCommit != "" && strings.Contains(got.text(), tc.wantCommit) {
				t.Fatalf("text() = %q contains the full commit %q, want at most 7 chars", got.text(), tc.wantCommit)
			}
		})
	}
}
