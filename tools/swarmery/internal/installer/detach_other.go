//go:build !unix

package installer

import "io"

// detachedRestart has no detached form off unix: the service backends exist
// only for launchd and systemd, so nil keeps the inline restart.
func detachedRestart(_, _ string, _ io.Writer) func() error { return nil }
