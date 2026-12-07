// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0
package inv04

import (
	"encoding/json"
	"testing"
	"time"
)

// heldOutCase is a small, labeled synthetic evaluation set kept separate from
// the provider adapter fixtures. Labels describe whether semantic evidence
// should support the expected effect, not whether an external side effect ran.
type heldOutCase struct {
	name     string
	positive bool
	mutate   func(*Observation)
	stale    bool
}

func TestHeldOutSemanticEvaluationReportsErrorClassesSeparately(t *testing.T) {
	cases := []heldOutCase{
		{name: "provider-a-positive", positive: true},
		{name: "provider-b-positive", positive: true},
		{name: "wrong-principal", mutate: func(o *Observation) { o.PrincipalSubject = "svc-other" }},
		{name: "wrong-operation", mutate: func(o *Observation) { o.Operation = "document.delete" }},
		{name: "wrong-target", mutate: func(o *Observation) { o.Target = "docs/elsewhere" }},
		{name: "wrong-tenant", mutate: func(o *Observation) { o.TenantScope = "tenant-other" }},
		{name: "wrong-parameters", mutate: func(o *Observation) {
			o.ParametersSHA256 = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		}},
		{name: "missing-principal", mutate: func(o *Observation) { o.PrincipalIssuer = "" }},
		{name: "stale-observation", stale: true},
	}
	var falsePositive, falseNegative, unknown, positiveCount, negativeCount int
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			adapter := Adapter(providerA{})
			if tc.name == "provider-b-positive" {
				adapter = providerB{}
			}
			file := "provider-a.json"
			if tc.name == "provider-b-positive" {
				file = "provider-b.json"
			}
			obs, err := adapter.Normalize(fixture(t, file))
			if err != nil {
				t.Fatal(err)
			}
			if tc.mutate != nil {
				tc.mutate(&obs)
			}
			now := fixedNow
			if tc.stale {
				obs.Provenance.ObservedAt = fixedNow.Add(-10 * time.Minute)
			}
			got := verify(expected(), obs, now, 5*time.Minute, "heldout-policy-v1")
			if tc.positive {
				positiveCount++
				if got.State != Supported {
					falseNegative++
				}
			} else {
				negativeCount++
				if got.State == Supported {
					falsePositive++
				}
			}
			if got.State == Unknown {
				unknown++
			}
		})
	}
	if falsePositive != 0 {
		t.Fatalf("false-positive SUPPORTED=%d; acceptance target is zero", falsePositive)
	}
	t.Logf("held-out synthetic evaluation: positives=%d negatives=%d false_positive_supported=%d false_negative=%d unknown=%d unknown_rate=%.3f",
		positiveCount, negativeCount, falsePositive, falseNegative, unknown, float64(unknown)/float64(len(cases)))
	if falseNegative > 0 {
		t.Logf("false negatives are reported separately; they are not converted into false positives")
	}
}

func TestReducerReplayDeterministicAcrossInputOrder(t *testing.T) {
	a, err := NormalizeAndVerify(providerA{}, fixture(t, "provider-a.json"), expected(), fixedNow, 5*time.Minute, "replay-policy")
	if err != nil {
		t.Fatal(err)
	}
	b, err := NormalizeAndVerify(providerB{}, fixture(t, "provider-b.json"), expected(), fixedNow, 5*time.Minute, "replay-policy")
	if err != nil {
		t.Fatal(err)
	}
	policy := ReducerPolicy{Version: "reducer-heldout-v1", Sources: map[string]SourceRule{
		"synthetic-a": {Authority: AuthorityAuthoritative, Required: true},
		"synthetic-b": {Authority: AuthorityAuthoritative, Required: true},
	}}
	first, _ := json.Marshal(ReduceWithPolicy([]SourceEvidence{{Verdict: a}, {Verdict: b}}, policy))
	second, _ := json.Marshal(ReduceWithPolicy([]SourceEvidence{{Verdict: b}, {Verdict: a}}, policy))
	if string(first) != string(second) {
		t.Fatalf("input order changed aggregate verdict:\n%s\n%s", first, second)
	}
}

func TestDuplicateJSONKeysRejected(t *testing.T) {
	payload := []byte(`{"schema_version":"a.v1","tenant":"tenant-7","tenant":"attacker"}`)
	if _, err := (providerA{}).Normalize(payload); err == nil {
		t.Fatal("duplicate JSON object key accepted")
	}
}

func FuzzProviderANormalizeStrict(f *testing.F) {
	f.Add([]byte(`{"schema_version":"a.v1"}`))
	f.Add([]byte(`{"schema_version":"a.v1","schema_version":"future.v9"}`))
	f.Add([]byte(`{"schema_version":7}`))
	f.Add([]byte(`{"schema_version":"a.v1"} trailing`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		obs, err := (providerA{}).Normalize(raw)
		if err == nil {
			if obs.Provenance.Provider != "synthetic-a" || obs.Provenance.SchemaVersion != "a.v1" {
				t.Fatalf("accepted payload produced inconsistent adapter provenance: %+v", obs.Provenance)
			}
		}
	})
}
