package service

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Rayoung567/primary/core/runner"
)

func startWithProxy(t *testing.T, s *Service, port int) int {
	t.Helper()
	t.Setenv("PRIMARY_FAKE_CORE", "ok")
	t.Setenv("PRIMARY_SINGBOX", os.Args[0])
	importDemo(t, s)
	_, pid, err := s.Start(context.Background(), RunOptions{ListenPort: port, ControllerPort: port + 1000, SystemProxy: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = s.Stop() })
	return pid
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// withInProcessSupervisor makes the service run its watcher as a goroutine and
// returns a channel that closes when the watcher has finished.
func withInProcessSupervisor(s *Service) <-chan struct{} {
	done := make(chan struct{}, 8)
	s.SpawnSupervisor = func() error {
		go func() {
			_ = s.Supervise(context.Background(), 20*time.Millisecond)
			done <- struct{}{}
		}()
		return nil
	}
	return done
}

func TestSupervisorRestoresProxyWhenCoreDies(t *testing.T) {
	fake := useFakeSysProxy(t)
	s := newService(t)
	done := withInProcessSupervisor(s)
	pid := startWithProxy(t, s, 17901)

	if err := runner.Kill(pid); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("supervisor did not react to the dead core")
	}
	if len(fake.restored) != 1 || s.SystemProxyActive() {
		t.Fatalf("proxy not restored: restored=%d active=%v", len(fake.restored), s.SystemProxyActive())
	}
	st, err := s.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Running || st.StaleProxy || st.CoreExited == nil || !st.CoreExited.ProxyRestored {
		t.Errorf("status = %+v", st)
	}
	if _, err := os.Stat(s.supervisorPIDPath()); err == nil {
		t.Error("supervisor pid file left behind")
	}
}

func TestStopIsNotMistakenForACrash(t *testing.T) {
	fake := useFakeSysProxy(t)
	s := newService(t)
	done := withInProcessSupervisor(s)
	startWithProxy(t, s, 17902)

	if stopped, err := s.Stop(); err != nil || !stopped {
		t.Fatalf("stop = %v, %v", stopped, err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("supervisor still running after stop")
	}
	if len(fake.restored) != 1 {
		t.Errorf("restored %d times, want exactly once", len(fake.restored))
	}
	if st, _ := s.Status(context.Background()); st.CoreExited != nil || st.StaleProxy || st.Running {
		t.Errorf("status after a clean stop = %+v", st)
	}
	if _, err := os.Stat(s.stoppingPath()); err == nil {
		t.Error("stop marker left behind")
	}
}

func TestDeadCoreIsReportedAndRepairedWithoutWatcher(t *testing.T) {
	fake := useFakeSysProxy(t)
	s := newService(t)
	pid := startWithProxy(t, s, 17903)
	ctx := context.Background()

	if err := runner.Kill(pid); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the core to exit", func() bool { return !runner.Alive(pid) })

	st, err := s.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Running || !st.StaleProxy || !st.SystemProxy || st.CoreExited == nil || st.CoreExited.ProxyRestored {
		t.Fatalf("a dead core with the proxy on must be reported: %+v", st)
	}
	if len(fake.restored) != 0 {
		t.Fatal("status alone must not change settings")
	}

	restored, err := s.Repair()
	if err != nil || !restored || len(fake.restored) != 1 {
		t.Fatalf("repair = %v, %v (restored %d)", restored, err, len(fake.restored))
	}
	if st, _ = s.Status(ctx); st.StaleProxy || st.SystemProxy || st.CoreExited == nil || !st.CoreExited.ProxyRestored {
		t.Errorf("status after repair = %+v", st)
	}
	if again, err := s.Repair(); err != nil || again {
		t.Errorf("second repair = %v, %v", again, err)
	}

	// Starting again clears the old message.
	if _, _, err := s.Start(ctx, RunOptions{ListenPort: 17903, ControllerPort: 18903}); err != nil {
		t.Fatal(err)
	}
	if st, _ = s.Status(ctx); st.CoreExited != nil || !st.Running {
		t.Errorf("status after restart = %+v", st)
	}
}

func TestStopAfterCrashRestoresProxy(t *testing.T) {
	fake := useFakeSysProxy(t)
	s := newService(t)
	pid := startWithProxy(t, s, 17904)
	_ = runner.Kill(pid)
	waitFor(t, "the core to exit", func() bool { return !runner.Alive(pid) })

	stopped, err := s.Stop()
	if err != nil || !stopped {
		t.Fatalf("stop = %v, %v", stopped, err)
	}
	if len(fake.restored) != 1 || s.SystemProxyActive() {
		t.Errorf("restored=%d active=%v", len(fake.restored), s.SystemProxyActive())
	}
	if st, _ := s.Status(context.Background()); st.CoreExited != nil || st.StaleProxy {
		t.Errorf("status = %+v", st)
	}
}

func TestSupervisorLeavesAWatchedRestartAlone(t *testing.T) {
	fake := useFakeSysProxy(t)
	s := newService(t)
	done := withInProcessSupervisor(s)
	startWithProxy(t, s, 17905)

	// `sysproxy off` while the core keeps running: the watcher has nothing to do.
	if restored, err := s.RestoreSystemProxy(); err != nil || !restored {
		t.Fatal(restored, err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("supervisor should exit once the proxy is no longer ours")
	}
	if len(fake.restored) != 1 {
		t.Errorf("restored = %d", len(fake.restored))
	}
	if st, _ := s.Status(context.Background()); !st.Running || st.CoreExited != nil {
		t.Errorf("status = %+v", st)
	}
}
