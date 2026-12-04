package macosdriver

import "testing"

func TestCloneSSHPort(t *testing.T) {
	never := func(int) bool { return false }
	all := func(int) bool { return true }
	for _, tt := range []struct {
		name       string
		sourcePort int
		inUse      func(int) bool
		want       int
	}{
		{"source without forwarding stays off", 0, never, 0},
		{"next free port after the source", 2222, never, 2223},
		{"skips ports that are already bound", 2222, func(p int) bool { return p <= 2225 }, 2226},
		{"falls back when the range is exhausted", 65533, all, 65534},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := cloneSSHPort(tt.sourcePort, tt.inUse); got != tt.want {
				t.Fatalf("cloneSSHPort(%d) = %d, want %d", tt.sourcePort, got, tt.want)
			}
		})
	}
}
