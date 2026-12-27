// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"strings"
	"sync"
	"testing"
)

func TestControlPlaneIDIsUniqueUnderConcurrency(t *testing.T) {
	const workers = 64
	const idsPerWorker = 64
	ids := make(chan string, workers*idsPerWorker)
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < idsPerWorker; i++ {
				ids <- controlPlaneID("TEST")
			}
		}()
	}
	wg.Wait()
	close(ids)

	seen := make(map[string]struct{}, workers*idsPerWorker)
	for id := range ids {
		if !strings.HasPrefix(id, "TEST-") {
			t.Fatalf("generated ID %q does not preserve prefix", id)
		}
		if _, exists := seen[id]; exists {
			t.Fatalf("duplicate control-plane ID generated: %s", id)
		}
		seen[id] = struct{}{}
	}
	if got, want := len(seen), workers*idsPerWorker; got != want {
		t.Fatalf("generated %d unique IDs, want %d", got, want)
	}
}
