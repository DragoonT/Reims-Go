package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/driver"
	"github.com/Nwflower/reims-go/internal/i18n"
	vmlifecycle "github.com/Nwflower/reims-go/internal/lifecycle"
	"github.com/Nwflower/reims-go/internal/macos/macosdriver"
	"github.com/Nwflower/reims-go/internal/macos/reims"
	"github.com/Nwflower/reims-go/internal/plugin"
	"github.com/Nwflower/reims-go/internal/qmp"
	rt "github.com/Nwflower/reims-go/internal/runtime"
	"github.com/Nwflower/reims-go/internal/tray"
)

func TestMacOSLaunchUsesLatestRuntimeSelection(t *testing.T) {
	cfg := config.Config{DataRoot: t.TempDir(), ActiveRuntime: "current", QEMUASLR: true}
	for _, version := range []string{"current", "backup"} {
		dir := folderTestDir(t, cfg.RuntimesDir(), version)
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a := &App{cfg: &cfg}
	d := macosdriver.NewReimsMacOSDriver(a.runtimeConfig, macosdriver.Options{OwnerID: "test.macos"})
	ref := driver.NewVMRef(d.ID(), "test")
	for _, version := range []string{"current", "backup", "current"} {
		saved := cfg
		saved.ActiveRuntime = version
		if err := config.Save("", &saved); err != nil {
			t.Fatal(err)
		}
		want := rt.Installed{Dir: filepath.Join(cfg.RuntimesDir(), version)}
		prep, err := a.prep(ref.Name)
		if err != nil {
			t.Fatal(err)
		}
		c, err := a.client()
		if err != nil {
			t.Fatal(err)
		}
		if c.Binary != want.ControlPath() || prep.Client.Binary != c.Binary || a.activeQemuPath() != want.QemuPath() {
			t.Fatalf("%s: native clients or bridge selected the wrong runtime", version)
		}
		// Only manifests are installed. The attempted control executable
		// identifies which runtime the same driver used for each new request.
		_, startErr := d.Start(t.Context(), driver.StartRequest{Ref: ref})
		_, resumeErr := d.Resume(t.Context(), driver.ResumeRequest{Ref: ref})
		for _, err := range []error{startErr, resumeErr} {
			if err == nil || !strings.Contains(err.Error(), want.ControlPath()) {
				t.Fatalf("expected a launch attempt with %q, got %v", want.ControlPath(), err)
			}
		}
	}
}

func TestPrepareLegacyColdStart(t *testing.T) {
	log := func(line string) { t.Log(line) }
	t.Run("recoverable snapshot", func(t *testing.T) {
		dir := t.TempDir()
		state := reims.SuspendStatePath(dir) + ".tmp"
		meta := reims.SuspendMetaPath(dir) + ".tmp"
		for _, path := range []string{state, meta} {
			if err := os.WriteFile(path, []byte("snapshot data"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		err := prepareLegacyColdStart(t.Context(), i18n.EnUS, "mac", "", reims.VMDetail{Directory: dir, State: "stopped"}, log)
		var coded *i18n.CodedError
		if !errors.As(err, &coded) || coded.Code != "E_VM_SUSPENDED" || coded.Key != "err.suspend.action_blocked" {
			t.Fatalf("legacy cold start = %v, want E_VM_SUSPENDED", err)
		}
		if !reims.HasSuspendState(dir) {
			t.Fatal("recoverable snapshot was removed")
		}
	})

	t.Run("inspection error", func(t *testing.T) {
		dir := t.TempDir()
		staged := reims.SuspendStatePath(dir) + ".tmp"
		if err := os.WriteFile(staged, []byte("snapshot data"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(reims.SuspendMetaPath(dir)+".tmp", 0o700); err != nil {
			t.Fatal(err)
		}
		err := prepareLegacyColdStart(t.Context(), i18n.EnUS, "mac", "", reims.VMDetail{Directory: dir, State: "stopped"}, log)
		if !errors.Is(err, reims.ErrSuspendArtifactsUncertain) {
			t.Fatalf("legacy cold start = %v, want inspection error", err)
		}
		if data, err := os.ReadFile(staged); err != nil || string(data) != "snapshot data" {
			t.Fatalf("staged state = %q, %v", data, err)
		}
	})

	for _, tt := range []struct {
		name, dir string
	}{
		{"postmigrate", "."},
		{"postmigrate on short socket for long VM directory", strings.Repeat("v", 100)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			const name, tmpDir = "mac", "tmp"
			if err := os.MkdirAll(tt.dir, 0o700); err != nil {
				t.Fatal(err)
			}
			staged := reims.SuspendStatePath(tt.dir) + ".tmp"
			if err := os.WriteFile(staged, []byte("snapshot data"), 0o600); err != nil {
				t.Fatal(err)
			}
			socket := qmp.SocketPathForVM(tt.dir, name, tmpDir)
			if err := os.MkdirAll(filepath.Dir(socket), 0o700); err != nil {
				t.Fatal(err)
			}
			ln, err := net.Listen("unix", socket)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = ln.Close() })
			if tt.dir != "." {
				if _, err := os.Lstat(qmp.SocketPath(tt.dir)); !os.IsNotExist(err) {
					t.Fatalf("unexpected VM directory socket: %v", err)
				}
			}
			go func() {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				_, _ = fmt.Fprintln(conn, `{"QMP":{}}`)
				sc := bufio.NewScanner(conn)
				if sc.Scan() {
					_, _ = fmt.Fprintln(conn, `{"return":{}}`)
				}
				if sc.Scan() {
					_, _ = fmt.Fprintln(conn, `{"return":{"running":false,"status":"postmigrate"}}`)
				}
			}()
			err = prepareLegacyColdStart(t.Context(), i18n.EnUS, name, tmpDir, reims.VMDetail{Directory: tt.dir, State: "stopped"}, log)
			if err == nil || !strings.Contains(err.Error(), "QEMU is still active (QMP status: postmigrate)") {
				t.Fatalf("legacy cold start = %v, want active QEMU error", err)
			}
			if data, err := os.ReadFile(staged); err != nil || string(data) != "snapshot data" {
				t.Fatalf("staged state = %q, %v", data, err)
			}
		})
	}
}

type appSecondDriver struct {
	id                           string
	vms                          []driver.VMInfo
	listErr                      error
	starts, stops, deletes, sets int
	actions                      []string
	actionResults                map[string]any
}

func (d *appSecondDriver) ID() string                                    { return d.id }
func (d *appSecondDriver) DisplayName() plugin.LocalizedText             { return plugin.LocalizedText{EnUS: d.id} }
func (d *appSecondDriver) RuntimeKind() string                           { return "test-runtime" }
func (d *appSecondDriver) RuntimeAPIRange() string                       { return "^1.0.0" }
func (d *appSecondDriver) Capabilities() []string                        { return nil }
func (d *appSecondDriver) CreateSchema() *plugin.SettingsSchema          { return nil }
func (d *appSecondDriver) SettingsSchema() *plugin.SettingsSchema        { return nil }
func (d *appSecondDriver) List(context.Context) ([]driver.VMInfo, error) { return d.vms, d.listErr }
func (d *appSecondDriver) Show(_ context.Context, name string) (driver.VMInfo, error) {
	for _, vm := range d.vms {
		if vm.Name == name {
			return vm, nil
		}
	}
	return driver.VMInfo{}, os.ErrNotExist
}
func (d *appSecondDriver) ValidateCreate(context.Context, driver.CreateRequest) []driver.ValidationIssue {
	return nil
}
func (d *appSecondDriver) Create(context.Context, driver.CreateRequest, io.Writer, io.Writer) error {
	return nil
}
func (d *appSecondDriver) ValidateSet(context.Context, driver.SetRequest) []driver.ValidationIssue {
	return nil
}
func (d *appSecondDriver) Set(context.Context, driver.SetRequest, io.Writer, io.Writer) error {
	d.sets++
	return nil
}
func (d *appSecondDriver) Start(context.Context, driver.StartRequest) (driver.StartResult, error) {
	d.starts++
	return driver.StartResult{}, nil
}
func (d *appSecondDriver) Stop(context.Context, string, bool, io.Writer, io.Writer) error {
	d.stops++
	return nil
}
func (d *appSecondDriver) Delete(context.Context, string, bool, io.Writer, io.Writer) error {
	d.deletes++
	return nil
}
func (d *appSecondDriver) InvokeAction(_ context.Context, _ string, action string, _ map[string]any) (any, error) {
	d.actions = append(d.actions, action)
	return d.actionResults[action], nil
}

func TestAppSecondDriverUserEntry(t *testing.T) {
	const driverID = "test.driver.linux"
	drv := &appSecondDriver{id: driverID, vms: []driver.VMInfo{{Name: "ubuntu", DriverID: driverID, Directory: t.TempDir(), State: "stopped"}}}
	reg := plugin.NewRegistry(nil)
	if err := reg.Register(plugin.PluginDef{Manifest: plugin.Manifest{ID: "test.linux", Version: "1.0.0"},
		Source: plugin.SourceBuiltin, Desired: true, Activate: func(_ context.Context, sc *plugin.Scope) error {
			reg.RegisterGuestDriver(sc, driverID, drv)
			return nil
		}}); err != nil {
		t.Fatal(err)
	}
	reg.Reconcile(context.Background())
	router := driver.NewRouter(reg, nil)
	a := &App{cfg: &config.Config{DataRoot: t.TempDir()}, lifecycleSvc: vmlifecycle.New(reg, router, nil),
		transitions: map[string]string{}, pendingChanges: map[string][]PendingChange{}}
	info, err := a.GetVMInfo(driverID, "ubuntu")
	if err != nil || info.DriverID != driverID {
		t.Fatalf("GetVMInfo = %+v, %v", info, err)
	}
	vms, err := a.listVMsInternal(context.Background())
	if err != nil || len(vms) != 1 || vms[0].DriverID != driverID {
		t.Fatalf("list = %+v, %v", vms, err)
	}
	if err := a.StartVM(driverID, "ubuntu"); err != nil {
		t.Fatal(err)
	}
	if err := a.StopVM(driverID, "ubuntu", false); err != nil {
		t.Fatal(err)
	}
	if err := a.startHandedVM(driverID, "ubuntu"); err != nil {
		t.Fatal(err)
	}
	if err := a.lifecycleSvc.Set(context.Background(), driver.NewVMRef(driverID, "ubuntu"), map[string]any{"memory": "8G"}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := a.RestartVM(driverID, "ubuntu"); err != nil {
		t.Fatal(err)
	}
	if err := a.DeleteVM(driverID, "ubuntu", false); err != nil {
		t.Fatal(err)
	}
	if drv.starts != 3 || drv.stops != 2 || drv.deletes != 1 || drv.sets != 1 {
		t.Fatalf("starts=%d stops=%d deletes=%d", drv.starts, drv.stops, drv.deletes)
	}
}

func TestForceQuitWithUnreachableVMDriver(t *testing.T) {
	const driverID = "test.driver.unreachable"
	listErr := errors.New("runtime unavailable")
	drv := &appSecondDriver{id: driverID, listErr: listErr}
	reg := plugin.NewRegistry(nil)
	if err := reg.Register(plugin.PluginDef{
		Manifest: plugin.Manifest{ID: "test.unreachable", Version: "1.0.0"},
		Source:   plugin.SourceBuiltin, Desired: true,
		Activate: func(_ context.Context, sc *plugin.Scope) error {
			reg.RegisterGuestDriver(sc, driverID, drv)
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	reg.Reconcile(t.Context())
	a := &App{
		cfg:          &config.Config{DataRoot: t.TempDir()},
		lifecycleSvc: vmlifecycle.New(reg, driver.NewRouter(reg, nil), nil),
	}
	if err := a.ForceQuitApp(); !errors.Is(err, listErr) || a.allowQuit {
		t.Fatalf("force quit: err=%v, allowQuit=%v", err, a.allowQuit)
	}
}

func TestAppRecoveryActionsUseLifecycle(t *testing.T) {
	const driverID = driver.BuiltinReimsMacOSDriverID
	drv := &appSecondDriver{id: driverID, vms: []driver.VMInfo{{Name: "ubuntu", DriverID: driverID, Directory: t.TempDir(), State: "running"}}, actionResults: map[string]any{
		"enter_recovery": map[string]any{"running": true, "scheduled": true},
		"finish_install": map[string]any{"running": true, "installer_ejected": true, "network_enabled": true, "upgraded_nvme": true, "disk_controller_from": "ahci", "recovery_pending": true},
	}}
	reg := plugin.NewRegistry(nil)
	if err := reg.Register(plugin.PluginDef{Manifest: plugin.Manifest{ID: "test.recovery", Version: "1.0.0"}, Source: plugin.SourceBuiltin, Desired: true, Activate: func(_ context.Context, sc *plugin.Scope) error {
		reg.RegisterGuestDriver(sc, driverID, drv)
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	reg.Reconcile(context.Background())
	a := &App{cfg: &config.Config{DataRoot: t.TempDir()}, lifecycleSvc: vmlifecycle.New(reg, driver.NewRouter(reg, nil), nil), transitions: map[string]string{}, pendingChanges: map[string][]PendingChange{}}
	if err := a.EnterRecovery("ubuntu"); err != nil {
		t.Fatal(err)
	}
	if got := a.pendingChanges[vmKey("ubuntu")]; len(got) != 1 || got[0].Field != "recovery" {
		t.Fatalf("enter pending = %+v", got)
	}
	a.pendingChanges = map[string][]PendingChange{}
	if err := a.FinishInstall("ubuntu"); err != nil {
		t.Fatal(err)
	}
	if got := a.pendingChanges[vmKey("ubuntu")]; len(got) != 4 {
		t.Fatalf("finish pending = %+v", got)
	}
	if len(drv.actions) != 2 || drv.actions[0] != "enter_recovery" || drv.actions[1] != "finish_install" {
		t.Fatalf("actions = %v", drv.actions)
	}
}

// A same-named VM in another driver must not make macOS-native flows or tray
// actions ambiguous once the owning driver is known.
func TestSameNameVMsAcrossDriversStayIndependent(t *testing.T) {
	mac := &appSecondDriver{id: driver.BuiltinReimsMacOSDriverID, vms: []driver.VMInfo{{Name: "dup", DriverID: driver.BuiltinReimsMacOSDriverID, Directory: t.TempDir(), State: "running"}}}
	lin := &appSecondDriver{id: "test.driver.linux", vms: []driver.VMInfo{{Name: "dup", DriverID: "test.driver.linux", Directory: t.TempDir(), State: "running"}}}
	reg := plugin.NewRegistry(nil)
	for _, d := range []*appSecondDriver{mac, lin} {
		d := d
		if err := reg.Register(plugin.PluginDef{Manifest: plugin.Manifest{ID: "test." + d.id, Version: "1.0.0"}, Source: plugin.SourceBuiltin, Desired: true,
			Activate: func(_ context.Context, sc *plugin.Scope) error { reg.RegisterGuestDriver(sc, d.id, d); return nil }}); err != nil {
			t.Fatal(err)
		}
	}
	reg.Reconcile(context.Background())
	a := &App{cfg: &config.Config{DataRoot: t.TempDir()}, lifecycleSvc: vmlifecycle.New(reg, driver.NewRouter(reg, nil), nil),
		transitions: map[string]string{}, pendingChanges: map[string][]PendingChange{}}

	if err := a.StopVM("", "dup", false); err == nil {
		t.Fatal("bare-name stop must stay ambiguous")
	}
	d, err := a.GetVMDetail("dup")
	if err != nil || d.Directory != mac.vms[0].Directory {
		t.Fatalf("GetVMDetail = %+v, %v", d, err)
	}
	if err := a.RestartVM(driver.BuiltinReimsMacOSDriverID, "dup"); err != nil {
		t.Fatal(err)
	}
	if mac.stops != 1 || mac.starts != 1 || lin.stops != 0 || lin.starts != 0 {
		t.Fatalf("macOS restart: mac stops=%d starts=%d, linux stops=%d starts=%d", mac.stops, mac.starts, lin.stops, lin.starts)
	}
	a.trayVMAction(lin.id, "dup", tray.ActRestart)
	if lin.stops != 1 || lin.starts != 1 || mac.stops != 1 || mac.starts != 1 {
		t.Fatalf("tray restart: mac stops=%d starts=%d, linux stops=%d starts=%d", mac.stops, mac.starts, lin.stops, lin.starts)
	}
}
