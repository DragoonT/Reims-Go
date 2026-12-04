package macosdriver

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/driver"
)

func TestReimsMacOSDriverValidateCreateRejectsLeftoverDir(t *testing.T) {
	cfg := config.Config{DataRoot: t.TempDir()}
	leftover := filepath.Join(cfg.XDGDataDir(), "reims-ctl", "vms", "macos-tahoe2")
	if err := os.MkdirAll(leftover, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(leftover, "vm.toml"), []byte("name = \"macos-tahoe2\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := NewReimsMacOSDriver(func() config.Config { return cfg })
	issues := d.ValidateCreate(context.Background(), driver.CreateRequest{
		Name: "macos-tahoe2",
		Options: map[string]any{
			"cpus":      2,
			"memory":    "4G",
			"disk_size": "64G",
		},
	})
	found := false
	for _, is := range issues {
		if is.Field == "dir" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected dir validation issue for leftover VM folder, got %+v", issues)
	}
}

func TestReimsMacOSDriverCreatePreservesAbortedDirWhenListFails(t *testing.T) {
	d := newFakeRuntimeDriver(t)
	cfg := d.getConfig()
	// Remove fake-ctl.json so `reims-ctl list --json` fails.
	if err := os.Remove(filepath.Join(cfg.XDGDataDir(), fakeCtlFixture)); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "custom-aborted")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, ".reims-ctl-creating"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	keepFile := filepath.Join(target, "important.txt")
	if err := os.WriteFile(keepFile, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	err := d.Create(context.Background(), driver.CreateRequest{
		Name: "new-mac",
		Dir:  target,
	}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "check existing VMs") {
		t.Fatalf("Create err = %v, want list failure error", err)
	}
	if _, statErr := os.Stat(keepFile); statErr != nil {
		t.Fatalf("target directory must not be deleted when list fails: %v", statErr)
	}
}

func TestReimsMacOSDriverCreateProtectsRegisteredVMInAbortedDir(t *testing.T) {
	d := newFakeRuntimeDriver(t)
	vms, err := d.List(context.Background())
	if err != nil || len(vms) == 0 {
		t.Fatalf("List = %+v, %v", vms, err)
	}
	parent := filepath.Dir(vms[0].Directory)
	marker := filepath.Join(parent, ".reims-ctl-creating")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	err = d.Create(context.Background(), driver.CreateRequest{
		Name: "new-mac",
		Dir:  parent,
	}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected Create to reject aborted dir holding registered VMs")
	}
	if _, statErr := os.Stat(vms[0].Directory); statErr != nil {
		t.Fatalf("registered VM dir %s must not be removed: %v", vms[0].Directory, statErr)
	}
}
