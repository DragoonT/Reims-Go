package app

import (
	"strings"

	"github.com/Nwflower/reims-go/internal/driver"
	"github.com/Nwflower/reims-go/internal/host"
)

type FullscreenHotkeyConfig struct {
	Enabled bool   `json:"enabled"`
	Hotkey  string `json:"hotkey"`
}

type FullscreenHotkeyStatus struct {
	Enabled       bool   `json:"enabled"`
	Hotkey        string `json:"hotkey"`
	DefaultHotkey string `json:"default_hotkey"`
	HookActive    bool   `json:"hook_active"`
}

type fullscreenHotkeyVM struct {
	driverID string
	target   host.IMETarget
}

type fullscreenHotkeyTargetCache struct {
	root      string
	legacy    bool
	supported map[fullscreenHotkeyVM]bool
}

func (a *App) GetFullscreenHotkey() FullscreenHotkeyStatus {
	a.mu.Lock()
	defer a.mu.Unlock()
	return FullscreenHotkeyStatus{
		Enabled:       a.cfg.FullscreenHotkeyEnabled,
		Hotkey:        effectiveFullscreenHotkey(a.cfg.FullscreenHotkey),
		DefaultHotkey: host.DefaultFullscreenHotkey,
		HookActive:    a.fullscreenHotkey.HookActive(),
	}
}

func (a *App) SetFullscreenHotkey(req FullscreenHotkeyConfig) (FullscreenHotkeyStatus, error) {
	if err := a.requireWritableDataRoot(); err != nil {
		return FullscreenHotkeyStatus{}, err
	}
	_, canonical, err := host.ParseFullscreenHotkey(req.Hotkey)
	if err != nil {
		return FullscreenHotkeyStatus{}, err
	}
	a.mu.Lock()
	oldEnabled, oldHotkey := a.cfg.FullscreenHotkeyEnabled, a.cfg.FullscreenHotkey
	if req.Enabled != oldEnabled && strings.TrimSpace(req.Hotkey) == "" {
		canonical = effectiveFullscreenHotkey(oldHotkey)
	}
	a.cfg.FullscreenHotkeyEnabled = req.Enabled
	a.cfg.FullscreenHotkey = canonical
	if err := a.saveConfigLocked(); err != nil {
		a.cfg.FullscreenHotkeyEnabled = oldEnabled
		a.cfg.FullscreenHotkey = oldHotkey
		a.mu.Unlock()
		return FullscreenHotkeyStatus{}, err
	}
	a.mu.Unlock()

	a.syncFullscreenHotkeyTargets()
	a.emitLifecycleStateChanged()
	return a.GetFullscreenHotkey(), nil
}

func effectiveFullscreenHotkey(raw string) string {
	_, canonical, err := host.ParseFullscreenHotkey(raw)
	if err != nil {
		return host.DefaultFullscreenHotkey
	}
	return canonical
}

func (a *App) syncFullscreenHotkeyTargets() {
	a.fullscreenSyncMu.Lock()
	defer a.fullscreenSyncMu.Unlock()
	a.mu.Lock()
	enabled, raw, root := a.cfg.FullscreenHotkeyEnabled, a.cfg.FullscreenHotkey, a.cfg.DataRoot
	vms, legacy := a.lastVMs, a.lifecycleSvc == nil
	a.mu.Unlock()
	hotkey, _, err := host.ParseFullscreenHotkey(raw)
	if err != nil {
		hotkey, _, _ = host.ParseFullscreenHotkey(host.DefaultFullscreenHotkey)
	}
	var targets []host.IMETarget
	var cache fullscreenHotkeyTargetCache
	if enabled {
		cache = a.fullscreenTargets
		if cache.root != root || cache.legacy != legacy {
			cache = fullscreenHotkeyTargetCache{root: root, legacy: legacy}
		}
		targets, cache.supported = a.fullscreenHotkeyTargets(vms, legacy, cache.supported)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cfg.DataRoot == root && a.cfg.FullscreenHotkeyEnabled == enabled && a.cfg.FullscreenHotkey == raw {
		a.fullscreenTargets = cache
		a.fullscreenHotkey.Sync(enabled, hotkey, targets, a.onFullscreenHotkey)
	}
}

func (a *App) fullscreenHotkeyTargets(vms []driver.VMListItem, legacy bool, cached map[fullscreenHotkeyVM]bool) ([]host.IMETarget, map[fullscreenHotkeyVM]bool) {
	var targets []host.IMETarget
	support := make(map[fullscreenHotkeyVM]bool, len(cached))
	for _, vm := range vms {
		if vm.State != "running" || vm.PID == nil || *vm.PID <= 0 {
			continue
		}
		target := host.IMETarget{VMName: vm.Name, VMDir: vm.Dir, PID: uint32(*vm.PID)}
		key := fullscreenHotkeyVM{driverID: vm.DriverID, target: target}
		supported, known := cached[key]
		if !known {
			supported, known = a.fullscreenHotkeySupported(vm, legacy)
			if !known {
				continue
			}
		}
		support[key] = supported
		if supported {
			targets = append(targets, target)
		}
	}
	return targets, support
}

func (a *App) fullscreenHotkeySupported(vm driver.VMListItem, legacy bool) (supported, known bool) {
	// Only cache running details so a lookup that races startup can be retried.
	if legacy {
		detail, err := a.GetVMDetail(vm.Name)
		return detail.Graphics != "vmware-svga", err == nil && detail.State == "running"
	}
	detail, err := a.resolveVMInfo(vm.DriverID, vm.Name)
	return detail.DriverData["graphics"] != "vmware-svga", err == nil && detail.State == "running"
}

func (a *App) onFullscreenHotkey(target host.IMETarget, hwnd uintptr) {
	a.mu.Lock()
	if a.inputShuttingDown || !a.cfg.FullscreenHotkeyEnabled {
		a.mu.Unlock()
		return
	}
	for _, vm := range a.lastVMs {
		if vm.State != "running" || vm.Name != target.VMName || vm.Dir != target.VMDir || vm.PID == nil || *vm.PID != int(target.PID) {
			continue
		}
		a.mu.Unlock()
		if !host.IsForegroundDisplayWindow(hwnd, target.PID) {
			return
		}
		if _, err := a.ToggleVMFullscreenWithDriver(vm.DriverID, target.VMName); err != nil {
			a.emitVMLogForDriver(vm.DriverID, target.VMName, err.Error())
		}
		return
	}
	a.mu.Unlock()
}
