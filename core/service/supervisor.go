package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Rayoung567/primary/core/runner"
	"github.com/Rayoung567/primary/core/storage"
)

// SuperviseInterval is how often the supervisor looks at the core.
const SuperviseInterval = 500 * time.Millisecond

// ExitNote records that the background core went away without being stopped
// by the user, and whether the system proxy was put back afterwards. It stays
// until the next start or stop so front ends can tell the user.
type ExitNote struct {
	At            time.Time `json:"at"`
	ProxyRestored bool      `json:"proxy_restored"`
}

func (s *Service) supervisorPIDPath() string {
	return filepath.Join(s.Store.RunDir(), "supervisor.pid")
}
func (s *Service) stoppingPath() string { return filepath.Join(s.Store.RunDir(), "stopping") }
func (s *Service) exitNotePath() string { return filepath.Join(s.Store.RunDir(), "exited.json") }

func (s *Service) loadExitNote() *ExitNote {
	b, err := os.ReadFile(s.exitNotePath())
	if err != nil {
		return nil
	}
	var n ExitNote
	if json.Unmarshal(b, &n) != nil || n.At.IsZero() {
		return nil
	}
	return &n
}

func (s *Service) saveExitNote(n ExitNote) {
	if b, err := json.Marshal(n); err == nil {
		_ = storage.WriteFileAtomic(s.exitNotePath(), b)
	}
}

// noteExit records an unexpected exit unless one is already recorded.
func (s *Service) noteExit() *ExitNote {
	if n := s.loadExitNote(); n != nil {
		return n
	}
	n := ExitNote{At: time.Now().UTC().Truncate(time.Second)}
	s.saveExitNote(n)
	return &n
}

func (s *Service) clearExitState() {
	_ = os.Remove(s.exitNotePath())
}

// repairLeftovers puts the system proxy back when this tool had changed it
// and the core is gone, and records that on the exit note. It returns whether
// settings were restored.
func (s *Service) repairLeftovers() (bool, error) {
	if !s.SystemProxyActive() {
		return false, nil
	}
	if run, err := runner.Running(s.Store.PIDPath()); err != nil || run != nil {
		return false, err
	}
	restored, err := s.RestoreSystemProxy()
	if restored {
		n := s.noteExit()
		n.ProxyRestored = true
		s.saveExitNote(*n)
	}
	return restored, err
}

// Repair restores a system proxy left behind by a core that died, and reports
// whether anything was restored. It does nothing while the core is running.
func (s *Service) Repair() (bool, error) { return s.repairLeftovers() }

// Supervise watches the background core and, if it exits without `stop`
// having been called, restores the system proxy so the internet keeps
// working. It returns when the core is gone, a different core took over, the
// system proxy is no longer ours to restore, or ctx is cancelled.
func (s *Service) Supervise(ctx context.Context, interval time.Duration) error {
	run, err := runner.Running(s.Store.PIDPath())
	if err != nil {
		return err
	}
	if err := storage.WriteFileAtomic(s.supervisorPIDPath(), []byte(strconv.Itoa(os.Getpid()))); err != nil {
		return err
	}
	defer func() {
		if b, err := os.ReadFile(s.supervisorPIDPath()); err == nil && strings.TrimSpace(string(b)) == strconv.Itoa(os.Getpid()) {
			_ = os.Remove(s.supervisorPIDPath())
		}
	}()
	watched := 0
	if run != nil {
		watched = run.PID
	}
	for {
		if run == nil {
			if _, err := os.Stat(s.stoppingPath()); err == nil {
				return nil
			}
			if !s.SystemProxyActive() {
				return nil
			}
			s.noteExit()
			_, err := s.repairLeftovers()
			return err
		}
		if run.PID != watched || !s.SystemProxyActive() {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(interval):
		}
		if run, err = runner.Running(s.Store.PIDPath()); err != nil {
			return err
		}
	}
}

func (s *Service) supervisorRunning() bool {
	b, err := os.ReadFile(s.supervisorPIDPath())
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	return err == nil && runner.Alive(pid)
}

// ensureSupervisor starts the watcher process once the core is running with
// the system proxy on. It is best effort: without it the proxy is still
// restored by `stop`, `status --repair` and the next `start`.
func (s *Service) ensureSupervisor() {
	if s.SpawnSupervisor == nil || s.supervisorRunning() {
		return
	}
	if run, _ := runner.Running(s.Store.PIDPath()); run == nil {
		return
	}
	_ = s.SpawnSupervisor()
}

// waitSupervisorGone gives the watcher a moment to notice a deliberate stop.
func (s *Service) waitSupervisorGone(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) && s.supervisorRunning() {
		time.Sleep(50 * time.Millisecond)
	}
}

// SpawnSupervisorProcess runs `primary supervise` as a detached process. The
// command line front end installs it as Service.SpawnSupervisor.
func (s *Service) SpawnSupervisorProcess() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir, err := filepath.Abs(s.Store.Dir)
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "--home", dir, "supervise")
	runner.Detach(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting the proxy watcher: %w", err)
	}
	return cmd.Process.Release()
}
