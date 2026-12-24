// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/NAEOS-foundation/naeos/internal/dashboard"
	ws "github.com/NAEOS-foundation/naeos/internal/websocket"
)

func TestDashboardHelp(t *testing.T) {
	root := NewRootCommand()
	output, err := executeCommand(root, "dashboard", "--help")
	if err != nil {
		t.Fatalf("dashboard help failed: %v", err)
	}
	if !strings.Contains(output, "Start the read-only NAEOS web dashboard") {
		t.Fatalf("expected dashboard help text, got %q", output)
	}
	if !strings.Contains(output, "--port") {
		t.Fatalf("expected --port flag in help, got %q", output)
	}
}

func TestDashboardPortConflict(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	root := NewRootCommand()
	_, err = executeCommand(root, "dashboard", "--port", fmt.Sprintf("127.0.0.1:%d", port))
	if err == nil {
		t.Fatal("expected dashboard to fail when the port is already in use")
	}
}

func TestDashboardListenAddrDefaultsToLoopback(t *testing.T) {
	got, err := dashboardListenAddr("3000")
	if err != nil {
		t.Fatalf("dashboardListenAddr: %v", err)
	}
	if want := "127.0.0.1:3000"; got != want {
		t.Fatalf("dashboard listener = %q, want %q", got, want)
	}
}

func TestDashboardListenAddrRejectsNonLoopback(t *testing.T) {
	for _, value := range []string{"0.0.0.0:3000", "192.0.2.10:3000", ":3000"} {
		if _, err := dashboardListenAddr(value); err == nil {
			t.Errorf("dashboardListenAddr(%q) unexpectedly succeeded", value)
		}
	}
}

func TestDashboardHandlerDoesNotExposeMutationAPI(t *testing.T) {
	dash, err := dashboard.New()
	if err != nil {
		t.Fatalf("create dashboard: %v", err)
	}
	handler := newDashboardHTTPHandler(
		dash,
		dashboard.NewActivityLog(10),
		dashboard.NewComponentHealth(),
		ws.NewServer(),
	)

	for _, path := range []string{
		"/api/v1/cloud/deploy",
		"/api/v1/cloud/destroy",
		"/api/v1/plugins/execute",
	} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("POST %s status = %d, want %d", path, rec.Code, http.StatusNotFound)
		}
	}
}

func TestDashboardReadOnlyAPIRejectsMutationMethods(t *testing.T) {
	dash, err := dashboard.New()
	if err != nil {
		t.Fatalf("create dashboard: %v", err)
	}
	handler := newDashboardHTTPHandler(
		dash,
		dashboard.NewActivityLog(10),
		dashboard.NewComponentHealth(),
		ws.NewServer(),
	)
	req := httptest.NewRequest(http.MethodPost, "/api/stats", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/stats status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}
