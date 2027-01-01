// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/NAEOS-foundation/naeos/internal/api"
	"github.com/NAEOS-foundation/naeos/internal/identity"
)

const (
	maxAuthorizationRequestBytes = 1 << 20
	decisionWriteScope            = "naeos:control-plane:decision:write"
)

// ProductionIdentityConfig selects one exact profile from the embedded,
// version-controlled trust registry. It cannot override trust anchors.
type ProductionIdentityConfig struct {
	ProfileID      string
	ProfileVersion uint64
}

// ConfigureIdentity installs JWKS authentication and repository-backed
// authorization. Readiness remains false until this succeeds.
func (r *ProductionRuntime) ConfigureIdentity(cfg ProductionIdentityConfig) error {
	if r == nil || r.Policies == nil || r.Grants == nil || r.Approvals == nil || r.Ledger == nil {
		return errors.New("control plane persistence dependencies are unavailable")
	}
	registry, profile, err := identity.LoadEmbeddedTokenProfileRegistry(cfg.ProfileID, cfg.ProfileVersion)
	if err != nil {
		return errors.New("control plane token profile configuration is invalid")
	}
	validator, err := api.NewProfiledJWKSValidator(profile.Issuer, profile.Audience, profile.JWKSURL, registry)
	if err != nil {
		return errors.New("control plane identity trust configuration is invalid")
	}
	warmupCtx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	if err := validator.Warmup(warmupCtx); err != nil {
		return errors.New("control plane JWKS endpoint could not be initialized")
	}
	r.identity = validator
	r.gateway = NewRepositoryDecisionGateway(r.Policies, r.Grants, r.Approvals, r.Ledger)
	ledgerRepository, err := NewPostgresLedgerRepository(r.Ledger)
	if err != nil {
		return errors.New("control plane reconciliation repository is unavailable")
	}
	r.reconciler = ledgerRepository
	return nil
}

// ProductionHandler exposes health probes, scoped read-only operations views,
// and the authenticated authorization route. Reconciliation is intentionally
// not mounted until its separate operator-authorization requirements are
// implemented and reviewed. No demo, reset, or scenario routes are mounted.

// and the authenticated authorization route. The F-09 reconciliation handler
// remains deliberately unmounted until its canonical identity, persisted
// entitlement, and durable pre-audit boundary are implemented and approved.
// No demo, reset, or scenario routes are mounted.
func (r *ProductionRuntime) ProductionHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "live"})
	})
	mux.Handle("GET /health/ready", r.readyHandler())
	mux.Handle("GET /api/control-plane/overview", r.readAuthorizationHandler(http.HandlerFunc(r.overviewHandler)))
	mux.Handle("GET /api/control-plane/decisions", r.readAuthorizationHandler(http.HandlerFunc(r.decisionsHandler)))
	mux.Handle("POST /api/control-plane/decision", r.authorizationHandler())
	// The reconciliation route remains deliberately unmounted until F-09
	// canonical identity, persisted entitlement, and durable pre-audit controls
	// are fully implemented and separately approved.
	return mux
}

func (r *ProductionRuntime) readyHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if r == nil || r.pool == nil || r.sqlDB == nil || r.identity == nil || r.gateway == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not_ready"})
			return
		}
		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()
		if err := r.pool.Ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not_ready"})
			return
		}
		if err := r.sqlDB.PingContext(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not_ready"})
			return
		}
		if err := verifyControlPlaneRuntimeRole(ctx, r.pool); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not_ready"})
			return
		}
		if err := verifyControlPlaneSchema(ctx, r.pool); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not_ready"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
}

func (r *ProductionRuntime) authorizationHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if r == nil || r.identity == nil || r.gateway == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authorization runtime unavailable"})
			return
		}
		token, ok := bearerToken(req.Header.Get("Authorization"))
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "bearer token required"})
			return
		}
		principal, err := r.identity.ValidateAndResolvePrincipal(req.Context(), token)
		if err != nil || !principal.Valid() || principal.BindingID() == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid bearer token"})
			return
		}
		if !principal.HasScope(decisionWriteScope) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "decision write scope required"})
			return
		}
		req.Body = http.MaxBytesReader(w, req.Body, maxAuthorizationRequestBytes)
		decoder := json.NewDecoder(req.Body)
		decoder.DisallowUnknownFields()
		var authorization AuthorizeRequest
		if err := decoder.Decode(&authorization); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid authorization request"})
			return
		}
		if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body must contain exactly one JSON object"})
			return
		}

		principalID := principal.BindingID()
		if authorization.AgentID != "" && authorization.AgentID != principalID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "token identity does not match requested agent"})
			return
		}
		if authorization.Action.AgentID != "" && authorization.Action.AgentID != principalID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "token identity does not match action agent"})
			return
		}
		// Identity comes only from the verified token. Client-supplied policy,
		// grant, and authorization-context objects are not sources of authority.
		authorization.AgentID = principalID
		authorization.Action.AgentID = principalID
		authorization.Grant = nil
		authorization.Policy = nil
		authorization.Context = AuthorizationContext{}
		// Authorization time is server-controlled. A caller-supplied timestamp could
		// backdate grant validity or approval expiry checks.
		authorization.Timestamp = time.Now().UTC()

		result, err := r.gateway.Authorize(req.Context(), authorization)
		if err != nil && result.Status == DecisionIndeterminate {
			writeJSON(w, http.StatusServiceUnavailable, result)
			return
		}
		switch result.Status {
		case DecisionAllow:
			writeJSON(w, http.StatusOK, result)
		case DecisionPending:
			writeJSON(w, http.StatusAccepted, result)
		case DecisionDeny:
			writeJSON(w, http.StatusForbidden, result)
		default:
			writeJSON(w, http.StatusServiceUnavailable, result)
		}
	})
}

type executionReconciliationRequest struct {
	Outcome     ExecutionOutcome `json:"outcome"`
	EvidenceRef string           `json:"evidence_ref"`
}

func (r *ProductionRuntime) reconciliationHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if r == nil || r.identity == nil || r.reconciler == nil || r.evidenceVerifier == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "execution reconciliation is not configured"})
			return
		}
		token, ok := bearerToken(req.Header.Get("Authorization"))
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "bearer token required"})
			return
		}
		principal, err := r.identity.ValidateAndResolvePrincipal(req.Context(), token)
		if err != nil || !principal.Valid() || principal.BindingID() == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid bearer token"})
			return
		}
		if !hasReconciliationScope(principal) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "execution reconciliation scope required"})
			return
		}
		executionID := strings.TrimSpace(req.PathValue("executionID"))
		if executionID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "execution ID is required"})
			return
		}
		req.Body = http.MaxBytesReader(w, req.Body, 16<<10)
		decoder := json.NewDecoder(req.Body)
		decoder.DisallowUnknownFields()
		var body executionReconciliationRequest
		if err := decoder.Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid reconciliation request"})
			return
		}
		if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body must contain exactly one JSON object"})
			return
		}
		if body.Outcome != ExecutionOutcomeCommitted && body.Outcome != ExecutionOutcomeNotCommitted {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported reconciliation outcome"})
			return
		}
		verifiedRef, err := r.evidenceVerifier.VerifyExecutionEvidence(req.Context(), executionID, body.Outcome, strings.TrimSpace(body.EvidenceRef))
		if err != nil || strings.TrimSpace(verifiedRef) == "" {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "authoritative execution evidence could not be verified"})
			return
		}
		event, sequence, err := r.reconciler.ReconcileExecution(req.Context(), executionID, body.Outcome, verifiedRef, principal.BindingID(), time.Now().UTC())
		if err != nil {
			switch {
			case errors.Is(err, ErrRepositoryConflict):
				writeJSON(w, http.StatusConflict, map[string]string{"error": "execution is already resolved or not eligible for reconciliation"})
			case errors.Is(err, ErrRepositoryNotFound):
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "execution not found"})
			default:
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "durable reconciliation could not be committed"})
			}
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"event": event, "sequence": sequence})
	})
}

func hasReconciliationScope(principal api.CanonicalPrincipal) bool {
	return principal.Valid() &&
		principal.Kind() == identity.PrincipalHuman &&
		principal.SubjectSemantics() == identity.SubjectUser &&
		principal.HasScope("naeos:execution:reconcile")
}

func bearerToken(header string) (string, bool) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
