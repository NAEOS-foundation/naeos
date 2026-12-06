// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0
package inv04

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"time"
)

func decodeStrict(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("provider payload contains trailing JSON data")
	}
	return nil
}

type providerA struct{}

func (providerA) Provider() string       { return "synthetic-a" }
func (providerA) SchemaVersion() string  { return "a.v1" }
func (providerA) AdapterVersion() string { return "adapter-a.v1" }

func (a providerA) Normalize(raw []byte) (Observation, error) {
	var payload struct {
		Schema string `json:"schema_version"`
		Tenant string `json:"tenant"`
		Actor  struct {
			Issuer  string `json:"iss"`
			Subject string `json:"sub"`
		} `json:"actor"`
		Action struct {
			Name     string `json:"name"`
			Resource string `json:"resource"`
			Params   string `json:"params_sha256"`
			Post     string `json:"postcondition"`
		} `json:"action"`
		Execution string `json:"execution"`
		Attempt   string `json:"attempt"`
		Request   string `json:"request_id"`
		Receipt   struct {
			ID       string    `json:"id"`
			Object   string    `json:"object"`
			Account  string    `json:"account"`
			Sequence string    `json:"sequence"`
			Occurred time.Time `json:"occurred_at"`
			Observed time.Time `json:"observed_at"`
		} `json:"receipt"`
	}
	if err := decodeStrict(raw, &payload); err != nil {
		return Observation{}, err
	}
	if payload.Schema != a.SchemaVersion() {
		return Observation{}, errors.New("unsupported provider A schema version")
	}
	if payload.Execution == "" || payload.Receipt.ID == "" {
		return Observation{}, errors.New("required provider A fields missing")
	}
	sum := sha256.Sum256(raw)
	return Observation{
		TenantScope:      payload.Tenant,
		PrincipalIssuer:  payload.Actor.Issuer,
		PrincipalSubject: payload.Actor.Subject,
		Operation:        payload.Action.Name,
		Target:           payload.Action.Resource,
		ParametersSHA256: payload.Action.Params,
		Postcondition:    payload.Action.Post,
		ExecutionID:      payload.Execution,
		AttemptID:        payload.Attempt,
		ProviderRequest:  payload.Request,
		Provenance: Provenance{
			Provider:          a.Provider(),
			AccountScope:      payload.Receipt.Account,
			EventID:           payload.Receipt.ID,
			ObjectID:          payload.Receipt.Object,
			SchemaVersion:     a.SchemaVersion(),
			AdapterVersion:    a.AdapterVersion(),
			MappingVersion:    "mapping-a.v1",
			SourceSequence:    payload.Receipt.Sequence,
			OccurredAt:        payload.Receipt.Occurred,
			ObservedAt:        payload.Receipt.Observed,
			RawEvidenceSHA256: hex.EncodeToString(sum[:]),
		},
	}, nil
}

type providerB struct{}

func (providerB) Provider() string       { return "synthetic-b" }
func (providerB) SchemaVersion() string  { return "b.v3" }
func (providerB) AdapterVersion() string { return "adapter-b.v1" }

func (b providerB) Normalize(raw []byte) (Observation, error) {
	var payload struct {
		Schema    string `json:"schema_version"`
		Scope     string `json:"scope_id"`
		Principal struct {
			Authority string `json:"authority"`
			ID        string `json:"principal_id"`
		} `json:"principal"`
		Mutation struct {
			Verb        string `json:"verb"`
			URI         string `json:"uri"`
			InputDigest string `json:"input_digest"`
			Result      string `json:"result_state"`
		} `json:"mutation"`
		Correlation struct {
			Execution string `json:"execution_ref"`
			Attempt   string `json:"attempt_ref"`
			Request   string `json:"request_ref"`
		} `json:"correlation"`
		Event struct {
			Key         string    `json:"event_key"`
			ResourceKey string    `json:"resource_key"`
			AccountKey  string    `json:"account_key"`
			Version     string    `json:"version"`
			Time        time.Time `json:"time"`
			Seen        time.Time `json:"seen"`
		} `json:"event"`
	}
	if err := decodeStrict(raw, &payload); err != nil {
		return Observation{}, err
	}
	if payload.Schema != b.SchemaVersion() {
		return Observation{}, errors.New("unsupported provider B schema version")
	}
	if payload.Correlation.Execution == "" || payload.Event.Key == "" {
		return Observation{}, errors.New("required provider B fields missing")
	}
	sum := sha256.Sum256(raw)
	return Observation{
		TenantScope:      payload.Scope,
		PrincipalIssuer:  payload.Principal.Authority,
		PrincipalSubject: payload.Principal.ID,
		Operation:        payload.Mutation.Verb,
		Target:           payload.Mutation.URI,
		ParametersSHA256: payload.Mutation.InputDigest,
		Postcondition:    payload.Mutation.Result,
		ExecutionID:      payload.Correlation.Execution,
		AttemptID:        payload.Correlation.Attempt,
		ProviderRequest:  payload.Correlation.Request,
		Provenance: Provenance{
			Provider:          b.Provider(),
			AccountScope:      payload.Event.AccountKey,
			EventID:           payload.Event.Key,
			ObjectID:          payload.Event.ResourceKey,
			SchemaVersion:     b.SchemaVersion(),
			AdapterVersion:    b.AdapterVersion(),
			MappingVersion:    "mapping-b.v1",
			SourceSequence:    payload.Event.Version,
			OccurredAt:        payload.Event.Time,
			ObservedAt:        payload.Event.Seen,
			RawEvidenceSHA256: hex.EncodeToString(sum[:]),
		},
	}, nil
}
