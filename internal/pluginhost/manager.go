// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package pluginhost

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	goplugin "plugin"
	"sort"
	"strings"
	"sync"
	"time"

	naeoserr "github.com/NAEOS-foundation/naeos/internal/errors"
	"github.com/NAEOS-foundation/naeos/internal/pluginsdk/wasm"
)

// Manager is the unified plugin manager that handles loading, lifecycle,
// sandboxing, and execution of plugins.
type Manager struct {
	pluginDir                       string
	plugins                         map[string]Plugin
	info                            map[string]*PluginInfo
	config                          PluginConfig
	sandbox                         *Sandbox
	events                          *EventBus
	capabilityBoundary              *CapabilityBoundary
	allowNativePluginsForInvocation bool
	executionLocks                  map[string]*sync.RWMutex
	policyGate                      sync.RWMutex
	mu                              sync.RWMutex
}

// PluginConfig is the persisted plugin configuration.
type PluginConfig struct {
	Plugins            []PluginInfo        `json:"plugins"`
	Sandbox            SandboxConfig       `json:"sandbox,omitempty"`
	CapabilityGrants   map[string][]string `json:"capability_grants,omitempty"`
	AllowNativePlugins bool                `json:"allow_native_plugins,omitempty"`
	Lazy               bool                `json:"lazy,omitempty"`
}

// NewManager creates a new PluginManager for the given directory.
func NewManager(pluginDir string) *Manager {
	return &Manager{
		pluginDir:          pluginDir,
		plugins:            make(map[string]Plugin),
		info:               make(map[string]*PluginInfo),
		config:             PluginConfig{Lazy: true},
		sandbox:            NewSandbox(SandboxConfig{}),
		events:             NewEventBus(),
		capabilityBoundary: mustCapabilityBoundary(nil),
		executionLocks:     make(map[string]*sync.RWMutex),
	}
}

func mustCapabilityBoundary(grants map[string][]string) *CapabilityBoundary {
	boundary, err := NewCapabilityBoundary(grants)
	if err != nil {
		panic(err)
	}
	return boundary
}

func (m *Manager) configPath() string {
	return filepath.Join(m.pluginDir, "plugins.json")
}

// executionLock returns the per-plugin execution gate. The map is protected by
// m.mu; the returned lock remains stable for the manager's lifetime.
func (m *Manager) executionLock(name string) *sync.RWMutex {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.executionLocks == nil {
		m.executionLocks = make(map[string]*sync.RWMutex)
	}
	gate := m.executionLocks[name]
	if gate == nil {
		gate = &sync.RWMutex{}
		m.executionLocks[name] = gate
	}
	return gate
}

// lockPluginGates acquires exclusive execution gates in a stable order. Callers
// must not hold m.mu while acquiring these gates. The returned function releases
// gates in reverse order.
func (m *Manager) lockPluginGates(names []string) func() {
	unique := make(map[string]struct{}, len(names))
	ordered := make([]string, 0, len(names))
	for _, name := range names {
		if name == "" {
			continue
		}
		if _, exists := unique[name]; exists {
			continue
		}
		unique[name] = struct{}{}
		ordered = append(ordered, name)
	}
	sort.Strings(ordered)

	gates := make([]*sync.RWMutex, 0, len(ordered))
	for _, name := range ordered {
		gate := m.executionLock(name)
		gate.Lock()
		gates = append(gates, gate)
	}
	return func() {
		for i := len(gates) - 1; i >= 0; i-- {
			gates[i].Unlock()
		}
	}
}

func (m *Manager) configuredPluginNames(extra []PluginInfo) []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	names := make([]string, 0, len(m.config.Plugins)+len(m.plugins)+len(m.info)+len(extra))
	for _, info := range m.config.Plugins {
		names = append(names, info.Name)
	}
	for name := range m.plugins {
		names = append(names, name)
	}
	for name := range m.info {
		names = append(names, name)
	}
	for _, info := range extra {
		names = append(names, info.Name)
	}
	return names
}

// LoadConfig parses a complete replacement before publishing it. Exclusive
// plugin gates prevent configuration, sandbox, or authorization replacement
// while any affected plugin is initializing or executing.
func (m *Manager) LoadConfig() error {
	config := PluginConfig{}
	data, err := os.ReadFile(m.configPath())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil {
		if err := json.Unmarshal(data, &config); err != nil {
			return err
		}
	}
	boundary, err := NewCapabilityBoundary(config.CapabilityGrants)
	if err != nil {
		return naeoserr.Wrapf(err, naeoserr.ErrValidation, "invalid plugin capability grants")
	}
	sandbox := NewSandbox(config.Sandbox)

	m.policyGate.Lock()
	defer m.policyGate.Unlock()
	unlock := m.lockPluginGates(m.configuredPluginNames(config.Plugins))
	defer unlock()
	m.mu.Lock()
	m.config = config
	m.sandbox = sandbox
	m.capabilityBoundary = boundary
	m.mu.Unlock()
	return nil
}

// SaveConfig writes a consistent snapshot of the plugin configuration to disk.
func (m *Manager) SaveConfig() error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.saveConfigLocked()
}

// saveConfigLocked writes the configuration while the caller holds m.mu.
func (m *Manager) saveConfigLocked() error {
	data, err := json.MarshalIndent(m.config, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(m.pluginDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(m.configPath(), data, 0o600)
}

func isNativePluginPath(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".so")
}

func (m *Manager) SetAllowNativePlugins(allow bool) error {
	m.policyGate.Lock()
	defer m.policyGate.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.config.AllowNativePlugins = allow
	return m.saveConfigLocked()
}

// SetAllowNativePluginsForInvocation enables or disables native plugin loading
// only for the lifetime of this Manager. It deliberately does not persist the
// trust decision to plugins.json.
func (m *Manager) SetAllowNativePluginsForInvocation(allow bool) {
	m.policyGate.Lock()
	defer m.policyGate.Unlock()
	m.mu.Lock()
	m.allowNativePluginsForInvocation = allow
	m.mu.Unlock()
}

// EventBus returns the plugin event bus for subscribing to pipeline events.
func (m *Manager) EventBus() *EventBus {
	return m.events
}

// List returns metadata for all configured plugins.
func (m *Manager) List() []PluginInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.config.Plugins
}

// Get returns a loaded plugin by name.
func (m *Manager) Get(name string) (Plugin, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.plugins[name]
	return p, ok
}

// GetInfo returns plugin info by name.
func (m *Manager) GetInfo(name string) (*PluginInfo, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := range m.config.Plugins {
		if m.config.Plugins[i].Name == name {
			info := m.config.Plugins[i]
			return &info, true
		}
	}
	if info, ok := m.info[name]; ok && info != nil {
		copy := *info
		return &copy, true
	}
	return nil, false
}

// preserveHostPluginPolicy carries host-owned authorization and enablement
// decisions across plugin metadata refreshes. Package metadata must never
// overwrite the host's enablement or action declarations.
func preserveHostPluginPolicy(existing *PluginInfo, refreshed *PluginInfo) {
	if existing == nil || refreshed == nil {
		return
	}
	refreshed.Enabled = existing.Enabled
	if existing.ActionCapabilities == nil {
		refreshed.ActionCapabilities = nil
		return
	}
	refreshed.ActionCapabilities = make(map[string][]string, len(existing.ActionCapabilities))
	for action, capabilities := range existing.ActionCapabilities {
		refreshed.ActionCapabilities[action] = append([]string(nil), capabilities...)
	}
}

// Install registers a plugin from a .so or .wasm file path.
// Native plugins export the PluginName, PluginVersion, PluginDescription,
// and PluginAuthor symbols; WASM plugins are named after their file.
func (m *Manager) Install(path string) (*PluginInfo, error) {
	if wasm.IsWASMPath(path) {
		return m.installWASM(path)
	}
	m.policyGate.RLock()
	defer m.policyGate.RUnlock()
	m.mu.RLock()
	allowNative := m.config.AllowNativePlugins || m.allowNativePluginsForInvocation
	m.mu.RUnlock()
	if isNativePluginPath(path) && !allowNative {
		return nil, naeoserr.New(naeoserr.ErrPermDenied, "native plugins execute in-process and require explicit allow_native_plugins host configuration")
	}
	m.mu.RLock()
	sandbox := m.sandbox
	m.mu.RUnlock()
	if sandbox == nil {
		return nil, naeoserr.New(naeoserr.ErrPermDenied, "plugin sandbox is not configured")
	}
	if err := sandbox.ValidatePath(path); err != nil {
		return nil, naeoserr.Wrapf(err, naeoserr.ErrPlugin, "sandbox validation failed for native plugin %q", path)
	}

	goPlugin, err := goplugin.Open(path)
	if err != nil {
		return nil, naeoserr.Wrapf(err, naeoserr.ErrPlugin, "open plugin %s", path)
	}

	symName, err := goPlugin.Lookup("PluginName")
	if err != nil {
		return nil, naeoserr.Wrapf(err, naeoserr.ErrPlugin, "plugin %s does not export PluginName", path)
	}
	namePtr, ok := symName.(**string)
	if !ok {
		return nil, naeoserr.New(naeoserr.ErrPlugin, fmt.Sprintf("plugin %q: exported PluginName must be a *string; rebuild the plugin with the correct type", path))
	}
	name := **namePtr

	version := "0.0.0"
	if symVersion, err := goPlugin.Lookup("PluginVersion"); err == nil {
		if vPtr, ok := symVersion.(**string); ok {
			version = **vPtr
		}
	}

	description := ""
	if symDesc, err := goPlugin.Lookup("PluginDescription"); err == nil {
		if dPtr, ok := symDesc.(**string); ok {
			description = **dPtr
		}
	}

	author := ""
	if symAuthor, err := goPlugin.Lookup("PluginAuthor"); err == nil {
		if aPtr, ok := symAuthor.(**string); ok {
			author = **aPtr
		}
	}

	pInfo := PluginInfo{
		Name:        name,
		Version:     version,
		Description: description,
		Author:      author,
		Path:        path,
		Enabled:     true,
		State:       StateCreated,
	}

	// Serialize metadata/path replacement with execution and lifecycle callbacks
	// for this plugin. The native module has been opened to read its identity,
	// but its manager registration is not changed until active calls finish.
	gate := m.executionLock(pInfo.Name)
	gate.Lock()
	defer gate.Unlock()

	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.config.Plugins {
		if m.config.Plugins[i].Name == pInfo.Name {
			preserveHostPluginPolicy(&m.config.Plugins[i], &pInfo)
			m.config.Plugins[i] = pInfo
			return &pInfo, m.saveConfigLocked()
		}
	}

	m.config.Plugins = append(m.config.Plugins, pInfo)
	return &pInfo, m.saveConfigLocked()
}

// installWASM registers a WASM plugin using its filename as metadata.
func (m *Manager) installWASM(path string) (*PluginInfo, error) {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))

	pInfo := PluginInfo{
		Name:    name,
		Version: "0.0.0",
		Path:    path,
		Enabled: true,
		State:   StateCreated,
	}

	gate := m.executionLock(pInfo.Name)
	gate.Lock()
	defer gate.Unlock()

	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.config.Plugins {
		if m.config.Plugins[i].Name == pInfo.Name {
			preserveHostPluginPolicy(&m.config.Plugins[i], &pInfo)
			m.config.Plugins[i] = pInfo
			return &pInfo, m.saveConfigLocked()
		}
	}

	m.config.Plugins = append(m.config.Plugins, pInfo)
	return &pInfo, m.saveConfigLocked()
}

// Uninstall removes a plugin from the config.
func (m *Manager) Uninstall(name string) error {
	gate := m.executionLock(name)
	gate.Lock()
	defer gate.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()

	for i, p := range m.config.Plugins {
		if p.Name == name {
			m.config.Plugins = append(m.config.Plugins[:i], m.config.Plugins[i+1:]...)
			delete(m.plugins, name)
			delete(m.info, name)
			return m.saveConfigLocked()
		}
	}
	return naeoserr.Wrap(naeoserr.ErrPlugin, fmt.Sprintf("plugin %q not found", name), nil)
}

// Enable enables a plugin by name.
func (m *Manager) Enable(name string) error {
	gate := m.executionLock(name)
	gate.Lock()
	defer gate.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()

	for i, p := range m.config.Plugins {
		if p.Name == name {
			m.config.Plugins[i].Enabled = true
			return m.saveConfigLocked()
		}
	}
	return naeoserr.Wrap(naeoserr.ErrPlugin, fmt.Sprintf("plugin %q not found", name), nil)
}

// Disable disables a plugin by name.
func (m *Manager) Disable(name string) error {
	gate := m.executionLock(name)
	gate.Lock()
	defer gate.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()

	for i, p := range m.config.Plugins {
		if p.Name == name {
			m.config.Plugins[i].Enabled = false
			return m.saveConfigLocked()
		}
	}
	return naeoserr.Wrap(naeoserr.ErrPlugin, fmt.Sprintf("plugin %q not found", name), nil)
}

// Register registers a plugin in-memory (for in-process plugins).
func (m *Manager) Register(p Plugin) error {
	if p == nil {
		return naeoserr.New(naeoserr.ErrValidation, "cannot register a nil plugin")
	}
	name := p.Name()
	m.policyGate.Lock()
	defer m.policyGate.Unlock()
	gate := m.executionLock(name)
	gate.Lock()
	defer gate.Unlock()

	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.plugins[name]; exists {
		return naeoserr.Wrap(naeoserr.ErrConflict, fmt.Sprintf("plugin %q already registered", name), nil)
	}

	m.plugins[name] = p
	m.info[name] = &PluginInfo{
		Name:    name,
		Version: p.Version(),
		Enabled: true,
		State:   StateCreated,
	}
	return nil
}

// Unregister removes a plugin from in-memory registration.
func (m *Manager) Unregister(name string) error {
	gate := m.executionLock(name)
	gate.Lock()
	defer gate.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.plugins[name]; !exists {
		return naeoserr.Wrap(naeoserr.ErrPlugin, fmt.Sprintf("plugin %q not found in memory", name), nil)
	}

	delete(m.plugins, name)
	delete(m.info, name)
	return nil
}

// LoadAll loads all enabled plugins from .so files.
// Returns a combined error if any plugins fail to load, but continues loading others.
// When Lazy is true, this still eagerly loads all plugins for backward compatibility.
func (m *Manager) LoadAll(ctx *PluginContext) error {
	m.mu.RLock()
	pluginsCopy := make([]PluginInfo, len(m.config.Plugins))
	copy(pluginsCopy, m.config.Plugins)
	m.mu.RUnlock()

	var errs []string
	for _, snapshot := range pluginsCopy {
		m.policyGate.RLock()
		gate := m.executionLock(snapshot.Name)
		gate.Lock()

		m.mu.RLock()
		var pInfo *PluginInfo
		for i := range m.config.Plugins {
			if m.config.Plugins[i].Name == snapshot.Name {
				pInfo = &m.config.Plugins[i]
				break
			}
		}
		if pInfo == nil || !pInfo.Enabled || pInfo.Path == "" {
			m.mu.RUnlock()
			gate.Unlock()
			m.policyGate.RUnlock()
			continue
		}
		info := *pInfo
		allowNative := m.config.AllowNativePlugins || m.allowNativePluginsForInvocation
		m.mu.RUnlock()

		if isNativePluginPath(info.Path) && !allowNative {
			errs = append(errs, fmt.Sprintf("plugin %q: native plugin loading is disabled; set allow_native_plugins explicitly for trusted in-process code", info.Name))
			gate.Unlock()
			m.policyGate.RUnlock()
			continue
		}
		if err := m.sandbox.ValidatePath(info.Path); err != nil {
			errs = append(errs, fmt.Sprintf("plugin %q: sandbox validation failed: %v", info.Name, err))
			gate.Unlock()
			m.policyGate.RUnlock()
			continue
		}
		p, err := m.loadPlugin(info.Path)
		if err != nil {
			errs = append(errs, fmt.Sprintf("plugin %q: load failed: %v", info.Name, err))
			gate.Unlock()
			m.policyGate.RUnlock()
			continue
		}
		if err := p.Initialize(ctx); err != nil {
			m.updateState(info.Name, StateError, err)
			errs = append(errs, fmt.Sprintf("plugin %q: init failed: %v", info.Name, err))
			gate.Unlock()
			m.policyGate.RUnlock()
			continue
		}
		m.mu.Lock()
		m.plugins[info.Name] = p
		m.updateStateLocked(info.Name, StateInitialized, nil)
		for i := range m.config.Plugins {
			if m.config.Plugins[i].Name == info.Name {
				m.config.Plugins[i].Loaded = true
				break
			}
		}
		m.mu.Unlock()
		gate.Unlock()
		m.policyGate.RUnlock()
	}
	if len(errs) > 0 {
		loadErrs := make([]error, len(errs))
		for i, e := range errs {
			loadErrs[i] = naeoserr.Wrap(naeoserr.ErrPlugin, e, nil)
		}
		return naeoserr.Group(loadErrs...)
	}
	return nil
}

func (m *Manager) loadPlugin(path string) (Plugin, error) {
	if wasm.IsWASMPath(path) {
		return m.loadWASMPlugin(path)
	}
	// All callers must enforce AllowNativePlugins before reaching this helper.
	// Do not acquire m.mu here: lazyLoad calls loadPlugin while holding the lock.
	goPlugin, err := goplugin.Open(path)
	if err != nil {
		return nil, err
	}

	sym, err := goPlugin.Lookup("NaeosPlugin")
	if err != nil {
		return nil, naeoserr.Wrapf(err, naeoserr.ErrPlugin, "plugin does not export NaeosPlugin")
	}

	pp, ok := sym.(*Plugin)
	if !ok {
		return nil, naeoserr.New(naeoserr.ErrPlugin, "NaeosPlugin does not implement pluginhost.Plugin interface")
	}
	p := *pp
	if p == nil {
		return nil, naeoserr.New(naeoserr.ErrPlugin, "NaeosPlugin is nil; initialize it in the plugin package")
	}

	return p, nil
}

// loadWASMPlugin compiles and wraps a WASM module as a Plugin.
func (m *Manager) loadWASMPlugin(path string) (Plugin, error) {
	rt := wasm.NewWASMRuntime(m.sandbox.config.ExecTimeout, m.config.Sandbox.MaxMemory)
	p, err := rt.Load(path)
	if err != nil {
		_ = rt.Close()
		return nil, naeoserr.Wrapf(err, naeoserr.ErrPlugin, "load wasm plugin %s", path)
	}
	return &wasmPluginAdapter{plugin: p}, nil
}

// wasmPluginAdapter adapts a WASM module to the pluginhost.Plugin interface.
type wasmPluginAdapter struct {
	plugin *wasm.WASMPlugin
}

func (w *wasmPluginAdapter) Name() string        { return w.plugin.Name() }
func (w *wasmPluginAdapter) Version() string     { return w.plugin.Version() }
func (w *wasmPluginAdapter) Description() string { return w.plugin.Description() }
func (w *wasmPluginAdapter) Initialize(_ *PluginContext) error {
	return nil
}
func (w *wasmPluginAdapter) Execute(action string, params map[string]any) (any, error) {
	resp, err := w.plugin.Execute(action, params)
	if err != nil {
		return nil, err
	}
	wasmResp, ok := resp.(*wasm.Response)
	if !ok {
		return resp, nil
	}
	if !wasmResp.OK {
		return nil, naeoserr.New(naeoserr.ErrPlugin, wasmResp.Error)
	}
	return wasmResp.Result, nil
}
func (w *wasmPluginAdapter) Shutdown() error { return nil }

// InitializeAll initializes all registered in-process plugins.
func (m *Manager) InitializeAll(ctx *PluginContext) error {
	m.mu.RLock()
	plugins := make(map[string]Plugin, len(m.plugins))
	for name, p := range m.plugins {
		plugins[name] = p
	}
	m.mu.RUnlock()

	for name := range plugins {
		m.policyGate.RLock()
		gate := m.executionLock(name)
		gate.Lock()
		m.mu.RLock()
		var info *PluginInfo
		for i := range m.config.Plugins {
			if m.config.Plugins[i].Name == name {
				info = &m.config.Plugins[i]
				break
			}
		}
		if info == nil {
			info = m.info[name]
		}
		p := m.plugins[name]
		enabled := info != nil && info.Enabled
		m.mu.RUnlock()
		if !enabled || p == nil {
			gate.RUnlock()
			m.policyGate.RUnlock()
			continue
		}
		if err := p.Initialize(ctx); err != nil {
			m.updateState(name, StateError, err)
			gate.RUnlock()
			m.policyGate.RUnlock()
			return naeoserr.Wrap(naeoserr.ErrPlugin, fmt.Sprintf("failed to initialize plugin %q", name), err)
		}
		m.updateState(name, StateInitialized, nil)
		gate.RUnlock()
		m.policyGate.RUnlock()
	}
	return nil
}

// shutdownLoadedPlugins serializes shutdown with execution and other lifecycle
// operations. Plugin callbacks run without the manager mutex held.
func (m *Manager) shutdownLoadedPlugins() []error {
	m.mu.RLock()
	names := make([]string, 0, len(m.plugins))
	for name := range m.plugins {
		names = append(names, name)
	}
	m.mu.RUnlock()

	var errs []error
	for _, name := range names {
		// Follow the manager-wide policy -> per-plugin lock order used by
		// configuration replacement and execution. Shutdown callbacks must not
		// hold a plugin gate while a policy replacement waits on that same gate.
		m.policyGate.RLock()
		gate := m.executionLock(name)
		gate.Lock()

		m.mu.RLock()
		p := m.plugins[name]
		m.mu.RUnlock()
		if p == nil {
			gate.Unlock()
			m.policyGate.RUnlock()
			continue
		}

		if err := p.Shutdown(); err != nil {
			wrapped := naeoserr.Wrap(naeoserr.ErrPlugin, fmt.Sprintf("failed to shutdown plugin %q", name), err)
			m.updateState(name, StateError, err)
			errs = append(errs, wrapped)
		} else {
			m.updateState(name, StateStopped, nil)
		}
		gate.Unlock()
		m.policyGate.RUnlock()
	}
	return errs
}

// ShutdownAll shuts down all loaded plugins after in-flight executions finish.
func (m *Manager) ShutdownAll() error {
	errs := m.shutdownLoadedPlugins()
	if len(errs) == 0 {
		return nil
	}
	return errs[len(errs)-1]
}

// SetCapabilityBoundary replaces the plugin capability boundary after all
// currently registered/configured plugin executions have completed.
func (m *Manager) SetCapabilityBoundary(boundary *CapabilityBoundary) {
	m.policyGate.Lock()
	defer m.policyGate.Unlock()
	unlock := m.lockPluginGates(m.configuredPluginNames(nil))
	defer unlock()
	m.mu.Lock()
	m.capabilityBoundary = boundary
	m.mu.Unlock()
}

// AuthorizeCapability checks a plugin action before execution.
func (m *Manager) AuthorizeCapability(name, action string, required []string) error {
	m.mu.RLock()
	boundary := m.capabilityBoundary
	m.mu.RUnlock()
	if boundary == nil {
		return naeoserr.New(naeoserr.ErrPermDenied, "plugin capability boundary is not configured")
	}
	return boundary.Authorize(name, action, required)
}

// Execute runs a plugin action with sandbox protections.
// If lazy loading is enabled and the plugin hasn't been loaded yet,
// it loads and initializes the plugin first.
func (m *Manager) Execute(ctx context.Context, name, action string, params map[string]any) (any, error) {
	// Resolve and authorize the host-defined action before lazy loading. Loading
	// can execute plugin initialization code, so an undeclared or ungranted
	// action must not trigger plugin code as a side effect.
	info, ok := m.GetInfo(name)
	if !ok {
		return nil, naeoserr.New(naeoserr.ErrPermDenied, "plugin action has no host-defined authorization metadata")
	}
	if !info.Enabled {
		return nil, naeoserr.New(naeoserr.ErrPermDenied, fmt.Sprintf("plugin %q is disabled by host configuration", name))
	}
	required, declared := info.ActionCapabilities[action]
	if !declared {
		return nil, naeoserr.New(naeoserr.ErrPermDenied, fmt.Sprintf("plugin %q action %q is not declared by host policy", name, action))
	}
	if err := m.AuthorizeCapability(name, action, required); err != nil {
		return nil, err
	}

	_, ok = m.Get(name)
	if !ok {
		m.mu.RLock()
		loadOnDemand := m.config.Lazy || m.allowNativePluginsForInvocation
		m.mu.RUnlock()
		if loadOnDemand {
			pluginCtx := &PluginContext{}
			m.policyGate.RLock()
			gate := m.executionLock(name)
			gate.RLock()
			err := m.lazyLoad(name, pluginCtx)
			gate.RUnlock()
			m.policyGate.RUnlock()
			if err != nil {
				return nil, naeoserr.Wrapf(err, naeoserr.ErrPlugin, "lazy load plugin %q", name)
			}
			_, ok = m.Get(name)
			if !ok {
				return nil, naeoserr.Wrap(naeoserr.ErrPlugin, fmt.Sprintf("plugin %s not loaded after lazy load", name), nil)
			}
		} else {
			return nil, naeoserr.Wrap(naeoserr.ErrPlugin, fmt.Sprintf("plugin %s not loaded", name), nil)
		}
	}
	// Pin the active sandbox and its timeout/rate-limit policy before starting
	// the worker. The read lock is intentionally released by the worker, not by
	// this caller: ExecuteWithTimeout may return on timeout while native plugin
	// code is still running, and policy replacement must wait for that code.
	m.policyGate.RLock()
	m.mu.RLock()
	sandbox := m.sandbox
	m.mu.RUnlock()
	if sandbox == nil {
		m.policyGate.RUnlock()
		return nil, naeoserr.New(naeoserr.ErrPermDenied, "plugin sandbox is not configured")
	}
	if err := sandbox.CheckRateLimit(name); err != nil {
		m.policyGate.RUnlock()
		return nil, err
	}

	// The per-plugin read gate and policy read gate are held until plugin code
	// actually returns. A timeout therefore does not release either revocation
	// gate while in-process code is still running.
	gate := m.executionLock(name)
	result, err := sandbox.ExecuteWithTimeout(ctx, func() (any, error) {
		defer m.policyGate.RUnlock()
		gate.RLock()
		defer gate.RUnlock()

		value, executionErr := func() (any, error) {
			m.mu.RLock()
			var currentInfo *PluginInfo
			for i := range m.config.Plugins {
				if m.config.Plugins[i].Name == name {
					currentInfo = &m.config.Plugins[i]
					break
				}
			}
			if currentInfo == nil {
				currentInfo = m.info[name]
			}
			if currentInfo == nil || !currentInfo.Enabled {
				m.mu.RUnlock()
				return nil, naeoserr.New(naeoserr.ErrPermDenied, fmt.Sprintf("plugin %q is disabled or no longer registered", name))
			}
			currentRequired, currentDeclared := currentInfo.ActionCapabilities[action]
			if !currentDeclared {
				m.mu.RUnlock()
				return nil, naeoserr.New(naeoserr.ErrPermDenied, fmt.Sprintf("plugin %q action %q is not declared by host policy", name, action))
			}
			if m.capabilityBoundary == nil {
				m.mu.RUnlock()
				return nil, naeoserr.New(naeoserr.ErrPermDenied, "plugin capability boundary is not configured")
			}
			if err := m.capabilityBoundary.Authorize(name, action, currentRequired); err != nil {
				m.mu.RUnlock()
				return nil, err
			}
			p, ok := m.plugins[name]
			m.mu.RUnlock()
			if !ok || p == nil {
				return nil, naeoserr.New(naeoserr.ErrPlugin, fmt.Sprintf("plugin %q is no longer loaded", name))
			}
			return p.Execute(action, params)
		}()

		// Record the actual callback completion, not the caller's timeout
		// response. A timed-out worker may still be executing native code;
		// marking it failed here would leave stale state after it eventually
		// returns. The worker owns the final state transition.
		if executionErr != nil {
			m.updateState(name, StateError, executionErr)
		} else {
			m.updateState(name, StateInitialized, nil)
		}
		return value, executionErr
	})
	return result, err
}

// lazyLoad loads a single plugin by name from its .so file, initializes it,
// and registers it in the manager.
func (m *Manager) lazyLoad(name string, ctx *PluginContext) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.config.Plugins {
		if m.config.Plugins[i].Name == name {
			if m.config.Plugins[i].Loaded {
				return nil
			}
			pInfo := &m.config.Plugins[i]
			if !pInfo.Enabled || pInfo.Path == "" {
				return naeoserr.Wrap(naeoserr.ErrPlugin, fmt.Sprintf("plugin %q is disabled or has no path", name), nil)
			}
			if isNativePluginPath(pInfo.Path) && !m.config.AllowNativePlugins && !m.allowNativePluginsForInvocation {
				return naeoserr.New(naeoserr.ErrPermDenied, "native plugins execute in-process and require explicit allow_native_plugins host configuration")
			}
			if err := m.sandbox.ValidatePath(pInfo.Path); err != nil {
				return naeoserr.Wrapf(err, naeoserr.ErrPlugin, "sandbox validation failed for plugin %q", name)
			}
			p, err := m.loadPlugin(pInfo.Path)
			if err != nil {
				return naeoserr.Wrapf(err, naeoserr.ErrPlugin, "load plugin %q", name)
			}
			if err := p.Initialize(ctx); err != nil {
				m.updateStateLocked(name, StateError, err)
				return naeoserr.Wrap(naeoserr.ErrPlugin, fmt.Sprintf("init plugin %q", name), err)
			}
			m.plugins[name] = p
			pInfo.Loaded = true
			m.updateStateLocked(name, StateInitialized, nil)
			return m.saveConfigLocked()
		}
	}
	return naeoserr.Wrap(naeoserr.ErrPlugin, fmt.Sprintf("plugin %s not found", name), nil)
}

// Cleanup shuts down loaded plugins after in-flight executions finish.
func (m *Manager) Cleanup() error {
	errs := m.shutdownLoadedPlugins()
	if len(errs) == 0 {
		return nil
	}
	return naeoserr.Group(errs...)
}

func (m *Manager) updateState(name string, state PluginState, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.updateStateLocked(name, state, err)
}

func (m *Manager) updateStateLocked(name string, state PluginState, err error) {
	if info, ok := m.info[name]; ok {
		info.State = state
		if state == StateInitialized || state == StateRunning {
			if info.StartedAt.IsZero() {
				info.StartedAt = time.Now()
			}
		}
		if err != nil {
			info.Error = err
		}
	}
	for i := range m.config.Plugins {
		if m.config.Plugins[i].Name == name {
			m.config.Plugins[i].State = state
			if err != nil {
				m.config.Plugins[i].Error = err
			}
			break
		}
	}
}
