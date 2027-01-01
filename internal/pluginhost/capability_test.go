// Copyright 2024-2026 NAEOS Foundation
// SPDX-License-Identifier: Apache-2.0

package pluginhost

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCapabilityBoundaryFailsClosed(t *testing.T) {
	b, err := NewCapabilityBoundary(map[string][]string{
		"reporter": {"fs.read"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Authorize("reporter", "read", []string{"fs.read"}); err != nil {
		t.Fatalf("expected granted capability: %v", err)
	}
	err = b.Authorize("reporter", "write", []string{"fs.write"})
	if err == nil || !strings.Contains(err.Error(), "ungranted") {
		t.Fatalf("expected ungranted capability denial, got %v", err)
	}
}

func TestCapabilityBoundaryRejectsWildcards(t *testing.T) {
	if _, err := NewCapabilityBoundary(map[string][]string{"p": {"fs.*"}}); err == nil {
		t.Fatal("expected wildcard capability to be rejected")
	}
}

func TestManagerDeniesPrivilegedPluginActionWithoutGrant(t *testing.T) {
	m := NewManager(t.TempDir())
	p := newStubPlugin("privileged")
	if err := m.Register(p); err != nil {
		t.Fatal(err)
	}
	m.config.Plugins = []PluginInfo{{
		Name:    "privileged",
		Enabled: true,
		ActionCapabilities: map[string][]string{
			"read-secret": {"secret.read"},
		},
	}}
	if _, err := m.Execute(context.Background(), "privileged", "read-secret", nil); err == nil {
		t.Fatal("expected privileged action to be denied without a grant")
	}
}

func TestManagerAllowsPrivilegedPluginActionWithExplicitGrant(t *testing.T) {
	m := NewManager(t.TempDir())
	p := newStubPlugin("privileged")
	if err := m.Register(p); err != nil {
		t.Fatal(err)
	}
	m.config.Plugins = []PluginInfo{{
		Name:    "privileged",
		Enabled: true,
		ActionCapabilities: map[string][]string{
			"read-secret": {"secret.read"},
		},
	}}
	b, err := NewCapabilityBoundary(map[string][]string{
		"privileged": {"secret.read"},
	})
	if err != nil {
		t.Fatal(err)
	}
	m.SetCapabilityBoundary(b)
	if _, err := m.Execute(context.Background(), "privileged", "read-secret", nil); err != nil {
		t.Fatalf("expected explicitly granted action to execute: %v", err)
	}
}

func TestManagerDeniesUndeclaredActionBeforeLazyLoad(t *testing.T) {
	m := NewManager(t.TempDir())
	m.config.Plugins = []PluginInfo{{
		Name:    "untrusted",
		Enabled: true,
		Path:    "missing-plugin.so",
	}}
	_, err := m.Execute(context.Background(), "untrusted", "run", nil)
	if err == nil || !strings.Contains(err.Error(), "not declared by host policy") {
		t.Fatalf("expected undeclared action to be denied before loading, got %v", err)
	}
	if _, loaded := m.Get("untrusted"); loaded {
		t.Fatal("undeclared action must not load or initialize plugin code")
	}
}

func TestManagerAllowsExplicitlyDeclaredCapabilityFreeAction(t *testing.T) {
	m := NewManager(t.TempDir())
	p := newStubPlugin("capability-free")
	if err := m.Register(p); err != nil {
		t.Fatal(err)
	}
	m.config.Plugins = []PluginInfo{{
		Name:    "capability-free",
		Enabled: true,
		ActionCapabilities: map[string][]string{
			"ping": {},
		},
	}}
	if _, err := m.Execute(context.Background(), "capability-free", "ping", nil); err != nil {
		t.Fatalf("explicitly declared capability-free action should execute: %v", err)
	}
}

func TestManagerDisablesNativePluginInstallByDefault(t *testing.T) {
	m := NewManager(t.TempDir())
	_, err := m.Install("untrusted.so")
	if err == nil || !strings.Contains(err.Error(), "execute in-process") {
		t.Fatalf("expected native plugin install to be denied by default, got %v", err)
	}
}

func TestManagerDisablesNativePluginLoadingByDefault(t *testing.T) {
	m := NewManager(t.TempDir())
	m.config.Plugins = []PluginInfo{{
		Name:    "native",
		Enabled: true,
		Path:    "untrusted.so",
	}}
	err := m.LoadAll(&PluginContext{})
	if err == nil || !strings.Contains(err.Error(), "native plugin loading is disabled") {
		t.Fatalf("expected native plugin loading to be denied by default, got %v", err)
	}
	if _, loaded := m.Get("native"); loaded {
		t.Fatal("native plugin must not load when host opt-in is absent")
	}
}

func TestManagerLazyLoadNativePluginWithExplicitOptInDoesNotDeadlock(t *testing.T) {
	m := NewManager(t.TempDir())
	m.config.AllowNativePlugins = true
	m.config.Plugins = []PluginInfo{{
		Name:    "trusted-native",
		Enabled: true,
		Path:    "missing-native-plugin.so",
	}}
	err := m.lazyLoad("trusted-native", &PluginContext{})
	if err == nil {
		t.Fatal("expected missing native plugin load to fail")
	}
	if strings.Contains(err.Error(), "native plugin loading is disabled") {
		t.Fatalf("explicit native opt-in should pass the host gate before file loading: %v", err)
	}
}

func TestSetAllowNativePluginsForInvocationDoesNotPersist(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.SetAllowNativePluginsForInvocation(true)
	if !m.allowNativePluginsForInvocation {
		t.Fatal("native plugin opt-in should apply to the current manager")
	}
	if m.config.AllowNativePlugins {
		t.Fatal("invocation-scoped opt-in must not change persisted configuration")
	}
	if err := m.SaveConfig(); err != nil {
		t.Fatalf("save plugin config: %v", err)
	}

	reloaded := NewManager(dir)
	if err := reloaded.LoadConfig(); err != nil {
		t.Fatalf("reload plugin config: %v", err)
	}
	if reloaded.config.AllowNativePlugins {
		t.Fatal("invocation-scoped opt-in must not survive manager restart")
	}
}

func TestManagerValidatesNativePluginPathBeforeOpen(t *testing.T) {
	root := t.TempDir()
	allowedDir := filepath.Join(root, "allowed")
	outsideDir := filepath.Join(root, "outside")
	m := NewManager(filepath.Join(root, "plugins"))
	m.sandbox = NewSandbox(SandboxConfig{AllowedDirs: []string{allowedDir}})
	m.SetAllowNativePluginsForInvocation(true)

	_, err := m.Install(filepath.Join(outsideDir, "untrusted.so"))
	if err == nil || !strings.Contains(err.Error(), "outside allowed directories") {
		t.Fatalf("expected native plugin path to be rejected before open, got %v", err)
	}
}

func TestInvocationNativeOptInLoadsOnlyRequestedPlugin(t *testing.T) {
	m := NewManager(t.TempDir())
	m.config.Lazy = false
	m.config.Plugins = []PluginInfo{
		{
			Name:               "target-native",
			Enabled:            true,
			Path:               "missing-target.so",
			ActionCapabilities: map[string][]string{"run": {}},
		},
		{
			Name:               "unrelated-native",
			Enabled:            true,
			Path:               "missing-unrelated.so",
			ActionCapabilities: map[string][]string{"run": {}},
		},
	}
	m.SetAllowNativePluginsForInvocation(true)

	_, err := m.Execute(context.Background(), "target-native", "run", nil)
	if err == nil {
		t.Fatal("expected missing target native plugin to fail loading")
	}
	if strings.Contains(err.Error(), "unrelated-native") {
		t.Fatalf("invocation-scoped opt-in must not load unrelated native plugins: %v", err)
	}
	if _, loaded := m.Get("unrelated-native"); loaded {
		t.Fatal("unrelated native plugin must remain unloaded")
	}
}

func TestInstallWASMPreservesHostPluginPolicy(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)
	m.config.Plugins = []PluginInfo{{
		Name:    "host-managed",
		Enabled: false,
		ActionCapabilities: map[string][]string{
			"health": {"plugin.health"},
			"read":   {"fs.read", "metadata.read"},
		},
	}}
	info, err := m.installWASM(filepath.Join(dir, "host-managed.wasm"))
	if err != nil {
		t.Fatalf("reinstall WASM plugin: %v", err)
	}
	if info.Enabled {
		t.Fatal("reinstall must not re-enable a plugin disabled by host policy")
	}
	if len(info.ActionCapabilities) != 2 || len(info.ActionCapabilities["health"]) != 1 ||
		info.ActionCapabilities["health"][0] != "plugin.health" ||
		len(info.ActionCapabilities["read"]) != 2 {
		t.Fatalf("host action declarations were not preserved: %#v", info.ActionCapabilities)
	}
	reloaded := NewManager(dir)
	if err := reloaded.LoadConfig(); err != nil {
		t.Fatalf("reload saved config: %v", err)
	}
	persisted, ok := reloaded.GetInfo("host-managed")
	if !ok || persisted.Enabled || len(persisted.ActionCapabilities) != 2 {
		t.Fatalf("persisted host policy was not preserved: %#v, found=%v", persisted, ok)
	}
}

func TestInstallWASMNewPluginDefaultsEnabledWithoutActionGrants(t *testing.T) {
	m := NewManager(t.TempDir())
	info, err := m.installWASM(filepath.Join(t.TempDir(), "new-plugin.wasm"))
	if err != nil {
		t.Fatalf("install new WASM plugin: %v", err)
	}
	if !info.Enabled {
		t.Fatal("new plugin should retain the existing enabled-by-default behavior")
	}
	if len(info.ActionCapabilities) != 0 {
		t.Fatalf("new install must not receive implicit action declarations: %#v", info.ActionCapabilities)
	}
}

func TestPluginHealthActionRequiresExplicitHostDeclaration(t *testing.T) {
	m := NewManager(t.TempDir())
	p := newStubPlugin("health-checked")
	if err := m.Register(p); err != nil {
		t.Fatal(err)
	}
	_, err := m.Execute(context.Background(), "health-checked", "health", nil)
	if err == nil || !strings.Contains(err.Error(), "not declared by host policy") {
		t.Fatalf("undeclared health action must be denied, got %v", err)
	}
	if p.executed {
		t.Fatal("undeclared health action must not execute plugin code")
	}

	m.info["health-checked"].ActionCapabilities = map[string][]string{"health": {}}
	if _, err := m.Execute(context.Background(), "health-checked", "health", nil); err != nil {
		t.Fatalf("explicitly declared capability-free health action should execute: %v", err)
	}
	if !p.executed {
		t.Fatal("explicitly declared health action was not executed")
	}
}

func TestSetCapabilityBoundaryWaitsForInFlightExecution(t *testing.T) {
	m := NewManager(t.TempDir())
	p := &blockingPlugin{
		BasePlugin: BasePlugin{NameVal: "boundary-blocker", VersionVal: "1.0.0"},
		started:    make(chan struct{}),
		release:    make(chan struct{}),
	}
	if err := m.Register(p); err != nil {
		t.Fatal(err)
	}
	m.config.Plugins = []PluginInfo{{
		Name: "boundary-blocker", Enabled: true,
		ActionCapabilities: map[string][]string{"run": {}},
	}}

	execDone := make(chan error, 1)
	go func() {
		_, err := m.Execute(context.Background(), "boundary-blocker", "run", nil)
		execDone <- err
	}()
	select {
	case <-p.started:
	case <-time.After(2 * time.Second):
		t.Fatal("plugin execution did not start")
	}

	boundaryDone := make(chan struct{})
	go func() {
		m.SetCapabilityBoundary(nil)
		close(boundaryDone)
	}()
	select {
	case <-boundaryDone:
		t.Fatal("capability boundary replacement must wait for in-flight execution")
	case <-time.After(50 * time.Millisecond):
	}

	close(p.release)
	select {
	case err := <-execDone:
		if err != nil {
			t.Fatalf("plugin execution failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("plugin execution did not finish")
	}
	select {
	case <-boundaryDone:
	case <-time.After(2 * time.Second):
		t.Fatal("capability boundary replacement did not finish")
	}
}

func TestLoadConfigWaitsForInFlightExecutionAndReplacesAtomically(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)
	p := &blockingPlugin{
		BasePlugin: BasePlugin{NameVal: "config-blocker", VersionVal: "1.0.0"},
		started:    make(chan struct{}),
		release:    make(chan struct{}),
	}
	if err := m.Register(p); err != nil {
		t.Fatal(err)
	}
	config := PluginConfig{
		Plugins: []PluginInfo{{
			Name: "config-blocker", Enabled: true,
			ActionCapabilities: map[string][]string{"run": {}},
		}},
		Sandbox: SandboxConfig{MaxCalls: 77},
	}
	data, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(m.configPath(), data, 0o600); err != nil {
		t.Fatal(err)
	}
	m.config = config

	execDone := make(chan error, 1)
	go func() {
		_, err := m.Execute(context.Background(), "config-blocker", "run", nil)
		execDone <- err
	}()
	select {
	case <-p.started:
	case <-time.After(2 * time.Second):
		t.Fatal("plugin execution did not start")
	}

	loadDone := make(chan error, 1)
	go func() { loadDone <- m.LoadConfig() }()
	select {
	case err := <-loadDone:
		t.Fatalf("LoadConfig must wait for in-flight execution, returned early: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(p.release)
	select {
	case err := <-execDone:
		if err != nil {
			t.Fatalf("plugin execution failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("plugin execution did not finish")
	}
	select {
	case err := <-loadDone:
		if err != nil {
			t.Fatalf("LoadConfig failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("LoadConfig did not finish")
	}
	if m.sandbox.config.MaxCalls != 77 {
		t.Fatalf("sandbox configuration was not atomically replaced: got %d", m.sandbox.config.MaxCalls)
	}
	if m.capabilityBoundary == nil {
		t.Fatal("loaded configuration must publish a non-nil capability boundary")
	}
}
