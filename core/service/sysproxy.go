package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Rayoung567/primary/core/runner"
	"github.com/Rayoung567/primary/core/storage"
	"github.com/Rayoung567/primary/core/sysproxy"
)

// newSysProxy is replaced in tests.
var newSysProxy = sysproxy.New

// sysProxyRecord is what is kept on disk while the system proxy is pointed at
// us, so the previous settings can be restored even after a crash.
type sysProxyRecord struct {
	Mechanism string          `json:"mechanism"`
	Snapshot  json.RawMessage `json:"snapshot"`
}

func (s *Service) sysProxyPath() string {
	return filepath.Join(s.Store.RunDir(), "sysproxy.json")
}

// SystemProxyActive reports whether this tool has changed the system proxy
// settings and not yet restored them.
func (s *Service) SystemProxyActive() bool {
	_, err := os.Stat(s.sysProxyPath())
	return err == nil
}

// EnableSystemProxy points the operating system's proxy settings at the local
// proxy. The previous settings are saved and brought back by
// RestoreSystemProxy. It is safe to call repeatedly; the original settings
// are only captured once.
func (s *Service) EnableSystemProxy(host string, port int) error {
	mgr, err := newSysProxy()
	if err != nil {
		return err
	}
	snapshot, err := mgr.Enable(sysproxy.Settings{Host: host, Port: port})
	if snapshot != nil && !s.SystemProxyActive() {
		rec, merr := json.Marshal(sysProxyRecord{Mechanism: mgr.Name(), Snapshot: snapshot})
		if merr != nil {
			return merr
		}
		if werr := storage.WriteFileAtomic(s.sysProxyPath(), rec); werr != nil {
			return werr
		}
	}
	return err
}

// RestoreSystemProxy undoes EnableSystemProxy. It returns false when there was
// nothing to restore.
func (s *Service) RestoreSystemProxy() (bool, error) {
	b, err := os.ReadFile(s.sysProxyPath())
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var rec sysProxyRecord
	if err := json.Unmarshal(b, &rec); err != nil {
		return false, fmt.Errorf("corrupt %s: %w", s.sysProxyPath(), err)
	}
	mgr, err := newSysProxy()
	if err != nil {
		return false, err
	}
	if err := mgr.Restore(rec.Snapshot); err != nil {
		return false, err
	}
	return true, os.Remove(s.sysProxyPath())
}

// cleanupStaleSystemProxy restores leftover system proxy settings when the
// core is not running (e.g. after a crash or reboot).
func (s *Service) cleanupStaleSystemProxy() {
	if !s.SystemProxyActive() {
		return
	}
	if run, _ := runner.Running(s.Store.PIDPath()); run == nil {
		_, _ = s.RestoreSystemProxy()
	}
}
