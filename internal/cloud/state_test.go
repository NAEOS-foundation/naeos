// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package cloud

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSaveAndLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	sm := NewStateManagerWithDir(dir)

	record := &DeploymentRecord{
		Project:     "myapp",
		Provider:    AWS,
		Environment: "prod",
		Region:      "us-east-1",
		Resources: []DeployedResource{
			{Name: "uploads", Type: "aws_s3_bucket", ID: "arn:aws:s3:::myapp-prod-uploads"},
			{Name: "api", Type: "aws_ecs_service", ID: "arn:aws:ecs:::myapp-prod-api"},
		},
		TerraformDir: "/tmp/tf-myapp",
		Status:       "deployed",
		Timestamp:    time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC),
	}

	if err := sm.Save(record); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := sm.Load("myapp", AWS)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if loaded.Project != record.Project {
		t.Errorf("project: got %s, want %s", loaded.Project, record.Project)
	}
	if loaded.Provider != record.Provider {
		t.Errorf("provider: got %s, want %s", loaded.Provider, record.Provider)
	}
	if loaded.Environment != record.Environment {
		t.Errorf("environment: got %s, want %s", loaded.Environment, record.Environment)
	}
	if loaded.Region != record.Region {
		t.Errorf("region: got %s, want %s", loaded.Region, record.Region)
	}
	if loaded.TerraformDir != record.TerraformDir {
		t.Errorf("terraform_dir: got %s, want %s", loaded.TerraformDir, record.TerraformDir)
	}
	if loaded.Status != record.Status {
		t.Errorf("status: got %s, want %s", loaded.Status, record.Status)
	}
	if len(loaded.Resources) != 2 {
		t.Fatalf("resources: got %d, want 2", len(loaded.Resources))
	}
	if loaded.Resources[0].Name != "uploads" {
		t.Errorf("resource[0].name: got %s, want uploads", loaded.Resources[0].Name)
	}
}

func TestSaveMultipleProviders(t *testing.T) {
	dir := t.TempDir()
	sm := NewStateManagerWithDir(dir)

	for _, provider := range []CloudProvider{AWS, GCP, Azure} {
		record := &DeploymentRecord{
			Project:  "multi",
			Provider: provider,
			Status:   "deployed",
		}
		if err := sm.Save(record); err != nil {
			t.Fatalf("Save %s failed: %v", provider, err)
		}
	}

	for _, provider := range []CloudProvider{AWS, GCP, Azure} {
		loaded, err := sm.Load("multi", provider)
		if err != nil {
			t.Fatalf("Load %s failed: %v", provider, err)
		}
		if loaded.Provider != provider {
			t.Errorf("provider: got %s, want %s", loaded.Provider, provider)
		}
	}
}

func TestListDeployments(t *testing.T) {
	dir := t.TempDir()
	sm := NewStateManagerWithDir(dir)

	records := []*DeploymentRecord{
		{Project: "alpha", Provider: AWS, Status: "deployed", Timestamp: time.Date(2025, 1, 10, 0, 0, 0, 0, time.UTC)},
		{Project: "beta", Provider: GCP, Status: "deployed", Timestamp: time.Date(2025, 1, 12, 0, 0, 0, 0, time.UTC)},
		{Project: "gamma", Provider: Azure, Status: "deployed", Timestamp: time.Date(2025, 1, 8, 0, 0, 0, 0, time.UTC)},
	}

	for _, r := range records {
		if err := sm.Save(r); err != nil {
			t.Fatalf("Save %s failed: %v", r.Project, err)
		}
	}

	list, err := sm.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}

	if len(list) != 3 {
		t.Fatalf("expected 3 deployments, got %d", len(list))
	}

	if list[0].Project != "beta" {
		t.Errorf("expected beta first (newest), got %s", list[0].Project)
	}
	if list[1].Project != "alpha" {
		t.Errorf("expected alpha second, got %s", list[1].Project)
	}
	if list[2].Project != "gamma" {
		t.Errorf("expected gamma third (oldest), got %s", list[2].Project)
	}
}

func TestListEmpty(t *testing.T) {
	dir := t.TempDir()
	sm := NewStateManagerWithDir(dir)

	list, err := sm.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("expected empty list, got %d", len(list))
	}
}

func TestListNonexistentDir(t *testing.T) {
	sm := NewStateManagerWithDir("/nonexistent/path/naeos-test")
	list, err := sm.List()
	if err != nil {
		t.Fatalf("List on nonexistent dir should return empty, got error: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("expected empty list, got %d", len(list))
	}
}

func TestDeleteDeployment(t *testing.T) {
	dir := t.TempDir()
	sm := NewStateManagerWithDir(dir)

	record := &DeploymentRecord{
		Project:  "deleteme",
		Provider: AWS,
		Status:   "deployed",
	}
	if err := sm.Save(record); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	if err := sm.Delete("deleteme", AWS); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	_, err := sm.Load("deleteme", AWS)
	if err == nil {
		t.Error("expected error loading deleted deployment")
	}
}

func TestDeleteNonexistent(t *testing.T) {
	dir := t.TempDir()
	sm := NewStateManagerWithDir(dir)

	err := sm.Delete("ghost", AWS)
	if err == nil {
		t.Error("expected error deleting nonexistent deployment")
	}
}

func TestLoadNonexistentReturnsError(t *testing.T) {
	dir := t.TempDir()
	sm := NewStateManagerWithDir(dir)

	_, err := sm.Load("nothere", AWS)
	if err == nil {
		t.Error("expected error loading nonexistent deployment")
	}
}

func TestSaveMissingProject(t *testing.T) {
	sm := NewStateManagerWithDir(t.TempDir())
	err := sm.Save(&DeploymentRecord{Provider: AWS})
	if err == nil {
		t.Error("expected error for missing project")
	}
}

func TestSaveMissingProvider(t *testing.T) {
	sm := NewStateManagerWithDir(t.TempDir())
	err := sm.Save(&DeploymentRecord{Project: "test"})
	if err == nil {
		t.Error("expected error for missing provider")
	}
}

func TestDeleteCleansUpEmptyParent(t *testing.T) {
	dir := t.TempDir()
	sm := NewStateManagerWithDir(dir)

	record := &DeploymentRecord{
		Project:  "orphan",
		Provider: GCP,
		Status:   "deployed",
	}
	if err := sm.Save(record); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	projectDir := filepath.Join(dir, "orphan")
	if _, err := os.Stat(projectDir); os.IsNotExist(err) {
		t.Fatal("project dir should exist before delete")
	}

	if err := sm.Delete("orphan", GCP); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	if _, err := os.Stat(projectDir); !os.IsNotExist(err) {
		t.Error("project dir should be removed after deleting last provider")
	}
}

func TestSaveSetsTimestamp(t *testing.T) {
	sm := NewStateManagerWithDir(t.TempDir())

	record := &DeploymentRecord{
		Project:  "ts-test",
		Provider: AWS,
		Status:   "deployed",
	}

	if err := sm.Save(record); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := sm.Load("ts-test", AWS)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if loaded.Timestamp.IsZero() {
		t.Error("expected timestamp to be set")
	}
}

func TestDestroyPendingQuarantineSurvivesManagerInstances(t *testing.T) {
	dir := t.TempDir()
	first := NewStateManagerWithDir(dir)
	second := NewStateManagerWithDir(dir)

	if err := first.Save(&DeploymentRecord{Project: "quarantined", Provider: AWS, Status: "deployed"}); err != nil {
		t.Fatalf("save deployment: %v", err)
	}
	if err := first.BeginDestroy("quarantined", AWS); err != nil {
		t.Fatalf("begin destroy: %v", err)
	}
	if err := second.CheckDestroyPending("quarantined", AWS); err == nil {
		t.Fatal("expected fresh manager to observe durable destroy quarantine")
	}
	if err := second.BeginDestroy("quarantined", AWS); err == nil {
		t.Fatal("expected second manager to be denied destroy admission")
	}

	// Removing deployment state must not remove the independent quarantine.
	if err := first.Delete("quarantined", AWS); err != nil {
		t.Fatalf("delete deployment state: %v", err)
	}
	if err := second.CheckDestroyPending("quarantined", AWS); err == nil {
		t.Fatal("deployment-state cleanup must not clear destroy quarantine")
	}
	if err := first.CompleteDestroy("quarantined", AWS); err != nil {
		t.Fatalf("complete successful destroy: %v", err)
	}
	if err := second.CheckDestroyPending("quarantined", AWS); err != nil {
		t.Fatalf("expected quarantine to clear only after explicit completion: %v", err)
	}
}

func TestDestroyPendingQuarantineIsExclusiveAcrossProcesses(t *testing.T) {
	dir := t.TempDir()
	runHelper := func() error {
		cmd := exec.Command(os.Args[0], "-test.run=^TestDestroyPendingHelperProcess$")
		cmd.Env = append(os.Environ(),
			"NAEOS_DESTROY_PENDING_HELPER=1",
			"NAEOS_DESTROY_PENDING_DIR="+dir,
		)
		return cmd.Run()
	}

	if err := runHelper(); err != nil {
		t.Fatalf("first process should acquire destroy admission: %v", err)
	}
	if err := runHelper(); err == nil {
		t.Fatal("second process must not acquire destroy admission while quarantine exists")
	}
}

func TestDestroyPendingHelperProcess(t *testing.T) {
	if os.Getenv("NAEOS_DESTROY_PENDING_HELPER") != "1" {
		return
	}
	sm := NewStateManagerWithDir(os.Getenv("NAEOS_DESTROY_PENDING_DIR"))
	if err := sm.BeginDestroy("process-quarantine", AWS); err != nil {
		t.Fatalf("begin destroy in helper process: %v", err)
	}
}

func TestOperationLockIsExclusiveAcrossManagers(t *testing.T) {
	dir := t.TempDir()
	first := NewStateManagerWithDir(dir)
	second := NewStateManagerWithDir(dir)

	release, err := first.AcquireOperationLock("serialized", AWS)
	if err != nil {
		t.Fatalf("first manager should acquire operation lock: %v", err)
	}
	if _, err := second.AcquireOperationLock("serialized", AWS); err == nil {
		t.Fatal("second manager must not acquire an active operation lock")
	}
	if err := release(); err != nil {
		t.Fatalf("release operation lock: %v", err)
	}
	releaseSecond, err := second.AcquireOperationLock("serialized", AWS)
	if err != nil {
		t.Fatalf("second manager should acquire lock after release: %v", err)
	}
	if err := releaseSecond(); err != nil {
		t.Fatalf("release second operation lock: %v", err)
	}
}

func TestOperationLockSurvivesDeploymentStateCleanup(t *testing.T) {
	dir := t.TempDir()
	first := NewStateManagerWithDir(dir)
	second := NewStateManagerWithDir(dir)
	if err := first.Save(&DeploymentRecord{Project: "stable-lock", Provider: AWS, Status: "deployed"}); err != nil {
		t.Fatalf("save deployment: %v", err)
	}
	release, err := first.AcquireOperationLock("stable-lock", AWS)
	if err != nil {
		t.Fatalf("acquire operation lock: %v", err)
	}
	if err := first.Delete("stable-lock", AWS); err != nil {
		t.Fatalf("delete deployment state: %v", err)
	}
	if _, err := second.AcquireOperationLock("stable-lock", AWS); err == nil {
		t.Fatal("state cleanup must not replace or bypass the active lock inode")
	}
	if err := release(); err != nil {
		t.Fatalf("release operation lock: %v", err)
	}
}

func TestOperationLockExcludesOtherProcesses(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestOperationLockHelperProcess$")
	cmd.Env = append(os.Environ(), "NAEOS_OPERATION_LOCK_HELPER=hold", "NAEOS_OPERATION_LOCK_DIR="+dir)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("create helper stdout pipe: %v", err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("create helper stdin pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start lock holder: %v", err)
	}
	reader := bufio.NewReader(stdout)
	line, err := reader.ReadString('\n')
	if err != nil || line != "LOCKED\n" {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("lock holder did not report acquisition: line=%q err=%v", line, err)
	}

	contender := exec.Command(os.Args[0], "-test.run=^TestOperationLockHelperProcess$")
	contender.Env = append(os.Environ(), "NAEOS_OPERATION_LOCK_HELPER=try", "NAEOS_OPERATION_LOCK_DIR="+dir)
	if output, err := contender.CombinedOutput(); err != nil {
		_ = stdin.Close()
		_ = cmd.Wait()
		t.Fatalf("contending process should observe a clean lock denial: %v; output=%s", err, output)
	}

	if _, err := stdin.Write([]byte("\n")); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("release lock holder: %v", err)
	}
	_ = stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("lock holder process failed: %v", err)
	}
}

func TestOperationLockReleasedAfterProcessExit(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestOperationLockHelperProcess$")
	cmd.Env = append(os.Environ(), "NAEOS_OPERATION_LOCK_HELPER=hold", "NAEOS_OPERATION_LOCK_DIR="+dir)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("create helper stdout pipe: %v", err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("create helper stdin pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start lock holder: %v", err)
	}
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || line != "LOCKED\n" {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("lock holder did not report acquisition: line=%q err=%v", line, err)
	}
	if err := cmd.Process.Kill(); err != nil {
		_ = stdin.Close()
		_ = cmd.Wait()
		t.Fatalf("simulate holder process crash: %v", err)
	}
	_ = stdin.Close()
	if err := cmd.Wait(); err == nil {
		t.Fatal("expected killed lock-holder process to exit unsuccessfully")
	}

	contender := exec.Command(os.Args[0], "-test.run=^TestOperationLockHelperProcess$")
	contender.Env = append(os.Environ(), "NAEOS_OPERATION_LOCK_HELPER=acquire", "NAEOS_OPERATION_LOCK_DIR="+dir)
	if output, err := contender.CombinedOutput(); err != nil {
		t.Fatalf("OS lock must be released after holder process exit: %v; output=%s", err, output)
	}
}

func TestCompleteDestroyRecreatesMissingQuarantine(t *testing.T) {
	sm := NewStateManagerWithDir(t.TempDir())
	if err := sm.BeginDestroy("missing-marker", AWS); err != nil {
		t.Fatalf("begin destroy: %v", err)
	}
	_, marker, err := sm.destroyPaths("missing-marker", AWS)
	if err != nil {
		t.Fatalf("resolve marker path: %v", err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatalf("simulate unexpected marker removal: %v", err)
	}
	if err := sm.CompleteDestroy("missing-marker", AWS); err == nil {
		t.Fatal("completion must fail closed when quarantine disappeared")
	}
	if err := sm.CheckDestroyPending("missing-marker", AWS); err == nil {
		t.Fatal("missing quarantine must be recreated before returning")
	}
}

func TestOperationLockHelperProcess(t *testing.T) {
	mode := os.Getenv("NAEOS_OPERATION_LOCK_HELPER")
	if mode == "" {
		return
	}
	sm := NewStateManagerWithDir(os.Getenv("NAEOS_OPERATION_LOCK_DIR"))
	release, err := sm.AcquireOperationLock("process-shared", AWS)
	if mode == "try" {
		if err == nil {
			_ = release()
			t.Fatal("contending process unexpectedly acquired operation lock")
		}
		if !strings.Contains(err.Error(), "already in progress") {
			t.Fatalf("expected operation-lock conflict, got: %v", err)
		}
		return
	}
	if err != nil {
		t.Fatalf("lock holder could not acquire operation lock: %v", err)
	}
	if mode == "acquire" {
		if err := release(); err != nil {
			t.Fatalf("one-shot lock release failed: %v", err)
		}
		return
	}
	if mode != "hold" {
		_ = release()
		t.Fatalf("unknown operation lock helper mode %q", mode)
	}
	_, _ = fmt.Fprintln(os.Stdout, "LOCKED")
	_, _ = os.Stdin.Read(make([]byte, 1))
	if err := release(); err != nil {
		t.Fatalf("lock holder release failed: %v", err)
	}
}

func TestDestroyPathsRejectTraversal(t *testing.T) {
	sm := NewStateManagerWithDir(t.TempDir())
	for _, project := range []string{"../escape", "nested/project", "..", ""} {
		if _, _, err := sm.destroyPaths(project, AWS); err == nil {
			t.Errorf("expected project %q to be rejected", project)
		}
	}
	if _, _, err := sm.destroyPaths("valid-project", CloudProvider("../escape")); err == nil {
		t.Fatal("expected traversal provider to be rejected")
	}
}
