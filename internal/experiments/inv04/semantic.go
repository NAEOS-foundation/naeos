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

type Verdict struct {
	State                       EvidenceState `json:"state"`
	ContractVersion             string        `json:"contract_version"`
	AuthorizationID             string        `json:"authorization_id"`
	AuthorizationVersion        string        `json:"authorization_version"`
	AuthorizationBindingSHA256  string        `json:"authorization_binding_sha256"`
	ExpectedEffectSHA256        string        `json:"expected_effect_sha256"`
	ObservationSHA256           string        `json:"observation_sha256"`
	SemanticSHA256              string        `json:"semantic_sha256"`
	RawEvidenceSHA256           string        `json:"raw_evidence_sha256"`
	Provider                    string        `json:"provider"`
	EventID                     string        `json:"event_id"`
	SchemaVersion               string        `json:"schema_version"`
	AdapterVersion              string        `json:"adapter_version"`
	MappingVersion              string        `json:"mapping_version"`
	CanonicalizationVersion     string        `json:"canonicalization_version"`
	PolicyVersion               string        `json:"policy_version"`
	Dimensions                  []Dimension   `json:"dimensions"`
	Explanation                 string        `json:"explanation"`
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

// Reduce preserves disagreement. It never chooses a success-looking observation
// over a contradictory or incomplete authoritative observation.
func Reduce(verdicts []Verdict) Verdict {
	if len(verdicts) == 0 {
		return Verdict{State: Unknown, Explanation: "no observations"}
	}
	states := map[EvidenceState]bool{}
	semanticHashes := map[string]bool{}
	for _, verdict := range verdicts {
		states[verdict.State] = true
		semanticHashes[verdict.SemanticSHA256] = true
	}
	if len(states) > 1 || len(semanticHashes) > 1 {
		result := verdicts[0]
		result.State = Conflicting
		result.Explanation = "authoritative observations disagree in semantic state or normalized effect; all source records must be retained"
		return result
	}
	return verdicts[0]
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
