package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// sync must reach the front door with a card list on stdin: `--cards -` is the
// advertised input, so the root's stdin has to be the caller's, not an empty
// reader. The parse/analyse rules are pinned in internal/cards; this pins the
// CLI contract (stdin, exit codes, envelope) the engine cannot see.
func TestRunSyncReadsCardsFromStdin(t *testing.T) {
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-a.yaml"), checkRequirementYAML)
	t.Chdir(dir)

	// init writes the mapping; without it a status the map does not name is
	// inactive and sync would propose done for work in progress.
	writeTestFile(t, filepath.Join(dir, ".david", "config.yaml"),
		"schema_version: 1\nactive_card_statuses:\n  in_progress: active\n  todo: active\n")
	cards := `{"schema":1,"cards":[{"id":"c1","board":"b","title":"Reconnect","status":"in_progress","body":"product: R14"}]}`
	old := cliStdin
	t.Cleanup(func() { cliStdin = old })
	cliStdin = strings.NewReader(cards)

	var out, errb bytes.Buffer
	if code := run([]string{"sync", "--cards", "-"}, &out, &errb); code != exitOK {
		t.Fatalf("sync = %d, want %d (stdout %q stderr %q)", code, exitOK, out.String(), errb.String())
	}
	for _, want := range []string{"cards: 1 (1 cite an item)", "c1 (in_progress)  active", "implies in_progress", "R14  draft -> in_progress", "sync: 1 proposals, 0 writes"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("stdout = %q, want %q", out.String(), want)
		}
	}

	out.Reset()
	errb.Reset()
	cliStdin = strings.NewReader(cards) // stdin is consumed once per run
	if code := run([]string{"sync", "--cards", "-", "--json"}, &out, &errb); code != exitOK {
		t.Fatalf("sync --json = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	for _, want := range []string{`"schema":1`, `"command":"sync"`, `"writes":0`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("sync --json stdout = %q, want %q", out.String(), want)
		}
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"sync"}, &out, &errb); code != exitUsage {
		t.Fatalf("sync without --cards = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(errb.String(), "fix: ") {
		t.Errorf("stderr = %q, want a fix line", errb.String())
	}
}

// TestSyncHelpDocumentsCardsSchema pins the discoverability fix (GD-53): the
// help must carry the input shape, the parsed line and the active-status rule,
// so a user never has to guess the JSON from a probe.
func TestSyncHelpDocumentsCardsSchema(t *testing.T) {
	var out, errb bytes.Buffer
	if code := runSync([]string{"--help"}, &out, &errb, nil); code != exitOK {
		t.Fatalf("sync --help = %d (stderr %q)", code, errb.String())
	}
	help := out.String()
	for _, want := range []string{`"schema":1`, `"cards"`, "product: R8", "active_card_statuses"} {
		if !strings.Contains(help, want) {
			t.Errorf("help does not mention %q:\n%s", want, help)
		}
	}
}
