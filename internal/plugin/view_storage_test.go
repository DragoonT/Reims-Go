package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestViewStorageLifecycleAndPersistence(t *testing.T) {
	root := t.TempDir()
	mgr, err := NewManager(ManagerOptions{DataRoot: root, HostVersion: "0.2.12"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mgr.Close)

	if _, found, err := mgr.ViewStorageGet("vendor.panel", "missing"); err != nil || found {
		t.Fatalf("missing value: found=%v err=%v", found, err)
	}
	want := map[string]any{"enabled": true, "count": float64(3)}
	if err := mgr.ViewStorageSet("vendor.panel", "draft", want); err != nil {
		t.Fatal(err)
	}
	if err := mgr.ViewStorageSet("vendor.panel", "alpha", "first"); err != nil {
		t.Fatal(err)
	}
	raw, found, err := mgr.ViewStorageGet("vendor.panel", "draft")
	if err != nil || !found {
		t.Fatalf("get draft: found=%v err=%v", found, err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("stored value = %#v, want %#v", got, want)
	}
	keys, err := mgr.ViewStorageList("vendor.panel")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(keys, []string{"alpha", "draft"}) {
		t.Fatalf("keys = %v", keys)
	}

	restarted, err := NewManager(ManagerOptions{DataRoot: root, HostVersion: "0.2.12"})
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	if _, found, err := restarted.ViewStorageGet("vendor.panel", "draft"); err != nil || !found {
		t.Fatalf("value did not survive restart: found=%v err=%v", found, err)
	}
	deleted, err := restarted.ViewStorageDelete("vendor.panel", "draft")
	if err != nil || !deleted {
		t.Fatalf("delete draft: deleted=%v err=%v", deleted, err)
	}
	deleted, err = restarted.ViewStorageDelete("vendor.panel", "draft")
	if err != nil || deleted {
		t.Fatalf("delete missing draft: deleted=%v err=%v", deleted, err)
	}
}

func TestViewStorageRejectsInvalidInputAndPreservesCorruptState(t *testing.T) {
	mgr, err := NewManager(ManagerOptions{DataRoot: t.TempDir(), HostVersion: "0.2.12"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mgr.Close)
	for _, key := range []string{"", " leading", "trailing ", "bad\nkey", strings.Repeat("k", maxViewStorageKeyBytes+1)} {
		if err := mgr.ViewStorageSet("vendor.panel", key, true); err == nil {
			t.Errorf("key %q was accepted", key)
		}
	}
	if err := mgr.ViewStorageSet("vendor.panel", "large", strings.Repeat("x", maxViewStorageValueBytes+1)); err == nil {
		t.Fatal("oversized value was accepted")
	}

	dir := mgr.layout.DataDir("vendor.panel")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, viewStorageFileName)
	corrupt := []byte("{not-json\n")
	if err := os.WriteFile(path, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := mgr.ViewStorageGet("vendor.panel", "draft"); err == nil {
		t.Fatal("corrupt storage was not reported")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, corrupt) {
		t.Fatal("corrupt storage was modified")
	}
}
