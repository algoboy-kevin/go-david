package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// next is advice: it must answer through the front door with the A8 field set
// and never fail a workspace that has one draft requirement. The engine's rules
// are pinned in internal/next; this pins the CLI contract (envelope, exit
// codes, flag errors) that the engine cannot see.
func TestRunNextAdviceAndUsage(t *testing.T) {
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-a.yaml"), checkRequirementYAML)
	t.Chdir(dir)

	var out, errb bytes.Buffer
	if code := run([]string{"next"}, &out, &errb); code != exitOK {
		t.Fatalf("next = %d, want %d (stdout %q stderr %q)", code, exitOK, out.String(), errb.String())
	}
	for _, want := range []string{"action: define", "item: R14", "why: ", "read: docs/requirements/R14-a.yaml", "steps: ", "requires_approval: false", "blocked: -"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("stdout = %q, want a line starting %q", out.String(), want)
		}
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"next", "--json"}, &out, &errb); code != exitOK {
		t.Fatalf("next --json = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	// The envelope carries the A8 header plus an actions array; the first
	// action's fields are also embedded at the root so a single-action consumer
	// never indexes into the array (pinned as a contract choice, not an accident).
	for _, want := range []string{`"schema":1`, `"command":"next"`, `"ok":true`, `"count":1`, `"actions":[{"action":"define"`, `"action":"define"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("next --json stdout = %q, want %q", out.String(), want)
		}
	}
	if !strings.Contains(out.String(), `"item":"R14 Reconnect on feed drop`) {
		t.Errorf("json item = %q, want the ref and title", out.String())
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"next", "--limit", "x"}, &out, &errb); code != exitUsage {
		t.Fatalf("next --limit x = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(errb.String(), "fix: ") {
		t.Errorf("stderr = %q, want a fix line", errb.String())
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"next", "--limit", "0"}, &out, &errb); code != exitUsage {
		t.Fatalf("next --limit 0 = %d, want %d", code, exitUsage)
	}
}
