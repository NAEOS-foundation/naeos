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
