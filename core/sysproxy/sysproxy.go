// Package sysproxy points the operating system's proxy settings at the local
// proxy and restores the previous settings afterwards. It needs no elevated
// privileges on any supported platform.
package sysproxy

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrUnsupported means the platform or desktop has no supported mechanism.
var ErrUnsupported = errors.New("system proxy is not supported here")

// Settings is the local proxy to point the system at. It speaks HTTP and
// SOCKS on the same port (sing-box "mixed" inbound).
type Settings struct {
	Host string
	Port int
}

// Manager switches system proxy settings.
type Manager interface {
	// Name describes the mechanism, e.g. "gsettings".
	Name() string
	// Enable applies s and returns an opaque snapshot of the previous
	// settings that Restore understands.
	Enable(s Settings) (snapshot []byte, err error)
	// Restore puts back the settings captured by Enable.
	Restore(snapshot []byte) error
}

// execFunc runs a command and returns its combined output. It is replaced in
// tests.
type execFunc func(name string, args ...string) ([]byte, error)

func realExec(name string, args ...string) ([]byte, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

// New returns the manager for the current platform.
func New() (Manager, error) { return newPlatform(realExec) }
