//go:build !windows

package bundled

import "os/exec"

// prepareChild is a Windows concern; elsewhere a helper inherits the caller's
// terminal, which is exactly what is wanted.
func prepareChild(*exec.Cmd, bool) {}
