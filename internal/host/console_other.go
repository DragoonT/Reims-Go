//go:build !windows

package host

import "os/exec"

// HideConsole does nothing: only Windows opens console windows.
func HideConsole(*exec.Cmd) {}
