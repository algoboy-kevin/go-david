package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// TestCheckAndStatusAgreeOnProblemCounts is the guard for the drift the shared
// assembler exists to prevent (GD-46).
//
// check and status used to build the finding stream separately, and the copies
// drifted twice: status missed the AGENTS.md block findings and the guide-drift
// findings, so on the same workspace check reported one warning and status
// reported none. Adding a gate to the assembler must move both numbers; a
// second copy of the stream would let them diverge again, and this test fails
// the moment they do.
func TestCheckAndStatusAgreeOnProblemCounts(t *testing.T) {
	cases := map[string]func(dir string){
		"no agents file": func(string) {},
		"current block":  func(dir string) { writeTestFile(t, filepath.Join(dir, "AGENTS.md"), currentAgentsFile()) },
		"damaged block": func(dir string) {
			writeTestFile(t, filepath.Join(dir, "AGENTS.md"), "<!-- david:begin template=1 sha256=deadbeef -->\n# notes\n")
		},
		"edited block": func(dir string) {
			writeTestFile(t, filepath.Join(dir, "AGENTS.md"),
				strings.Replace(currentAgentsFile(), "Product files live under", "Product files lived under", 1))
		},
	}

	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			dir := newTestWorkspace(t)
			writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-a.yaml"), checkRequirementYAML)
			setup(dir)
			t.Chdir(dir)

			var checkOut, checkErr bytes.Buffer
			runCheckCommand(t, nil, &checkOut, &checkErr)

			var statusOut, statusErr bytes.Buffer
			if code := runStatus(nil, &statusOut, &statusErr); code != exitOK {
				t.Fatalf("status = %d, want %d (stderr %q)", code, exitOK, statusErr.String())
			}

			want := lastLineWith(checkOut.String(), "check: ")
			got := lastLineWith(statusOut.String(), "check: ")
			if want == "" {
				t.Fatalf("check printed no summary line: %q", checkOut.String())
			}
			if got != want {
				t.Errorf("status says %q, check says %q - the two verbs disagree about the same workspace", got, want)
			}
		})
	}
}

// lastLineWith returns the last line beginning with prefix, trimmed.
func lastLineWith(s, prefix string) string {
	found := ""
	for _, line := range strings.Split(s, "\n") {
		if strings.HasPrefix(line, prefix) {
			found = strings.TrimSpace(line)
		}
	}
	return found
}
