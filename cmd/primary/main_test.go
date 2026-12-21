package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(t *testing.T, home string, args ...string) (string, error) {
	t.Helper()
	cmd := newRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(append([]string{"--home", home}, args...))
	err := cmd.Execute()
	return out.String(), err
}

func TestCLIImportListExportSelect(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	fixture := filepath.Join("..", "..", "testdata", "subscriptions", "uri-list.b64")

	out, err := runCLI(t, home, "import", "demo", fixture)
	if err != nil || !strings.Contains(out, `imported "demo": 10 nodes`) {
		t.Fatalf("import: %q, %v", out, err)
	}
	out, err = runCLI(t, home, "list")
	if err != nil || !strings.Contains(out, "demo") || !strings.Contains(out, "base64uri") {
		t.Fatalf("list: %q, %v", out, err)
	}
	out, err = runCLI(t, home, "list", "demo")
	if err != nil || !strings.Contains(out, "VLESS Reality") || strings.Contains(out, "test-password") {
		t.Fatalf("list nodes: %q, %v", out, err)
	}
	if out, err = runCLI(t, home, "select", "hysteria"); err != nil || !strings.Contains(out, `"Hysteria2"`) {
		t.Fatalf("select: %q, %v", out, err)
	}
	cfgFile := filepath.Join(t.TempDir(), "config.json")
	if _, err = runCLI(t, home, "export", "-o", cfgFile, "--port", "8080"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(cfgFile)
	if !strings.Contains(string(b), `"listen_port": 8080`) || !strings.Contains(string(b), `"default": "Hysteria2"`) {
		t.Errorf("export content unexpected:\n%s", b)
	}
	out, err = runCLI(t, home, "status")
	if err != nil || !strings.Contains(out, "not running") || !strings.Contains(out, "Hysteria2") {
		t.Errorf("status: %q, %v", out, err)
	}
	if _, err = runCLI(t, home, "list", "missing"); err == nil {
		t.Error("expected error for unknown profile")
	}
}

func TestCLIOtherFormatsAndOwnFormatExport(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	dir := filepath.Join("..", "..", "testdata", "subscriptions")
	for name, want := range map[string]string{
		"sb":  `imported "sb": 4 nodes (singbox)`,
		"sip": `imported "sip": 2 nodes (sip008)`,
		"own": `imported "own": 10 nodes (primary)`,
	} {
		file := map[string]string{"sb": "singbox.json", "sip": "sip008.json", "own": "primary.json"}[name]
		if out, err := runCLI(t, home, "import", name, filepath.Join(dir, file)); err != nil || !strings.Contains(out, want) {
			t.Fatalf("import %s: %q, %v", name, out, err)
		}
	}
	out, err := runCLI(t, home, "export", "--format", "primary", "-p", "sip")
	if err != nil || !strings.Contains(out, `"format": "primary.subscription"`) || !strings.Contains(out, "SIP008 Basic") {
		t.Fatalf("export primary: %q, %v", out, err)
	}
	if _, err = runCLI(t, home, "export", "--format", "yaml"); err == nil {
		t.Error("unknown export format accepted")
	}
	out, err = runCLI(t, home, "export", "--tun", "-p", "sip")
	if err != nil || !strings.Contains(out, `"type": "tun"`) {
		t.Errorf("export --tun: %v", err)
	}
	if _, err = runCLI(t, home, "start", "--tun", "--system-proxy"); err == nil || !strings.Contains(err.Error(), "alternatives") {
		t.Errorf("tun + system-proxy: %v", err)
	}
}

func TestFormatUsage(t *testing.T) {
	if got := formatBytes(1536); got != "1.5 KiB" {
		t.Errorf("formatBytes = %q", got)
	}
}

func TestCLISettingsAndJSONOutputs(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	out, err := runCLI(t, home, "settings", "--json")
	quotedHome, _ := json.Marshal(home)
	if err != nil || !strings.Contains(out, `"mode": "proxy"`) || !strings.Contains(out, `"auto_update_hours": 12`) || !strings.Contains(out, string(quotedHome)) {
		t.Fatalf("settings defaults: %q, %v", out, err)
	}
	if out, err = runCLI(t, home, "settings", "--mode", "system", "--auto-update-hours", "0", "--close-to-tray=false"); err != nil || !strings.Contains(out, "mode: system") || !strings.Contains(out, "close-to-tray: false") {
		t.Fatalf("settings set: %q, %v", out, err)
	}
	if _, err = runCLI(t, home, "settings", "--mode", "bogus"); err == nil {
		t.Error("invalid mode accepted")
	}

	out, err = runCLI(t, home, "core", "info", "--json", "--core", filepath.Join(home, "missing"))
	if err != nil || !strings.Contains(out, `"installed": false`) {
		t.Fatalf("core info for a missing core: %q, %v", out, err)
	}

	fixture := filepath.Join("..", "..", "testdata", "subscriptions", "uri-list.b64")
	if _, err = runCLI(t, home, "import", "demo", fixture); err != nil {
		t.Fatal(err)
	}
	out, err = runCLI(t, home, "update", "--json", "--if-older", "1h")
	if err != nil || !strings.Contains(out, `"name": "demo"`) || !strings.Contains(out, `"skipped": true`) {
		t.Fatalf("update --json: %q, %v", out, err)
	}
}

func TestStatusReportsAProxyLeftByADeadCore(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	if _, err := runCLI(t, home, "settings", "--json"); err != nil {
		t.Fatal(err)
	}
	// What `start --system-proxy` leaves behind when the core is killed.
	run := filepath.Join(home, "run")
	if err := os.MkdirAll(run, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, "sysproxy.json"), []byte(`{"mechanism":"x","snapshot":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	out, err := runCLI(t, home, "status")
	if err != nil || !strings.Contains(out, "not running") || !strings.Contains(out, "exited unexpectedly") || !strings.Contains(out, "WARNING") || !strings.Contains(out, "status --repair") {
		t.Fatalf("status = %q, %v", out, err)
	}
	out, err = runCLI(t, home, "status", "--json")
	if err != nil || !strings.Contains(out, `"stale_proxy": true`) || !strings.Contains(out, `"core_exited"`) {
		t.Fatalf("status --json = %q, %v", out, err)
	}
}
