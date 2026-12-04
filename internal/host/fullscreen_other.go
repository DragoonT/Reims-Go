//go:build !windows

package host

import "errors"

// IsProcessWindowFullscreen is not implemented off Windows.
func IsProcessWindowFullscreen(uint32) bool { return false }

// IsProcessTreeWindowFullscreen is not implemented off Windows.
func IsProcessTreeWindowFullscreen([]uint32) bool { return false }

// ToggleProcessWindowFullscreen is not implemented off Windows.
func ToggleProcessWindowFullscreen(uint32) (bool, error) {
	return false, errors.New("toggling a VM window's full screen mode is only supported on Windows")
}

// ToggleProcessTreeWindowFullscreen is not implemented off Windows.
func ToggleProcessTreeWindowFullscreen([]uint32) (bool, error) {
	return false, errors.New("toggling a VM window's full screen mode is only supported on Windows")
}
