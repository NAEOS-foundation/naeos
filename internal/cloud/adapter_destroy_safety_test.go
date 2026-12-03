// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package cloud

import (
	"errors"
	"strings"
	"testing"
	"time"
)

type destroyFailureRunner struct {
	calls []string
}

func (r *destroyFailureRunner) Run(name string, args []string, dir string) ([]byte, error) {
	call := strings.Join(append([]string{name}, args...), " ")
	r.calls = append(r.calls, call)
	if name == "terraform" && len(args) > 0 && args[0] == "destroy" {
		return nil, errors.New("simulated ambiguous destroy failure")
	}
	return []byte("ok"), nil
}

func newIsolatedRunnerPool() *RunnerPool {
	return &RunnerPool{
		entries: make(map[string]*poolEntry),
		maxSize: 2,
		idleTTL: time.Minute,
	}
}

func TestDestroyAdapterPooledFailureDoesNotLaunchFallback(t *testing.T) {
	project := "destroy-pooled-failure-test"
	pool := newIsolatedRunnerPool()
	runner := &destroyFailureRunner{}
	pool.Put(project, AWS, NewTerraformRunnerWithRunner(t.TempDir(), runner), true)
	stateDir := t.TempDir()
	state := NewStateManagerWithDir(stateDir)

	adapter := &AWSAdapter{Runner: runner}
	config := &DeployConfig{
		Provider: AWS,
		Region:   "us-east-1",
		Project:  project,
		Resources: []Resource{
			{Name: "uploads", Type: ResourceStorage},
		},
	}

	err := destroyAdapterWithDependencies(adapter, config, AWS, "test", pool, state)
	if err == nil {
		t.Fatal("expected destroy failure")
	}
	if len(runner.calls) != 1 || !strings.Contains(runner.calls[0], "destroy") {
		t.Fatalf("expected exactly one destroy invocation, got %v", runner.calls)
	}
	if _, ok := pool.Get(project, AWS); !ok {
		t.Fatal("expected failed pooled runner to remain available for explicit reconciliation")
	}

	// A new StateManager instance simulates a later request or process.
	retryState := NewStateManagerWithDir(stateDir)
	if err := destroyAdapterWithDependencies(adapter, config, AWS, "test", pool, retryState); err == nil {
		t.Fatal("expected subsequent pooled destroy to be quarantined")
	}
	if len(runner.calls) != 1 {
		t.Fatalf("quarantined retry must not invoke Terraform again, got %v", runner.calls)
	}
}

func TestDestroyAdapterStateBackedFailureDoesNotRegeneratePlan(t *testing.T) {
	project := "destroy-state-failure-test"
	pool := newIsolatedRunnerPool()
	stateDir := t.TempDir()
	state := NewStateManagerWithDir(stateDir)
	terraformDir := t.TempDir()
	if err := state.Save(&DeploymentRecord{
		Project:      project,
		Provider:     AWS,
		Environment:  "test",
		Region:       "us-east-1",
		TerraformDir: terraformDir,
		Status:       "deployed",
	}); err != nil {
		t.Fatalf("save deployment state: %v", err)
	}

	runner := &destroyFailureRunner{}
	adapter := &AWSAdapter{Runner: runner}
	config := &DeployConfig{
		Provider: AWS,
		Region:   "us-east-1",
		Project:  project,
		Resources: []Resource{
			{Name: "uploads", Type: ResourceStorage},
		},
	}

	err := destroyAdapterWithDependencies(adapter, config, AWS, "test", pool, state)
	if err == nil {
		t.Fatal("expected destroy failure")
	}
	if len(runner.calls) != 2 || !strings.Contains(runner.calls[0], "init") || !strings.Contains(runner.calls[1], "destroy") {
		t.Fatalf("expected only init followed by one destroy, got %v", runner.calls)
	}
	if _, err := state.Load(project, AWS); err != nil {
		t.Fatalf("expected deployment state to be preserved after ambiguous failure: %v", err)
	}

	// The quarantine must survive a fresh manager instance.
	retryState := NewStateManagerWithDir(stateDir)
	if err := destroyAdapterWithDependencies(adapter, config, AWS, "test", pool, retryState); err == nil {
		t.Fatal("expected subsequent state-backed destroy to be quarantined")
	}
	if len(runner.calls) != 2 {
		t.Fatalf("quarantined retry must not invoke Terraform again, got %v", runner.calls)
	}
}
