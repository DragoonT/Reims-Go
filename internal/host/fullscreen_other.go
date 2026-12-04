//go:build !windows

package host

import "errors"

// IsProcessTreeWindowFullscreen is not implemented off Windows.
func IsProcessTreeWindowFullscreen([]uint32) bool { return false }

// ToggleProcessTreeWindowFullscreen is not implemented off Windows.
func ToggleProcessTreeWindowFullscreen([]uint32) (bool, error) {
	return false, errors.New("toggling a VM window's full screen mode is only supported on Windows")
}
