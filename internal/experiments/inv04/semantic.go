// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0
//
// Package inv04 is an isolated research prototype. It is not wired to runtime,
// provider credentials, persistence, or production verification paths.
package inv04

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const ContractVersion = "inv04-effect-contract-v0"
const CanonicalizationVersion = "json-struct-v1"

const expectedEffectDigestDomain = "NAEOS/INV04/EXPECTED-EFFECT"
const authorizationBindingDigestDomain = "NAEOS/INV04/AUTHORIZATION-BINDING"

type ExpectedEffect struct {
	ContractVersion       string            `json:"contract_version"`
	TenantScope           string            `json:"tenant_scope"`
	ProviderAccountScopes map[string]string `json:"provider_account_scopes"`
	PrincipalIssuer       string            `json:"principal_issuer"`
	PrincipalSubject      string            `json:"principal_subject"`
	Operation             string            `json:"operation"`
	Target                string            `json:"target"`
	ParametersSHA256      string            `json:"parameters_sha256"`
	Postcondition         string            `json:"postcondition"`
	ExecutionID           string            `json:"execution_id"`
	AttemptID             string            `json:"attempt_id"`
	AuthorizationID       string            `json:"authorization_id"`
	AuthorizationVersion  string            `json:"authorization_version"`
}

type Provenance struct {
	Provider          string    `json:"provider"`
	AccountScope      string    `json:"account_scope"`
	EventID           string    `json:"event_id"`
	ObjectID          string    `json:"object_id"`
	SchemaVersion     string    `json:"schema_version"`
	AdapterVersion    string    `json:"adapter_version"`
	MappingVersion    string    `json:"mapping_version"`
	SourceSequence    string    `json:"source_sequence,omitempty"`
	SequenceNumber    uint64    `json:"sequence_number,omitempty"`
	SequencePresent   bool      `json:"sequence_present"`
	PreviousEventID   string    `json:"previous_event_id,omitempty"`
	OccurredAt        time.Time `json:"occurred_at"`
	ObservedAt        time.Time `json:"observed_at"`
	RawEvidenceSHA256 string    `json:"raw_evidence_sha256"`
}

type Observation struct {
	TenantScope      string     `json:"tenant_scope"`
	PrincipalIssuer  string     `json:"principal_issuer"`
	PrincipalSubject string     `json:"principal_subject"`
	Operation        string     `json:"operation"`
	Target           string     `json:"target"`
	ParametersSHA256 string     `json:"parameters_sha256"`
	Postcondition    string     `json:"postcondition"`
	ExecutionID      string     `json:"execution_id"`
	AttemptID        string     `json:"attempt_id"`
	ProviderRequest  string     `json:"provider_request_id"`
	Provenance       Provenance `json:"provenance"`
}

type Adapter interface {
	Provider() string
	SchemaVersion() string
	AdapterVersion() string
	Normalize(raw []byte) (Observation, error)
}

type EvidenceState string

const (
	Supported    EvidenceState = "SUPPORTED"
	Contradicted EvidenceState = "CONTRADICTED"
	Incomplete   EvidenceState = "INCOMPLETE"
	Stale        EvidenceState = "STALE"
	Conflicting  EvidenceState = "CONFLICTING"
	Unknown      EvidenceState = "UNKNOWN"
)

type Dimension struct {
	Name   string `json:"name"`
	Result string `json:"result"`
}

type AuthorityClass string

const (
	AuthorityAuthoritative AuthorityClass = "AUTHORITATIVE"
	AuthorityCorroborating AuthorityClass = "CORROBORATING"
)

type SourceRule struct {
	Authority                  AuthorityClass
	Required                   bool
	RequireSequence            bool
	ExpectedSequence           uint64
	RequirePredecessor         bool
	ExpectedPredecessorEventID string
}

type ReducerPolicy struct {
	Version string
	Sources map[string]SourceRule // keyed by provider; policy is supplied out-of-band
}

type SourceEvidence struct {
	Verdict         Verdict
	SequenceNumber  uint64
	SequencePresent bool
	PreviousEventID string
}

type SourceReference struct {
	Provider          string         `json:"provider"`
	EventID           string         `json:"event_id"`
	Authority         AuthorityClass `json:"authority"`
	State             EvidenceState  `json:"state"`
	SemanticSHA256    string         `json:"semantic_sha256"`
	RawEvidenceSHA256 string         `json:"raw_evidence_sha256"`
	SequenceNumber    uint64         `json:"sequence_number,omitempty"`
	PreviousEventID   string         `json:"previous_event_id,omitempty"`
}

type Verdict struct {
	State                      EvidenceState     `json:"state"`
	ContractVersion            string            `json:"contract_version"`
	AuthorizationID            string            `json:"authorization_id"`
	AuthorizationVersion       string            `json:"authorization_version"`
	AuthorizationBindingSHA256 string            `json:"authorization_binding_sha256"`
	ExpectedEffectSHA256       string            `json:"expected_effect_sha256"`
	ObservationSHA256          string            `json:"observation_sha256"`
	SemanticSHA256             string            `json:"semantic_sha256"`
	RawEvidenceSHA256          string            `json:"raw_evidence_sha256"`
	Provider                   string            `json:"provider"`
	EventID                    string            `json:"event_id"`
	SequenceNumber             uint64            `json:"sequence_number,omitempty"`
	SequencePresent            bool              `json:"sequence_present"`
	PreviousEventID            string            `json:"previous_event_id,omitempty"`
	SchemaVersion              string            `json:"schema_version"`
	AdapterVersion             string            `json:"adapter_version"`
	MappingVersion             string            `json:"mapping_version"`
	CanonicalizationVersion    string            `json:"canonicalization_version"`
	PolicyVersion              string            `json:"policy_version"`
	ReducerPolicyVersion       string            `json:"reducer_policy_version,omitempty"`
	Sources                    []SourceReference `json:"sources,omitempty"`
	Dimensions                 []Dimension       `json:"dimensions"`
	Explanation                string            `json:"explanation"`
}

func Digest(v any) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// digestWithDomain prevents a digest created for one semantic purpose or
// contract version from being reused as another purpose/version.
func digestWithDomain(domain, version string, value any) (string, error) {
	if strings.TrimSpace(domain) == "" || strings.TrimSpace(version) == "" {
		return "", errors.New("digest domain and version are required")
	}
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	framed := append([]byte(domain+"\x00"+version+"\x00"), data...)
	sum := sha256.Sum256(framed)
	return hex.EncodeToString(sum[:]), nil
}

func ValidSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func verify(expected ExpectedEffect, obs Observation, now time.Time, maxAge time.Duration, policyVersion string) Verdict {
	verdict := Verdict{
		State:                   Unknown,
		ContractVersion:         expected.ContractVersion,
		AuthorizationID:         expected.AuthorizationID,
		AuthorizationVersion:    expected.AuthorizationVersion,
		Provider:                obs.Provenance.Provider,
		EventID:                 obs.Provenance.EventID,
		SchemaVersion:           obs.Provenance.SchemaVersion,
		AdapterVersion:          obs.Provenance.AdapterVersion,
		MappingVersion:          obs.Provenance.MappingVersion,
		CanonicalizationVersion: CanonicalizationVersion,
		PolicyVersion:           policyVersion,
		RawEvidenceSHA256:       obs.Provenance.RawEvidenceSHA256,
		SequenceNumber:          obs.Provenance.SequenceNumber,
		SequencePresent:         obs.Provenance.SequencePresent,
		PreviousEventID:         obs.Provenance.PreviousEventID,
	}
	verdict.ExpectedEffectSHA256, _ = digestWithDomain(expectedEffectDigestDomain, expected.ContractVersion, expected)
	authorizationBinding := struct {
		AuthorizationID      string
		AuthorizationVersion string
	}{expected.AuthorizationID, expected.AuthorizationVersion}
	verdict.AuthorizationBindingSHA256, _ = digestWithDomain(
		authorizationBindingDigestDomain,
		expected.ContractVersion,
		authorizationBinding,
	)
	verdict.ObservationSHA256, _ = Digest(obs)

	semantic := struct {
		TenantScope, PrincipalIssuer, PrincipalSubject     string
		Operation, Target, ParametersSHA256, Postcondition string
		ExecutionID, AttemptID                             string
	}{
		obs.TenantScope, obs.PrincipalIssuer, obs.PrincipalSubject,
		obs.Operation, obs.Target, obs.ParametersSHA256, obs.Postcondition,
		obs.ExecutionID, obs.AttemptID,
	}
	verdict.SemanticSHA256, _ = Digest(semantic)

	if policyVersion == "" || maxAge <= 0 || expected.ContractVersion == "" ||
		expected.ContractVersion != ContractVersion ||
		expected.ExecutionID == "" || expected.AttemptID == "" ||
		expected.AuthorizationID == "" || expected.AuthorizationVersion == "" {
		verdict.State = Incomplete
		verdict.Explanation = "required policy, supported contract version, freshness bound, execution, attempt, or authorization reference binding is missing"
		return verdict
	}
	if !ValidSHA256(obs.Provenance.RawEvidenceSHA256) ||
		obs.Provenance.Provider == "" ||
		obs.Provenance.EventID == "" ||
		obs.Provenance.ObjectID == "" ||
		obs.Provenance.SchemaVersion == "" ||
		obs.Provenance.AdapterVersion == "" ||
		obs.Provenance.MappingVersion == "" ||
		obs.Provenance.OccurredAt.IsZero() ||
		obs.Provenance.ObservedAt.IsZero() {
		verdict.State = Incomplete
		verdict.Explanation = "source provenance is incomplete or its raw-evidence digest is malformed"
		return verdict
	}

	age := now.Sub(obs.Provenance.ObservedAt)
	if age < -30*time.Second || age > maxAge || obs.Provenance.OccurredAt.After(now.Add(30*time.Second)) {
		verdict.State = Stale
		verdict.Explanation = "observation is outside the accepted freshness or clock-skew window"
		return verdict
	}

	checks := []struct {
		name string
		got  string
		want string
	}{
		{"tenant_scope", obs.TenantScope, expected.TenantScope},
		{"principal_issuer", obs.PrincipalIssuer, expected.PrincipalIssuer},
		{"principal_subject", obs.PrincipalSubject, expected.PrincipalSubject},
		{"operation", obs.Operation, expected.Operation},
		{"target", obs.Target, expected.Target},
		{"parameters_sha256", obs.ParametersSHA256, expected.ParametersSHA256},
		{"postcondition", obs.Postcondition, expected.Postcondition},
		{"execution_id", obs.ExecutionID, expected.ExecutionID},
		{"attempt_id", obs.AttemptID, expected.AttemptID},
		{"provider_object_id", obs.Provenance.ObjectID, expected.Target},
	}
	mismatch := false
	missing := false
	for _, check := range checks {
		result := "MATCH"
		if strings.TrimSpace(check.got) == "" || strings.TrimSpace(check.want) == "" {
			result = "MISSING"
			missing = true
		} else if check.got != check.want {
			result = "MISMATCH"
			mismatch = true
		}
		verdict.Dimensions = append(verdict.Dimensions, Dimension{Name: check.name, Result: result})
	}

	expectedAccount, accountConfigured := expected.ProviderAccountScopes[obs.Provenance.Provider]
	accountResult := "MATCH"
	if !accountConfigured || strings.TrimSpace(expectedAccount) == "" || strings.TrimSpace(obs.Provenance.AccountScope) == "" {
		missing = true
		accountResult = "MISSING"
	} else if obs.Provenance.AccountScope != expectedAccount {
		mismatch = true
		accountResult = "MISMATCH"
	}
	verdict.Dimensions = append(verdict.Dimensions, Dimension{Name: "provider_account_scope", Result: accountResult})

	switch {
	case mismatch:
		verdict.State = Contradicted
		verdict.Explanation = "one or more required semantic dimensions contradict the authorized expected effect"
	case missing:
		verdict.State = Incomplete
		verdict.Explanation = "one or more required semantic dimensions are missing"
	default:
		verdict.State = Supported
		verdict.Explanation = "all required semantic dimensions match under the pinned prototype policy"
	}
	return verdict
}

// Reduce deliberately refuses to infer source authority from provider payloads.
// Call ReduceWithPolicy with an independently pinned policy to obtain an aggregate.
func Reduce(verdicts []Verdict) Verdict {
	if len(verdicts) == 0 {
		return Verdict{State: Unknown, Explanation: "no observations"}
	}
	return Verdict{State: Unknown, Explanation: "source authority policy is required; provider observations cannot self-assign authority"}
}

// SourceEvidenceFromVerdict carries only sequence and causality fields that the
// provider adapter actually normalized. It never infers a predecessor.
func SourceEvidenceFromVerdict(verdict Verdict) SourceEvidence {
	return SourceEvidence{
		Verdict:         verdict,
		SequenceNumber:  verdict.SequenceNumber,
		SequencePresent: verdict.SequencePresent,
		PreviousEventID: verdict.PreviousEventID,
	}
}

func ReduceWithPolicy(evidence []SourceEvidence, policy ReducerPolicy) Verdict {
	result := Verdict{State: Unknown, ReducerPolicyVersion: policy.Version}
	if strings.TrimSpace(policy.Version) == "" || len(policy.Sources) == 0 {
		result.Explanation = "pinned reducer policy and source rules are required"
		return result
	}
	if len(evidence) == 0 {
		result.Explanation = "no source evidence"
		return result
	}

	seen := make(map[string]SourceEvidence)
	presentProviders := make(map[string]bool)
	sequenceInvalid, predecessorInvalid := false, false
	unknownAuthority, duplicateConflict := false, false
	for _, item := range evidence {
		v := item.Verdict
		if strings.TrimSpace(v.Provider) == "" || strings.TrimSpace(v.EventID) == "" {
			result.State = Incomplete
			result.Explanation = "source identity requires provider and event ID"
			return result
		}
		rule, ok := policy.Sources[v.Provider]
		if !ok || (rule.Authority != AuthorityAuthoritative && rule.Authority != AuthorityCorroborating) {
			unknownAuthority = true
		}
		if ok && rule.RequireSequence && (!item.SequencePresent || item.SequenceNumber != rule.ExpectedSequence) {
			sequenceInvalid = true
		}
		if ok && rule.RequirePredecessor && (strings.TrimSpace(item.PreviousEventID) == "" ||
			item.PreviousEventID != rule.ExpectedPredecessorEventID) {
			predecessorInvalid = true
		}

		sourceID := v.Provider + "\x00" + v.EventID
		if previous, duplicate := seen[sourceID]; duplicate {
			if previous.Verdict.State != v.State ||
				previous.Verdict.SemanticSHA256 != v.SemanticSHA256 ||
				previous.Verdict.RawEvidenceSHA256 != v.RawEvidenceSHA256 {
				duplicateConflict = true
			}
		} else {
			seen[sourceID] = item
		}
		presentProviders[v.Provider] = true
		result.Sources = append(result.Sources, SourceReference{
			Provider: v.Provider, EventID: v.EventID, Authority: rule.Authority,
			State: v.State, SemanticSHA256: v.SemanticSHA256,
			RawEvidenceSHA256: v.RawEvidenceSHA256,
			SequenceNumber:    item.SequenceNumber, PreviousEventID: item.PreviousEventID,
		})
	}

	sort.Slice(result.Sources, func(i, j int) bool {
		if result.Sources[i].Provider != result.Sources[j].Provider {
			return result.Sources[i].Provider < result.Sources[j].Provider
		}
		if result.Sources[i].EventID != result.Sources[j].EventID {
			return result.Sources[i].EventID < result.Sources[j].EventID
		}
		return result.Sources[i].RawEvidenceSHA256 < result.Sources[j].RawEvidenceSHA256
	})

	for provider, rule := range policy.Sources {
		if rule.Required && !presentProviders[provider] {
			result.State = Incomplete
			result.Explanation = "one or more required source providers are absent"
			return result
		}
	}
	if unknownAuthority {
		result.State = Unknown
		result.Explanation = "one or more source authorities are absent or ambiguous in the pinned reducer policy"
		return result
	}
	if sequenceInvalid || predecessorInvalid {
		result.State = Incomplete
		result.Explanation = "required source sequence or causal predecessor is missing or inconsistent with the pinned source contract"
		return result
	}
	if duplicateConflict {
		result.State = Conflicting
		result.Explanation = "duplicate source identity carries non-identical evidence"
		return result
	}

	hasAuthoritative := false
	hasContradicted, hasConflicting := false, false
	hasUnknown, hasIncomplete, hasStale := false, false, false
	semanticDigest := ""
	sourceIDs := make([]string, 0, len(seen))
	for sourceID := range seen {
		sourceIDs = append(sourceIDs, sourceID)
	}
	sort.Strings(sourceIDs)
	for _, sourceID := range sourceIDs {
		v := seen[sourceID].Verdict
		rule := policy.Sources[v.Provider]
		if rule.Authority == AuthorityAuthoritative {
			hasAuthoritative = true
		}
		switch v.State {
		case Contradicted:
			hasContradicted = true
			continue
		case Conflicting:
			hasConflicting = true
			continue
		case Unknown:
			hasUnknown = true
			continue
		case Incomplete:
			hasIncomplete = true
			continue
		case Stale:
			hasStale = true
			continue
		case Supported:
			if !ValidSHA256(v.SemanticSHA256) {
				hasIncomplete = true
				continue
			}
		default:
			hasUnknown = true
			continue
		}
		if semanticDigest == "" {
			semanticDigest = v.SemanticSHA256
		} else if semanticDigest != v.SemanticSHA256 {
			result.State = Conflicting
			result.Explanation = "policy-recognized sources disagree on normalized semantic effect"
			return result
		}
	}
	if hasContradicted {
		result.State = Contradicted
		result.Explanation = "at least one policy-recognized source contradicts the expected effect"
		return result
	}
	if hasConflicting {
		result.State = Conflicting
		result.Explanation = "one or more source verdicts are already conflicting"
		return result
	}
	if hasUnknown {
		result.State = Unknown
		result.Explanation = "one or more source verdicts remain unknown"
		return result
	}
	if hasIncomplete {
		result.State = Incomplete
		result.Explanation = "one or more source verdicts are incomplete or lack a valid semantic digest"
		return result
	}
	if hasStale {
		result.State = Stale
		result.Explanation = "one or more source verdicts are stale"
		return result
	}
	if !hasAuthoritative {
		result.State = Unknown
		result.Explanation = "corroborating sources alone cannot establish an authoritative supported result"
		return result
	}
	if semanticDigest == "" {
		result.State = Incomplete
		result.Explanation = "no supported semantic digest is available"
		return result
	}
	result.State = Supported
	result.SemanticSHA256 = semanticDigest
	result.Explanation = "all required sources are present, authority is pinned, sequence/causality constraints pass, and normalized effects agree"
	return result
}

func NormalizeAndVerify(adapter Adapter, raw []byte, expected ExpectedEffect, now time.Time, maxAge time.Duration, policyVersion string) (Verdict, error) {
	if adapter == nil {
		return Verdict{}, errors.New("adapter is required")
	}
	obs, err := adapter.Normalize(raw)
	if err != nil {
		return Verdict{}, fmt.Errorf("normalize provider observation: %w", err)
	}
	sum := sha256.Sum256(raw)
	if obs.Provenance.RawEvidenceSHA256 != hex.EncodeToString(sum[:]) {
		return Verdict{}, errors.New("adapter raw-evidence digest does not match captured payload bytes")
	}
	if obs.Provenance.Provider != adapter.Provider() ||
		obs.Provenance.SchemaVersion != adapter.SchemaVersion() ||
		obs.Provenance.AdapterVersion != adapter.AdapterVersion() {
		return Verdict{}, errors.New("adapter output version/provider binding mismatch")
	}
	return verify(expected, obs, now, maxAge, policyVersion), nil
}
