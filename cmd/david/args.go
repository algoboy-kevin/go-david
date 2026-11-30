package main

import (
	"flag"
	"fmt"
	"strings"
)

// parseInterspersed parses args against fs, allowing flags before, between and after positional arguments.
// It returns the positional arguments in their original order.
func parseInterspersed(fs *flag.FlagSet, args []string) (positional []string, err error) {
	var flagArgs []string
	flagsEnded := false
	for i := 0; i < len(args); i++ {
		tok := args[i]
		if flagsEnded {
			positional = append(positional, tok)
			continue
		}
		if tok == "--" {
			flagsEnded = true
			continue
		}
		if tok == "-" || !strings.HasPrefix(tok, "-") {
			positional = append(positional, tok)
			continue
		}
		// A dash followed by a digit is a negative number, not a flag.
		if len(tok) > 1 && tok[1] >= '0' && tok[1] <= '9' {
			positional = append(positional, tok)
			continue
		}

		flagArgs = append(flagArgs, tok)
		name := strings.TrimLeft(tok, "-")
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			name = name[:eq]
		}
		f := fs.Lookup(name)
		if f == nil {
			// Let fs.Parse report the standard "not defined" error.
			continue
		}
		if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
			continue
		}
		// Non-bool flags take the next token as their value, even if it starts with '-'.
		if !strings.Contains(tok, "=") {
			if i+1 >= len(args) {
				return nil, fmt.Errorf("flag needs an argument: -%s", name)
			}
			i++
			flagArgs = append(flagArgs, args[i])
		}
	}
	err = fs.Parse(flagArgs)
	return positional, err
}
