//go:build !linux && !darwin && !windows

package sysproxy

func newPlatform(execFunc) (Manager, error) { return nil, ErrUnsupported }
