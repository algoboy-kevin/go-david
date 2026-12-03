package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/output"
)

// rebaseQuote is the line R14.1 cites. The fixture puts it at
// internal/x_test.go:42; inserting a line above it moves it to 43, which is
// exactly the case GD-56 exists for.
const rebaseQuote = "if got != want {"

const rebaseRequirementYAML = `id: R14
title: Reconnect on feed drop
statement: The client reconnects when the socket drops.
rationale: A dropped feed silently stops updates.
priority: must
phase: v0.2
state: draft
features: []
needs: []
blocked: false
criteria:
  - id: R14.1
    text: The client reconnects within five seconds.
    state: passed
    evidence: '"if got != want {" -- internal/x_test.go:42'
    evidence_level: unit
  - id: R14.2
    text: Emits one event per reconnect.
    state: not_run
    evidence_level: none
body: Free prose.
`

// rebaseSecondRequirementYAML is the --all case: a second file and a second
// unique quote, so one run has two moves to report.
const rebaseSecondRequirementYAML = `id: R20
title: Second requirement
statement: The loop stops.
rationale: A spinning loop burns CPU.
priority: should
phase: v0.2
state: draft
features: []
needs: []
blocked: false
criteria:
  - id: R20.1
    text: The loop exits.
    state: passed
    evidence: '"if err != nil {" -- internal/y_test.go:5'
    evidence_level: unit
body: Free prose.
`

// rebaseRequirementPath and rebaseSecondPath are the two files a rebase writes.
func rebaseRequirementPath(t *testing.T, dir string) string {
	t.Helper()
	return filepath.Join(dir, "docs", "requirements", "R14-reconnect.yaml")
}

func rebaseSecondPath(t *testing.T, dir string) string {
	t.Helper()
	return filepath.Join(dir, "docs", "requirements", "R20-second.yaml")
}

// newRebaseWorkspace is a scratch repository whose R14.1 citation resolves.
// AGENTS.md carries the current block so check has no unrelated findings.
func newRebaseWorkspace(t *testing.T) string {
	t.Helper()
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "AGENTS.md"), currentAgentsFile())
	writeTestFile(t, rebaseRequirementPath(t, dir), rebaseRequirementYAML)
	writeTestFile(t, filepath.Join(dir, "internal", "x_test.go"), passProofFile())
	return dir
}

// newTwoCitationWorkspace adds R20.1, whose quote is unique in its own file,
// so --all has two criteria to move.
func newTwoCitationWorkspace(t *testing.T) string {
	t.Helper()
	dir := newRebaseWorkspace(t)
	writeTestFile(t, rebaseSecondPath(t, dir), rebaseSecondRequirementYAML)
	var b strings.Builder
	b.WriteString("package internal\n\n")
	for i := 3; i < 5; i++ {
		b.WriteString("// line\n")
	}
	b.WriteString("if err != nil {\n")
	b.WriteString("\treturn\n}\n")
	writeTestFile(t, filepath.Join(dir, "internal", "y_test.go"), b.String())
	if _, _, errOut := runVerb(t, dir, "check"); errOut != "" {
		t.Fatalf("fixture check wrote to stderr: %s", errOut)
	}
	return dir
}

// insertLineAbove shifts every line of R14.1's cited file down by one, the
// unrelated edit that turns a green citation red.
func insertLineAbove(t *testing.T, dir string) {
	t.Helper()
	insertLineAboveFile(t, dir, filepath.Join("internal", "x_test.go"))
}

func insertLineAboveFile(t *testing.T, dir, rel string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, path, "// an unrelated edit inserted this line\n"+string(body))
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// TestCheckNamesTheMovedLine is R32.1's acceptance: insert a line above the
// cited quote, and check names the new line in its fix while still exiting 1.
func TestCheckNamesTheMovedLine(t *testing.T) {
	dir := newRebaseWorkspace(t)
	insertLineAbove(t, dir)

	code, stdout, stderr := runVerb(t, dir, "check")
	if code != exitFindings {
		t.Fatalf("check exit = %d, want %d (stdout %q stderr %q)", code, exitFindings, stdout, stderr)
	}
	if !strings.Contains(stdout, "evidence_unresolved") {
		t.Fatalf("check stdout = %q, want the evidence_unresolved finding", stdout)
	}
	if !strings.Contains(stdout, "same quote is now at internal/x_test.go:43") {
		t.Fatalf("check stdout = %q, want the moved line named", stdout)
	}
	if !strings.Contains(stdout, "is not at internal/x_test.go:42") {
		t.Fatalf("check stdout = %q, want the cited line kept in the message", stdout)
	}
	// Propose-only: the store file must be untouched by a read verb.
	if got := readFileString(t, rebaseRequirementPath(t, dir)); got != rebaseRequirementYAML {
		t.Fatalf("check rewrote the requirement file:\n%s", got)
	}
}

// TestEvidenceRebaseToMovesCitation is R32.2's acceptance.
func TestEvidenceRebaseToMovesCitation(t *testing.T) {
	dir := newRebaseWorkspace(t)
	insertLineAbove(t, dir)

	code, stdout, stderr := runVerb(t, dir, "evidence", "rebase", "R14.1", "--to", "internal/x_test.go:43")
	if code != exitOK {
		t.Fatalf("evidence rebase exit = %d, want %d (stdout %q stderr %q)", code, exitOK, stdout, stderr)
	}
	if !strings.Contains(stdout, `internal/x_test.go:42 -> "if got != want {" -- internal/x_test.go:43`) {
		t.Errorf("stdout = %q, want the from -> to move", stdout)
	}
	got := readFileString(t, rebaseRequirementPath(t, dir))
	if !strings.Contains(got, `evidence: '"if got != want {" -- internal/x_test.go:43'`) {
		t.Fatalf("requirement file does not cite line 43:\n%s", got)
	}
	if !strings.Contains(got, "state: passed") || !strings.Contains(got, "evidence_level: unit") {
		t.Fatalf("rebase changed a key other than evidence:\n%s", got)
	}
	if code, stdout, stderr := runVerb(t, dir, "check"); code != exitOK {
		t.Fatalf("check after rebase = %d, want %d (stdout %q stderr %q)", code, exitOK, stdout, stderr)
	}
}

// TestEvidenceRebaseUsesTheUniqueMatch covers the no---to form: the cited file
// holds the quote once, so the verb moves the citation there.
func TestEvidenceRebaseUsesTheUniqueMatch(t *testing.T) {
	dir := newRebaseWorkspace(t)
	insertLineAbove(t, dir)

	code, stdout, stderr := runVerb(t, dir, "evidence", "rebase", "R14.1")
	if code != exitOK {
		t.Fatalf("evidence rebase exit = %d, want %d (stdout %q stderr %q)", code, exitOK, stdout, stderr)
	}
	if !strings.Contains(stdout, "internal/x_test.go:43") {
		t.Errorf("stdout = %q, want the unique moved line named", stdout)
	}
	if code, out, stderr := runVerb(t, dir, "check"); code != exitOK {
		t.Fatalf("check after rebase = %d, want %d (stdout %q stderr %q)", code, exitOK, out, stderr)
	}
}

// TestEvidenceRebaseAllDryRunWritesNothing is R32.3's acceptance: every unique
// move is reported and no file byte changes.
func TestEvidenceRebaseAllDryRunWritesNothing(t *testing.T) {
	dir := newTwoCitationWorkspace(t)
	insertLineAbove(t, dir)
	insertLineAboveFile(t, dir, filepath.Join("internal", "y_test.go"))

	before := map[string]string{
		"R14": readFileString(t, rebaseRequirementPath(t, dir)),
		"R20": readFileString(t, rebaseSecondPath(t, dir)),
	}
	code, stdout, stderr := runVerb(t, dir, "evidence", "rebase", "--all", "--dry-run")
	if code != exitOK {
		t.Fatalf("--all --dry-run exit = %d, want %d (stdout %q stderr %q)", code, exitOK, stdout, stderr)
	}
	for _, want := range []string{"R14.1", "R20.1", "internal/x_test.go:43", "internal/y_test.go:6", "dry run: 2 move(s) not written"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout = %q, want it to contain %q", stdout, want)
		}
	}
	if got := readFileString(t, rebaseRequirementPath(t, dir)); got != before["R14"] {
		t.Fatalf("--dry-run wrote R14:\n%s", got)
	}
	if got := readFileString(t, rebaseSecondPath(t, dir)); got != before["R20"] {
		t.Fatalf("--dry-run wrote R20:\n%s", got)
	}

	// The same run without --dry-run performs both moves and check goes clean.
	if code, stdout, stderr := runVerb(t, dir, "evidence", "rebase", "--all"); code != exitOK {
		t.Fatalf("--all exit = %d, want %d (stdout %q stderr %q)", code, exitOK, stdout, stderr)
	}
	if code, out, stderr := runVerb(t, dir, "check"); code != exitOK {
		t.Fatalf("check after --all = %d, want %d (stdout %q stderr %q)", code, exitOK, out, stderr)
	}
}

// TestEvidenceRebaseRefusesAmbiguousQuote: a quote that occurs twice is
// refused with the count and nothing is written.
func TestEvidenceRebaseRefusesAmbiguousQuote(t *testing.T) {
	dir := newRebaseWorkspace(t)
	body := "package internal\n\n// one\n\nif got != want {\n\treturn\n}\n// two\nif got != want {\n"
	writeTestFile(t, filepath.Join(dir, "internal", "x_test.go"), body)

	code, stdout, stderr := runVerb(t, dir, "evidence", "rebase", "R14.1")
	if code != exitFindings {
		t.Fatalf("exit = %d, want %d (stdout %q stderr %q)", code, exitFindings, stdout, stderr)
	}
	if !strings.Contains(stderr, "occurs 2 time(s)") {
		t.Errorf("stderr = %q, want the match count named", stderr)
	}
	if got := readFileString(t, rebaseRequirementPath(t, dir)); got != rebaseRequirementYAML {
		t.Fatalf("a refusal wrote the requirement file:\n%s", got)
	}
}

// TestEvidenceRebaseRefusesNoMatch names the zero count instead of guessing.
func TestEvidenceRebaseRefusesNoMatch(t *testing.T) {
	dir := newRebaseWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "internal", "x_test.go"), "package internal\n\n// gone\n")

	code, _, stderr := runVerb(t, dir, "evidence", "rebase", "R14.1")
	if code != exitFindings {
		t.Fatalf("exit = %d, want %d (stderr %q)", code, exitFindings, stderr)
	}
	if !strings.Contains(stderr, "occurs 0 time(s)") {
		t.Errorf("stderr = %q, want the zero count named", stderr)
	}
	if got := readFileString(t, rebaseRequirementPath(t, dir)); got != rebaseRequirementYAML {
		t.Fatalf("a refusal wrote the requirement file:\n%s", got)
	}
}

// TestEvidenceRebaseRefusesATargetWithoutTheQuote keeps --to honest: the line
// must actually hold the quote, the same rule pass applies.
func TestEvidenceRebaseRefusesATargetWithoutTheQuote(t *testing.T) {
	dir := newRebaseWorkspace(t)

	code, _, stderr := runVerb(t, dir, "evidence", "rebase", "R14.1", "--to", "internal/x_test.go:3")
	if code != exitFindings {
		t.Fatalf("exit = %d, want %d (stderr %q)", code, exitFindings, stderr)
	}
	if !strings.Contains(stderr, "evidence_unresolved") || !strings.Contains(stderr, "if got != want {") {
		t.Errorf("stderr = %q, want the refusal code and the quote", stderr)
	}
	if got := readFileString(t, rebaseRequirementPath(t, dir)); got != rebaseRequirementYAML {
		t.Fatalf("a refusal wrote the requirement file:\n%s", got)
	}
}

// TestEvidenceRebaseRefusesUncitedCriterion: only a passed or waived criterion
// has a citation to move.
func TestEvidenceRebaseRefusesUncitedCriterion(t *testing.T) {
	dir := newRebaseWorkspace(t)
	code, _, stderr := runVerb(t, dir, "evidence", "rebase", "R14.2")
	if code != exitFindings {
		t.Fatalf("exit = %d, want %d (stderr %q)", code, exitFindings, stderr)
	}
	if !strings.Contains(stderr, "no_citation") {
		t.Errorf("stderr = %q, want a no_citation refusal", stderr)
	}
}

// TestEvidenceRebaseUsage refuses the flag combinations the verb cannot honour.
func TestEvidenceRebaseUsage(t *testing.T) {
	dir := newRebaseWorkspace(t)
	tests := []struct {
		name string
		args []string
	}{
		{"no ref", []string{"evidence", "rebase"}},
		{"two refs", []string{"evidence", "rebase", "R14.1", "R14.2"}},
		{"all with ref", []string{"evidence", "rebase", "R14.1", "--all"}},
		{"all with to", []string{"evidence", "rebase", "--all", "--to", "internal/x_test.go:43"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if code, stdout, _ := runVerb(t, dir, tc.args...); code != exitUsage {
				t.Fatalf("%v exit = %d, want %d (stdout %q)", tc.args, code, exitUsage, stdout)
			}
		})
	}
}

// TestEvidenceRebaseJSON is the schema:1 surface for a moved citation and for
// a refusal.
func TestEvidenceRebaseJSON(t *testing.T) {
	dir := newRebaseWorkspace(t)
	insertLineAbove(t, dir)

	code, stdout, stderr := runVerb(t, dir, "evidence", "rebase", "R14.1", "--dry-run", "--json")
	if code != exitOK {
		t.Fatalf("exit = %d, want %d (stdout %q stderr %q)", code, exitOK, stdout, stderr)
	}
	if strings.Count(stdout, "\n") != 1 || !strings.HasSuffix(stdout, "\n") {
		t.Fatalf("stdout = %q, want one newline-terminated JSON object", stdout)
	}
	line := []byte(strings.TrimSuffix(stdout, "\n"))
	if err := output.CheckEnvelope(line, "evidence"); err != nil {
		t.Fatalf("envelope: %v (%s)", err, line)
	}
	h, fields, err := output.DecodeEnvelope(line)
	if err != nil {
		t.Fatal(err)
	}
	if !h.OK {
		t.Fatalf("ok = false, want true (%s)", line)
	}
	for _, name := range []string{"ref", "dry_run", "all", "moves", "refusals"} {
		if _, ok := fields[name]; !ok {
			t.Errorf("envelope has no %q field: %s", name, line)
		}
	}
	if !strings.Contains(string(fields["moves"]), "internal/x_test.go:43") {
		t.Errorf("moves = %s, want the new line", fields["moves"])
	}

	// A refusal keeps the same header and names the count in refusals.
	code, stdout, _ = runVerb(t, dir, "evidence", "rebase", "R14.1", "--json")
	if code != exitOK {
		t.Fatalf("second dry run exit = %d, want %d (stdout %q)", code, exitOK, stdout)
	}
	if code, stdout, _ = runVerb(t, dir, "evidence", "rebase", "R14.9", "--json"); code != exitFindings {
		t.Fatalf("unknown ref exit = %d, want %d (stdout %q)", code, exitFindings, stdout)
	}
	line = []byte(strings.TrimSuffix(stdout, "\n"))
	h, fields, err = output.DecodeEnvelope(line)
	if err != nil {
		t.Fatal(err)
	}
	if h.OK {
		t.Fatalf("ok = true, want false (%s)", line)
	}
	if err := output.ValidateFinding(fields["error"]); err != nil {
		t.Errorf("error finding: %v", err)
	}
	if !strings.Contains(string(fields["refusals"]), "unresolved_ref") {
		t.Errorf("refusals = %s, want unresolved_ref", fields["refusals"])
	}
}

// TestEvidenceRebaseIsRegistered is the front door: the parent is on the cobra
// root and the rebase child answers, or the shipped binary cannot reach it.
func TestEvidenceRebaseIsRegistered(t *testing.T) {
	if !registeredVerb("evidence") {
		t.Fatal("cobra root does not register evidence")
	}
	root := newRootCmd(new(bytes.Buffer), new(bytes.Buffer))
	found, _, err := root.Find([]string{"evidence", "rebase"})
	if err != nil || found == nil || found.Name() != "rebase" {
		t.Fatalf("root.Find(evidence rebase) = %v, %v", found, err)
	}
	if found.Flags().Lookup("json") == nil || found.Flags().Lookup("dry-run") == nil || found.Flags().Lookup("to") == nil || found.Flags().Lookup("all") == nil {
		t.Fatal("evidence rebase is missing one of --to, --all, --dry-run, --json")
	}
	// The built binary must refuse the same way, not with "unknown command".
	var stdout, stderr bytes.Buffer
	if code := run([]string{"evidence", "rebase", "--help"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("evidence rebase --help = %d, want %d (stderr %q)", code, exitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "--dry-run") {
		t.Fatalf("help = %q, want the flags listed", stdout.String())
	}
}
