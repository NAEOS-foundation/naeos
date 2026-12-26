// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NAEOS-foundation/naeos/internal/governance/control"
	"github.com/NAEOS-foundation/naeos/internal/runtime/gateway"
)

func TestLoadCLIReplayStorePersistsInvocationClaims(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	store, closeStore, err := loadCLIReplayStore("")
	if err != nil {
		t.Fatalf("load local replay store: %v", err)
	}
	claimed, err := store.Claim("runtime-invocation-001")
	if err != nil || !claimed {
		t.Fatalf("first claim = %v, err=%v; want true, nil", claimed, err)
	}
	closeStore()

	reopened, closeReopened, err := loadCLIReplayStore("")
	if err != nil {
		t.Fatalf("reopen local replay store: %v", err)
	}
	defer closeReopened()
	claimed, err = reopened.Claim("runtime-invocation-001")
	if err != nil {
		t.Fatalf("replay claim: %v", err)
	}
	if claimed {
		t.Fatal("replayed invocation must remain consumed after store reopen")
	}
}

func TestLoadCLIReplayStoreRejectsSymlinkedDatabase(t *testing.T) {
	configDir := t.TempDir()
	naeosDir := filepath.Join(configDir, "naeos")
	if err := os.MkdirAll(naeosDir, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "target.db")
	if err := os.WriteFile(target, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(naeosDir, "runtime-replay.db")); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	t.Setenv("XDG_CONFIG_HOME", configDir)

	if _, _, err := loadCLIReplayStore(""); err == nil || !strings.Contains(err.Error(), "symlinked") {
		t.Fatalf("error = %v; want symlink rejection", err)
	}
}

func TestRuntimeExecRequiresInvocationID(t *testing.T) {
	cmd := newRuntimeExecCommand()
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"--tool", "shell", "--action", "run"})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "invocation-id") {
		t.Fatalf("error = %v; want required invocation-id error", err)
	}
}

func TestEvidenceLogRequiresInvocationID(t *testing.T) {
	cmd := newEvidenceLogCommand()
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"--tool", "shell", "--action", "run"})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "invocation-id") {
		t.Fatalf("error = %v; want required invocation-id error", err)
	}
}

func TestRuntimeResultExitRejectsReplayDeniedStatus(t *testing.T) {
	err := runtimeResultExit(gateway.ExecutionResult{
		Status: "denied",
		Output: "invocation already consumed",
	})
	if err == nil {
		t.Fatal("replay-denied execution must produce a non-zero command result")
	}
}

// Keep the control-plane package referenced in this CLI test package to ensure
// the runtime CLI test compiles with the production authorization types.
var _ = control.DecisionAllow
