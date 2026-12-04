package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/datamigrate"
	"github.com/Nwflower/reims-go/internal/dataroot"
	"github.com/Nwflower/reims-go/internal/macos/reims"
	"github.com/Nwflower/reims-go/internal/version"
)

func dirEntries(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	_ = filepath.Walk(dir, func(p string, _ os.FileInfo, err error) error {
		if err == nil && p != dir {
			out = append(out, p)
		}
		return nil
	})
	return out
}

// Before first-run setup a.cfg only suggests a folder. Picking a language on
// the setup screen or starting plugins must not write anything into it.
func TestNothingWrittenBeforeSetup(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.DataRoot = dir
	a := &App{cfg: cfg, needsSetup: true}

	if err := a.SetLocale("en-US"); err != nil {
		t.Fatalf("SetLocale before setup: %v", err)
	}
	if a.cfg.Locale != "en-US" {
		t.Fatalf("locale not kept in memory: %q", a.cfg.Locale)
	}
	a.initPlugins()
	if a.pluginMgr != nil {
		t.Fatal("plugins started before setup")
	}
	a.appendUICrashLog("renderer unresponsive")
	if got := dirEntries(t, dir); len(got) != 0 {
		t.Fatalf("suggested folder written before setup: %v", got)
	}
	if err := a.StartVM("", "mac"); err == nil {
		t.Fatal("StartVM before setup must be refused")
	}
}

// A folder written by a newer release opens read-only: settings, VM starts
// and plugins are all refused, and the folder is left as it was.
func TestReadOnlyFolderRefusesWrites(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "reims-go.json")
	if err := os.WriteFile(cfgPath, []byte(`{"data_root": "x", "locale": "zh-CN"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, datamigrate.StampFile), []byte(`{"data_version": 999}`), 0o644); err != nil {
		t.Fatal(err)
	}
	before := dirEntries(t, dir)

	cfg := config.Default()
	cfg.DataRoot = dir
	a := &App{cfg: cfg, root: dataroot.Open(dir, version.Version)}
	if !a.root.ReadOnly {
		t.Fatalf("root = %+v, want read-only", a.root)
	}

	if err := a.SetLocale("en-US"); err == nil {
		t.Fatal("SetLocale on a read-only folder must fail")
	}
	if raw, _ := os.ReadFile(cfgPath); string(raw) != `{"data_root": "x", "locale": "zh-CN"}` {
		t.Fatalf("config rewritten: %s", raw)
	}
	if err := a.StartVM("", "mac"); err == nil {
		t.Fatal("StartVM on a read-only folder must be refused")
	}
	a.initPlugins()
	if a.pluginMgr != nil {
		t.Fatal("plugins started on a read-only folder")
	}
	a.appendUICrashLog("renderer unresponsive")
	if got := dirEntries(t, dir); len(got) != len(before) {
		t.Fatalf("read-only folder changed: before %v, after %v", before, got)
	}
}

func TestSetDataRoot_RelocatesMovedVMRegistry(t *testing.T) {
	t.Setenv("REIMS_CTL_CONFIG_DIR", "")
	base := t.TempDir()
	t.Setenv("REIMS_GO_LOCATION_FILE", filepath.Join(base, "location.json"))

	oldRoot := filepath.Join(base, "old-root")
	newRoot := filepath.Join(base, "new-root")
	if err := (&config.Config{DataRoot: oldRoot}).EnsureDirs(); err != nil {
		t.Fatal(err)
	}

	// Simulate moving the entire data folder from oldRoot to newRoot:
	// reims-go.json and vms.toml inside newRoot still reference oldRoot.
	if err := (&config.Config{DataRoot: newRoot}).EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	oldCfg := config.Default()
	oldCfg.DataRoot = oldRoot
	if err := config.Save(filepath.Join(newRoot, "reims-go.json"), oldCfg); err != nil {
		t.Fatal(err)
	}
	newVMDir := filepath.Join((&config.Config{DataRoot: newRoot}).XDGDataDir(), "reims-ctl", "vms", "macos-tahoe")
	if err := os.MkdirAll(newVMDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newVMDir, "vm.toml"), []byte("disk = \"disk.qcow2\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldVMDir := filepath.Join((&config.Config{DataRoot: oldRoot}).XDGDataDir(), "reims-ctl", "vms", "macos-tahoe")
	regDir := filepath.Join((&config.Config{DataRoot: newRoot}).XDGConfigDir(), "reims-ctl")
	if err := os.MkdirAll(regDir, 0o755); err != nil {
		t.Fatal(err)
	}
	vmsToml := "[[vm]]\nname = 'macos-tahoe'\ndir = '" + strings.ReplaceAll(oldVMDir, "'", "''") + "'\n"
	if err := os.WriteFile(filepath.Join(regDir, "vms.toml"), []byte(vmsToml), 0o644); err != nil {
		t.Fatal(err)
	}

	a := &App{
		cfg:  &config.Config{DataRoot: oldRoot, Locale: "zh-CN"},
		root: dataroot.Open(oldRoot, version.Version),
	}
	noopASLR := func(context.Context, string, string) error { return nil }
	if err := a.setDataRoot(newRoot, noopASLR); err != nil {
		t.Fatalf("setDataRoot: %v", err)
	}

	vms, err := reims.ListRegisteredVMs(newRoot)
	if err != nil {
		t.Fatalf("ListRegisteredVMs: %v", err)
	}
	if len(vms) != 1 {
		t.Fatalf("got %d vms, want 1", len(vms))
	}
	if !strings.EqualFold(filepath.Clean(vms[0].Directory), filepath.Clean(newVMDir)) {
		t.Fatalf("vm dir = %q, want %q", vms[0].Directory, newVMDir)
	}
}
