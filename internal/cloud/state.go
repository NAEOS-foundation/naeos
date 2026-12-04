// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package cloud

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	naeoserrors "github.com/NAEOS-foundation/naeos/internal/errors"
	"github.com/NAEOS-foundation/naeos/internal/securityext"
)

// DeploymentRecord stores the state of a completed cloud deployment.
type DeploymentRecord struct {
	Project      string             `json:"project"`
	Provider     CloudProvider      `json:"provider"`
	Environment  string             `json:"environment"`
	Region       string             `json:"region"`
	Resources    []DeployedResource `json:"resources"`
	TerraformDir string             `json:"terraform_dir"`
	Timestamp    time.Time          `json:"timestamp"`
	Status       string             `json:"status"`
}

// destroyPendingFile is a durable quarantine marker for ambiguous destroy outcomes.
const destroyPendingFile = "destroy.pending"

// StateManager persists deployment records to disk.
type StateManager struct {
	mu      sync.RWMutex
	baseDir string
}

// NewStateManager creates a state manager using ~/.naeos/cloud as the base directory.
func NewStateManager() *StateManager {
	home, _ := os.UserHomeDir()
	base := filepath.Join(home, ".naeos", "cloud")
	return &StateManager{baseDir: base}
}

// NewStateManagerWithDir creates a state manager with a custom base directory.
func NewStateManagerWithDir(baseDir string) *StateManager {
	return &StateManager{baseDir: baseDir}
}

func (s *StateManager) deploymentPath(project, provider string) string {
	return filepath.Join(s.baseDir, project, provider, "deployment.json")
}

// destroyPaths returns validated paths beneath the configured cloud-state root.
func (s *StateManager) destroyPaths(project string, provider CloudProvider) (string, string, error) {
	if err := securityext.ValidatePluginName(project); err != nil {
		return "", "", naeoserrors.Wrap(naeoserrors.ErrValidation, "invalid project name", err)
	}
	if err := securityext.ValidatePluginName(string(provider)); err != nil {
		return "", "", naeoserrors.Wrap(naeoserrors.ErrValidation, "invalid provider name", err)
	}

	relative := filepath.Join(".destroy-quarantine", project, string(provider)+".pending")
	if !filepath.IsLocal(relative) {
		return "", "", naeoserrors.New(naeoserrors.ErrValidation, "destroy quarantine path must be local")
	}
	root, err := filepath.Abs(s.baseDir)
	if err != nil {
		return "", "", naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to resolve cloud state root", err)
	}
	dir := filepath.Join(root, ".destroy-quarantine", project)
	path := filepath.Join(root, relative)
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return "", "", naeoserrors.New(naeoserrors.ErrValidation, "destroy quarantine path escapes cloud state root")
	}
	return dir, path, nil
}

// AcquireOperationLock obtains the exclusive per-project/provider operation lock.
// The lock file lives outside deployment state so successful destroy cleanup cannot
// replace its inode while another process is waiting. The file is intentionally kept.
// Locks coordinate processes sharing this state root and filesystem; they are not
// distributed locks across hosts with independent local state directories.
func (s *StateManager) AcquireOperationLock(project string, provider CloudProvider) (func() error, error) {
	if err := securityext.ValidatePluginName(project); err != nil {
		return nil, naeoserrors.Wrap(naeoserrors.ErrValidation, "invalid project name", err)
	}
	if err := securityext.ValidatePluginName(string(provider)); err != nil {
		return nil, naeoserrors.Wrap(naeoserrors.ErrValidation, "invalid provider name", err)
	}

	root, err := filepath.Abs(s.baseDir)
	if err != nil {
		return nil, naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to resolve cloud state root", err)
	}
	relative := filepath.Join(".operation-locks", project, string(provider)+".lock")
	if !filepath.IsLocal(relative) {
		return nil, naeoserrors.New(naeoserrors.ErrValidation, "cloud operation lock path must be local")
	}
	lockPath := filepath.Join(root, relative)
	rel, err := filepath.Rel(root, lockPath)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, naeoserrors.New(naeoserrors.ErrValidation, "cloud operation lock path escapes state root")
	}

	// #nosec G703 -- path components are validated and containment-checked above.
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		return nil, naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to create cloud operation lock directory", err)
	}
	// #nosec G703 -- lockPath is derived only from validated local components beneath root.
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to open cloud operation lock", err)
	}

	locked, err := tryLockOperationFile(file)
	if err != nil {
		_ = file.Close()
		return nil, naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to acquire cloud operation lock", err)
	}
	if !locked {
		_ = file.Close()
		return nil, naeoserrors.New(naeoserrors.ErrConflict, "another cloud operation is already in progress")
	}

	release := func() error {
		unlockErr := unlockOperationFile(file)
		closeErr := file.Close()
		if unlockErr != nil {
			return errors.Join(unlockErr, closeErr)
		}
		return closeErr
	}
	return release, nil
}

// CheckDestroyPending rejects normal operations while a previous destroy is unresolved.
func (s *StateManager) CheckDestroyPending(project string, provider CloudProvider) error {
	_, path, err := s.destroyPaths(project, provider)
	if err != nil {
		return err
	}
	_, err = os.Stat(path)
	if err == nil {
		return naeoserrors.New(naeoserrors.ErrConflict, "destroy outcome is unresolved; explicit operator reconciliation is required")
	}
	if !os.IsNotExist(err) {
		return naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to inspect destroy quarantine", err)
	}
	return nil
}

// BeginDestroy atomically creates a durable quarantine before any destroy command.
// The marker is intentionally not cleared by retries. CompleteDestroy removes it
// only after provider success and deployment-state cleanup.
func (s *StateManager) BeginDestroy(project string, provider CloudProvider) error {
	dir, path, err := s.destroyPaths(project, provider)
	if err != nil {
		return err
	}

	// #nosec G703 -- project/provider are validated as local single path components;
	// destroyPaths also checks filepath.IsLocal and verifies containment beneath baseDir.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to create destroy quarantine directory", err)
	}

	// #nosec G703 -- path is returned only by destroyPaths after local-path and
	// base-directory containment validation; O_EXCL prevents replacement of an existing marker.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return naeoserrors.New(naeoserrors.ErrConflict, "destroy outcome is unresolved; explicit operator reconciliation is required")
		}
		return naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to create destroy quarantine", err)
	}

	_, writeErr := file.WriteString(time.Now().UTC().Format(time.RFC3339Nano) + "\n")
	syncErr := file.Sync()
	closeErr := file.Close()
	if writeErr != nil {
		return naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to write destroy quarantine", writeErr)
	}
	if syncErr != nil {
		return naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to sync destroy quarantine", syncErr)
	}
	if closeErr != nil {
		return naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to close destroy quarantine", closeErr)
	}
	return nil
}

// CompleteDestroy removes the durable quarantine only after provider success and
// deployment-state cleanup. If the marker unexpectedly disappeared, recreate it
// and fail closed rather than allowing a later operation to proceed.
func (s *StateManager) CompleteDestroy(project string, provider CloudProvider) error {
	_, path, err := s.destroyPaths(project, provider)
	if err != nil {
		return err
	}
	// #nosec G703 -- path is returned by destroyPaths after local-path and containment validation.
	if err := os.Remove(path); err != nil {
		if os.IsNotExist(err) {
			if beginErr := s.BeginDestroy(project, provider); beginErr != nil {
				return errors.Join(
					naeoserrors.Wrap(naeoserrors.ErrCloud, "destroy quarantine disappeared during completion", err),
					beginErr,
				)
			}
			return naeoserrors.New(naeoserrors.ErrConflict, "destroy quarantine was missing and has been recreated; operator reconciliation is required")
		}
		return naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to clear destroy quarantine after successful cleanup", err)
	}
	return nil
}

// Save persists a deployment record to disk.
func (s *StateManager) Save(record *DeploymentRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if record.Project == "" {
		return naeoserrors.New(naeoserrors.ErrValidation, "project name is required")
	}
	if record.Provider == "" {
		return naeoserrors.New(naeoserrors.ErrValidation, "provider is required")
	}

	if err := securityext.ValidatePluginName(record.Project); err != nil {
		return naeoserrors.Wrap(naeoserrors.ErrValidation, "invalid project name", err)
	}
	if err := securityext.ValidatePluginName(string(record.Provider)); err != nil {
		return naeoserrors.Wrap(naeoserrors.ErrValidation, "invalid provider name", err)
	}

	if record.Timestamp.IsZero() {
		record.Timestamp = time.Now()
	}

	dir := filepath.Dir(s.deploymentPath(record.Project, string(record.Provider)))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to create state directory", err)
	}

	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to marshal deployment record", err)
	}

	path := s.deploymentPath(record.Project, string(record.Provider))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to write deployment record", err)
	}
	return nil
}

// Load retrieves a deployment record by project and provider.
func (s *StateManager) Load(project string, provider CloudProvider) (*DeploymentRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := securityext.ValidatePluginName(project); err != nil {
		return nil, naeoserrors.Wrap(naeoserrors.ErrValidation, "invalid project name", err)
	}
	if err := securityext.ValidatePluginName(string(provider)); err != nil {
		return nil, naeoserrors.Wrap(naeoserrors.ErrValidation, "invalid provider name", err)
	}

	path := s.deploymentPath(project, string(provider))
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, naeoserrors.Wrap(naeoserrors.ErrNotFound, fmt.Sprintf("deployment not found: %s/%s", project, provider), err)
		}
		return nil, naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to read deployment record", err)
	}

	var record DeploymentRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to parse deployment record", err)
	}
	return &record, nil
}

// List returns all deployment records sorted by timestamp descending.
func (s *StateManager) List() ([]DeploymentRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var records []DeploymentRecord

	projects, err := os.ReadDir(s.baseDir)
	if err != nil {
		if os.IsNotExist(err) {
			return records, nil
		}
		return nil, naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to read state directory", err)
	}

	for _, projectDir := range projects {
		if !projectDir.IsDir() {
			continue
		}
		providers, err := os.ReadDir(filepath.Join(s.baseDir, projectDir.Name()))
		if err != nil {
			continue
		}
		for _, providerDir := range providers {
			if !providerDir.IsDir() {
				continue
			}
			recordPath := filepath.Join(s.baseDir, projectDir.Name(), providerDir.Name(), "deployment.json")
			data, err := os.ReadFile(recordPath)
			if err != nil {
				continue
			}
			var record DeploymentRecord
			if err := json.Unmarshal(data, &record); err != nil {
				continue
			}
			records = append(records, record)
		}
	}

	sort.Slice(records, func(i, j int) bool {
		return records[i].Timestamp.After(records[j].Timestamp)
	})

	return records, nil
}

// Delete removes a deployment record from disk.
func (s *StateManager) Delete(project string, provider CloudProvider) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := securityext.ValidatePluginName(project); err != nil {
		return naeoserrors.Wrap(naeoserrors.ErrValidation, "invalid project name", err)
	}
	if err := securityext.ValidatePluginName(string(provider)); err != nil {
		return naeoserrors.Wrap(naeoserrors.ErrValidation, "invalid provider name", err)
	}

	dir := filepath.Join(s.baseDir, project, string(provider))
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return naeoserrors.Wrap(naeoserrors.ErrNotFound, fmt.Sprintf("deployment not found: %s/%s", project, provider), err)
	}
	if err := os.RemoveAll(dir); err != nil {
		return naeoserrors.Wrap(naeoserrors.ErrCloud, "failed to delete deployment state", err)
	}

	parent := filepath.Join(s.baseDir, project)
	entries, _ := os.ReadDir(parent)
	if len(entries) == 0 {
		os.Remove(parent)
	}

	return nil
}
