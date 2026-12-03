//go:build !windows

package host

import (
	"context"
	"errors"
)

func ApplyQEMUASLR(_, _ string) error {
	return errors.New("QEMU ASLR requires Windows")
}

func SyncQEMUASLR(_ context.Context, runtimesDir, qemuPath string) error {
	if qemuPath == "" {
		return nil
	}
	return ApplyQEMUASLR(runtimesDir, qemuPath)
}
