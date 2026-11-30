package main

import (
	"flag"
	"io"
	"reflect"
	"strings"
	"testing"
)

func newTestFlags() (*flag.FlagSet, *bool, *string, *int) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	showJSON := fs.Bool("json", false, "json output")
	section := fs.String("section", "", "section name")
	limit := fs.Int("limit", 0, "limit")
	return fs, showJSON, section, limit
}

func TestParseInterspersed(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		wantPos     []string
		wantJSON    bool
		wantSection string
		wantLimit   int
		wantErr     string
	}{
		{name: "flags before", args: []string{"--json", "R14"}, wantPos: []string{"R14"}, wantJSON: true},
		{name: "flags after", args: []string{"R14", "--json"}, wantPos: []string{"R14"}, wantJSON: true},
		{name: "flags between", args: []string{"a", "--json", "b"}, wantPos: []string{"a", "b"}, wantJSON: true},
		{name: "single dash flag", args: []string{"-json", "a"}, wantPos: []string{"a"}, wantJSON: true},
		{name: "double dash terminator", args: []string{"a", "--", "--json", "b"}, wantPos: []string{"a", "--json", "b"}},
		{name: "lone dash", args: []string{"-", "x"}, wantPos: []string{"-", "x"}},
		{name: "negative number", args: []string{"-5", "x"}, wantPos: []string{"-5", "x"}},
		{name: "equals form", args: []string{"--section=x", "a"}, wantPos: []string{"a"}, wantSection: "x"},
		{name: "single dash equals form", args: []string{"-section=y", "a"}, wantPos: []string{"a"}, wantSection: "y"},
		{name: "separate value", args: []string{"--section", "x", "a"}, wantPos: []string{"a"}, wantSection: "x"},
		{name: "value starts with dash", args: []string{"--section", "-x", "a"}, wantPos: []string{"a"}, wantSection: "-x"},
		{name: "int flag with negative value", args: []string{"--limit", "-5", "a"}, wantPos: []string{"a"}, wantLimit: -5},
		{name: "string flag between positionals", args: []string{"a", "--section", "x", "b"}, wantPos: []string{"a", "b"}, wantSection: "x"},
		{name: "bool explicitly false", args: []string{"--json=false", "a"}, wantPos: []string{"a"}},
		{name: "missing value", args: []string{"--section"}, wantErr: "flag needs an argument: -section"},
		{name: "undefined flag", args: []string{"--nope"}, wantErr: "flag provided but not defined: -nope"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fs, showJSON, section, limit := newTestFlags()
			pos, err := parseInterspersed(fs, tc.args)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("parseInterspersed(%q) returned no error, want %q", tc.args, tc.wantErr)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("parseInterspersed(%q) error = %q, want it to contain %q", tc.args, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseInterspersed(%q) returned error: %v", tc.args, err)
			}
			if !reflect.DeepEqual(pos, tc.wantPos) {
				t.Fatalf("parseInterspersed(%q) positional = %q, want %q", tc.args, pos, tc.wantPos)
			}
			if *showJSON != tc.wantJSON {
				t.Fatalf("parseInterspersed(%q) json = %v, want %v", tc.args, *showJSON, tc.wantJSON)
			}
			if *section != tc.wantSection {
				t.Fatalf("parseInterspersed(%q) section = %q, want %q", tc.args, *section, tc.wantSection)
			}
			if *limit != tc.wantLimit {
				t.Fatalf("parseInterspersed(%q) limit = %d, want %d", tc.args, *limit, tc.wantLimit)
			}
		})
	}
}
