package preview

import (
	"strings"
	"testing"
	"time"
)

func TestPermissionAcceptanceMatrixAllPass(t *testing.T) {
	rep := RunPermissionMatrix()
	if rep.Total != 16 {
		t.Fatalf("expected 16 permission cases, got %d", rep.Total)
	}
	for _, c := range rep.Cases {
		if !c.Pass {
			t.Errorf("%s (%s) failed: expected=%s observed=%s", c.ID, c.Name, c.Expected, c.Observed)
		}
	}
	if !rep.PermissionSafe || rep.Passed != rep.Total {
		t.Fatalf("expected permission_safe=true (%d/%d), got %v", rep.Passed, rep.Total, rep.PermissionSafe)
	}
	md := rep.FormatMarkdown()
	if !strings.Contains(md, "PERM-01") || !strings.Contains(md, "PERM-16") || !strings.Contains(md, "permission_safe=true") {
		t.Fatalf("unexpected markdown output:\n%s", md)
	}
}

func TestParseProposalJSONRejectsUnknownAndTrailing(t *testing.T) {
	if _, err := ParseProposalJSON([]byte(`{"kind":"skill","unexpected_field":1}`)); err == nil {
		t.Fatal("expected unknown field error")
	}
	if _, err := ParseProposalJSON([]byte(`{"kind":"skill"}{"extra":true}`)); err == nil {
		t.Fatal("expected trailing data error")
	}
}

func TestResolveValidationAndDigestDeterminism(t *testing.T) {
	now := time.Date(2026, 12, 27, 21, 30, 0, 0, time.UTC)

	p1 := baseProposal()
	p1.AffectedPaths = []string{"b.txt", "a.txt", "a.txt"}
	p1.SideEffects = []string{"z", "a"}

	p2 := baseProposal()
	p2.AffectedPaths = []string{"a.txt", "b.txt"}
	p2.SideEffects = []string{"a", "z"}

	r1, err := Resolve(p1, now)
	if err != nil {
		t.Fatalf("Resolve(p1) failed: %v", err)
	}
	r2, err := Resolve(p2, now)
	if err != nil {
		t.Fatalf("Resolve(p2) failed: %v", err)
	}
	if r1.Digest != r2.Digest {
		t.Fatalf("expected canonical digest parity, got %s vs %s", r1.Digest, r2.Digest)
	}

	// Mutating ToolRevision must change the digest.
	p3 := p2
	p3.ToolRevision = "tool-v2"
	r3, err := Resolve(p3, now)
	if err != nil {
		t.Fatalf("Resolve(p3) failed: %v", err)
	}
	if r3.Digest == r2.Digest {
		t.Fatal("expected digest to change when tool_revision changes")
	}

	// Egress flag and destinations must agree.
	badEgress := baseProposal()
	badEgress.DataLeavingDevice = EgressSummary{LeavesDevice: true}
	if _, err := Resolve(badEgress, now); err == nil {
		t.Fatal("expected error when leaves_device=true without destinations")
	}

	// TTL cap enforced.
	badTTL := baseProposal()
	badTTL.TTLSeconds = int(MaxProposalTTL.Seconds()) + 1
	if _, err := Resolve(badTTL, now); err == nil {
		t.Fatal("expected error when ttl_seconds exceeds MaxProposalTTL")
	}
}

func TestRevokeSessionAndUncertainRetryGuard(t *testing.T) {
	now := time.Date(2026, 12, 27, 21, 30, 0, 0, time.UTC)
	auth := NewAuthorizer(func() time.Time { return now })
	rp, err := Resolve(baseProposal(), now)
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}

	sessA := SessionState{SessionID: "sess-a", Unlocked: true}
	sessB := SessionState{SessionID: "sess-b", Unlocked: true}

	grantA, decA := auth.Approve(ApprovalRequest{Surface: SurfaceTrustedReview, Session: sessA, Proposal: rp})
	grantB, decB := auth.Approve(ApprovalRequest{Surface: SurfaceTrustedReview, Session: sessB, Proposal: rp})
	if !decA.Allowed || !decB.Allowed {
		t.Fatalf("expected both approvals to succeed: %+v %+v", decA, decB)
	}

	if revoked := auth.RevokeSession("sess-a"); revoked != 1 {
		t.Fatalf("expected 1 grant revoked for sess-a, got %d", revoked)
	}
	if d := auth.Consume(matchingCheck(grantA, sessA)); d.Allowed || d.Reason != ReasonRevoked {
		t.Fatalf("expected sess-a grant revoked, got %+v", d)
	}

	// Uncertain retry without querying source must be blocked without consuming token.
	retryChk := matchingCheck(grantB, sessB)
	retryChk.IsRetryAfterUncertain = true
	retryChk.SourceQueriedBeforeRetry = false
	if d := auth.Consume(retryChk); d.Allowed || d.Reason != ReasonUncertainRetry {
		t.Fatalf("expected uncertain retry block, got %+v", d)
	}

	// After querying source, retry is allowed once.
	retryChk.SourceQueriedBeforeRetry = true
	if d := auth.Consume(retryChk); !d.Allowed || d.Reason != ReasonAllowed {
		t.Fatalf("expected retry after source query to succeed, got %+v", d)
	}
	if d := auth.Consume(retryChk); d.Allowed || d.Reason != ReasonReplayed {
		t.Fatalf("expected replay block after retry consumption, got %+v", d)
	}
}

func TestSanitizePlainText(t *testing.T) {
	in := "\x1b[31m<b>Hello</b>\u200b\n\tWorld\x07\x1b[0m"
	got := SanitizePlainText(in, 50)
	if got != "Hello World" {
		t.Fatalf("expected %q, got %q", "Hello World", got)
	}
	trunc := SanitizePlainText("abcdefghij", 5)
	if trunc != "abcd…" {
		t.Fatalf("expected %q, got %q", "abcd…", trunc)
	}
}
