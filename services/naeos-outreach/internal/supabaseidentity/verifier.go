// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

// Package supabaseidentity verifies Supabase-issued Outreach access tokens against
// a configured issuer and public JWKS. It intentionally establishes identity
// only; authorization and membership are separate server-side decisions.
package supabaseidentity

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/NAEOS-foundation/naeos/services/naeos-outreach/internal/identitycontract"
)

const (
	ExpectedAlgorithm = "ES256"
	ExpectedCurve     = "P-256"
)

var (
	ErrInvalidToken = errors.New("invalid bearer token")
	ErrUnavailable  = errors.New("identity verification unavailable")
)

type Config struct {
	Issuer     string
	JWKSURL    string
	Audience   string
	ClockSkew  time.Duration
	CacheTTL   time.Duration
	HTTPClient *http.Client
}

type Verifier struct {
	cfg         Config
	mu          sync.Mutex
	keys        map[string]*ecdsa.PublicKey
	expires     time.Time
	lastRefresh time.Time
}

type jwtHeader struct {
	Alg  string   `json:"alg"`
	Kid  string   `json:"kid"`
	Typ  string   `json:"typ,omitempty"`
	Crit []string `json:"crit,omitempty"`
	B64  *bool    `json:"b64,omitempty"`
}

type jwtClaims struct {
	Iss string          `json:"iss"`
	Sub string          `json:"sub"`
	Aud json.RawMessage `json:"aud"`
	Exp *int64          `json:"exp"`
	Nbf *int64          `json:"nbf,omitempty"`
	Iat *int64          `json:"iat,omitempty"`
}

type jwksDocument struct {
	Keys []jwk `json:"keys"`
}

type jwk struct {
	Kty    string   `json:"kty"`
	Crv    string   `json:"crv"`
	Alg    string   `json:"alg,omitempty"`
	Kid    string   `json:"kid"`
	Use    string   `json:"use,omitempty"`
	KeyOps []string `json:"key_ops,omitempty"`
	X      string   `json:"x"`
	Y      string   `json:"y"`
}

func New(cfg Config) (*Verifier, error) {
	if cfg.Issuer == "" || cfg.Issuer != strings.TrimSpace(cfg.Issuer) || cfg.JWKSURL == "" || cfg.Audience == "" || cfg.Audience != strings.TrimSpace(cfg.Audience) {
		return nil, errors.New("issuer, JWKS URL, and audience must be configured exactly")
	}
	jwksURL, err := url.Parse(cfg.JWKSURL)
	if err != nil || jwksURL.Host == "" || (jwksURL.Scheme != "https" && !(jwksURL.Scheme == "http" && (jwksURL.Hostname() == "localhost" || jwksURL.Hostname() == "127.0.0.1" || jwksURL.Hostname() == "::1"))) {
		return nil, errors.New("JWKS URL must use HTTPS; HTTP is allowed only for loopback tests")
	}
	if cfg.ClockSkew < 0 {
		return nil, errors.New("clock skew must not be negative")
	}
	if cfg.ClockSkew == 0 {
		cfg.ClockSkew = 60 * time.Second
	}
	if cfg.CacheTTL <= 0 {
		cfg.CacheTTL = 5 * time.Minute
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{}
	}
	// Copy caller-provided client so verifier enforces its own timeout and
	// redirect policy without mutating a shared client.
	safeClient := *client
	safeClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}
	if safeClient.Timeout <= 0 || safeClient.Timeout > 5*time.Second {
		safeClient.Timeout = 5 * time.Second
	}
	cfg.HTTPClient = &safeClient
	return &Verifier{cfg: cfg, keys: map[string]*ecdsa.PublicKey{}}, nil
}

// VerifyAccessToken validates the JWT and returns only the issuer-qualified
// principal. Bearer parsing is deliberately kept outside this function.
func (v *Verifier) VerifyAccessToken(ctx context.Context, token string) (identitycontract.Principal, error) {
	if len(token) > 16*1024 {
		return identitycontract.Principal{}, ErrInvalidToken
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 || token == "" {
		return identitycontract.Principal{}, ErrInvalidToken
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return identitycontract.Principal{}, ErrInvalidToken
	}
	var h jwtHeader
	if hasDuplicateJSONKeys(headerBytes) || json.Unmarshal(headerBytes, &h) != nil || h.Alg != ExpectedAlgorithm || h.Kid == "" || len(h.Crit) != 0 || (h.B64 != nil && !*h.B64) {
		return identitycontract.Principal{}, ErrInvalidToken
	}
	// Reject malformed or ambiguous claims before network access. Claims remain
	// untrusted until the signature below has been verified.
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || hasDuplicateJSONKeys(payload) {
		return identitycontract.Principal{}, ErrInvalidToken
	}
	key, err := v.keyFor(ctx, h.Kid)
	if err != nil {
		if errors.Is(err, ErrUnavailable) {
			return identitycontract.Principal{}, ErrUnavailable
		}
		return identitycontract.Principal{}, ErrInvalidToken
	}

	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		return identitycontract.Principal{}, ErrInvalidToken
	}
	signingInput := parts[0] + "." + parts[1]
	hash := sha256.Sum256([]byte(signingInput))
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:])
	if !ecdsa.Verify(key, hash[:], r, s) {
		return identitycontract.Principal{}, ErrInvalidToken
	}

	var claims jwtClaims
	if json.Unmarshal(payload, &claims) != nil {
		return identitycontract.Principal{}, ErrInvalidToken
	}
	if claims.Iss != v.cfg.Issuer || claims.Sub == "" || strings.TrimSpace(claims.Sub) != claims.Sub || claims.Exp == nil || claims.Iat == nil {
		return identitycontract.Principal{}, ErrInvalidToken
	}
	if !audienceContains(claims.Aud, v.cfg.Audience) {
		return identitycontract.Principal{}, ErrInvalidToken
	}
	now := time.Now()
	skew := v.cfg.ClockSkew
	if now.After(time.Unix(*claims.Exp, 0).Add(skew)) {
		return identitycontract.Principal{}, ErrInvalidToken
	}
	if claims.Nbf != nil && now.Add(skew).Before(time.Unix(*claims.Nbf, 0)) {
		return identitycontract.Principal{}, ErrInvalidToken
	}
	if now.Add(skew).Before(time.Unix(*claims.Iat, 0)) {
		return identitycontract.Principal{}, ErrInvalidToken
	}

	p := identitycontract.Principal{Issuer: claims.Iss, Subject: claims.Sub}
	if p.Validate() != nil {
		return identitycontract.Principal{}, ErrInvalidToken
	}
	return p, nil
}

// hasDuplicateJSONKeys rejects duplicate object keys recursively so different
// JSON parsers cannot interpret security claims or JWK fields inconsistently.
func hasDuplicateJSONKeys(raw []byte) bool {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if duplicateJSONValue(dec) {
		return true
	}
	if _, err := dec.Token(); err == nil {
		return true
	}
	return false
}

func duplicateJSONValue(dec *json.Decoder) bool {
	tok, err := dec.Token()
	if err != nil {
		return true
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return false
	}
	switch delim {
	case '{':
		seen := map[string]struct{}{}
		for dec.More() {
			keyToken, err := dec.Token()
			if err != nil {
				return true
			}
			key, ok := keyToken.(string)
			if !ok {
				return true
			}
			if _, exists := seen[key]; exists {
				return true
			}
			seen[key] = struct{}{}
			if duplicateJSONValue(dec) {
				return true
			}
		}
		end, err := dec.Token()
		return err != nil || end != json.Delim('}')
	case '[':
		for dec.More() {
			if duplicateJSONValue(dec) {
				return true
			}
		}
		end, err := dec.Token()
		return err != nil || end != json.Delim(']')
	default:
		return true
	}
}

func audienceContains(raw json.RawMessage, expected string) bool {
	var single string
	if json.Unmarshal(raw, &single) == nil {
		return single == expected
	}
	var values []string
	if json.Unmarshal(raw, &values) == nil {
		for _, v := range values {
			if v == expected {
				return true
			}
		}
	}
	return false
}

func (v *Verifier) keyFor(ctx context.Context, kid string) (*ecdsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := time.Now()
	if key, ok := v.keys[kid]; ok && now.Before(v.expires) {
		return key, nil
	}
	if now.Before(v.expires) && now.Sub(v.lastRefresh) < 30*time.Second {
		return nil, ErrInvalidToken
	}
	if err := v.refresh(ctx); err != nil {
		return nil, ErrUnavailable
	}
	key, ok := v.keys[kid]
	if !ok {
		return nil, ErrInvalidToken
	}
	return key, nil
}

func (v *Verifier) refresh(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.cfg.JWKSURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := v.cfg.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("JWKS HTTP status %d", resp.StatusCode)
	}

	const maxJWKSBytes = 1024 * 1024
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxJWKSBytes+1))
	if err != nil || len(body) > maxJWKSBytes {
		return errors.New("JWKS document exceeds size limit")
	}
	var doc jwksDocument
	if hasDuplicateJSONKeys(body) || json.Unmarshal(body, &doc) != nil || len(doc.Keys) > 100 {
		return errors.New("invalid or oversized JWKS key set")
	}
	keys := make(map[string]*ecdsa.PublicKey)
	for _, item := range doc.Keys {
		if item.Kty != "EC" || item.Crv != ExpectedCurve || item.Kid == "" || (item.Alg != "" && item.Alg != ExpectedAlgorithm) || (item.Use != "" && item.Use != "sig") {
			continue
		}
		if len(item.KeyOps) > 0 && !contains(item.KeyOps, "verify") {
			continue
		}
		x, ex := base64.RawURLEncoding.DecodeString(item.X)
		y, ey := base64.RawURLEncoding.DecodeString(item.Y)
		if ex != nil || ey != nil || len(x) != 32 || len(y) != 32 || item.Kid == "" {
			continue
		}
		pub := &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}
		if !pub.Curve.IsOnCurve(pub.X, pub.Y) {
			continue
		}
		if _, exists := keys[item.Kid]; exists {
			return errors.New("JWKS contains duplicate key id")
		}
		keys[item.Kid] = pub
	}
	if len(keys) == 0 {
		return errors.New("JWKS has no usable ES256 P-256 signing keys")
	}
	v.keys = keys
	v.lastRefresh = time.Now()
	v.expires = v.lastRefresh.Add(v.cfg.CacheTTL)
	return nil
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
