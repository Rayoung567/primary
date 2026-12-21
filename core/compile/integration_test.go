//go:build integration

package compile_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Rayoung567/primary/core/adapters"
	"github.com/Rayoung567/primary/core/compile"
	"github.com/Rayoung567/primary/core/runner"
)

// TestSingBoxAcceptsGeneratedConfig runs `sing-box check` on the compiled
// fixtures. It needs a real sing-box (PRIMARY_SINGBOX or PATH):
//
//	go test -tags integration ./core/compile
func TestSingBoxAcceptsGeneratedConfig(t *testing.T) {
	bin, err := runner.Locate("", "")
	if err != nil {
		t.Skipf("sing-box not available: %v", err)
	}
	core := &runner.SingBox{Binary: bin}
	version, err := core.EnsureSupported(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("sing-box %s", version)

	for _, fixture := range []string{"uri-list.txt", "clash.yaml", "singbox.json", "sip008.json", "primary.json"} {
		t.Run(fixture, func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "subscriptions", fixture))
			if err != nil {
				t.Fatal(err)
			}
			sub, err := adapters.Parse(body)
			if err != nil {
				t.Fatal(err)
			}
			for _, variant := range []struct {
				selected string
				tun      bool
			}{{"", false}, {sub.Nodes[0].Name, false}, {"", true}} {
				selected := variant.selected
				out, err := compile.SingBox(sub, compile.Options{
					ControllerAddr: "127.0.0.1:9090", ControllerSecret: "x", Selected: selected, Tun: variant.tun,
				})
				if err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(t.TempDir(), "config.json")
				if err := os.WriteFile(path, out.Config, 0o600); err != nil {
					t.Fatal(err)
				}
				if err := core.Check(context.Background(), path); err != nil {
					t.Errorf("selected=%q tun=%v: %v", selected, variant.tun, err)
				}
			}
		})
	}
}
