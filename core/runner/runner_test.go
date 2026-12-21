package runner

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestMain lets the test binary double as a fake sing-box: when
// PRIMARY_FAKE_CORE is set it implements "version", "check" and "run".
func TestMain(m *testing.M) {
	if mode := os.Getenv("PRIMARY_FAKE_CORE"); mode != "" && len(os.Args) > 1 {
		switch os.Args[1] {
		case "version":
			fmt.Println("sing-box version 1.13.2\n\nEnvironment: go1.x")
			os.Exit(0)
		case "check":
			if mode == "reject" {
				fmt.Fprintln(os.Stderr, "\x1b[31mFATAL\x1b[0m bad config")
				os.Exit(1)
			}
			os.Exit(0)
		case "run":
			if mode == "crash" {
				fmt.Fprintln(os.Stderr, "boom")
				os.Exit(3)
			}
			fmt.Println("fake core running")
			time.Sleep(time.Minute)
			os.Exit(0)
		}
	}
	os.Exit(m.Run())
}

func fakeCore(t *testing.T, mode string) *SingBox {
	t.Helper()
	t.Setenv("PRIMARY_FAKE_CORE", mode)
	return &SingBox{Binary: os.Args[0]}
}

func TestVersionAtLeast(t *testing.T) {
	cases := []struct {
		v, min string
		want   bool
	}{
		{"1.12.0", "1.12.0", true},
		{"1.12.3", "1.12.0", true},
		{"1.11.9", "1.12.0", false},
		{"1.14.10", "1.12.0", true},
		{"2.0.0", "1.12.0", true},
		{"1.15.0-beta.4", "1.12.0", true},
		{"v1.12", "1.12.0", true},
		{"0.9.0", "1.12.0", false},
	}
	for _, c := range cases {
		got, err := VersionAtLeast(c.v, c.min)
		if err != nil || got != c.want {
			t.Errorf("VersionAtLeast(%q,%q) = %v, %v; want %v", c.v, c.min, got, err, c.want)
		}
	}
	if _, err := VersionAtLeast("garbage", "1.12.0"); err == nil {
		t.Error("expected error for garbage version")
	}
}

func TestVersionAndCheck(t *testing.T) {
	c := fakeCore(t, "ok")
	v, err := c.EnsureSupported(context.Background())
	if err != nil || v != "1.13.2" {
		t.Fatalf("version = %q, %v", v, err)
	}
	if err := c.Check(context.Background(), "x.json"); err != nil {
		t.Fatal(err)
	}
	c = fakeCore(t, "reject")
	err = c.Check(context.Background(), "x.json")
	if err == nil || !strings.Contains(err.Error(), "bad config") || strings.Contains(err.Error(), "\x1b") {
		t.Errorf("check error = %q", err)
	}
}

func TestLocate(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "my-singbox")
	if err := os.WriteFile(bin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if p, err := Locate(bin, ""); err != nil || p != bin {
		t.Errorf("explicit: %q %v", p, err)
	}
	t.Setenv(EnvBinary, bin)
	if p, err := Locate("", ""); err != nil || p != bin {
		t.Errorf("env: %q %v", p, err)
	}
	t.Setenv(EnvBinary, filepath.Join(dir, "missing"))
	if _, err := Locate("", ""); err == nil {
		t.Error("expected error for missing env binary")
	}
	t.Setenv(EnvBinary, "")
	t.Setenv("PATH", t.TempDir())
	if _, err := Locate("", t.TempDir()); err == nil {
		t.Error("expected not found error")
	}
}

func TestStartStop(t *testing.T) {
	c := fakeCore(t, "ok")
	dir := t.TempDir()
	cfg, logPath, pidPath := filepath.Join(dir, "config.json"), filepath.Join(dir, "core.log"), filepath.Join(dir, "core.pid")
	if err := os.WriteFile(cfg, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	pid, err := c.Start(cfg, logPath, pidPath)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Running(pidPath)
	if err != nil || p == nil || p.PID != pid {
		t.Fatalf("Running = %+v, %v", p, err)
	}
	stopped, err := Stop(pidPath, 5*time.Second)
	if err != nil || !stopped {
		t.Fatalf("Stop = %v, %v", stopped, err)
	}
	if p, _ := Running(pidPath); p != nil {
		t.Errorf("still running after stop: %+v", p)
	}
	if stopped, err := Stop(pidPath, time.Second); err != nil || stopped {
		t.Errorf("second Stop = %v, %v", stopped, err)
	}
	if b, _ := os.ReadFile(logPath); !strings.Contains(string(b), "fake core running") {
		t.Errorf("log = %q", b)
	}
}

func TestStartDetectsCrash(t *testing.T) {
	c := fakeCore(t, "crash")
	dir := t.TempDir()
	_, err := c.Start("cfg.json", filepath.Join(dir, "core.log"), filepath.Join(dir, "core.pid"))
	if err == nil || !strings.Contains(err.Error(), "exited immediately") {
		t.Errorf("err = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "core.pid")); statErr == nil {
		t.Error("pid file written for crashed core")
	}
}

func TestStalePIDFileIsRemoved(t *testing.T) {
	pidPath := filepath.Join(t.TempDir(), "core.pid")
	if err := WritePID(pidPath, PIDFile{PID: 2147483646, Config: "x"}); err != nil {
		t.Fatal(err)
	}
	if p, err := Running(pidPath); p != nil || err != nil {
		t.Errorf("Running = %+v, %v", p, err)
	}
	if _, err := os.Stat(pidPath); err == nil {
		t.Error("stale pid file not removed")
	}
}

func TestRunForegroundStopsOnCancel(t *testing.T) {
	c := fakeCore(t, "ok")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx, "cfg.json", io.Discard, io.Discard) }()
	time.Sleep(500 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run returned %v after cancel", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
}

func TestController(t *testing.T) {
	var gotAuth, gotBody, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.Path
		switch r.Method {
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			gotBody = string(b)
			w.WriteHeader(http.StatusNoContent)
		default:
			if strings.HasSuffix(r.URL.Path, "/delay") {
				fmt.Fprint(w, `{"delay": 123}`)
				return
			}
			fmt.Fprint(w, `{"now": "node-1"}`)
		}
	}))
	defer srv.Close()
	c := &Controller{Addr: strings.TrimPrefix(srv.URL, "http://"), Secret: "s3"}
	ctx := context.Background()

	if err := c.Select(ctx, "proxy", "My Node"); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer s3" || gotPath != "/proxies/proxy" || gotBody != `{"name":"My Node"}` {
		t.Errorf("auth=%q path=%q body=%q", gotAuth, gotPath, gotBody)
	}
	if now, err := c.Selected(ctx, "proxy"); err != nil || now != "node-1" {
		t.Errorf("Selected = %q, %v", now, err)
	}
	if d, err := c.Delay(ctx, "node-1", "https://example.com", time.Second); err != nil || d != 123 {
		t.Errorf("Delay = %d, %v", d, err)
	}
}
