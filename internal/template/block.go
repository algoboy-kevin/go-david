package template

import (
	_ "embed"
)

//go:embed block.md
var agentsBlock []byte

// AgentsBlock returns the exact bytes of the managed AGENTS.md block body.
// The bytes are compiled into the binary; nothing is read at runtime.
func AgentsBlock() []byte {
	return append([]byte(nil), agentsBlock...)
}
