// Package testutil holds end-to-end checks that need the built david binary.
// It is test-only: it has no non-test code.
package testutil

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// davidBin is the david binary built once by TestMain.
var davidBin string

// repoRoot is the module root, relative to this package directory.
const repoRoot = "../.."

// writeVerbs are the commands that may write; the no-moving-parts test does not
// run them. Every other command the binary advertises must have a case below.
var writeVerbs = map[string]bool{"init": true, "new": true, "set": true, "hook": true, "pass": true, "evidence": true}

// cases maps a read verb to the argv variants the no-moving-parts test runs;
// the verb set comes from the built binary, so a missing entry fails the test.
var cases = map[string][][]string{
	"check":      {{"check"}},
	"completion": {{"completion", "bash"}, {"completion", "zsh"}, {"completion", "fish"}, {"completion", "powershell"}},
	"doctor":     {{"doctor"}},
	"gate":       {{"gate", "--phase", "v0.0.0"}},
	"graph":      {{"graph"}},
	"help":       {{"help"}},
	"list":       {{"list"}},
	"next":       {{"next"}},
	"review":     {{"review"}},
	"show":       {{"show", "R1"}},
	"status":     {{"status"}},
	"sync":       {{"sync", "--cards", "-"}},
	"trace":      {{"trace", "R1"}},
	"validate":   {{"validate", "docs/requirements/R1-probe-requirement.yaml"}},
	"version":    {{"version"}},
}

// syncStdin is the one-object cards document `sync --cards -` reads.
const syncStdin = `{"schema":1,"cards":[]}` + "\n"

// proxyNowhere points every proxy variable at a port nothing listens on, so an
// outbound HTTP call fails fast instead of succeeding.
const proxyNowhere = "http://127.0.0.1:1"

func TestMain(m *testing.M) {
	if runtime.GOOS == "windows" {
		fmt.Fprintln(os.Stderr, "testutil: skipped on windows (releases target macOS and Linux)")
		os.Exit(0)
	}
	dir, err := os.MkdirTemp("", "david-testutil-bin-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "testutil: mkdir bin: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(dir)
	davidBin = filepath.Join(dir, "david")
	build := exec.Command("go", "build", "-o", davidBin, "./cmd/david")
	build.Dir = repoRoot
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "testutil: go build ./cmd/david: %v\n%s", err, out)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

// hermeticEnv is the whole environment of a verb under test: HOME and the
// proxy variables, and nothing else. PATH is absent on purpose.
func hermeticEnv(home string) []string {
	return []string{
		"HOME=" + home,
		"HTTP_PROXY=" + proxyNowhere,
		"HTTPS_PROXY=" + proxyNowhere,
		"http_proxy=" + proxyNowhere,
		"https_proxy=" + proxyNowhere,
		"NO_PROXY=",
	}
}

// fixture is a git-rooted workspace with one requirement, plus a HOME directory.
// base holds everything the test may touch; bin is kept out of the snapshot.
type fixture struct {
	base, ws, home string
}

// newFixture seeds a workspace through the binary itself. Seeding runs with
// the ordinary environment: it is setup, not the thing under test.
func newFixture(t *testing.T) fixture {
	t.Helper()
	base := t.TempDir()
	f := fixture{base: base, ws: filepath.Join(base, "ws"), home: filepath.Join(base, "home")}
	for _, d := range []string{f.ws, f.home} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	git := exec.Command("git", "init", "-q", f.ws)
	if out, err := git.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	for _, argv := range [][]string{{"init", "--yes"}, {"new", "R", "probe requirement"}} {
		cmd := exec.Command(davidBin, argv...)
		cmd.Dir = f.ws
		cmd.Env = append(os.Environ(), "HOME="+f.home)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("seed david %v: %v\n%s", argv, err, out)
		}
	}
	return f
}

// snapshot maps every path under root (excluding the bin dir) to a digest of its
// type, mode, mtime and content, so any write changes an entry.
func snapshot(t *testing.T, root, skip string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == skip {
			return filepath.SkipDir
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		h := sha256.New()
		fmt.Fprintf(h, "mode=%s mtime=%d\n", info.Mode(), info.ModTime().UnixNano())
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "link=%s\n", target)
		case info.Mode().IsRegular():
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			h.Write(data)
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		out[rel] = hex.EncodeToString(h.Sum(nil))
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return out
}

// diffSnapshots lists paths added, removed or changed between two snapshots.
func diffSnapshots(before, after map[string]string) []string {
	var d []string
	for p, h := range before {
		if a, ok := after[p]; !ok {
			d = append(d, "removed "+p)
		} else if a != h {
			d = append(d, "changed "+p)
		}
	}
	for p := range after {
		if _, ok := before[p]; !ok {
			d = append(d, "added "+p)
		}
	}
	sort.Strings(d)
	return d
}

// verbsFromHelp reads the command names cobra lists under "Available Commands:"
// in the built binary's root help.
func verbsFromHelp(t *testing.T) []string {
	t.Helper()
	cmd := exec.Command(davidBin, "--help")
	cmd.Env = hermeticEnv(t.TempDir())
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("david --help: %v", err)
	}
	var verbs []string
	in := false
	for _, line := range strings.Split(string(out), "\n") {
		switch {
		case line == "Available Commands:":
			in = true
		case in && strings.TrimSpace(line) == "":
			in = false
		case in:
			verbs = append(verbs, strings.Fields(line)[0])
		}
	}
	if len(verbs) == 0 {
		t.Fatal("david --help lists no commands")
	}
	return verbs
}

// TestNoMovingParts runs every read verb hermetically and asserts that the
// workspace and HOME trees are byte-identical before and after.
func TestNoMovingParts(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	verbs := verbsFromHelp(t)
	for _, verb := range verbs {
		if writeVerbs[verb] {
			continue
		}
		variants, ok := cases[verb]
		if !ok {
			t.Errorf("verb %q is advertised by the binary but has no no-moving-parts case; add it to cases or to writeVerbs", verb)
			continue
		}
		for _, argv := range variants {
			t.Run(strings.Join(argv, "_"), func(t *testing.T) {
				f := newFixture(t)
				before := snapshot(t, f.base, filepath.Join(f.base, "bin"))

				cmd := exec.Command(davidBin, argv...)
				cmd.Dir = f.ws
				cmd.Env = hermeticEnv(f.home)
				if argv[0] == "sync" {
					cmd.Stdin = strings.NewReader(syncStdin)
				}
				var stdout, stderr bytes.Buffer
				cmd.Stdout, cmd.Stderr = &stdout, &stderr
				code := 0
				if err := cmd.Run(); err != nil {
					exitErr, ok := err.(*exec.ExitError)
					if !ok {
						t.Fatalf("david %v: %v\nstdout: %s\nstderr: %s", argv, err, stdout.String(), stderr.String())
					}
					code = exitErr.ExitCode()
				}
				if want := wantExit[argv[0]]; code != want {
					t.Fatalf("david %v exit = %d, want %d\nstdout: %s\nstderr: %s", argv, code, want, stdout.String(), stderr.String())
				}

				after := snapshot(t, f.base, filepath.Join(f.base, "bin"))
				if d := diffSnapshots(before, after); len(d) > 0 {
					t.Fatalf("david %v moved the filesystem:\n%s", argv, strings.Join(d, "\n"))
				}
			})
		}
	}
}

// wantExit pins the exit code a no-moving-parts variant ends with. A read verb
// normally exits 0; gate legitimately exits 1 when the named phase has no
// requirement, and the no-write rule must hold on that failing path too.
var wantExit = map[string]int{"gate": 1}
