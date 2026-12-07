// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0
package inv04

import (
	"encoding/json"
	"os"
	"path/filepath"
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

type heldOutCaseResult struct {
	Name           string        `json:"name"`
	Expected       string        `json:"expected"`
	Actual         EvidenceState `json:"actual"`
	Classification string        `json:"classification"`
}

type evaluationThreshold struct {
	Max  *int `json:"max,omitempty"`
	Gate bool `json:"gate"`
}

type heldOutEvaluationReport struct {
	SchemaVersion          string                         `json:"schema_version"`
	EvaluationID           string                         `json:"evaluation_id"`
	Dataset                string                         `json:"dataset"`
	Synthetic              bool                           `json:"synthetic"`
	SampleCount            int                            `json:"sample_count"`
	PositiveCount          int                            `json:"positive_count"`
	NegativeCount          int                            `json:"negative_count"`
	TruePositive           int                            `json:"true_positive"`
	TrueNegative            int                            `json:"true_negative"`
	FalsePositiveSupported int                            `json:"false_positive_supported"`
	FalseNegative          int                            `json:"false_negative"`
	UnknownCount           int                            `json:"unknown_count"`
	UnknownRate            float64                        `json:"unknown_rate"`
	FalseNegativeRate      float64                        `json:"false_negative_rate"`
	Thresholds             map[string]evaluationThreshold `json:"thresholds"`
	CaseResults            []heldOutCaseResult            `json:"case_results"`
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

	zeroFalsePositives := 0
	report := heldOutEvaluationReport{
		SchemaVersion: "1.0",
		EvaluationID:  "inv04-heldout-semantic-v1",
		Dataset:       "synthetic-heldout-v1",
		Synthetic:     true,
		Thresholds: map[string]evaluationThreshold{
			"false_positive_supported": {Max: &zeroFalsePositives, Gate: true},
			"false_negative":           {Gate: false},
			"unknown_rate":             {Gate: false},
		},
	}
	for _, tc := range cases {
		adapter := Adapter(providerA{})
		file := "provider-a.json"
		if tc.name == "provider-b-positive" {
			adapter = providerB{}
			file = "provider-b.json"
		}
		obs, err := adapter.Normalize(fixture(t, file))
		if err != nil {
			t.Fatalf("%s: normalize fixture: %v", tc.name, err)
		}
		if tc.mutate != nil {
			tc.mutate(&obs)
		}
		now := fixedNow
		if tc.stale {
			obs.Provenance.ObservedAt = fixedNow.Add(-10 * time.Minute)
		}
		got := verify(expected(), obs, now, 5*time.Minute, "heldout-policy-v1")
		expectedLabel := "NEGATIVE"
		if tc.positive {
			expectedLabel = "POSITIVE"
			report.PositiveCount++
		} else {
			report.NegativeCount++
		}

		classification := "TRUE_NEGATIVE"
		if got.State == Unknown {
			report.UnknownCount++
			classification = "UNKNOWN"
			if tc.positive {
				// UNKNOWN on a positive sample is both an unresolved result and
				// a false negative for the SUPPORTED detection metric.
				report.FalseNegative++
				classification = "FALSE_NEGATIVE_AND_UNKNOWN"
			}
		} else if tc.positive && got.State == Supported {
			classification = "TRUE_POSITIVE"
			report.TruePositive++
		} else if tc.positive {
			classification = "FALSE_NEGATIVE"
			report.FalseNegative++
		} else if got.State == Supported {
			classification = "FALSE_POSITIVE_SUPPORTED"
			report.FalsePositiveSupported++
		} else {
			report.TrueNegative++
		}
		report.CaseResults = append(report.CaseResults, heldOutCaseResult{
			Name: tc.name, Expected: expectedLabel, Actual: got.State, Classification: classification,
		})
	}
	report.SampleCount = len(cases)
	if report.PositiveCount > 0 {
		report.FalseNegativeRate = float64(report.FalseNegative) / float64(report.PositiveCount)
	}
	if report.SampleCount > 0 {
		report.UnknownRate = float64(report.UnknownCount) / float64(report.SampleCount)
	}

	// CI sets this path so the exact evaluation result is retained as an artifact.
	// Local runs remain side-effect-free unless the caller explicitly opts in.
	if outputPath := os.Getenv("INV04_EVALUATION_REPORT"); outputPath != "" {
		if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
			t.Fatalf("create evaluation report directory: %v", err)
		}
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatalf("marshal evaluation report: %v", err)
		}
		if err := os.WriteFile(outputPath, append(data, '\n'), 0o644); err != nil {
			t.Fatalf("write evaluation report: %v", err)
		}
	}

	t.Logf("held-out synthetic evaluation: samples=%d positives=%d negatives=%d true_positive=%d true_negative=%d false_positive_supported=%d false_negative=%d unknown=%d unknown_rate=%.3f false_negative_rate=%.3f",
		report.SampleCount, report.PositiveCount, report.NegativeCount, report.TruePositive, report.TrueNegative,
		report.FalsePositiveSupported, report.FalseNegative, report.UnknownCount, report.UnknownRate, report.FalseNegativeRate)
	if report.FalsePositiveSupported > *report.Thresholds["false_positive_supported"].Max {
		t.Fatalf("false-positive SUPPORTED=%d; maximum allowed=%d", report.FalsePositiveSupported, report.Thresholds["false_positive_supported"].Max)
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
