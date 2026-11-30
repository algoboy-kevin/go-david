package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/schema"
	"github.com/algoboy-kevin/go-david/internal/source"
	"github.com/algoboy-kevin/go-david/internal/validate"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/algoboy-kevin/go-david/internal/yamlio"
)

// newShowFlagSet builds the flag set for `david show REF [--body] [--section H]
// [--max-chars N] [--json]` (A8).
func newShowFlagSet() (*flag.FlagSet, *bool, *bool, *string, *int) {
	fs := flag.NewFlagSet("show", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	body := fs.Bool("body", false, "print the Markdown body")
	showJSON := fs.Bool("json", false, "print one schema:1 JSON object")
	section := fs.String("section", "", "print only this section of the body")
	maxChars := fs.Int("max-chars", 0, "bound the printed body to N characters")
	return fs, body, showJSON, section, maxChars
}

// runShow is the I/O half of the show verb. It returns the A8 exit code: 0 on
// success, 1 on a refusal (unknown ref or section), 2 when it cannot run (bad
// flag or no workspace). The parent registers this function with the dispatcher.
func runShow(args []string, stdout, stderr io.Writer) int {
	fs, body, showJSON, section, maxChars := newShowFlagSet()
	for _, a := range args {
		if a == "--help" || a == "-h" || a == "-help" {
			fs.SetOutput(stdout)
			_ = fs.Parse([]string{"--help"})
			return exitOK
		}
	}
	positional, err := parseInterspersed(fs, args)
	if err != nil {
		fmt.Fprintf(stderr, "david show: %v\nfix: pass --body, --section H, --max-chars N or --json\n", err)
		return exitUsage
	}
	if len(positional) != 1 {
		fmt.Fprintf(stderr, "david show: expected exactly one REF, got %d\nfix: run david show R14\n", len(positional))
		return exitUsage
	}
	if *maxChars < 0 {
		fmt.Fprintf(stderr, "david show: --max-chars %d is negative\nfix: pass a non-negative character count\n", *maxChars)
		return exitUsage
	}
	ref := positional[0]

	src, err := NewSource(".")
	if err != nil {
		fmt.Fprintf(stderr, "david show: %v\nfix: run david show inside a git repository\n", err)
		return exitUsage
	}
	if _, err := workspace.Find(src, "."); err != nil {
		fmt.Fprintf(stderr, "david show: %v\nfix: run david init in this repository\n", err)
		return exitUsage
	}
	items, err := loadShowItems(src)
	if err != nil {
		fmt.Fprintf(stderr, "david show: %v\nfix: fix the item file and run david show again\n", err)
		return exitUsage
	}

	opt := output.ShowOptions{Ref: ref, Body: *body, Section: *section, MaxChars: *maxChars}
	it, err := output.Resolve(ref, items)
	if err != nil {
		showFailure(stdout, *showJSON, "unresolved_ref", err.Error(), "run david list to see valid ids")
		return exitFindings
	}
	text, err := output.Show(it, opt)
	if err != nil {
		showFailure(stdout, *showJSON, "unresolved_section", err.Error(), "run david show REF --body to list the sections")
		return exitFindings
	}

	if *showJSON {
		env := showEnvelope{
			Schema:  1,
			Command: "show",
			OK:      true,
			Ref:     it.ID(),
			Item: &showJSONItem{
				Kind:  it.Kind,
				ID:    it.ID(),
				Title: it.Title(),
				State: it.State(),
			},
		}
		if *body || *section != "" {
			b := text
			env.Body = &b
		}
		b, err := json.Marshal(env)
		if err != nil {
			fmt.Fprintf(stderr, "david show: render json: %v\n", err)
			return exitUsage
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return exitOK
	}
	fmt.Fprint(stdout, text)
	return exitOK
}

// loadShowItems lists the workspace, keeps item files by kind, and decodes
// them. It is deliberately local to this verb: GD-7 owns a similar loader in
// its own worktree, and the parent hoists one copy at integration.
func loadShowItems(src source.Source) (output.ShowItems, error) {
	paths, err := src.List()
	if err != nil {
		return nil, fmt.Errorf("list workspace: %w", err)
	}
	sort.Strings(paths)
	items := make(output.ShowItems, 0, len(paths))
	for _, p := range paths {
		kind, known := validate.KindFor(p)
		if !known || kind == schema.KindConfig || kind == schema.KindPRD {
			continue
		}
		data, err := src.Read(p)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", p, err)
		}
		var it output.ShowItem
		switch kind {
		case schema.KindRequirement:
			var r model.Requirement
			doc, probs := yamlio.Load(data, &r)
			if len(probs) > 0 {
				return nil, fmt.Errorf("%s: %s", p, probs[0].String())
			}
			if doc.HasFront {
				r.Body = doc.Body
			}
			it = output.ShowItem{Kind: "R", Requirement: &r}
		case schema.KindFeature:
			var f model.Feature
			doc, probs := yamlio.Load(data, &f)
			if len(probs) > 0 {
				return nil, fmt.Errorf("%s: %s", p, probs[0].String())
			}
			if doc.HasFront {
				f.Body = doc.Body
			}
			it = output.ShowItem{Kind: "F", Feature: &f}
		case schema.KindSpec:
			var s model.Spec
			doc, probs := yamlio.Load(data, &s)
			if len(probs) > 0 {
				return nil, fmt.Errorf("%s: %s", p, probs[0].String())
			}
			if doc.HasFront {
				s.Body = doc.Body
			}
			it = output.ShowItem{Kind: "S", Spec: &s}
		case schema.KindReview:
			var v model.ReviewItem
			doc, probs := yamlio.Load(data, &v)
			if len(probs) > 0 {
				return nil, fmt.Errorf("%s: %s", p, probs[0].String())
			}
			if doc.HasFront {
				v.Body = doc.Body
			}
			it = output.ShowItem{Kind: "REV", Review: &v}
		case schema.KindDocument:
			var d model.Document
			doc, probs := yamlio.Load(data, &d)
			if len(probs) > 0 {
				return nil, fmt.Errorf("%s: %s", p, probs[0].String())
			}
			if doc.HasFront {
				d.Body = doc.Body
			}
			it = output.ShowItem{Kind: "DOC", Document: &d}
		}
		items = append(items, it)
	}
	return items, nil
}

// showError is the A8 finding inside an error envelope.
type showError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

// showJSONItem is the item summary in a success envelope.
type showJSONItem struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Title string `json:"title"`
	State string `json:"state"`
}

// showEnvelope is the schema:1 shape show --json prints.
type showEnvelope struct {
	Schema  int           `json:"schema"`
	Command string        `json:"command"`
	OK      bool          `json:"ok"`
	Ref     string        `json:"ref,omitempty"`
	Item    *showJSONItem `json:"item,omitempty"`
	Body    *string       `json:"body,omitempty"`
	Error   *showError    `json:"error,omitempty"`
}

// showFailure writes one A8 finding: JSON to stdout for --json, compact text
// to stdout otherwise. "cannot run" diagnostics go to stderr, not here.
func showFailure(stdout io.Writer, showJSON bool, code, message, fix string) {
	if showJSON {
		b, err := json.Marshal(showEnvelope{
			Schema:  1,
			Command: "show",
			OK:      false,
			Error:   &showError{Code: code, Message: message, Fix: fix},
		})
		if err != nil {
			return
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return
	}
	fmt.Fprintf(stdout, "error  %s  %s  fix: %s\n", code, strings.TrimSpace(message), fix)
}
