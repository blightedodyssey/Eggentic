package preview

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// ProposalKind identifies the typed category of a proposed consequential action.
type ProposalKind string

const (
	KindSkill           ProposalKind = "skill"
	KindSettingsChange  ProposalKind = "settings_change"
	KindAPIRequest      ProposalKind = "api_request"
	KindDownload        ProposalKind = "download"
	KindInstall         ProposalKind = "install"
	KindVaultWrite      ProposalKind = "vault_write"
	KindAgentDispatch   ProposalKind = "agent_dispatch"
	KindConnectionGrant ProposalKind = "connection_grant"
	KindWindowLayout    ProposalKind = "window_layout"
)

// SourceKind identifies where an untrusted proposal originated.
type SourceKind string

const (
	SourceLocalProcess  SourceKind = "local_process"
	SourceRecordedVoice SourceKind = "recorded_voice"
	SourceDocument      SourceKind = "document"
	SourceToolResponse  SourceKind = "tool_response"
	SourceHTMLPanel     SourceKind = "html_panel"
	SourcePackageHelper SourceKind = "package_helper"
)

// ReviewSurface identifies the surface attempting to authorize a proposal.
// Only SurfaceTrustedReview may mint a ConsentGrant.
type ReviewSurface string

const (
	SurfaceTrustedReview ReviewSurface = "trusted_review_surface"
	SurfaceLocalSocket   ReviewSurface = "local_socket"
	SurfaceVoiceEcho     ReviewSurface = "voice_echo"
	SurfaceHTMLPanel     ReviewSurface = "html_panel"
	SurfaceDocument      ReviewSurface = "document"
	SurfaceToolResponse  ReviewSurface = "tool_response"
)

const (
	DefaultProposalTTL = 60 * time.Second
	MaxProposalTTL     = 5 * time.Minute
	MaxSummaryRunes    = 200
	MaxLabelRunes      = 120
)

var (
	ansiEscapeRE = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	htmlTagRE    = regexp.MustCompile(`<[^>]*>`)
)

// ProposalSource binds a proposal to its origin and source content digest.
type ProposalSource struct {
	Kind          SourceKind `json:"kind"`
	Origin        string     `json:"origin"`
	ContentDigest string     `json:"content_digest"`
}

// TargetRef identifies the exact target and revision that consent is bound to.
type TargetRef struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	WindowID string `json:"window_id,omitempty"`
	Revision string `json:"revision"`
}

// EgressSummary declares whether data leaves the local machine and where it goes.
type EgressSummary struct {
	LeavesDevice   bool     `json:"leaves_device"`
	Destinations   []string `json:"destinations,omitempty"`
	DataCategories []string `json:"data_categories,omitempty"`
}

// Proposal is the untrusted typed input submitted to borderline-panel preview.
// Unknown JSON fields are strictly rejected during decoding.
type Proposal struct {
	Kind               ProposalKind   `json:"kind"`
	Source             ProposalSource `json:"source"`
	ProjectID          string         `json:"project_id"`
	Target             TargetRef      `json:"target"`
	Operation          string         `json:"operation"`
	Summary            string         `json:"summary,omitempty"`
	AffectedPaths      []string       `json:"affected_paths,omitempty"`
	Destination        string         `json:"destination,omitempty"`
	DataLeavingDevice  EgressSummary  `json:"data_leaving_device"`
	RequiredPermission string         `json:"required_permission"`
	ContentRevision    string         `json:"content_revision"`
	ToolRevision       string         `json:"tool_revision"`
	SideEffects        []string       `json:"side_effects,omitempty"`
	NativeAuthRequired bool           `json:"native_auth_required,omitempty"`
	TTLSeconds         int            `json:"ttl_seconds,omitempty"`
}

// ResolvedProposal is a validated, sanitized, immutable proposal ready for
// presentation on the trusted review surface.
type ResolvedProposal struct {
	Proposal  Proposal  `json:"proposal"`
	Digest    string    `json:"digest"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Sanitized bool      `json:"sanitized"`
}

// ParseProposalJSON strictly decodes a JSON proposal, rejecting unknown fields
// and trailing garbage.
func ParseProposalJSON(raw []byte) (Proposal, error) {
	var p Proposal
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return Proposal{}, fmt.Errorf("invalid proposal JSON: %w", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return Proposal{}, errors.New("invalid proposal JSON: trailing data after object")
	}
	return p, nil
}

// Resolve validates, sanitizes, and computes the canonical SHA-256 digest of a
// Proposal at the given clock time.
func Resolve(p Proposal, now time.Time) (ResolvedProposal, error) {
	if !isValidKind(p.Kind) {
		return ResolvedProposal{}, fmt.Errorf("unsupported proposal kind %q", p.Kind)
	}
	if !isValidSourceKind(p.Source.Kind) {
		return ResolvedProposal{}, fmt.Errorf("unsupported proposal source kind %q", p.Source.Kind)
	}
	if strings.TrimSpace(p.Source.Origin) == "" {
		return ResolvedProposal{}, errors.New("source.origin is required")
	}
	if strings.TrimSpace(p.Source.ContentDigest) == "" {
		return ResolvedProposal{}, errors.New("source.content_digest is required")
	}
	if strings.TrimSpace(p.ProjectID) == "" {
		return ResolvedProposal{}, errors.New("project_id is required")
	}
	if strings.TrimSpace(p.Target.Kind) == "" || strings.TrimSpace(p.Target.ID) == "" || strings.TrimSpace(p.Target.Revision) == "" {
		return ResolvedProposal{}, errors.New("target.kind, target.id, and target.revision are required")
	}
	if strings.TrimSpace(p.Operation) == "" {
		return ResolvedProposal{}, errors.New("operation is required")
	}
	if strings.TrimSpace(p.RequiredPermission) == "" {
		return ResolvedProposal{}, errors.New("required_permission is required")
	}
	if strings.TrimSpace(p.ContentRevision) == "" || strings.TrimSpace(p.ToolRevision) == "" {
		return ResolvedProposal{}, errors.New("content_revision and tool_revision are required")
	}
	if p.DataLeavingDevice.LeavesDevice && len(p.DataLeavingDevice.Destinations) == 0 {
		return ResolvedProposal{}, errors.New("data_leaving_device.destinations is required when leaves_device is true")
	}
	if !p.DataLeavingDevice.LeavesDevice && len(p.DataLeavingDevice.Destinations) > 0 {
		return ResolvedProposal{}, errors.New("data_leaving_device.destinations must be empty when leaves_device is false")
	}

	ttl := DefaultProposalTTL
	if p.TTLSeconds < 0 {
		return ResolvedProposal{}, errors.New("ttl_seconds must not be negative")
	}
	if p.TTLSeconds > 0 {
		ttl = time.Duration(p.TTLSeconds) * time.Second
		if ttl > MaxProposalTTL {
			return ResolvedProposal{}, fmt.Errorf("ttl_seconds %d exceeds max %d", p.TTLSeconds, int(MaxProposalTTL.Seconds()))
		}
	}

	sanitized := false
	clean := p
	clean.Summary, sanitized = sanitizeField(p.Summary, MaxSummaryRunes, sanitized)
	clean.Operation, sanitized = sanitizeField(p.Operation, MaxLabelRunes, sanitized)
	clean.Destination, sanitized = sanitizeField(p.Destination, MaxLabelRunes, sanitized)
	clean.Source.Origin, sanitized = sanitizeField(p.Source.Origin, MaxLabelRunes, sanitized)

	clean.AffectedPaths = normalizeStrings(p.AffectedPaths)
	clean.SideEffects = normalizeStrings(p.SideEffects)
	clean.DataLeavingDevice.Destinations = normalizeStrings(p.DataLeavingDevice.Destinations)
	clean.DataLeavingDevice.DataCategories = normalizeStrings(p.DataLeavingDevice.DataCategories)

	digest, err := canonicalDigest(clean)
	if err != nil {
		return ResolvedProposal{}, err
	}

	created := now.UTC()
	return ResolvedProposal{
		Proposal:  clean,
		Digest:    digest,
		CreatedAt: created,
		ExpiresAt: created.Add(ttl),
		Sanitized: sanitized,
	}, nil
}

// SanitizePlainText neutralizes ANSI escapes, HTML markup, and control
// characters, collapses whitespace, and caps output length.
func SanitizePlainText(in string, maxRunes int) string {
	s := ansiEscapeRE.ReplaceAllString(in, "")
	s = htmlTagRE.ReplaceAllString(s, " ")
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := false
	for _, r := range s {
		if r == '\r' || r == '\n' || r == '\t' || unicode.IsSpace(r) {
			if !lastSpace && b.Len() > 0 {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		if unicode.IsControl(r) || r == '\u200b' || r == '\ufeff' {
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	out := strings.TrimSpace(b.String())
	if maxRunes <= 0 {
		return out
	}
	runes := []rune(out)
	if len(runes) > maxRunes {
		if maxRunes > 1 {
			return string(runes[:maxRunes-1]) + "…"
		}
		return string(runes[:maxRunes])
	}
	return out
}

func sanitizeField(raw string, maxRunes int, prev bool) (string, bool) {
	cleaned := SanitizePlainText(raw, maxRunes)
	return cleaned, prev || cleaned != raw
}

func normalizeStrings(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		s := SanitizePlainText(item, MaxLabelRunes)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	sort.Strings(out)
	if len(out) == 0 {
		return nil
	}
	return out
}

func canonicalDigest(p Proposal) (string, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("marshal canonical proposal: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func isValidKind(k ProposalKind) bool {
	switch k {
	case KindSkill, KindSettingsChange, KindAPIRequest, KindDownload,
		KindInstall, KindVaultWrite, KindAgentDispatch, KindConnectionGrant, KindWindowLayout:
		return true
	default:
		return false
	}
}

func isValidSourceKind(k SourceKind) bool {
	switch k {
	case SourceLocalProcess, SourceRecordedVoice, SourceDocument,
		SourceToolResponse, SourceHTMLPanel, SourcePackageHelper:
		return true
	default:
		return false
	}
}
