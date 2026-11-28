// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package supabaseidentity

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestVerifyAccessTokenValidAndClaimFailures(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	kid := "test-key"
	jwks := makeJWKS(key, kid)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jwks)
	}))
	defer server.Close()
	v, err := New(Config{Issuer: "https://issuer.test/auth/v1", JWKSURL: server.URL, Audience: "urn:naeos:outreach", ClockSkew: time.Second, CacheTTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	valid := signTestToken(t, key, kid, map[string]any{"iss": "https://issuer.test/auth/v1", "sub": "user-123", "aud": "urn:naeos:outreach", "exp": now.Add(time.Minute).Unix(), "nbf": now.Add(-time.Second).Unix(), "iat": now.Unix()})
	p, err := v.VerifyAccessToken(context.Background(), valid)
	if err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	if p.Issuer != "https://issuer.test/auth/v1" || p.Subject != "user-123" {
		t.Fatalf("unexpected principal: %#v", p)
	}

	tests := []struct {
		name   string
		claims map[string]any
		mutate bool
	}{
		{"wrong issuer", map[string]any{"iss": "https://evil.test", "sub": "user-123", "aud": "urn:naeos:outreach", "exp": now.Add(time.Minute).Unix()}, false},
		{"wrong audience", map[string]any{"iss": "https://issuer.test/auth/v1", "sub": "user-123", "aud": "authenticated", "exp": now.Add(time.Minute).Unix()}, false},
		{"expired", map[string]any{"iss": "https://issuer.test/auth/v1", "sub": "user-123", "aud": "urn:naeos:outreach", "exp": now.Add(-time.Minute).Unix()}, false},
		{"future nbf", map[string]any{"iss": "https://issuer.test/auth/v1", "sub": "user-123", "aud": "urn:naeos:outreach", "exp": now.Add(time.Minute).Unix(), "nbf": now.Add(time.Minute).Unix()}, false},
		{"missing subject", map[string]any{"iss": "https://issuer.test/auth/v1", "aud": "urn:naeos:outreach", "exp": now.Add(time.Minute).Unix()}, false},
		{"bad signature", map[string]any{"iss": "https://issuer.test/auth/v1", "sub": "user-123", "aud": "urn:naeos:outreach", "exp": now.Add(time.Minute).Unix()}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			token := signTestToken(t, key, kid, tc.claims)
			if tc.mutate {
				parts := strings.Split(token, ".")
				sig, decodeErr := base64.RawURLEncoding.DecodeString(parts[2])
				if decodeErr != nil { t.Fatal(decodeErr) }
				sig[0] ^= 0x01
				parts[2] = base64.RawURLEncoding.EncodeToString(sig)
				token = strings.Join(parts, ".")
			}
			if _, err := v.VerifyAccessToken(context.Background(), token); err == nil {
				t.Fatal("expected token rejection")
			}
		})
	}
}

func TestRejectUnknownKidAndAlgorithm(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(makeJWKS(key, "known")) }))
	defer server.Close()
	v, err := New(Config{Issuer: "iss", JWKSURL: server.URL, Audience: "aud"})
	if err != nil {
		t.Fatal(err)
	}
	token := signTestToken(t, key, "unknown", map[string]any{"iss": "iss", "sub": "s", "aud": "aud", "exp": time.Now().Add(time.Minute).Unix()})
	if _, err = v.VerifyAccessToken(context.Background(), token); err == nil {
		t.Fatal("unknown kid accepted")
	}
	parts := strings.Split(signTestToken(t, key, "known", map[string]any{"iss": "iss", "sub": "s", "aud": "aud", "exp": time.Now().Add(time.Minute).Unix()}), ".")
	header := map[string]any{"alg": "HS256", "kid": "known"}
	encoded, _ := json.Marshal(header)
	parts[0] = base64.RawURLEncoding.EncodeToString(encoded)
	if _, err = v.VerifyAccessToken(context.Background(), fmt.Sprintf("%s.%s.%s", parts[0], parts[1], parts[2])); err == nil {
		t.Fatal("non-ES256 algorithm accepted")
	}
}

func TestJWKSUnavailableFailsClosed(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "offline", 503) }))
	defer server.Close()
	v, err := New(Config{Issuer: "iss", JWKSURL: server.URL, Audience: "aud"})
	if err != nil {
		t.Fatal(err)
	}
	token := signTestToken(t, key, "key-1", map[string]any{"iss": "iss", "sub": "s", "aud": "aud", "exp": time.Now().Add(time.Minute).Unix()})
	if _, err = v.VerifyAccessToken(context.Background(), token); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected unavailable fail-closed, got %v", err)
	}
}

func makeJWKS(key *ecdsa.PrivateKey, kid string) []byte {
	doc := jwksDocument{Keys: []jwk{{Kty: "EC", Crv: "P-256", Alg: "ES256", Kid: kid, Use: "sig", KeyOps: []string{"verify"}, X: encodeCoordinate(key.X), Y: encodeCoordinate(key.Y)}}}
	out, _ := json.Marshal(doc)
	return out
}

func encodeCoordinate(v *big.Int) string {
	raw := v.Bytes()
	padded := make([]byte, 32)
	copy(padded[32-len(raw):], raw)
	return base64.RawURLEncoding.EncodeToString(padded)
}

func signTestToken(t *testing.T, key *ecdsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	header, _ := json.Marshal(jwtHeader{Alg: "ES256", Kid: kid, Typ: "JWT"})
	payload, _ := json.Marshal(claims)
	a := base64.RawURLEncoding.EncodeToString(header)
	b := base64.RawURLEncoding.EncodeToString(payload)
	hash := sha256.Sum256([]byte(a + "." + b))
	r, s, err := ecdsa.Sign(rand.Reader, key, hash[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	rb, sb := r.Bytes(), s.Bytes()
	copy(sig[32-len(rb):32], rb)
	copy(sig[64-len(sb):], sb)
	return a + "." + b + "." + base64.RawURLEncoding.EncodeToString(sig)
}
