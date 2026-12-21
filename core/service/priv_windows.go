package service

// checkTunPrivileges is a no-op on Windows: sing-box reports a clear error
// itself when it is not started from an elevated prompt.
func checkTunPrivileges() error { return nil }
