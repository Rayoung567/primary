package main

import (
	"bytes"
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
