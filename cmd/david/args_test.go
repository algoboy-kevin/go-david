package main

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// TestCobraInterspersed replaces the deleted parseInterspersed table: the same
// flag-placement cases are now driven through one cobra/pflag command and the
// real dispatcher wrapper. Negative bare positionals are the one deliberate
// difference (pflag treats -5 as shorthand flags); no verb accepts one.
func TestCobraInterspersed(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		wantPos     []string
		wantJSON    bool
		wantSection string
		wantLimit   int
		wantCode    int
		wantErr     string
	}{
		{name: "flags before", args: []string{"--json", "R14"}, wantPos: []string{"R14"}, wantJSON: true, wantCode: exitOK},
		{name: "flags after", args: []string{"R14", "--json"}, wantPos: []string{"R14"}, wantJSON: true, wantCode: exitOK},
		{name: "flags between", args: []string{"a", "--json", "b"}, wantPos: []string{"a", "b"}, wantJSON: true, wantCode: exitOK},
		{name: "single dash flag", args: []string{"-json", "a"}, wantPos: []string{"a"}, wantJSON: true, wantCode: exitOK},
		{name: "double dash terminator", args: []string{"a", "--", "--json", "b"}, wantPos: []string{"a", "--json", "b"}, wantCode: exitOK},
		{name: "lone dash", args: []string{"-", "x"}, wantPos: []string{"-", "x"}, wantCode: exitOK},
		{name: "bare negative positional rejected by pflag", args: []string{"-5", "x"}, wantCode: exitUsage, wantErr: "unknown shorthand flag: '5' in -5"},
		{name: "equals form", args: []string{"--section=x", "a"}, wantPos: []string{"a"}, wantSection: "x", wantCode: exitOK},
		{name: "single dash equals form", args: []string{"-section=y", "a"}, wantPos: []string{"a"}, wantSection: "y", wantCode: exitOK},
		{name: "separate value", args: []string{"--section", "x", "a"}, wantPos: []string{"a"}, wantSection: "x", wantCode: exitOK},
		{name: "value starts with dash", args: []string{"--section", "-x", "a"}, wantPos: []string{"a"}, wantSection: "-x", wantCode: exitOK},
		{name: "int flag with negative value", args: []string{"--limit", "-5", "a"}, wantPos: []string{"a"}, wantLimit: -5, wantCode: exitOK},
		{name: "string flag between positionals", args: []string{"a", "--section", "x", "b"}, wantPos: []string{"a", "b"}, wantSection: "x", wantCode: exitOK},
		{name: "bool explicitly false", args: []string{"--json=false", "a"}, wantPos: []string{"a"}, wantCode: exitOK},
		{name: "missing value", args: []string{"--section"}, wantCode: exitUsage, wantErr: "flag needs an argument: -section"},
		{name: "undefined flag", args: []string{"--nope"}, wantCode: exitUsage, wantErr: "flag provided but not defined: -nope"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var positional []string
			cmd := &cobra.Command{Use: "test", SilenceErrors: true, SilenceUsage: true}
			cmd.SetFlagErrorFunc(flagErrorFunc("test", ""))
			cmd.Run = func(_ *cobra.Command, args []string) { positional = args }
			showJSON := bindBool(cmd.Flags(), "json", false, "json output")
			section := bindString(cmd.Flags(), "section", "", "section name")
			limit := bindInt(cmd.Flags(), "limit", 0, "limit")

			var stdout, stderr bytes.Buffer
			code := executeCommand(cmd, tc.args, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("executeCommand(%q) = %d, want %d (stdout=%q stderr=%q)", tc.args, code, tc.wantCode, stdout.String(), stderr.String())
			}
			if tc.wantErr != "" {
				if !strings.Contains(stderr.String(), tc.wantErr) {
					t.Fatalf("executeCommand(%q) stderr = %q, want it to contain %q", tc.args, stderr.String(), tc.wantErr)
				}
				return
			}
			if !reflect.DeepEqual(positional, tc.wantPos) {
				t.Fatalf("executeCommand(%q) positional = %q, want %q", tc.args, positional, tc.wantPos)
			}
			if *showJSON != tc.wantJSON || *section != tc.wantSection || *limit != tc.wantLimit {
				t.Fatalf("executeCommand(%q): json=%v section=%q limit=%d, want %v/%q/%d",
					tc.args, *showJSON, *section, *limit, tc.wantJSON, tc.wantSection, tc.wantLimit)
			}
		})
	}
}

// A single-dash long flag must reach the command that owns it THROUGH the front
// door. The table above exercises executeCommand directly, which is why the
// root-level path could regress unnoticed: at the root only --help exists, so
// `list -json` was parsed by pflag as a shorthand cluster and refused.
func TestRunNormalizesSingleDashFlagsForTheTargetCommand(t *testing.T) {
	dir := newTestWorkspace(t)
	t.Chdir(dir)
	for _, args := range [][]string{
		{"list", "-json"},
		{"list", "-json=true"},
		{"list", "-json", "--phase", "v0.1"},
	} {
		var out, errb bytes.Buffer
		if code := run(args, &out, &errb); code != exitOK {
			t.Fatalf("run(%v) = %d, want %d (stdout %q stderr %q)", args, code, exitOK, out.String(), errb.String())
		}
		if !strings.HasPrefix(out.String(), `{"`) || !strings.Contains(out.String(), `"schema":1`) {
			t.Errorf("run(%v) stdout = %q, want the schema:1 JSON envelope", args, out.String())
		}
	}
}
