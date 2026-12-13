// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"crypto"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var ErrJWKSKeyNotTrusted = errors.New("service JWT key is not trusted")

const (
	serviceJWKSCacheTTL = 5 * time.Minute
	serviceJWKSMaxBytes = 1 << 20
)

// JWKSValidator accepts RS256 and ES256 service JWTs signed by the configured
// issuer. It validates audience, expiry, not-before, and service scopes.
type JWKSValidator struct {
	issuer   string
	audience string
	url      string
	client   *http.Client
	mu       sync.Mutex
	keys     map[string]crypto.PublicKey
	fetched  time.Time
}

type serviceJWK struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type serviceJWKS struct {
	Keys []serviceJWK `json:"keys"`
}

type serviceJWTHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

func isRS256Token(token string) bool {
	return hasJWTAlgorithm(token, "RS256")
}

func isES256Token(token string) bool {
	return hasJWTAlgorithm(token, "ES256")
}

func hasJWTAlgorithm(token, algorithm string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false
	}
	encoded, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	var header serviceJWTHeader
	return json.Unmarshal(encoded, &header) == nil && header.Alg == algorithm
}

func hasJWTClaimScope(claims *JWTClaims, expected string) bool {
	if claims == nil {
		return false
	}
	for _, scope := range strings.Fields(claims.Scope) {
		if scope == expected {
			return true
		}
	}
	for _, scope := range claims.Scopes {
		if strings.TrimSpace(scope) == expected {
			return true
		}
	}
	return false
}

type serviceJWTClaims struct {
	Issuer    string          `json:"iss"`
	Subject   string          `json:"sub"`
	ClientID  string          `json:"client_id"`
	Audience  json.RawMessage `json:"aud"`
	Expires   int64           `json:"exp"`
	NotBefore int64           `json:"nbf"`
	IssuedAt  int64           `json:"iat"`
	Scope     string          `json:"scope"`
	Scopes    []string        `json:"scopes"`
}

func NewJWKSValidator(issuer, audience, endpoint string) (*JWKSValidator, error) {
	issuer = strings.TrimSpace(issuer)
	audience = strings.TrimSpace(audience)
	endpoint = strings.TrimSpace(endpoint)
	issuerURL, issuerErr := url.Parse(issuer)
	endpointURL, endpointErr := url.Parse(endpoint)
	if issuer == "" || audience == "" || endpoint == "" || issuerErr != nil || endpointErr != nil ||
		issuerURL.Scheme != "https" || issuerURL.Host == "" || issuerURL.User != nil || issuerURL.Fragment != "" ||
		endpointURL.Scheme != "https" || endpointURL.Host == "" || endpointURL.User != nil || endpointURL.Fragment != "" {
		return nil, errors.New("service JWT issuer, audience, and HTTPS JWKS URL are required")
	}
	return &JWKSValidator{
		issuer:   issuer,
		audience: audience,
		url:      endpoint,
		client: &http.Client{
			Timeout: 5 * time.Second,
			// The configured JWKS URL is a trust anchor. Do not follow redirects
			// to a different endpoint when fetching signing keys.
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (v *JWKSValidator) Validate(ctx context.Context, token string) (*JWTClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed service JWT")
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("malformed service JWT header")
	}
	var header serviceJWTHeader
	if err := json.Unmarshal(headerBytes, &header); err != nil || (header.Alg != "RS256" && header.Alg != "ES256") || header.Kid == "" {
		return nil, errors.New("unsupported service JWT header")
	}
	key, err := v.key(ctx, header.Kid)
	if err != nil {
		return nil, err
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("malformed service JWT signature")
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	var verifyErr error
	switch header.Alg {
	case "RS256":
		publicKey, ok := key.(*rsa.PublicKey)
		if !ok {
			return nil, errors.New("JWT algorithm does not match trusted key type")
		}
		verifyErr = rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, digest[:], signature)
	case "ES256":
		publicKey, ok := key.(*ecdsa.PublicKey)
		if !ok || len(signature) != 64 {
			return nil, errors.New("JWT algorithm does not match trusted key type or signature size")
		}
		r := new(big.Int).SetBytes(signature[:32])
		s := new(big.Int).SetBytes(signature[32:])
		if !ecdsa.Verify(publicKey, digest[:], r, s) {
			verifyErr = errors.New("invalid ES256 signature")
		}
	}
	if verifyErr != nil {
		return nil, errors.New("invalid service JWT signature")
	}
	claimBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("malformed service JWT claims")
	}
	var claims serviceJWTClaims
	if err := json.Unmarshal(claimBytes, &claims); err != nil {
		return nil, errors.New("malformed service JWT claims")
	}
	now := time.Now().Unix()
	if claims.Issuer != v.issuer || !serviceAudienceContains(claims.Audience, v.audience) || claims.Expires <= now ||
		(claims.NotBefore != 0 && claims.NotBefore > now) || (claims.IssuedAt != 0 && claims.IssuedAt > now+60) {
		return nil, errors.New("service JWT claims failed validation")
	}
	subject := strings.TrimSpace(claims.Subject)
	if subject == "" {
		return nil, errors.New("service JWT has no subject identity")
	}
	return &JWTClaims{
		Issuer:    claims.Issuer,
		Sub:       subject,
		ClientID:  strings.TrimSpace(claims.ClientID),
	// The JWT subject and OAuth client identifier are distinct identity
	// attributes. Never substitute client_id for sub: doing so collapses two
	// separate trust dimensions and can corrupt canonical principal mapping.
	if claims.Subject == "" || strings.TrimSpace(claims.Subject) != claims.Subject {
		return nil, errors.New("service JWT has no valid subject")
	}
	if claims.ClientID != "" && (strings.TrimSpace(claims.ClientID) == "" ||
		strings.TrimSpace(claims.ClientID) != claims.ClientID) {
		return nil, errors.New("service JWT has an invalid client identity")
	}
	audiences, err := serviceAudiences(claims.Audience)
	if err != nil {
		return nil, errors.New("service JWT has invalid audience")
	}
	return &JWTClaims{
		Sub:       claims.Subject,
		ClientID:  claims.ClientID,
		ExpiresAt: claims.Expires,
		IssuedAt:  claims.IssuedAt,
		NotBefore: claims.NotBefore,
		Scope:     claims.Scope,
		Scopes:    claims.Scopes,
		Issuer:    claims.Issuer,
		Audiences: audiences,
		Algorithm: header.Alg,
	}, nil
}

func serviceAudienceContains(raw json.RawMessage, expected string) bool {
	audiences, err := serviceAudiences(raw)
	if err != nil {
		return false
	}
	for _, audience := range audiences {
		if audience == expected {
			return true
		}
	}
	return false
}

// serviceAudiences preserves the exact audience identifiers from either
// permitted JWT representation without normalizing or rewriting them.
func serviceAudiences(raw json.RawMessage) ([]string, error) {
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		if one == "" {
			return nil, errors.New("empty JWT audience")
		}
		return []string{one}, nil
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err != nil || len(many) == 0 {
		return nil, errors.New("invalid JWT audience")
	}
	for _, audience := range many {
		if audience == "" {
			return nil, errors.New("empty JWT audience")
		}
	}
	return many, nil
}

func (v *JWKSValidator) key(ctx context.Context, kid string) (crypto.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if time.Since(v.fetched) < serviceJWKSCacheTTL && v.keys != nil {
		if key := v.keys[kid]; key != nil {
			return key, nil
		}
		return nil, ErrJWKSKeyNotTrusted
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.url, nil)
	if err != nil {
		return nil, errors.New("could not create JWKS request")
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return nil, errors.New("JWKS endpoint unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("JWKS endpoint returned unsuccessful status")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, serviceJWKSMaxBytes+1))
	if err != nil || len(body) > serviceJWKSMaxBytes {
		return nil, errors.New("JWKS response invalid or too large")
	}
	var document serviceJWKS
	if err := json.Unmarshal(body, &document); err != nil {
		return nil, errors.New("JWKS response invalid")
	}
	keys := make(map[string]crypto.PublicKey)
	seenKids := make(map[string]struct{}, len(document.Keys))
	for _, item := range document.Keys {
		if item.Kid != "" {
			if _, exists := seenKids[item.Kid]; exists {
				return nil, errors.New("JWKS contains duplicate key identifier")
			}
			seenKids[item.Kid] = struct{}{}
		}
		if (item.Use != "" && item.Use != "sig") || item.Kid == "" {
			continue
		}
		switch item.Kty {
		case "RSA":
			if item.Alg != "" && item.Alg != "RS256" {
				continue
			}
			modulus, errN := base64.RawURLEncoding.DecodeString(item.N)
			exponent, errE := base64.RawURLEncoding.DecodeString(item.E)
			if errN != nil || errE != nil || len(modulus) < 256 || len(exponent) == 0 || len(exponent) > 4 {
				continue
			}
			modulusInt := new(big.Int).SetBytes(modulus)
			if modulusInt.BitLen() < 2048 {
				continue
			}
			e := 0
			for _, b := range exponent {
				e = e<<8 | int(b)
			}
			if e < 3 || e%2 == 0 {
				continue
			}
			keys[item.Kid] = &rsa.PublicKey{N: modulusInt, E: e}
		case "EC":
			if (item.Alg != "" && item.Alg != "ES256") || item.Crv != "P-256" {
				continue
			}
			xBytes, errX := base64.RawURLEncoding.DecodeString(item.X)
			yBytes, errY := base64.RawURLEncoding.DecodeString(item.Y)
			if errX != nil || errY != nil || len(xBytes) != 32 || len(yBytes) != 32 {
				continue
			}
			// crypto/ecdh validates that the encoded point is on the P-256 curve.
			encodedPoint := make([]byte, 1+len(xBytes)+len(yBytes))
			encodedPoint[0] = 4 // SEC 1 uncompressed point encoding.
			copy(encodedPoint[1:1+len(xBytes)], xBytes)
			copy(encodedPoint[1+len(xBytes):], yBytes)
			_, err := ecdh.P256().NewPublicKey(encodedPoint)
			if err != nil {
				continue
			}
			keys[item.Kid] = &ecdsa.PublicKey{
				Curve: elliptic.P256(),
				X:     new(big.Int).SetBytes(xBytes),
				Y:     new(big.Int).SetBytes(yBytes),
			}
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("JWKS contains no acceptable signing keys")
	}
	v.keys, v.fetched = keys, time.Now()
	if key := keys[kid]; key != nil {
		return key, nil
	}
	return nil, ErrJWKSKeyNotTrusted
}

// Warmup fetches and validates the configured JWKS before a production server becomes ready.
// The sentinel for an intentionally unknown probe kid means the keyset itself was loaded.
func (v *JWKSValidator) Warmup(ctx context.Context) error {
	_, err := v.key(ctx, "NAEOS-JWKS-WARMUP-UNKNOWN-KID")
	if errors.Is(err, ErrJWKSKeyNotTrusted) {
		return nil
	}
	return err
}
