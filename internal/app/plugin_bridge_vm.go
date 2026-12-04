package app

import (
	"github.com/Nwflower/reims-go/internal/driver"
	"github.com/Nwflower/reims-go/internal/plugin"
)

func panelVMView(vm driver.VMInfo) map[string]any {
	return map[string]any{
		"vm":                 vm.Ref().Key(),
		"name":               vm.Name,
		"driver_id":          vm.DriverID,
		"driver_name":        vm.DriverName,
		"state":              vm.State,
		"phase":              computerUseVMPhase(vm),
		"cpus":               vm.CPUs,
		"memory":             vm.Memory,
		"disk_summary":       vm.DiskSummary,
		"network":            vm.Network,
		"capabilities":       vm.Capabilities,
		"driver_unavailable": vm.DriverUnavailable,
	}
}

func (a *App) panelVMGet(mgr *plugin.Manager, pluginID string, params map[string]any) (any, error) {
	if err := mgr.Broker().Authorize(pluginID, "vm:read"); err != nil {
		return nil, err
	}
	ref, err := panelTextParam(params, "vm", true, 200, false)
	if err != nil {
		return nil, err
	}
	vm, err := a.resolveComputerUseVMInfo(ref)
	if err != nil {
		return nil, err
	}
	return panelVMView(vm), nil
}
