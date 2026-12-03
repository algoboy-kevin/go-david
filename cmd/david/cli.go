package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// exit codes (A8): 0 success, 1 findings or refusal, 2 cannot run / bad usage
const (
	exitOK       = 0
	exitFindings = 1
	exitUsage    = 2
)

// cliError is the typed error every verb returns. reportError turns it into
// stderr text + an exit code.
type cliError struct {
	Code int    // exitFindings or exitUsage
	Msg  string // one line, no trailing newline
	Fix  string // optional one line; printed as "fix: <Fix>" on the next line
}

func (e *cliError) Error() string { return e.Msg }

func usageErrorf(format string, a ...any) *cliError {
	return &cliError{Code: exitUsage, Msg: fmt.Sprintf(format, a...)}
}

// env is what a verb may touch: no verb may use os.Stdout/os.Stderr/os.Args directly.
type env struct {
	Stdout io.Writer
	Stderr io.Writer
}

// exitStatus carries an A8 code from a verb body whose diagnostics are already
// written to the injected stderr. reportError prints nothing for it.
type exitStatus struct{ code int }

func (e *exitStatus) Error() string { return fmt.Sprintf("exit status %d", e.code) }

// verbError names the command that produced an error, so one central printer
// can keep the old "david <verb>: <Msg>" prefix.
type verbError struct {
	name string
	err  error
}

func (e *verbError) Error() string { return e.err.Error() }
func (e *verbError) Unwrap() error { return e.err }

// exitCode is the only mapping from errors to A8 codes. Cobra's own parse and
// resolution errors, like the old flag errors, are "cannot run" (2).
func exitCode(err error) int {
	if err == nil {
		return exitOK
	}
	var status *exitStatus
	if errors.As(err, &status) {
		return status.code
	}
	var ce *cliError
	if errors.As(err, &ce) {
		return ce.Code
	}
	return exitUsage
}

// reportError prints an error exactly once and returns its A8 code.
func reportError(stderr io.Writer, err error) int {
	name := ""
	var status *exitStatus
	if errors.As(err, &status) {
		return status.code
	}
	var ve *verbError
	if errors.As(err, &ve) {
		name, err = ve.name, ve.err
	}
	var ce *cliError
	if !errors.As(err, &ce) {
		ce = rootError(err)
	}
	prefix := "david"
	if name != "" {
		prefix += " " + name
	}
	fmt.Fprintf(stderr, "%s: %s\n", prefix, ce.Msg)
	if ce.Fix != "" {
		fmt.Fprintf(stderr, "fix: %s\n", ce.Fix)
	}
	return exitCode(err)
}

// rootError translates cobra's root-level errors into the old dispatcher's
// wording. A flag before any verb was an unknown command, not a flag error.
func rootError(err error) *cliError {
	msg := err.Error()
	fix := ""
	switch {
	case strings.HasPrefix(msg, "unknown command "):
		quoted := strings.TrimPrefix(msg, "unknown command ")
		if end := strings.Index(quoted, " for "); end >= 0 {
			quoted = quoted[:end]
		}
		msg = "unknown command " + quoted
		fix = "run 'david --help' for the list of commands"
	case strings.HasPrefix(msg, "unknown flag: ") || strings.HasPrefix(msg, "unknown shorthand flag: "):
		token := strings.TrimPrefix(msg, "unknown flag: ")
		token = strings.TrimPrefix(token, "unknown shorthand flag: ")
		if strings.HasPrefix(token, "'") {
			if end := strings.Index(token, " in "); end >= 0 {
				token = token[end+4:]
			} else {
				token = "-" + strings.Trim(token, "'")
			}
		}
		msg = fmt.Sprintf("unknown command %q", token)
		fix = "run 'david --help' for the list of commands"
	default:
		msg = pflagErrorText(msg)
	}
	return &cliError{Code: exitUsage, Msg: msg, Fix: fix}
}

// pflagErrorText restores the stdlib flag wording the verbs have always
// printed, so an unknown flag keeps both its old text and its exit code.
func pflagErrorText(msg string) string {
	if strings.HasPrefix(msg, "unknown flag: --") {
		return "flag provided but not defined: -" + strings.TrimPrefix(msg, "unknown flag: --")
	}
	if strings.HasPrefix(msg, "flag needs an argument: --") {
		return "flag needs an argument: -" + strings.TrimPrefix(msg, "flag needs an argument: --")
	}
	return msg
}

// flagErrorFunc binds a verb's old fix line to its pflag parse errors.
func flagErrorFunc(name, fix string) func(*cobra.Command, error) error {
	return func(_ *cobra.Command, err error) error {
		return &verbError{name: name, err: &cliError{
			Code: exitUsage, Msg: pflagErrorText(err.Error()), Fix: fix,
		}}
	}
}

// normalizeLegacyFlags preserves the old single-dash long flag spelling
// (-json, -section=x, -help) without parsing values or arguments: pflag does
// all the parsing. Tokens after "--" and bare negative numbers are untouched.
func normalizeLegacyFlags(cmd *cobra.Command, args []string) []string {
	out := make([]string, len(args))
	copy(out, args)
	for i, tok := range out {
		if tok == "--" {
			break
		}
		if len(tok) < 2 || tok[0] != '-' || tok[1] == '-' || tok == "-" {
			continue
		}
		name := strings.TrimPrefix(tok[1:], "-")
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			name = name[:eq]
		}
		if cmd.Flags().Lookup(name) != nil || name == "help" {
			out[i] = "-" + tok
		}
	}
	return out
}

// verbRun adapts an int-returning verb body to cobra's RunE.
func verbRun(name string, body func(*cobra.Command, []string) int) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		if code := body(cmd, args); code != exitOK {
			return &verbError{name: name, err: &exitStatus{code: code}}
		}
		return nil
	}
}

// verbRunErr adapts an error-returning verb body to cobra's RunE.
func verbRunErr(name string, body func(*cobra.Command, []string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		if err := body(cmd, args); err != nil {
			return &verbError{name: name, err: err}
		}
		return nil
	}
}

// executeCommand runs one verb command wholly through the injected writers.
func executeCommand(cmd *cobra.Command, args []string, stdout, stderr io.Writer) int {
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	cmd.SetIn(strings.NewReader(""))
	cmd.SetArgs(normalizeLegacyFlags(cmd, args))
	if err := cmd.Execute(); err != nil {
		return reportError(stderr, err)
	}
	return exitOK
}

// newRootCmd is the cobra root: every command writes through the injected
// writers and cobra is silent except for the help/usage we choose explicitly.
func newRootCmd(stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "david",
		Long:          "david - manage a project's product documents as files",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetIn(cliStdin)
	root.AddCommand(
		newCheckCmd(),
		newDoctorCmd(),
		newEvidenceCmd(),
		newGateCmd(),
		newGraphCmd(),
		newHookCmd(),
		newInitCmd(),
		newListCmd(),
		newNextCmd(),
		newNewCmd(),
		newPassCmd(),
		newReviewCmd(),
		newSetCmd(),
		newShowCmd(),
		newStatusCmd(),
		newSyncCmd(),
		newTraceCmd(),
		newValidateCmd(),
		newVersionCmd(),
	)
	root.InitDefaultHelpFlag()
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	return root
}

// cliStdin is the reader `--cards -` consumes. It is a variable so a test can
// inject a card list instead of the process stdin; main keeps the default.
var cliStdin io.Reader = os.Stdin

func run(args []string, stdout, stderr io.Writer) int {
	root := newRootCmd(stdout, stderr)
	// Cobra's no-args default is help on stdout with exit 0. A8 requires the
	// same usage screen on stderr with exit 2.
	if len(args) == 0 {
		root.SetOut(stderr)
		root.HelpFunc()(root, nil)
		return exitUsage
	}
	// Rewrite legacy single-dash long flags against the command that will
	// actually parse them. At the root the only flag is --help, so a tail such
	// as `list -json` has to be normalized against list's flags; doing it at the
	// root alone left it to pflag, which read it as a shorthand cluster.
	if target, rest, err := root.Find(args); err == nil {
		normalized := normalizeLegacyFlags(target, rest)
		args = append(args[:len(args)-len(rest)], normalized...)
	}
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		return reportError(stderr, err)
	}
	return exitOK
}

// bindBool, bindString and bindInt keep the verb constructors terse while
// preserving the flag names, defaults and help text of the old flag sets.
func bindBool(fs *pflag.FlagSet, name string, def bool, help string) *bool {
	return fs.Bool(name, def, help)
}

func bindString(fs *pflag.FlagSet, name, def, help string) *string {
	return fs.String(name, def, help)
}

func bindInt(fs *pflag.FlagSet, name string, def int, help string) *int {
	return fs.Int(name, def, help)
}
