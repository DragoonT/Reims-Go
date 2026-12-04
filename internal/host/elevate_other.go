//go:build !windows

package host

import (
	"context"
	"fmt"
	"runtime"
)

// RunElevatedAction is only available on Windows.
func RunElevatedAction(_ context.Context, action, _ string) (ElevationResult, error) {
	if _, ok := LookupElevationAction(action); !ok {
		return ElevationResult{Action: action}, fmt.Errorf("unsupported elevation action %q", action)
	}
	return ElevationResult{Action: action}, fmt.Errorf("elevated actions are a Windows feature (current OS: %s)", runtime.GOOS)
}
