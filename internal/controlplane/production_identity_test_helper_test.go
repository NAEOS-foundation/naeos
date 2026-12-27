// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NAEOS-foundation/naeos/internal/api"
	"github.com/NAEOS-foundation/naeos/internal/identity"
)

func newProductionTestPrincipal(t *testing.T, scopes ...string) api.CanonicalPrincipal {
	return newProductionTestPrincipalWithKind(t, identity.PrincipalService, identity.SubjectServicePrincipal, scopes...)
}

func newProductionTestHumanPrincipal(t *testing.T, scopes ...string) api.CanonicalPrincipal {
	return newProductionTestPrincipalWithKind(t, identity.PrincipalHuman, identity.SubjectUser, scopes...)
}

func newProductionTestPrincipalWithKind(t *testing.T, principalKind identity.PrincipalKind, subjectSemantics identity.SubjectSemantics, scopes ...string) api.CanonicalPrincipal {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	kid := "test-key"
	jwks := map[string]any{"keys": []any{map[string]string{
		"kty": "RSA", "use": "sig", "alg": "RS256", "kid": kid,
		"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
	}}}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	t.Cleanup(server.Close)

	oldTransport := http.DefaultTransport
	transport := oldTransport.(*http.Transport).Clone()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	http.DefaultTransport = transport
	t.Cleanup(func() {
		http.DefaultTransport = oldTransport
		transport.CloseIdleConnections()
	})

	profile := identity.TokenProfile{
		ID: "control-plane-test", Version: 1,
		Issuer: "https://issuer.example.test", Audience: "naeos-control-plane",
		JWKSURL: server.URL, AllowedAlgorithms: []string{"RS256"},
		PrincipalKind:    principalKind,
		SubjectSemantics: subjectSemantics,
		ClientIDRule:     identity.ClientIDOptional, Active: true,
	}
	registry, err := identity.NewTokenProfileRegistry([]identity.TokenProfile{profile})
	if err != nil {
		t.Fatal(err)
	}
	validator, err := api.NewProfiledJWKSValidator(profile.Issuer, profile.Audience, profile.JWKSURL, registry)
	if err != nil {
		t.Fatal(err)
	}
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": kid})
	claims := map[string]any{
		"iss": profile.Issuer, "aud": profile.Audience, "sub": "agent-gateway",
		"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(),
		"scope": strings.Join(scopes, " "),
	}
	payload, _ := json.Marshal(claims)
	encodedHeader := base64.RawURLEncoding.EncodeToString(header)
	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	signingInput := encodedHeader + "." + encodedPayload
	digest := sha256.Sum256([]byte(signingInput))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	token := signingInput + "." + base64.RawURLEncoding.EncodeToString(signature)
	if err := validator.Warmup(t.Context()); err != nil {
		t.Fatalf("JWKS warmup: %v", err)
	}
	principal, err := validator.ValidateAndResolvePrincipal(t.Context(), token)
	if err != nil {
		t.Fatalf("profiled token validation: %v", err)
	}
	return principal
}
