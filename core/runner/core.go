// Package runner manages a proxy core process. The Core interface keeps the
// rest of the application independent of which core is used; sing-box is the
// only implementation today.
package runner

import (
	"context"
	"io"
)

// Core is a proxy core that can validate a configuration and run it.
type Core interface {
	// Name identifies the core, e.g. "sing-box".
	Name() string
	// Version returns the core's version string, e.g. "1.12.3".
	Version(ctx context.Context) (string, error)
	// Check validates a configuration file without running it.
	Check(ctx context.Context, configPath string) error
	// Run runs the core in the foreground until it exits or ctx is cancelled,
	// in which case the core is asked to shut down gracefully.
	Run(ctx context.Context, configPath string, stdout, stderr io.Writer) error
	// Start launches the core detached from this process and returns its PID.
	// Output is appended to logPath. The PID is written to pidPath.
	Start(configPath, logPath, pidPath string) (int, error)
}
