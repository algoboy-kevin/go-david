package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

// preCommitHook is the pre-commit script, embedded so the installed copy never
// depends on the user's working tree. It is written only by `david hook install`.
//
//go:embed hooks/pre-commit
var preCommitHook []byte

// hookRelPath is where the installed hook lives, relative to the repository root.
const hookRelPath = ".david/hooks/pre-commit"

const hookHelp = `david hook install - write the pre-commit hook, only when asked

usage: david hook install

Writes .david/hooks/pre-commit (mode 0755). The hook runs david validate on the
staged item files under the docs root and blocks the commit on any finding.
init never installs it. Nothing is written when the file already exists.

Git only runs the hook after you point it at the directory:
  git config core.hooksPath .david/hooks
`

const hookInstallHelp = `david hook install - write .david/hooks/pre-commit

usage: david hook install

Refuses when .david/hooks/pre-commit already exists; remove it to reinstall.
Git runs the hook once core.hooksPath is set to .david/hooks.
`

const hookInstallFix = "use david hook install (takes no arguments)"

func newHookCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "hook",
		Short:         "manage the optional pre-commit hook",
		Long:          hookHelp,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.AddCommand(newHookInstallCmd())
	return cmd
}

func newHookInstallCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "install",
		Short:         "write .david/hooks/pre-commit (explicit request only)",
		Long:          hookInstallHelp,
		Example:       "  david hook install",
		Args:          cobra.NoArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("hook install", hookInstallFix))
	cmd.RunE = verbRunErr("hook install", func(c *cobra.Command, _ []string) error {
		return runHookInstall(c.OutOrStdout())
	})
	return cmd
}

// runHookInstall finds the repository and writes the embedded hook. It never
// overwrites: an existing path of any kind (file, symlink, directory) is refused.
func runHookInstall(stdout io.Writer) error {
	src, err := NewSource(".")
	if err != nil {
		return &cliError{Code: exitUsage, Msg: err.Error(), Fix: "run david hook install inside a git repository"}
	}
	root := "."
	if fsrc, ok := src.(*fsSource); ok && fsrc.root != "" {
		root = fsrc.root
	}
	target := filepath.Join(root, filepath.FromSlash(hookRelPath))
	if _, err := os.Lstat(target); err == nil {
		return &cliError{
			Code: exitFindings,
			Msg:  fmt.Sprintf("%s already exists; nothing written", hookRelPath),
			Fix:  fmt.Sprintf("remove %s and run david hook install again", hookRelPath),
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return &cliError{Code: exitUsage, Msg: fmt.Sprintf("stat %s: %v", hookRelPath, err), Fix: "check that the repository is readable"}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return &cliError{Code: exitUsage, Msg: fmt.Sprintf("create %s: %v", filepath.Dir(hookRelPath), err), Fix: "check that the repository is writable"}
	}
	if err := atomicCreate(target, preCommitHook); err != nil {
		if errors.Is(err, os.ErrExist) {
			return &cliError{Code: exitFindings, Msg: fmt.Sprintf("%s already exists; nothing written", hookRelPath), Fix: fmt.Sprintf("remove %s and run david hook install again", hookRelPath)}
		}
		return &cliError{Code: exitUsage, Msg: fmt.Sprintf("write %s: %v", hookRelPath, err), Fix: "check that the repository is writable"}
	}
	// go:embed drops the executable bit, and git refuses to run a non-executable hook.
	if err := os.Chmod(target, 0o755); err != nil {
		return &cliError{Code: exitUsage, Msg: fmt.Sprintf("chmod %s: %v", hookRelPath, err), Fix: "check that the repository is writable"}
	}
	fmt.Fprintf(stdout, "installed  %s\n", hookRelPath)
	fmt.Fprintln(stdout, "fix: git config core.hooksPath .david/hooks   (activates the hook)")
	return nil
}
