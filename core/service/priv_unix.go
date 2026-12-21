//go:build !windows

package service

import (
	"errors"
	"os"
)

// checkTunPrivileges fails early with an actionable message instead of
// letting sing-box fail with a permission error.
func checkTunPrivileges() error {
	if os.Geteuid() != 0 {
		return errors.New("TUN mode needs administrator privileges: re-run with sudo and the same --home (e.g. `sudo primary --home \"$HOME/.config/primary\" start --tun`)")
	}
	return nil
}
