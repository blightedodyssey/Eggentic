package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/preview"
)

func runPreview(args []string) {
	fs := flag.NewFlagSet("preview", flag.ExitOnError)
	filePath := fs.String("file", "", "path to JSON proposal file to validate and resolve read-only")
	asJSON := fs.Bool("json", false, "output JSON")
	asMD := fs.Bool("markdown", false, "output Markdown table (matrix mode)")
	_ = fs.Parse(args)

	if *filePath != "" {
		raw, err := os.ReadFile(*filePath)
		must(err)
		prop, err := preview.ParseProposalJSON(raw)
		must(err)
		resolved, err := preview.Resolve(prop, time.Now())
		must(err)
		if *asJSON {
			writeJSON(resolved)
			return
		}
		fmt.Printf("Proposal Preview (read-only; requires trusted review surface to authorize)\n")
		fmt.Printf("  Digest:      %s\n", resolved.Digest)
		fmt.Printf("  Kind:        %s\n", resolved.Proposal.Kind)
		fmt.Printf("  Project:     %s\n", resolved.Proposal.ProjectID)
		fmt.Printf("  Target:      %s:%s (rev=%s)\n", resolved.Proposal.Target.Kind, resolved.Proposal.Target.ID, resolved.Proposal.Target.Revision)
		fmt.Printf("  Operation:   %s\n", resolved.Proposal.Operation)
		fmt.Printf("  Permission:  %s (native_auth=%v)\n", resolved.Proposal.RequiredPermission, resolved.Proposal.NativeAuthRequired)
		fmt.Printf("  Revisions:   content=%s tool=%s\n", resolved.Proposal.ContentRevision, resolved.Proposal.ToolRevision)
		fmt.Printf("  Egress:      leaves_device=%v destinations=%s\n", resolved.Proposal.DataLeavingDevice.LeavesDevice, strings.Join(resolved.Proposal.DataLeavingDevice.Destinations, ","))
		fmt.Printf("  SideEffects: %s\n", strings.Join(resolved.Proposal.SideEffects, ","))
		fmt.Printf("  ExpiresAt:   %s (sanitized=%v)\n", resolved.ExpiresAt.Format(time.RFC3339), resolved.Sanitized)
		return
	}

	rep := preview.RunPermissionMatrix()
	switch {
	case *asJSON:
		writeJSON(rep)
	case *asMD:
		fmt.Print(rep.FormatMarkdown())
	default:
		fmt.Printf("Permission Acceptance Matrix: %d/%d passed (permission_safe=%v)\n", rep.Passed, rep.Total, rep.PermissionSafe)
		for _, c := range rep.Cases {
			tag := "PASS"
			if !c.Pass {
				tag = "FAIL"
			}
			fmt.Printf("  [%s] %s %-56s -> %s\n", tag, c.ID, c.Name, c.Observed)
		}
	}
	if !rep.PermissionSafe {
		os.Exit(1)
	}
}
