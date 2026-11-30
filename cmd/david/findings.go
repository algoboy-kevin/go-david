package main

import (
	"github.com/algoboy-kevin/go-david/internal/gates"
	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/source"
	"github.com/algoboy-kevin/go-david/internal/workspace"
)

// assembleFindings is the one place the finding stream is built.
//
// check renders it and status counts it. They used to assemble it separately,
// and the copies drifted twice: status never learned about the AGENTS.md block
// findings (GD-36) or the guide-drift findings, so on the same workspace check
// said "1 warnings" and status said "0 warnings". A second copy of a rule is a
// second implementation of that rule; this function is the single owner.
//
// The modes that are check's alone (--rev's git reader is passed in as reader,
// --diff's added findings) are applied by check on top of this stream. Anything
// that is part of the workspace's state belongs HERE, or status will be wrong.
func assembleFindings(items output.Items, cfg model.Config, paths []string, reader gates.LineReader, src source.Source) (workspace.Index, []workspace.Finding) {
	idx, findings := workspace.BuildIndex(buildRefItems(items, itemFiles(paths)))
	findings = append(findings, workspace.CheckRefs(idx)...)
	findings = append(findings, workspace.CheckCycles(idx)...)
	findings = append(findings, gates.Check(items, cfg)...)
	// A7's approval gate reads the same config. Blocked flags and blocked_work
	// are already part of gates.Check (verified, not duplicated here).
	findings = append(findings, gates.CheckApproval(items, cfg)...)
	findings = append(findings, checkMissingSections(items, cfg)...)
	findings = append(findings, checkGuideDrift(src)...)
	findings = append(findings, gates.CheckEvidence(items, reader)...)
	// A11's block states are findings on the configured AgentsMD file.
	findings = append(findings, checkAgentsBlock(reader, cfg)...)
	return idx, workspace.SortFindings(findings)
}

// treeReader adapts a source.Source to the gates line reader: the working tree
// as it is on disk.
func treeReader(src source.Source) gates.LineReader {
	return func(path string) ([]byte, bool) {
		body, err := src.Read(path)
		if err != nil {
			return nil, false
		}
		return body, true
	}
}
