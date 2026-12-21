package compile

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Rayoung567/primary/core/adapters"
	"github.com/Rayoung567/primary/core/ir"
)

var update = flag.Bool("update", false, "rewrite golden files")

func testOptions() Options {
	return Options{ControllerAddr: "127.0.0.1:9090", ControllerSecret: "test-secret"}
}

func load(t *testing.T, fixture string) *ir.Subscription {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "subscriptions", fixture))
	if err != nil {
		t.Fatal(err)
	}
	sub, err := adapters.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return sub
}

func TestGolden(t *testing.T) {
	for fixture, golden := range map[string]string{
		"uri-list.txt": "uri-list.singbox.json",
		"clash.yaml":   "clash.singbox.json",
	} {
		t.Run(fixture, func(t *testing.T) {
			out, err := SingBox(load(t, fixture), testOptions())
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("..", "..", "testdata", "golden", golden)
			if *update {
				if err := os.WriteFile(path, out.Config, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(want) != string(out.Config) {
				t.Errorf("output differs from %s; run `go test ./core/compile -update` and review the diff", path)
			}
		})
	}
}

func decode(t *testing.T, out *Output) map[string]any {
	t.Helper()
	var cfg map[string]any
	if err := json.Unmarshal(out.Config, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func outboundByTag(t *testing.T, cfg map[string]any, tag string) map[string]any {
	t.Helper()
	for _, o := range cfg["outbounds"].([]any) {
		m := o.(map[string]any)
		if m["tag"] == tag {
			return m
		}
	}
	t.Fatalf("outbound %q not found", tag)
	return nil
}

func TestStructure(t *testing.T) {
	sub := load(t, "uri-list.txt")
	out, err := SingBox(sub, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	cfg := decode(t, out)

	sel := outboundByTag(t, cfg, TagSelector)
	members := sel["outbounds"].([]any)
	if len(members) != len(sub.Nodes)+1 || members[0] != TagAuto || sel["default"] != TagAuto {
		t.Errorf("selector = %v", sel)
	}
	route := cfg["route"].(map[string]any)
	if route["final"] != TagSelector {
		t.Errorf("route = %v", route)
	}
	in := cfg["inbounds"].([]any)[0].(map[string]any)
	if in["listen"] != "127.0.0.1" || in["listen_port"] != float64(7890) {
		t.Errorf("inbound = %v", in)
	}
	api := cfg["experimental"].(map[string]any)["clash_api"].(map[string]any)
	if api["secret"] != "test-secret" {
		t.Errorf("clash_api = %v", api)
	}

	reality := outboundByTag(t, cfg, "VLESS Reality")
	tls := reality["tls"].(map[string]any)
	if tls["reality"].(map[string]any)["public_key"] == "" || tls["utls"].(map[string]any)["fingerprint"] != "chrome" {
		t.Errorf("reality tls = %v", tls)
	}
	ws := outboundByTag(t, cfg, "VMess WS TLS")["transport"].(map[string]any)
	if ws["type"] != "ws" || ws["max_early_data"] != float64(2048) ||
		ws["headers"].(map[string]any)["Host"] != "cdn.example.com" {
		t.Errorf("ws transport = %v", ws)
	}
	hy := outboundByTag(t, cfg, "Hysteria2")
	if hy["obfs"].(map[string]any)["type"] != "salamander" || hy["tls"].(map[string]any)["insecure"] != true {
		t.Errorf("hysteria2 = %v", hy)
	}
}

func TestNoControllerByDefault(t *testing.T) {
	out, err := SingBox(load(t, "clash.yaml"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := decode(t, out)["experimental"]; ok {
		t.Error("experimental section present without controller")
	}
}

func TestSelected(t *testing.T) {
	sub := load(t, "clash.yaml")
	opts := testOptions()
	opts.Selected = "Clash Hy2"
	out, err := SingBox(sub, opts)
	if err != nil {
		t.Fatal(err)
	}
	if out.Selected != "Clash Hy2" || outboundByTag(t, decode(t, out), TagSelector)["default"] != "Clash Hy2" {
		t.Errorf("selected = %q", out.Selected)
	}
	opts.Selected = "does-not-exist"
	if _, err := SingBox(sub, opts); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("err = %v", err)
	}
}

func TestUniqueTags(t *testing.T) {
	got := UniqueTags([]string{"a", "a", "auto", "direct", "", "a"})
	want := []string{"a", "a (2)", "auto (2)", "direct (2)", "node", "a (3)"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestEmptySubscription(t *testing.T) {
	if _, err := SingBox(&ir.Subscription{}, Options{}); err == nil {
		t.Error("expected error")
	}
}

func TestCompiledConfigRoundTripsThroughSingBoxAdapter(t *testing.T) {
	for _, fixture := range []string{"uri-list.txt", "clash.yaml", "primary.json"} {
		t.Run(fixture, func(t *testing.T) {
			orig := load(t, fixture)
			out, err := SingBox(orig, testOptions())
			if err != nil {
				t.Fatal(err)
			}
			back, err := adapters.ParseAs("singbox", out.Config)
			if err != nil {
				t.Fatal(err)
			}
			if len(back.Nodes) != len(orig.Nodes) {
				t.Fatalf("got %d nodes, want %d", len(back.Nodes), len(orig.Nodes))
			}
			for i := range orig.Nodes {
				if !reflect.DeepEqual(orig.Nodes[i], back.Nodes[i]) {
					t.Errorf("node %q changed:\n orig %+v\n back %+v", orig.Nodes[i].Name, orig.Nodes[i], back.Nodes[i])
				}
			}
		})
	}
}

func TestTunMode(t *testing.T) {
	opts := testOptions()
	opts.Tun = true
	out, err := SingBox(load(t, "clash.yaml"), opts)
	if err != nil {
		t.Fatal(err)
	}
	cfg := decode(t, out)

	var tun map[string]any
	for _, in := range cfg["inbounds"].([]any) {
		if m := in.(map[string]any); m["type"] == "tun" {
			tun = m
		}
	}
	if tun == nil || tun["auto_route"] != true || tun["strict_route"] != true {
		t.Fatalf("tun inbound = %v", tun)
	}
	if len(cfg["inbounds"].([]any)) != 2 {
		t.Error("the mixed inbound must stay alongside TUN")
	}

	route := cfg["route"].(map[string]any)
	if route["auto_detect_interface"] != true {
		t.Errorf("route = %v", route)
	}
	rules := route["rules"].([]any)
	if rules[0].(map[string]any)["action"] != "sniff" || rules[1].(map[string]any)["action"] != "hijack-dns" {
		t.Errorf("sniff must come first, then hijack-dns: %v", rules)
	}
	dns := cfg["dns"].(map[string]any)
	if dns["final"] != "remote" {
		t.Errorf("dns = %v", dns)
	}
	remote := dns["servers"].([]any)[1].(map[string]any)
	if remote["detour"] != TagSelector {
		t.Errorf("remote DNS must go through the proxy: %v", remote)
	}

	plain, _ := SingBox(load(t, "clash.yaml"), testOptions())
	if strings.Contains(string(plain.Config), `"tun"`) {
		t.Error("TUN present without Tun option")
	}
}
