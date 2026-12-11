// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"flag"
	"testing"
)

func TestDefaultListenAddressIsLoopback(t *testing.T) {
	addrFlag := flag.Lookup("addr")
	if addrFlag == nil {
		t.Fatal("addr flag is not registered")
	}
	if got, want := addrFlag.DefValue, "127.0.0.1:9090"; got != want {
		t.Fatalf("default listen address = %q, want %q", got, want)
	}
}

func TestDemoURLs(t *testing.T) {
	tests := []struct {
		name          string
		listenAddr    string
		wantDashboard string
		wantAPI       string
		wantWebSocket string
		wantErr       bool
	}{
		{
			name:          "loopback IPv4",
			listenAddr:    "127.0.0.1:9090",
			wantDashboard: "http://127.0.0.1:9090/",
			wantAPI:       "http://127.0.0.1:9090/api/",
			wantWebSocket: "ws://127.0.0.1:9090/ws",
		},
		{
			name:          "localhost hostname",
			listenAddr:    "localhost:9090",
			wantDashboard: "http://localhost:9090/",
			wantAPI:       "http://localhost:9090/api/",
			wantWebSocket: "ws://localhost:9090/ws",
		},
		{
			name:          "wildcard IPv4",
			listenAddr:    "0.0.0.0:9090",
			wantDashboard: "http://localhost:9090/",
			wantAPI:       "http://localhost:9090/api/",
			wantWebSocket: "ws://localhost:9090/ws",
		},
		{
			name:          "wildcard IPv6",
			listenAddr:    "[::]:9090",
			wantDashboard: "http://localhost:9090/",
			wantAPI:       "http://localhost:9090/api/",
			wantWebSocket: "ws://localhost:9090/ws",
		},
		{
			name:          "IPv6 loopback",
			listenAddr:    "[::1]:9090",
			wantDashboard: "http://[::1]:9090/",
			wantAPI:       "http://[::1]:9090/api/",
			wantWebSocket: "ws://[::1]:9090/ws",
		},
		{
			name:       "empty port",
			listenAddr: "localhost:",
			wantErr:    true,
		},
		{
			name:       "malformed address",
			listenAddr: "bad-address",
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dashboardURL, apiURL, websocketURL, err := demoURLs(tt.listenAddr)
			if (err != nil) != tt.wantErr {
				t.Fatalf("demoURLs(%q) error = %v, wantErr %v", tt.listenAddr, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if dashboardURL != tt.wantDashboard {
				t.Errorf("dashboard URL = %q, want %q", dashboardURL, tt.wantDashboard)
			}
			if apiURL != tt.wantAPI {
				t.Errorf("API URL = %q, want %q", apiURL, tt.wantAPI)
			}
			if websocketURL != tt.wantWebSocket {
				t.Errorf("WebSocket URL = %q, want %q", websocketURL, tt.wantWebSocket)
			}
		})
	}
}
