package runner

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/Rayoung567/primary/core/storage"
)

// PIDFile is the content of the pid file of a background core.
type PIDFile struct {
	PID    int    `json:"pid"`
	Config string `json:"config"`
}

// WritePID records a background core.
func WritePID(path string, p PIDFile) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return storage.WriteFileAtomic(path, b)
}

// ReadPID reads the pid file. It returns (nil, nil) when none exists.
func ReadPID(path string) (*PIDFile, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var p PIDFile
	if err := json.Unmarshal(b, &p); err != nil || p.PID <= 0 {
		return nil, fmt.Errorf("corrupt pid file %s", path)
	}
	return &p, nil
}

// Running returns the recorded background core if its process is still alive.
// A stale pid file (dead process, or a PID reused by an unrelated program) is
// removed and reported as not running.
func Running(pidPath string) (*PIDFile, error) {
	p, err := ReadPID(pidPath)
	if err != nil || p == nil {
		return nil, err
	}
	if !processAlive(p.PID) || !processLooksLike(p.PID, p.Config) {
		_ = os.Remove(pidPath)
		return nil, nil
	}
	return p, nil
}

// Stop terminates the background core, waiting up to timeout for a graceful
// exit before killing it. It returns false when nothing was running.
func Stop(pidPath string, timeout time.Duration) (bool, error) {
	p, err := Running(pidPath)
	if err != nil || p == nil {
		return false, err
	}
	proc, err := os.FindProcess(p.PID)
	if err != nil {
		return false, err
	}
	if err := interrupt(proc); err != nil && processAlive(p.PID) {
		return false, fmt.Errorf("signalling pid %d: %w", p.PID, err)
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !processAlive(p.PID) {
			_ = os.Remove(pidPath)
			return true, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err := proc.Kill(); err != nil && processAlive(p.PID) {
		return false, fmt.Errorf("killing pid %d: %w", p.PID, err)
	}
	_ = os.Remove(pidPath)
	return true, nil
}
