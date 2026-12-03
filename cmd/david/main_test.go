package main

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

// registeredVerb checks the cobra root, not a verb table: a verb absent from
// the root answers "unknown command" in the shipped binary.
func registeredVerb(name string) bool {
	for _, c := range newRootCmd(io.Discard, io.Discard).Commands() {
		if c.Name() == name {
			return true
		}
	}
	return false
}

// wantUsage pins cobra's root help screen byte for byte.
const wantUsage = "david - manage a project's product documents as files\n" +
	"\n" +
	"Usage:\n" +
	"  david [command]\n" +
	"\n" +
	"Available Commands:\n" +
	"  check       check references, duplicate IDs and dependency cycles\n" +
	"  completion  Generate the autocompletion script for the specified shell\n" +
	"  doctor      report workspace health and unmanaged Markdown (read-only)\n" +
	"  evidence    manage evidence citations (rebase a moved quote)\n" +
	"  gate        print the acceptance verdict for a release phase (read-only)\n" +
	"  graph       print the feature dependency graph\n" +
	"  help        Help about any command\n" +
	"  hook        manage the optional pre-commit hook\n" +
	"  init        create the workspace skeleton and config\n" +
	"  list        print one line per item\n" +
	"  new         scaffold one item with the next free ID\n" +
	"  next        print the next action, why, which files to read and the fixed steps\n" +
	"  pass        record a criterion's evidence and mark it passed\n" +
	"  review      print pending reviews or one review's detail\n" +
	"  set         change one item's state in place, after the state gate passes\n" +
	"  show        print one item's detail or body\n" +
	"  status      print the dashboard: counts, progress, reviews, next action and problems\n" +
	"  sync        compare stored states with cards and print read-only proposals\n" +
	"  trace       print the connected tree for one item\n" +
	"  validate    check item files against their schema\n" +
	"  version     print the version\n" +
	"\n" +
	"Flags:\n" +
	"  -h, --help   help for david\n" +
	"\n" +
	"Use \"david [command] --help\" for more information about a command.\n"

const unknownVersionFix = "fix: run 'david --help' for the list of commands\n"

// TestCompletionRegistered pins the A8 completion verb, which cobra supplies.
func TestCompletionRegistered(t *testing.T) {
	if !registeredVerb("completion") {
		t.Fatal("cobra root does not register completion")
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"completion", "bash"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("completion bash = %d, want %d (stderr %q)", code, exitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "bash completion V2 for david") && !strings.Contains(stdout.String(), "complete -o default") {
		t.Fatalf("completion bash stdout does not look like a script: %.120q", stdout.String())
	}
}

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
			// -- ends flag parsing: --json is a positional here, so version
			// refuses it instead of printing JSON.
			name:       "version terminator",
			args:       []string{"version", "--", "--json"},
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
