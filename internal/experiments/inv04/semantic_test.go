// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0
package inv04

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var fixedNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

func expected() ExpectedEffect {
	return ExpectedEffect{
		ContractVersion:       ContractVersion,
		TenantScope:           "tenant-7",
		ProviderAccountScopes: map[string]string{"synthetic-a": "account-a", "synthetic-b": "account-b"},
		PrincipalIssuer:       "https://issuer.example",
		PrincipalSubject:      "svc-agent-4",
		Operation:             "document.publish",
		Target:                "docs/42",
		ParametersSHA256:      "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Postcondition:         "state=PUBLISHED",
		ExecutionID:           "exec-100",
		AttemptID:             "attempt-1",
		AuthorizationID:       "authz-9",
		AuthorizationVersion:  "policy-12",
	}
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestEquivalentProviderSchemasNormalizeSameSemanticEffectButKeepProvenance(t *testing.T) {
	a, err := NormalizeAndVerify(providerA{}, fixture(t, "provider-a.json"), expected(), fixedNow, 5*time.Minute, "effect-policy-v1")
	if err != nil {
		t.Fatal(err)
	}
	b, err := NormalizeAndVerify(providerB{}, fixture(t, "provider-b.json"), expected(), fixedNow, 5*time.Minute, "effect-policy-v1")
	if err != nil {
		t.Fatal(err)
	}
	if a.State != Supported || b.State != Supported {
		t.Fatalf("states: %s %s", a.State, b.State)
	}
	if a.ObservationSHA256 == b.ObservationSHA256 {
		t.Fatal("source-specific provenance must remain distinct")
	}
	if a.SemanticSHA256 != b.SemanticSHA256 {
		t.Fatal("equivalent normalized effects must have the same semantic digest")
	}
	if got := ReduceWithPolicy([]SourceEvidence{
		{Verdict: a}, {Verdict: b},
	}, ReducerPolicy{Version: "reducer-v1", Sources: map[string]SourceRule{
		"synthetic-a": {Authority: AuthorityAuthoritative, Required: true},
		"synthetic-b": {Authority: AuthorityAuthoritative, Required: true},
	}}); got.State != Supported {
		t.Fatalf("equivalent provider observations reduced to %s: %s", got.State, got.Explanation)
	}
	if a.Provider == b.Provider || a.EventID == b.EventID || a.SchemaVersion == b.SchemaVersion {
		t.Fatal("provider provenance was erased")
	}
}

func TestSuccessLabelCannotOverrideWrongSemanticDimensions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Observation)
	}{
		{"wrong principal", func(obs *Observation) { obs.PrincipalSubject = "other" }},
		{"wrong operation", func(obs *Observation) { obs.Operation = "document.delete" }},
		{"wrong resource", func(obs *Observation) { obs.Target = "docs/99" }},
		{"wrong provider object", func(obs *Observation) { obs.Provenance.ObjectID = "docs/other" }},
		{"wrong tenant", func(obs *Observation) { obs.TenantScope = "tenant-other" }},
		{"wrong parameters", func(obs *Observation) {
			obs.ParametersSHA256 = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		}},
		{"wrong postcondition", func(obs *Observation) { obs.Postcondition = "state=DELETED" }},
		{"wrong execution", func(obs *Observation) { obs.ExecutionID = "exec-other" }},
		{"wrong attempt", func(obs *Observation) { obs.AttemptID = "attempt-other" }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			obs, err := providerA{}.Normalize(fixture(t, "provider-a.json"))
			if err != nil {
				t.Fatal(err)
			}
			test.mutate(&obs)
			verdict := verify(expected(), obs, fixedNow, 5*time.Minute, "effect-policy-v1")
			if verdict.State != Contradicted {
				t.Fatalf("state=%s; want CONTRADICTED", verdict.State)
			}
		})
	}
}

func TestMissingRequiredSemanticFieldIsIncomplete(t *testing.T) {
	obs, _ := providerA{}.Normalize(fixture(t, "provider-a.json"))
	obs.PrincipalSubject = ""
	if verdict := verify(expected(), obs, fixedNow, 5*time.Minute, "effect-policy-v1"); verdict.State != Incomplete {
		t.Fatalf("state=%s", verdict.State)
	}
}

func TestUnsupportedSchemaAndMalformedPayloadFailClosed(t *testing.T) {
	raw := fixture(t, "provider-a.json")
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil {
		t.Fatal(err)
	}
	object["schema_version"] = "future.v99"
	raw, err := json.Marshal(object)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (providerA{}).Normalize(raw); err == nil {
		t.Fatal("unsupported provider schema accepted")
	}
	if _, err := (providerA{}).Normalize([]byte("{")); err == nil {
		t.Fatal("malformed payload accepted")
	}
	object["schema_version"] = "a.v1"
	object["unexpected"] = "must reject"
	raw, err = json.Marshal(object)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (providerA{}).Normalize(raw); err == nil {
		t.Fatal("unknown provider field accepted")
	}
}

func TestConflictingAuthoritativeObservationsArePreserved(t *testing.T) {
	obs, _ := providerA{}.Normalize(fixture(t, "provider-a.json"))
	first := verify(expected(), obs, fixedNow, 5*time.Minute, "policy-v1")
	obs.Target = "docs/99"
	second := verify(expected(), obs, fixedNow, 5*time.Minute, "policy-v1")
	got := ReduceWithPolicy([]SourceEvidence{{Verdict: first}, {Verdict: second}},
		ReducerPolicy{Version: "reducer-v1", Sources: map[string]SourceRule{
			"synthetic-a": {Authority: AuthorityAuthoritative},
		}})
	if got.State != Conflicting {
		t.Fatalf("state=%s", got.State)
	}
}

func TestStaleFutureAndExpiredObservationsDoNotConfirm(t *testing.T) {
	cases := []struct {
		name  string
		shift time.Duration
		want  EvidenceState
	}{
		{"stale", -10 * time.Minute, Stale},
		{"future", time.Minute, Stale},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			obs, _ := providerA{}.Normalize(fixture(t, "provider-a.json"))
			obs.Provenance.ObservedAt = fixedNow.Add(test.shift)
			verdict := verify(expected(), obs, fixedNow, 5*time.Minute, "policy-v1")
			if verdict.State != test.want {
				t.Fatalf("state=%s", verdict.State)
			}
		})
	}
}

func TestReplayAcrossExecutionAttemptOrTenantCannotConfirm(t *testing.T) {
	obs, _ := providerA{}.Normalize(fixture(t, "provider-a.json"))
	cases := []struct {
		name   string
		effect ExpectedEffect
	}{
		{"execution", func() ExpectedEffect { effect := expected(); effect.ExecutionID = "exec-else"; return effect }()},
		{"attempt", func() ExpectedEffect { effect := expected(); effect.AttemptID = "attempt-else"; return effect }()},
		{"tenant", func() ExpectedEffect { effect := expected(); effect.TenantScope = "tenant-else"; return effect }()},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if verdict := verify(test.effect, obs, fixedNow, 5*time.Minute, "policy-v1"); verdict.State != Contradicted {
				t.Fatalf("state=%s", verdict.State)
			}
		})
	}
}

func TestVerdictIsBoundToAdapterMappingSchemaAndPolicyVersions(t *testing.T) {
	verdict, err := NormalizeAndVerify(providerA{}, fixture(t, "provider-a.json"), expected(), fixedNow, 5*time.Minute, "policy-v1")
	if err != nil {
		t.Fatal(err)
	}
	if verdict.AdapterVersion != "adapter-a.v1" ||
		verdict.MappingVersion != "mapping-a.v1" ||
		verdict.SchemaVersion != "a.v1" ||
		verdict.PolicyVersion != "policy-v1" ||
		verdict.CanonicalizationVersion != CanonicalizationVersion {
		t.Fatalf("version binding missing: %+v", verdict)
	}
	second, err := NormalizeAndVerify(providerA{}, fixture(t, "provider-a.json"), expected(), fixedNow, 5*time.Minute, "policy-v2")
	if err != nil {
		t.Fatal(err)
	}
	if verdict.PolicyVersion == second.PolicyVersion {
		t.Fatal("policy version change not reflected")
	}
}

type digestTamperingAdapter struct{ providerA }

func (a digestTamperingAdapter) Normalize(raw []byte) (Observation, error) {
	obs, err := a.providerA.Normalize(raw)
	if err == nil {
		obs.Provenance.RawEvidenceSHA256 = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	}
	return obs, err
}

func TestAdapterCannotReturnDigestDifferentFromCapturedPayload(t *testing.T) {
	_, err := NormalizeAndVerify(digestTamperingAdapter{}, fixture(t, "provider-a.json"), expected(), fixedNow, 5*time.Minute, "policy-v1")
	if err == nil {
		t.Fatal("adapter output digest mismatch accepted")
	}
}

func TestProviderAccountScopeMustMatchExpectedProviderBinding(t *testing.T) {
	obs, err := providerA{}.Normalize(fixture(t, "provider-a.json"))
	if err != nil {
		t.Fatal(err)
	}
	obs.Provenance.AccountScope = "account-attacker"
	verdict := verify(expected(), obs, fixedNow, 5*time.Minute, "policy-v1")
	if verdict.State != Contradicted {
		t.Fatalf("state=%s; want CONTRADICTED", verdict.State)
	}
}

func TestMalformedRawEvidenceDigestFailsClosed(t *testing.T) {
	obs, _ := providerA{}.Normalize(fixture(t, "provider-a.json"))
	obs.Provenance.RawEvidenceSHA256 = "not-a-sha256"
	if verdict := verify(expected(), obs, fixedNow, 5*time.Minute, "policy-v1"); verdict.State != Incomplete {
		t.Fatalf("state=%s", verdict.State)
	}
}

func TestPinnedInputsProduceStableVerdictBytes(t *testing.T) {
	obs, _ := providerA{}.Normalize(fixture(t, "provider-a.json"))
	first, _ := json.Marshal(verify(expected(), obs, fixedNow, 5*time.Minute, "policy-v1"))
	second, _ := json.Marshal(verify(expected(), obs, fixedNow, 5*time.Minute, "policy-v1"))
	if string(first) != string(second) {
		t.Fatalf("non-deterministic verdict:\n%s\n%s", first, second)
	}
}

func TestMissingPolicyOrInvalidFreshnessBoundFailsClosed(t *testing.T) {
	obs, _ := providerA{}.Normalize(fixture(t, "provider-a.json"))
	cases := []struct {
		policy string
		age    time.Duration
	}{
		{"", 5 * time.Minute},
		{"policy-v1", 0},
	}
	for _, test := range cases {
		if verdict := verify(expected(), obs, fixedNow, test.age, test.policy); verdict.State != Incomplete {
			t.Fatalf("state=%s", verdict.State)
		}
	}
}

func TestEmptyObservationSetRemainsUnknown(t *testing.T) {
	if verdict := Reduce(nil); verdict.State != Unknown {
		t.Fatalf("state=%s", verdict.State)
	}
}

func TestReducerRequiresPinnedAuthorityPolicy(t *testing.T) {
	obs, err := providerA{}.Normalize(fixture(t, "provider-a.json"))
	if err != nil {
		t.Fatal(err)
	}
	v := verify(expected(), obs, fixedNow, 5*time.Minute, "policy-v1")
	if got := Reduce([]Verdict{v}); got.State != Unknown {
		t.Fatalf("unconfigured reduction state=%s", got.State)
	}
	if got := ReduceWithPolicy([]SourceEvidence{{Verdict: v}}, ReducerPolicy{
		Version: "reducer-v1", Sources: map[string]SourceRule{
			"synthetic-a": {Authority: AuthorityCorroborating},
		},
	}); got.State != Unknown {
		t.Fatalf("corroborating-only reduction state=%s", got.State)
	}
}

func TestReducerFailsClosedOnUnknownAuthorityAndMissingRequiredSource(t *testing.T) {
	obs, _ := providerA{}.Normalize(fixture(t, "provider-a.json"))
	v := verify(expected(), obs, fixedNow, 5*time.Minute, "policy-v1")
	unknown := v
	unknown.Provider = "unconfigured-provider"
	if got := ReduceWithPolicy([]SourceEvidence{{Verdict: unknown}}, ReducerPolicy{
		Version: "reducer-v1", Sources: map[string]SourceRule{
			"synthetic-a": {Authority: AuthorityAuthoritative},
		},
	}); got.State != Unknown {
		t.Fatalf("unknown authority state=%s", got.State)
	}
	if got := ReduceWithPolicy([]SourceEvidence{{Verdict: v}}, ReducerPolicy{
		Version: "reducer-v1", Sources: map[string]SourceRule{
			"synthetic-a": {Authority: AuthorityAuthoritative, Required: true},
			"synthetic-b": {Authority: AuthorityAuthoritative, Required: true},
		},
	}); got.State != Incomplete {
		t.Fatalf("missing required source state=%s", got.State)
	}
}


func TestProviderAdaptersCarryOnlyTypedSequenceEvidenceIntoReducer(t *testing.T) {
	providerAVerdict, err := NormalizeAndVerify(providerA{}, fixture(t, "provider-a.json"), expected(), fixedNow, 5*time.Minute, "policy-v1")
	if err != nil {
		t.Fatal(err)
	}
	if !providerAVerdict.SequencePresent || providerAVerdict.SequenceNumber != 104 {
		t.Fatalf("provider A typed sequence missing or incorrect: %+v", providerAVerdict)
	}
	providerAEvidence := SourceEvidenceFromVerdict(providerAVerdict)
	if !providerAEvidence.SequencePresent || providerAEvidence.SequenceNumber != 104 || providerAEvidence.PreviousEventID != "" {
		t.Fatalf("provider A evidence unexpectedly inferred or lost fields: %+v", providerAEvidence)
	}
	policy := ReducerPolicy{Version: "reducer-v1", Sources: map[string]SourceRule{
		"synthetic-a": {
			Authority: AuthorityAuthoritative, Required: true,
			RequireSequence: true, ExpectedSequence: 104,
			RequirePredecessor: true, ExpectedPredecessorEventID: "event-a-000",
		},
	}}
	if got := ReduceWithPolicy([]SourceEvidence{providerAEvidence}, policy); got.State != Incomplete {
		t.Fatalf("missing provider predecessor must remain INCOMPLETE, got %s", got.State)
	}

	providerBVerdict, err := NormalizeAndVerify(providerB{}, fixture(t, "provider-b.json"), expected(), fixedNow, 5*time.Minute, "policy-v1")
	if err != nil {
		t.Fatal(err)
	}
	if providerBVerdict.SequencePresent || providerBVerdict.SequenceNumber != 0 {
		t.Fatalf("opaque provider B version must not be interpreted as numeric sequence: %+v", providerBVerdict)
	}
	providerBEvidence := SourceEvidenceFromVerdict(providerBVerdict)
	if got := ReduceWithPolicy([]SourceEvidence{providerBEvidence}, ReducerPolicy{
		Version: "reducer-v1", Sources: map[string]SourceRule{
			"synthetic-b": {Authority: AuthorityAuthoritative, RequireSequence: true, ExpectedSequence: 7},
		},
	}); got.State != Incomplete {
		t.Fatalf("opaque provider B version must remain INCOMPLETE, got %s", got.State)
	}
}

func TestProviderANonNumericSequenceFailsClosed(t *testing.T) {
	raw := strings.Replace(string(fixture(t, "provider-a.json")), `"sequence": "104"`, `"sequence": "10x"`, 1)
	if _, err := (providerA{}).Normalize([]byte(raw)); err == nil {
		t.Fatal("non-numeric provider A sequence was accepted")
	}
}

func TestReducerSequenceGapAndCausalReorderingRemainIncomplete(t *testing.T) {
	obs, _ := providerA{}.Normalize(fixture(t, "provider-a.json"))
	v := verify(expected(), obs, fixedNow, 5*time.Minute, "policy-v1")
	policy := ReducerPolicy{Version: "reducer-v1", Sources: map[string]SourceRule{
		"synthetic-a": {
			Authority: AuthorityAuthoritative, Required: true,
			RequireSequence: true, ExpectedSequence: 101,
			RequirePredecessor: true, ExpectedPredecessorEventID: "evt-100",
		},
	}}
	for _, tc := range []struct {
		name     string
		evidence SourceEvidence
	}{
		{"missing sequence", SourceEvidence{Verdict: v}},
		{"sequence gap", SourceEvidence{Verdict: v, SequencePresent: true, SequenceNumber: 103, PreviousEventID: "evt-100"}},
		{"reordered predecessor", SourceEvidence{Verdict: v, SequencePresent: true, SequenceNumber: 101, PreviousEventID: "evt-099"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ReduceWithPolicy([]SourceEvidence{tc.evidence}, policy); got.State != Incomplete {
				t.Fatalf("state=%s; want INCOMPLETE", got.State)
			}
		})
	}
	valid := SourceEvidence{Verdict: v, SequencePresent: true, SequenceNumber: 101, PreviousEventID: "evt-100"}
	if got := ReduceWithPolicy([]SourceEvidence{valid}, policy); got.State != Supported {
		t.Fatalf("valid sequence state=%s: %s", got.State, got.Explanation)
	}
}

func TestReducerDuplicateEventHandling(t *testing.T) {
	obs, _ := providerA{}.Normalize(fixture(t, "provider-a.json"))
	v := verify(expected(), obs, fixedNow, 5*time.Minute, "policy-v1")
	policy := ReducerPolicy{Version: "reducer-v1", Sources: map[string]SourceRule{
		"synthetic-a": {Authority: AuthorityAuthoritative},
	}}
	if got := ReduceWithPolicy([]SourceEvidence{{Verdict: v}, {Verdict: v}}, policy); got.State != Supported {
		t.Fatalf("identical duplicate state=%s", got.State)
	}
	changed := v
	changed.SemanticSHA256 = "different-semantic"
	if got := ReduceWithPolicy([]SourceEvidence{{Verdict: v}, {Verdict: changed}}, policy); got.State != Conflicting {
		t.Fatalf("conflicting duplicate state=%s", got.State)
	}
}

func TestMissingAuthorizationBindingFailsClosed(t *testing.T) {
	obs, err := providerA{}.Normalize(fixture(t, "provider-a.json"))
	if err != nil {
		t.Fatal(err)
	}
	effect := expected()
	effect.AuthorizationID = ""
	if verdict := verify(effect, obs, fixedNow, 5*time.Minute, "policy-v1"); verdict.State != Incomplete {
		t.Fatalf("missing authorization ID state=%s", verdict.State)
	}
	effect = expected()
	effect.AuthorizationVersion = ""
	if verdict := verify(effect, obs, fixedNow, 5*time.Minute, "policy-v1"); verdict.State != Incomplete {
		t.Fatalf("missing authorization version state=%s", verdict.State)
	}
}

func TestVerdictBindsAuthorizationReferencesAndContractVersion(t *testing.T) {
	obs, err := providerA{}.Normalize(fixture(t, "provider-a.json"))
	if err != nil {
		t.Fatal(err)
	}
	base := expected()
	first := verify(base, obs, fixedNow, 5*time.Minute, "policy-v1")
	if first.State != Supported {
		t.Fatalf("baseline state=%s", first.State)
	}
	if first.ContractVersion != ContractVersion ||
		first.AuthorizationID != base.AuthorizationID ||
		first.AuthorizationVersion != base.AuthorizationVersion ||
		!ValidSHA256(first.AuthorizationBindingSHA256) {
		t.Fatalf("verdict authorization/contract binding missing: %+v", first)
	}

	changedID := base
	changedID.AuthorizationID = "authz-other"
	second := verify(changedID, obs, fixedNow, 5*time.Minute, "policy-v1")
	if first.ExpectedEffectSHA256 == second.ExpectedEffectSHA256 ||
		first.AuthorizationBindingSHA256 == second.AuthorizationBindingSHA256 {
		t.Fatal("authorization ID change did not change bound fingerprints")
	}

	changedVersion := base
	changedVersion.AuthorizationVersion = "policy-13"
	third := verify(changedVersion, obs, fixedNow, 5*time.Minute, "policy-v1")
	if first.ExpectedEffectSHA256 == third.ExpectedEffectSHA256 ||
		first.AuthorizationBindingSHA256 == third.AuthorizationBindingSHA256 {
		t.Fatal("authorization version change did not change bound fingerprints")
	}

	changedContract := base
	changedContract.ContractVersion = "inv04-effect-contract-v1"
	fourth := verify(changedContract, obs, fixedNow, 5*time.Minute, "policy-v1")
	if fourth.State != Incomplete {
		t.Fatalf("unsupported contract version state=%s; want INCOMPLETE", fourth.State)
	}
	if first.ExpectedEffectSHA256 == fourth.ExpectedEffectSHA256 ||
		fourth.ContractVersion != changedContract.ContractVersion {
		t.Fatal("contract version change was not reflected in verdict fingerprint")
	}
}

func TestAuthorizationBindingIsNotProviderObservation(t *testing.T) {
	obs, err := providerA{}.Normalize(fixture(t, "provider-a.json"))
	if err != nil {
		t.Fatal(err)
	}
	verdict := verify(expected(), obs, fixedNow, 5*time.Minute, "policy-v1")
	if verdict.AuthorizationID == "" || verdict.AuthorizationVersion == "" {
		t.Fatal("expected authorization references absent from verdict")
	}
	if obs.Provenance.EventID == verdict.AuthorizationID ||
		obs.ExecutionID == verdict.AuthorizationVersion {
		t.Fatal("authorization references must remain separate from provider observation fields")
	}
}
