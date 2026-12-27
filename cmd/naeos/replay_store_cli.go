// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/NAEOS-foundation/naeos/internal/database"
	"github.com/NAEOS-foundation/naeos/internal/runtime/gateway"
)

// loadCLIReplayStore uses a local durable SQLite store by default. A named
// database connection may be supplied when the operator has explicitly
// configured a shared durable store for multi-replica protection.
func loadCLIReplayStore(name string) (gateway.InvocationStore, func(), error) {
	if name != "" {
		return loadReplayStore(name)
	}

	configDir, err := os.UserConfigDir()
	if err != nil {
		return nil, nil, fmt.Errorf("resolve user config directory for replay protection: %w", err)
	}
	dir := filepath.Join(configDir, "naeos")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, fmt.Errorf("create NAEOS replay directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, nil, fmt.Errorf("secure NAEOS replay directory: %w", err)
	}

	path := filepath.Join(dir, "runtime-replay.db")
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return nil, nil, fmt.Errorf("refusing symlinked replay database path")
	} else if err != nil && !os.IsNotExist(err) {
		return nil, nil, fmt.Errorf("inspect replay database path: %w", err)
	}

	db := database.New("sqlite")
	if db == nil {
		return nil, nil, fmt.Errorf("local SQLite replay protection is unavailable in this build")
	}
	if err := db.Connect(&database.Config{Database: path, MaxOpenConns: 1, MaxIdleConns: 1}); err != nil {
		return nil, nil, fmt.Errorf("open local durable replay database: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = db.Close()
		return nil, nil, fmt.Errorf("secure local replay database: %w", err)
	}
	return gateway.NewDatabaseInvocationStore(db), func() { _ = db.Close() }, nil
}
