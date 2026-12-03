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

// TestSyncArrayAndObjectReconcileIdentically is R35.1 through the CLI: the
// same board as the bare array and as the schema:1 object must print the same
// reconcile, in both text and JSON.
func TestSyncArrayAndObjectReconcileIdentically(t *testing.T) {
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-reconnect.yaml"), syncRequirementYAML)
	t.Chdir(dir)

	array := `[{"id":"c1","status":"todo","body":"product: R14"}]`
	object := `{"schema":1,"cards":[{"id":"c1","status":"todo","body":"product: R14"}]}`
	for _, extra := range [][]string{nil, {"--json"}} {
		var arrayOut, arrayErr bytes.Buffer
		if code := runSync(append([]string{"--cards", "-"}, extra...), &arrayOut, &arrayErr, strings.NewReader(array)); code != exitOK {
			t.Fatalf("sync array %v = %d (stderr %q)", extra, code, arrayErr.String())
		}
		var objectOut, objectErr bytes.Buffer
		if code := runSync(append([]string{"--cards", "-"}, extra...), &objectOut, &objectErr, strings.NewReader(object)); code != exitOK {
			t.Fatalf("sync object %v = %d (stderr %q)", extra, code, objectErr.String())
		}
		if arrayOut.String() != objectOut.String() {
			t.Errorf("array and object differ for %v:\narray  %q\nobject %q", extra, arrayOut.String(), objectOut.String())
		}
	}
}

// TestSyncGateUncitedCandidate is R35.2: --gate exits 1 on an active card with
// no citation and leaves the reconcile alone; without it the exit is 0, and an
// inactive card is never a candidate.
func TestSyncGateUncitedCandidate(t *testing.T) {
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-reconnect.yaml"), syncRequirementYAML)
	t.Chdir(dir)

	uncited := `[{"id":"c1","status":"todo","body":"no link"},{"id":"c2","status":"done","body":"no link"}]`
	var out, errb bytes.Buffer
	if code := runSync([]string{"--cards", "-"}, &out, &errb, strings.NewReader(uncited)); code != exitOK {
		t.Fatalf("sync without --gate = %d, want %d (stdout %q stderr %q)", code, exitOK, out.String(), errb.String())
	}
	plain := out.String()

	out.Reset()
	errb.Reset()
	code := runSync([]string{"--cards", "-", "--gate"}, &out, &errb, strings.NewReader(uncited))
	if code != exitFindings {
		t.Fatalf("sync --gate = %d, want %d (stdout %q stderr %q)", code, exitFindings, out.String(), errb.String())
	}
	for _, want := range []string{"gate_card_uncited", "c1", "candidate card c1 cites no product item"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("sync --gate stdout = %q, want %q", out.String(), want)
		}
	}
	if !strings.Contains(out.String(), "sync: 0 proposals, 0 writes") {
		t.Errorf("sync --gate stdout = %q, want the same reconcile footer", out.String())
	}
	if last := out.String()[strings.LastIndex(out.String(), "error  "):]; strings.Contains(last, "c2") {
		t.Errorf("gate finding = %q, must not name the inactive c2", last)
	}
	if !strings.HasPrefix(out.String(), strings.TrimSuffix(plain, "\n")) {
		t.Errorf("sync --gate changed the reconcile:\nplain %q\ngate  %q", plain, out.String())
	}

	// A board with only an inactive uncited card exits 0 under --gate.
	inactive := `[{"id":"c2","status":"done","body":"no link"}]`
	out.Reset()
	errb.Reset()
	if code := runSync([]string{"--cards", "-", "--gate"}, &out, &errb, strings.NewReader(inactive)); code != exitOK {
		t.Fatalf("sync --gate with inactive only = %d, want %d (stdout %q)", code, exitOK, out.String())
	}
}

// syncRequirementYAML is a draft requirement with no linked kinds, so sync's
// only finding surface is the card itself.
const syncRequirementYAML = `id: R14
title: Reconnect on feed drop
statement: The client reconnects when the socket drops.
rationale: A dropped feed silently stops updates.
priority: must
phase: v0.2
state: draft
features: []
needs: []
blocked: false
criteria: []
body: Free prose.
`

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
