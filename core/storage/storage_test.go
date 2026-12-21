package storage

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Rayoung567/primary/core/ir"
)

func TestProfileRoundTrip(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "home"))
	if err != nil {
		t.Fatal(err)
	}
	sub := ir.New("clash")
	sub.Nodes = []ir.Node{{Name: "a", Protocol: ir.ProtocolTrojan, Server: "x.example.com", Port: 443, Trojan: &ir.Trojan{Password: "p"}}}
	p := &Profile{Name: "work", URL: "https://example.com/sub?token=t", UpdatedAt: time.Unix(1700000000, 0).UTC(), Subscription: sub}
	if err := s.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadProfile("work")
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != p.URL || len(got.Subscription.Nodes) != 1 || got.Subscription.Nodes[0].Trojan.Password != "p" {
		t.Errorf("round trip mismatch: %+v", got)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(filepath.Join(s.Dir, "profiles", "work.json"))
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("profile mode = %v, want 0600", fi.Mode().Perm())
		}
	}

	list, err := s.ListProfiles()
	if err != nil || len(list) != 1 || list[0].Name != "work" {
		t.Errorf("list = %v, %v", list, err)
	}
	if err := s.DeleteProfile("work"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadProfile("work"); !errors.Is(err, ErrNotFound) {
		t.Errorf("after delete: %v", err)
	}
	if err := s.DeleteProfile("work"); !errors.Is(err, ErrNotFound) {
		t.Errorf("double delete: %v", err)
	}
}

func TestValidateName(t *testing.T) {
	for _, ok := range []string{"a", "work", "my-sub_1.2"} {
		if err := ValidateName(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "../x", "a/b", `a\b`, ".hidden", "a b", "名字"} {
		if err := ValidateName(bad); err == nil {
			t.Errorf("%q should be invalid", bad)
		}
	}
	s, _ := Open(t.TempDir())
	if _, err := s.LoadProfile("../state"); err == nil {
		t.Error("path traversal accepted")
	}
}

func TestState(t *testing.T) {
	s, _ := Open(t.TempDir())
	st, err := s.LoadState()
	if err != nil || st.Active != "" {
		t.Fatalf("empty state: %+v %v", st, err)
	}
	if err := s.SaveState(&State{Active: "work", ListenPort: 1234}); err != nil {
		t.Fatal(err)
	}
	st, _ = s.LoadState()
	if st.Active != "work" || st.ListenPort != 1234 {
		t.Errorf("state = %+v", st)
	}
}

func TestDefaultDirEnv(t *testing.T) {
	t.Setenv(EnvHome, "/tmp/custom-primary")
	if d, _ := DefaultDir(); d != "/tmp/custom-primary" {
		t.Errorf("dir = %q", d)
	}
}

func TestSettingsDefaultsAndRoundTrip(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "home"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadSettings()
	if err != nil || *got != DefaultSettings() {
		t.Fatalf("defaults = %+v, %v", got, err)
	}
	got.Mode, got.AutoUpdateHours = ModeTun, 0
	if err := s.SaveSettings(got); err != nil {
		t.Fatal(err)
	}
	back, err := s.LoadSettings()
	if err != nil || back.Mode != ModeTun || back.AutoUpdateHours != 0 || !back.CloseToTray {
		t.Fatalf("round trip = %+v, %v", back, err)
	}
	for _, bad := range []Settings{{Mode: "vpn"}, {Mode: ModeProxy, AutoUpdateHours: -1}, {Mode: ModeProxy, AutoUpdateHours: 100000}} {
		if err := s.SaveSettings(&bad); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	// A hand-edited file with only some keys keeps the other defaults.
	if err := os.WriteFile(filepath.Join(s.Dir, "settings.json"), []byte(`{"mode":"system"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	partial, err := s.LoadSettings()
	if err != nil || partial.Mode != ModeSystem || partial.AutoUpdateHours != DefaultAutoUpdateHours {
		t.Errorf("partial = %+v, %v", partial, err)
	}
}
