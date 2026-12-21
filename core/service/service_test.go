package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Rayoung567/primary/core/compile"
)

// TestMain lets the test binary act as a fake sing-box (see runner tests).
func TestMain(m *testing.M) {
	if os.Getenv("PRIMARY_FAKE_CORE") != "" && len(os.Args) > 1 {
		switch os.Args[1] {
		case "version":
			fmt.Println("sing-box version 1.13.0")
			os.Exit(0)
		case "check":
			os.Exit(0)
		case "run":
			time.Sleep(time.Minute)
			os.Exit(0)
		}
	}
	os.Exit(m.Run())
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "subscriptions", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newService(t *testing.T) *Service {
	t.Helper()
	s, err := New(filepath.Join(t.TempDir(), "home"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// subscriptionServer serves body with an ETag; the mode can be flipped to
// "fail" to simulate an outage or "garbage" for an unparsable body.
func subscriptionServer(t *testing.T, body []byte) (url string, mode *atomic.Value) {
	t.Helper()
	mode = &atomic.Value{}
	mode.Store("ok")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode.Load() {
		case "fail":
			http.Error(w, "down", http.StatusBadGateway)
		case "garbage":
			_, _ = w.Write([]byte("<html>maintenance</html>"))
		default:
			if r.Header.Get("If-None-Match") == `"v1"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Subscription-Userinfo", "upload=1; download=2; total=100")
			_, _ = w.Write(body)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/sub?token=abc", mode
}

func TestImportUpdateAndRollback(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	url, mode := subscriptionServer(t, fixture(t, "uri-list.b64"))

	p, err := s.Import(ctx, "main", url, ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Subscription.Nodes) != 10 || p.Subscription.Meta.Total != 100 || p.Subscription.Meta.Name != "main" {
		t.Fatalf("imported = %d nodes, meta %+v", len(p.Subscription.Nodes), p.Subscription.Meta)
	}
	if st, _ := s.Store.LoadState(); st.Active != "main" {
		t.Errorf("first profile should become active, got %q", st.Active)
	}

	res, err := s.Update(ctx, nil, UpdateOptions{})
	if err != nil || len(res) != 1 || res[0].Err != nil || res[0].Changed {
		t.Fatalf("304 update = %+v, %v", res, err)
	}

	for _, m := range []string{"fail", "garbage"} {
		mode.Store(m)
		res, err = s.Update(ctx, []string{"main"}, UpdateOptions{})
		if err != nil || res[0].Err == nil || res[0].Nodes != 10 {
			t.Fatalf("%s update = %+v, %v", m, res, err)
		}
		if strings.Contains(res[0].Err.Error(), "token=abc") {
			t.Errorf("error leaks token: %v", res[0].Err)
		}
		kept, _ := s.Store.LoadProfile("main")
		if len(kept.Subscription.Nodes) != 10 || kept.LastError == "" {
			t.Errorf("%s: previous subscription not kept: %d nodes, lastError=%q", m, len(kept.Subscription.Nodes), kept.LastError)
		}
	}

	mode.Store("ok")
	if res, _ = s.Update(ctx, nil, UpdateOptions{}); res[0].Err != nil {
		t.Fatal(res[0].Err)
	}
	if healed, _ := s.Store.LoadProfile("main"); healed.LastError != "" {
		t.Errorf("lastError not cleared: %q", healed.LastError)
	}
}

func TestImportFileAndProfileManagement(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "clash.yaml")
	if err := os.WriteFile(file, fixture(t, "clash.yaml"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Import(ctx, "local", file, ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Import(ctx, "forced", file, ImportOptions{Format: "base64uri"}); err == nil {
		t.Error("forcing the wrong format should fail")
	}
	if _, err := s.Import(ctx, "../evil", file, ImportOptions{}); err == nil {
		t.Error("invalid name accepted")
	}
	res, err := s.Update(ctx, nil, UpdateOptions{})
	if err != nil || !res[0].Skipped {
		t.Errorf("file profile update = %+v, %v", res, err)
	}

	if _, err := s.Import(ctx, "second", file, ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := s.Use("second"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("second"); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.Store.LoadState(); st.Active != "local" {
		t.Errorf("active after remove = %q", st.Active)
	}
	if err := s.Use("nope"); err == nil {
		t.Error("Use of unknown profile should fail")
	}
}

func TestResolveNode(t *testing.T) {
	s := newService(t)
	file := filepath.Join(t.TempDir(), "clash.yaml")
	_ = os.WriteFile(file, fixture(t, "clash.yaml"), 0o600)
	p, err := s.Import(context.Background(), "x", file, ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"Clash Hy2": "Clash Hy2",
		"6":         "Clash Hy2",
		"hy2":       "Clash Hy2",
		"reality":   "Clash VLESS Reality",
		"auto":      compile.SelectAuto,
	}
	for in, want := range cases {
		if got, err := ResolveNode(p.Subscription, in); err != nil || got != want {
			t.Errorf("ResolveNode(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"clash", "nothing", "0", "99"} {
		if _, err := ResolveNode(p.Subscription, in); err == nil {
			t.Errorf("ResolveNode(%q) should fail", in)
		}
	}
}

func TestStartStatusSelectStop(t *testing.T) {
	t.Setenv("PRIMARY_FAKE_CORE", "ok")
	t.Setenv("PRIMARY_SINGBOX", os.Args[0])
	s := newService(t)
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "clash.yaml")
	_ = os.WriteFile(file, fixture(t, "clash.yaml"), 0o600)
	if _, err := s.Import(ctx, "demo", file, ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Select(ctx, "", "Clash SS"); err != nil {
		t.Fatal(err)
	}

	prep, pid, err := s.Start(ctx, RunOptions{ListenPort: 17890, ControllerPort: 19090})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	if pid == 0 || prep.CoreVersion != "1.13.0" || prep.ListenPort != 17890 {
		t.Errorf("prep = %+v pid=%d", prep, pid)
	}
	cfg, err := os.ReadFile(s.Store.ConfigPath())
	if err != nil || !strings.Contains(string(cfg), `"listen_port": 17890`) || !strings.Contains(string(cfg), `"default": "Clash SS"`) {
		t.Errorf("config not written as expected: %v", err)
	}

	if _, _, err := s.Start(ctx, RunOptions{}); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Errorf("second start err = %v", err)
	}
	st, err := s.Status(ctx)
	if err != nil || !st.Running || st.PID != pid || st.Profile != "demo" || st.ListenPort != 17890 {
		t.Errorf("status = %+v, %v", st, err)
	}

	stopped, err := s.Stop()
	if err != nil || !stopped {
		t.Fatalf("stop = %v, %v", stopped, err)
	}
	if st, _ := s.Status(ctx); st.Running {
		t.Error("still running after stop")
	}
}

func TestSelectedNodeMissingFallsBackToAuto(t *testing.T) {
	s := newService(t)
	file := filepath.Join(t.TempDir(), "clash.yaml")
	_ = os.WriteFile(file, fixture(t, "clash.yaml"), 0o600)
	p, _ := s.Import(context.Background(), "demo", file, ImportOptions{})
	p.Selected = "Removed Node"
	_ = s.Store.SaveProfile(p)
	out, _, err := s.Compile(RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Selected != compile.TagAuto {
		t.Errorf("selected = %q", out.Selected)
	}
}
