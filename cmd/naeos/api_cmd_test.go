// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

func TestAPIListenAddrBindsLoopback(t *testing.T) {
	tests := []struct {
		name string
		port string
		want string
	}{
		{name: "default port", port: "8080", want: "127.0.0.1:8080"},
		{name: "custom port", port: "9090", want: "127.0.0.1:9090"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := apiListenAddr(tt.port); got != tt.want {
				t.Fatalf("apiListenAddr(%q) = %q, want %q", tt.port, got, tt.want)
			}
		})
	}
}
