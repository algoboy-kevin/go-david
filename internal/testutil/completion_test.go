package testutil

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// completionGoldenDir holds one <shell>-header.txt per shell: the first lines
// the shell needs, never the whole script (cobra's body changes between versions).
const completionGoldenDir = "../../testdata/golden/completion"

func lineAt(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "<missing>"
}

// TestCompletionHeaders runs `david completion <shell>` and asserts the output
// begins with the golden header for that shell. It also asserts the command
// writes nothing: stdout carries the script and no file appears in the workspace.
func TestCompletionHeaders(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		t.Run(shell, func(t *testing.T) {
			want, err := os.ReadFile(filepath.Join(completionGoldenDir, shell+"-header.txt"))
			if err != nil {
				t.Fatalf("read golden: %v", err)
			}
			f := newFixture(t)
			before := snapshot(t, f.base, "")

			cmd := exec.Command(davidBin, "completion", shell)
			cmd.Dir = f.ws
			cmd.Env = hermeticEnv(f.home)
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("david completion %s: %v\nstderr: %s", shell, err, stderr.String())
			}
			// Each golden line must prefix the output line at the same position.
			// Prefix, not equality: cobra pads the bash and fish headers.
			got := strings.Split(stdout.String(), "\n")
			wantLines := strings.Split(strings.TrimRight(string(want), "\n"), "\n")
			for i, w := range wantLines {
				if i >= len(got) || !strings.HasPrefix(got[i], w) {
					t.Fatalf("david completion %s line %d = %q, want prefix %q", shell, i+1, lineAt(got, i), w)
				}
			}
			if d := diffSnapshots(before, snapshot(t, f.base, "")); len(d) > 0 {
				t.Fatalf("david completion %s wrote to disk:\n%s", shell, strings.Join(d, "\n"))
			}
		})
	}
}
