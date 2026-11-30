package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/ids"
	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/source"
	"github.com/algoboy-kevin/go-david/internal/template"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/algoboy-kevin/go-david/internal/yamlio"
)

// newNewFlagSet builds the flag set for `david new <KIND> <title...> [--slug S]
// [--dry-run]`. The title is the rest of the positionals joined by one space,
// so an unquoted title works.
func newNewFlagSet() (*flag.FlagSet, *string, *bool) {
	fs := flag.NewFlagSet("new", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	slug := fs.String("slug", "", "override the file-name slug")
	dryRun := fs.Bool("dry-run", false, "print the path and bytes without writing")
	return fs, slug, dryRun
}

// newRefuse prints a refusal with a fix line and returns the findings exit code.
func newRefuse(stderr io.Writer, field, message, fix string) int {
	fmt.Fprintf(stderr, "david new: %s: %s\n", field, message)
	fmt.Fprintf(stderr, "fix: %s\n", fix)
	return exitFindings
}

// newUsage prints a "cannot run" error and returns the usage exit code.
func newUsage(stderr io.Writer, message, fix string) int {
	fmt.Fprintf(stderr, "david new: %s\n", message)
	fmt.Fprintf(stderr, "fix: %s\n", fix)
	return exitUsage
}

// runNewExit adapts new to the dispatcher's env. The parent registers this
// adapter in cli.go's verbs(); this file does not edit that list.
func runNewExit(e env, args []string) int { return runNew(args, e.Stdout, e.Stderr) }

// runNew is the I/O half of the verb: it finds the workspace, scans git refs,
// allocates the ID, renders the template and creates exactly one file.
func runNew(args []string, stdout, stderr io.Writer) int {
	fs, slugFlag, dryRun := newNewFlagSet()
	for _, a := range args {
		if a == "--help" || a == "-h" || a == "-help" {
			fs.SetOutput(stdout)
			_ = fs.Parse([]string{"--help"})
			return exitOK
		}
	}

	positional, err := parseInterspersed(fs, args)
	if err != nil {
		return newUsage(stderr, err.Error(), "use david new <R|F|S|REV|DOC> <title> [--slug S]")
	}
	if len(positional) < 1 {
		return newRefuse(stderr, "kind", "missing kind", "use david new <R|F|S|REV|DOC> <title>")
	}
	kind := positional[0]
	title := strings.Join(positional[1:], " ")
	tmpl, ok := template.For(kind)
	if !ok {
		return newRefuse(stderr, "kind", fmt.Sprintf("unknown kind %q", kind), "use R, F, S, REV or DOC")
	}
	if strings.TrimSpace(title) == "" {
		return newRefuse(stderr, "title", "empty title", "give the item a title, such as: david new R Reconnect on feed drop")
	}

	slug := ids.Slug(title)
	if *slugFlag != "" {
		slug = *slugFlag
	}
	if badSlug(slug) {
		return newRefuse(stderr, "slug", fmt.Sprintf("slug %q escapes docs_root or is not a file-name slug", slug),
			"use a slug such as reconnect-on-feed-drop")
	}

	src, err := NewSource(".")
	if err != nil {
		return newUsage(stderr, err.Error(), "run david new inside a git repository")
	}
	ws, err := workspace.Find(src, ".")
	if err != nil {
		var ce *workspace.ConfigError
		if errors.As(err, &ce) {
			return newUsage(stderr, ce.Error(), "fix .david/config.yaml and run david new again")
		}
		return newUsage(stderr, err.Error(), "run david init in this repository first")
	}

	git, err := exec.LookPath("git")
	if err != nil {
		return newUsage(stderr, "git is not installed or not on PATH", "install git and put it on PATH, then run david new again")
	}
	root := "."
	if fsrc, ok := src.(*fsSource); ok && fsrc.root != "" {
		root = fsrc.root
	}

	refs := ids.FromBranches(scanRefs(git, root, src))
	id, err := ids.NextFree(kind, refs)
	if err != nil {
		return newRefuse(stderr, "kind", err.Error(), "use R, F, S, REV or DOC")
	}
	for _, ref := range refs {
		if ref == id {
			return newRefuse(stderr, "id", fmt.Sprintf("allocated ID %s is already present in a scanned source", id),
				"remove the conflicting item from the working tree or the branch, then run david new again")
		}
	}

	docsRoot := ws.Config.DocsRoot
	if docsRoot == "" {
		docsRoot = workspace.DefaultDocsRoot
	}
	rel, err := source.Clean(path.Join(docsRoot, tmpl.Dir, id+"-"+slug+tmpl.Ext))
	if err != nil || !withinDocsRoot(rel, docsRoot) {
		return newRefuse(stderr, "slug", "slug resolves outside docs_root",
			"use a slug such as reconnect-on-feed-drop, with no path separators")
	}

	rendered := template.Render(tmpl, id, title, slug)
	for _, section := range configRequiredSections(src, kind) {
		if template.MissingSections(kind, rendered, []string{section}) != nil {
			fmt.Fprintf(stderr, "warning  missing_section  %s  %s\n", id, section)
		}
	}

	if *dryRun {
		fmt.Fprintf(stdout, "%s\n%s", rel, rendered)
		return exitOK
	}

	target := filepath.Join(root, filepath.FromSlash(rel))
	if _, err := os.Stat(target); err == nil {
		return newRefuse(stderr, "path", fmt.Sprintf("target already exists: %s", rel),
			"choose a different title or --slug, or remove the existing file")
	} else if !errors.Is(err, os.ErrNotExist) {
		return newUsage(stderr, fmt.Sprintf("check %s: %v", rel, err), "make sure the docs root is readable")
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return newUsage(stderr, fmt.Sprintf("create %s: %v", filepath.Dir(rel), err), "check the docs root is writable and run david new again")
	}
	if err := atomicCreate(target, rendered); err != nil {
		if errors.Is(err, os.ErrExist) {
			return newRefuse(stderr, "path", fmt.Sprintf("target already exists: %s", rel),
				"choose a different title or --slug, or remove the existing file")
		}
		return newUsage(stderr, fmt.Sprintf("create %s: %v", rel, err), "check the docs root is writable and run david new again")
	}
	fmt.Fprintln(stdout, rel)
	return exitOK
}

// badSlug rejects a --slug value that is not one file-name component. The
// generated slug from ids.Slug always passes; a hand-written one must not carry
// separators or dot segments that could move the target outside docs_root.
func badSlug(slug string) bool {
	return slug == "" || slug == "." || slug == ".." || strings.ContainsAny(slug, "/\\")
}

// withinDocsRoot checks that a cleaned repo-relative path stays under docsRoot.
func withinDocsRoot(cleaned, docsRoot string) bool {
	if docsRoot == "." || docsRoot == "" {
		return !strings.HasPrefix(cleaned, "..")
	}
	return cleaned == docsRoot || strings.HasPrefix(cleaned, docsRoot+"/")
}

// scanRefs collects paths from the working tree, HEAD and every local branch.
// Git output is never interpreted by a shell: each command is one os/exec call
// with explicit arguments. A command that fails (for example, HEAD in a repo
// with no commits) simply contributes no paths.
func scanRefs(git, root string, src source.Source) []string {
	var paths []string
	if listed, err := src.List(); err == nil {
		paths = append(paths, listed...)
	}
	run := func(args ...string) []string {
		argv := append([]string{"-C", root}, args...)
		out, err := exec.Command(git, argv...).Output()
		if err != nil {
			return nil
		}
		var lines []string
		for _, line := range strings.Split(string(out), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				lines = append(lines, line)
			}
		}
		return lines
	}
	paths = append(paths, run("ls-tree", "-r", "--name-only", "HEAD")...)
	for _, branch := range run("for-each-ref", "--format=%(refname:short)", "refs/heads/") {
		paths = append(paths, run("ls-tree", "-r", "--name-only", branch)...)
	}
	return paths
}

// atomicCreate writes to a temp file in the target directory, syncs and closes
// it, then links it to the target. os.Link is the no-clobber step: it fails if
// the target appeared between the existence check and the write. The temp file
// is removed on every path.
func atomicCreate(target string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), ".david-new-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	linked := false
	defer func() {
		if !linked {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Link(tmpName, target); err != nil {
		return err
	}
	linked = true
	return os.Remove(tmpName)
}

// configRequiredSections reads the config's per-kind required sections for one
// kind. It decodes .david/config.yaml with the strict loader rather than
// hand-parsing YAML: the key is part of config.schema.json, so a typo in it is a
// validate finding, not a silent no-op.
func configRequiredSections(src source.Source, kind string) []string {
	data, err := src.Read(workspace.ConfigPath)
	if err != nil {
		return nil
	}
	var cfg model.Config
	if _, probs := yamlio.Load(data, &cfg); len(probs) > 0 {
		return nil
	}
	return cfg.RequiredSections[kind]
}
