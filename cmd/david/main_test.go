package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const wantUsage = "david - manage a project's product documents as files\n" +
	"usage: david <command> [flags] [arguments]\n" +
	"commands:\n" +
	"  check     check references, duplicate IDs and dependency cycles\n" +
	"  graph     print the feature dependency graph\n" +
	"  init      create the workspace skeleton and config\n" +
	"  list      print one line per item\n" +
	"  new       scaffold one item with the next free ID\n" +
	"  review    print pending reviews or one review's detail\n" +
	"  show      print one item's detail or body\n" +
	"  trace     print the connected tree for one item\n" +
	"  validate  check item files against their schema\n" +
	"  version   print the version\n" +
	"run 'david <command> --help' for a command's flags\n"

const unknownVersionFix = "fix: run 'david --help' for the list of commands\n"

func TestRun(t *testing.T) {
	tests := []struct {
		name             string
		args             []string
		wantCode         int
		wantStdout       string
		wantStderr       string
		stdoutHas        string
		stderrHas        string
		checkVersionLine bool
		checkJSON        bool
	}{
		{
			name:       "no args",
			args:       nil,
			wantCode:   exitUsage,
			wantStdout: "",
			wantStderr: wantUsage,
		},
		{
			name:       "long help",
			args:       []string{"--help"},
			wantCode:   exitOK,
			wantStdout: wantUsage,
			wantStderr: "",
		},
		{
			name:       "short help",
			args:       []string{"-h"},
			wantCode:   exitOK,
			wantStdout: wantUsage,
			wantStderr: "",
		},
		{
			name:       "help verb",
			args:       []string{"help"},
			wantCode:   exitOK,
			wantStdout: wantUsage,
			wantStderr: "",
		},
		{
			name:       "unknown verb",
			args:       []string{"nope"},
			wantCode:   exitUsage,
			wantStdout: "",
			wantStderr: "david: unknown command \"nope\"\n" + unknownVersionFix,
		},
		{
			name:             "version",
			args:             []string{"version"},
			wantCode:         exitOK,
			wantStderr:       "",
			checkVersionLine: true,
		},
		{
			name:       "version json",
			args:       []string{"version", "--json"},
			wantCode:   exitOK,
			wantStderr: "",
			checkJSON:  true,
		},
		{
			name:       "leading flag is a verb name",
			args:       []string{"--json", "version"},
			wantCode:   exitUsage,
			wantStdout: "",
			wantStderr: "david: unknown command \"--json\"\n" + unknownVersionFix,
		},
		{
			name:       "version extra argument",
			args:       []string{"version", "extra"},
			wantCode:   exitUsage,
			wantStdout: "",
			wantStderr: "david version: version takes no arguments\n",
		},
		{
			name:       "version unknown flag",
			args:       []string{"version", "--nope"},
			wantCode:   exitUsage,
			wantStdout: "",
			stderrHas:  "flag provided but not defined: -nope",
		},
		{
			name:       "version help",
			args:       []string{"version", "--help"},
			wantCode:   exitOK,
			wantStderr: "",
			stdoutHas:  "-json",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tc.args, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("run(%q) = %d, want %d (stdout=%q stderr=%q)", tc.args, code, tc.wantCode, stdout.String(), stderr.String())
			}
			out := stdout.String()
			errOut := stderr.String()
			if !tc.checkVersionLine && !tc.checkJSON && tc.stdoutHas == "" && out != tc.wantStdout {
				t.Fatalf("run(%q) stdout = %q, want %q", tc.args, out, tc.wantStdout)
			}
			if tc.stderrHas == "" && errOut != tc.wantStderr {
				t.Fatalf("run(%q) stderr = %q, want %q", tc.args, errOut, tc.wantStderr)
			}
			if tc.stderrHas != "" && !strings.Contains(errOut, tc.stderrHas) {
				t.Fatalf("run(%q) stderr = %q, want it to contain %q", tc.args, errOut, tc.stderrHas)
			}
			if tc.stdoutHas != "" && !strings.Contains(out, tc.stdoutHas) {
				t.Fatalf("run(%q) stdout = %q, want it to contain %q", tc.args, out, tc.stdoutHas)
			}
			if tc.checkVersionLine {
				if !strings.HasPrefix(out, "david ") || !strings.HasSuffix(out, "\n") || strings.Count(out, "\n") != 1 {
					t.Fatalf("run(%q) stdout = %q, want exactly one line starting 'david '", tc.args, out)
				}
			}
			if tc.checkJSON {
				if strings.Count(out, "\n") != 1 || !strings.HasSuffix(out, "\n") {
					t.Fatalf("run(%q) stdout = %q, want exactly one newline-terminated line", tc.args, out)
				}
				var m map[string]any
				if err := json.Unmarshal([]byte(out), &m); err != nil {
					t.Fatalf("run(%q) stdout %q is not JSON: %v", tc.args, out, err)
				}
				if m["schema"] != float64(1) || m["command"] != "version" || m["ok"] != true {
					t.Fatalf("run(%q) JSON = %v, want schema=1 command=version ok=true", tc.args, m)
				}
			}
		})
	}
}
