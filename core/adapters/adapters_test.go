package adapters

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rayoung567/primary/core/ir"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "subscriptions", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func nodeByName(t *testing.T, s *ir.Subscription, name string) ir.Node {
	t.Helper()
	for _, n := range s.Nodes {
		if n.Name == name {
			return n
		}
	}
	t.Fatalf("node %q not found; have %v", name, nodeNames(s))
	return ir.Node{}
}

func nodeNames(s *ir.Subscription) []string {
	var names []string
	for _, n := range s.Nodes {
		names = append(names, n.Name)
	}
	return names
}

func TestParseURIListVariants(t *testing.T) {
	for _, name := range []string{"uri-list.txt", "uri-list.b64", "uri-list.urlsafe.b64"} {
		t.Run(name, func(t *testing.T) {
			sub, err := Parse(fixture(t, name))
			if err != nil {
				t.Fatal(err)
			}
			if sub.Format != "base64uri" {
				t.Errorf("format = %q", sub.Format)
			}
			if got := len(sub.Nodes); got != 10 {
				t.Fatalf("nodes = %d (%v), want 10", got, nodeNames(sub))
			}
			// ssr:// and tuic:// are unsupported and must be reported, without
			// leaking credentials into the warning.
			if len(sub.Warnings) != 2 {
				t.Fatalf("warnings = %v", sub.Warnings)
			}
			for _, w := range sub.Warnings {
				if strings.Contains(w, "tuic-pass") || strings.Contains(w, "example.com") {
					t.Errorf("warning leaks link content: %q", w)
				}
			}
		})
	}
}

func TestURIListNodes(t *testing.T) {
	sub, err := Parse(fixture(t, "uri-list.txt"))
	if err != nil {
		t.Fatal(err)
	}

	ss := nodeByName(t, sub, "SS Basic")
	if ss.Protocol != ir.ProtocolShadowsocks || ss.Server != "ss1.example.com" || ss.Port != 8388 ||
		ss.Shadowsocks.Method != "aes-256-gcm" || ss.Shadowsocks.Password != "test-password" {
		t.Errorf("SS Basic = %+v %+v", ss, ss.Shadowsocks)
	}

	obfs := nodeByName(t, sub, "SS Obfs")
	if obfs.Shadowsocks.Plugin != "obfs-local" || obfs.Shadowsocks.PluginOpts != "obfs=http;obfs-host=cdn.example.com" {
		t.Errorf("SS Obfs plugin = %+v", obfs.Shadowsocks)
	}

	legacy := nodeByName(t, sub, "SS Legacy")
	if legacy.Server != "ss3.example.com" || legacy.Port != 8390 || legacy.Shadowsocks.Password != "legacy-pass" {
		t.Errorf("SS Legacy = %+v %+v", legacy, legacy.Shadowsocks)
	}

	v6 := nodeByName(t, sub, "SS 2022 IPv6")
	if v6.Server != "2001:db8::1" || v6.Shadowsocks.Method != "2022-blake3-aes-128-gcm" ||
		v6.Shadowsocks.Password != "cGFzc3dvcmQxMjM0NTY3OA==" {
		t.Errorf("SS IPv6 = %+v %+v", v6, v6.Shadowsocks)
	}

	vm := nodeByName(t, sub, "VMess WS TLS")
	if vm.VMess.UUID != "11111111-2222-3333-4444-555555555555" || vm.Port != 443 {
		t.Errorf("vmess = %+v %+v", vm, vm.VMess)
	}
	if tr := vm.Transport; tr == nil || tr.Type != ir.TransportWS || tr.Path != "/ws" ||
		tr.Host != "cdn.example.com" || tr.MaxEarlyData != 2048 || tr.EarlyDataHeader != "Sec-WebSocket-Protocol" {
		t.Errorf("vmess transport = %+v", vm.Transport)
	}
	if vm.TLS == nil || vm.TLS.ServerName != "cdn.example.com" || len(vm.TLS.ALPN) != 2 || vm.TLS.Fingerprint != "chrome" {
		t.Errorf("vmess tls = %+v", vm.TLS)
	}

	grpc := nodeByName(t, sub, "VMess gRPC")
	if grpc.Port != 8443 || grpc.Transport == nil || grpc.Transport.Type != ir.TransportGRPC || grpc.Transport.ServiceName != "svc" {
		t.Errorf("vmess grpc = %+v %+v", grpc, grpc.Transport)
	}

	vr := nodeByName(t, sub, "VLESS Reality")
	if vr.VLESS.Flow != "xtls-rprx-vision" || vr.TLS == nil || vr.TLS.Reality == nil ||
		vr.TLS.Reality.ShortID != "abcd1234" || vr.TLS.ServerName != "www.example.org" || vr.Transport != nil {
		t.Errorf("vless reality = %+v tls=%+v", vr, vr.TLS)
	}

	vw := nodeByName(t, sub, "VLESS WS")
	if vw.Transport == nil || vw.Transport.Path != "/vl" || vw.TLS == nil || vw.TLS.Reality != nil {
		t.Errorf("vless ws = %+v %+v", vw.Transport, vw.TLS)
	}

	tj := nodeByName(t, sub, "Trojan WS")
	if tj.Trojan.Password != "trojan-pass/x" || tj.TLS == nil || tj.Transport == nil || tj.Transport.Path != "/tr" {
		t.Errorf("trojan = %+v %+v %+v", tj.Trojan, tj.TLS, tj.Transport)
	}

	hy := nodeByName(t, sub, "Hysteria2")
	if hy.Hysteria2.Password != "hy2-pass" || hy.Hysteria2.Obfs != "salamander" ||
		hy.Hysteria2.ObfsPassword != "obfs-pass" || !hy.TLS.Insecure || hy.TLS.ServerName != "hy2.example.com" {
		t.Errorf("hysteria2 = %+v %+v", hy.Hysteria2, hy.TLS)
	}
}

func TestParseClash(t *testing.T) {
	sub, err := Parse(fixture(t, "clash.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if sub.Format != "clash" {
		t.Errorf("format = %q", sub.Format)
	}
	if len(sub.Nodes) != 6 {
		t.Fatalf("nodes = %v", nodeNames(sub))
	}
	var unsupported, groups, rules bool
	for _, w := range sub.Warnings {
		unsupported = unsupported || strings.Contains(w, "snell")
		groups = groups || strings.Contains(w, "proxy-groups")
		rules = rules || strings.Contains(w, "rules")
	}
	if !unsupported || !groups || !rules {
		t.Errorf("warnings = %v", sub.Warnings)
	}

	ss := nodeByName(t, sub, "Clash SS Obfs")
	if ss.Shadowsocks.Plugin != "obfs-local" || ss.Shadowsocks.PluginOpts != "obfs=http;obfs-host=cdn.example.com" {
		t.Errorf("ss plugin = %+v", ss.Shadowsocks)
	}

	vm := nodeByName(t, sub, "Clash VMess WS")
	if vm.Transport == nil || vm.Transport.Type != ir.TransportWS || vm.Transport.Path != "/ws" ||
		vm.Transport.Host != "cdn.example.com" || vm.TLS == nil || vm.TLS.ServerName != "cdn.example.com" {
		t.Errorf("vmess = %+v %+v", vm.Transport, vm.TLS)
	}

	vl := nodeByName(t, sub, "Clash VLESS Reality")
	if vl.Port != 443 || vl.TLS == nil || vl.TLS.Reality == nil || vl.TLS.Reality.PublicKey == "" || vl.TLS.Fingerprint != "chrome" {
		t.Errorf("vless = %+v %+v", vl, vl.TLS)
	}

	tj := nodeByName(t, sub, "Clash Trojan gRPC")
	if tj.TLS == nil || tj.Transport == nil || tj.Transport.ServiceName != "svc" {
		t.Errorf("trojan = %+v %+v", tj.TLS, tj.Transport)
	}

	hy := nodeByName(t, sub, "Clash Hy2")
	if hy.Hysteria2.UpMbps != 50 || hy.Hysteria2.DownMbps != 200 || hy.Hysteria2.Obfs != "salamander" || !hy.TLS.Insecure {
		t.Errorf("hy2 = %+v %+v", hy.Hysteria2, hy.TLS)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"empty":        "  \n",
		"garbage":      "this is not a subscription at all!!",
		"json":         `{"outbounds":[]}`,
		"yaml no node": "proxies: []\n",
		"only unknown": "ssr://abc\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if sub, err := Parse([]byte(body)); err == nil {
				t.Errorf("expected error, got %d nodes", len(sub.Nodes))
			}
		})
	}
}

func TestMalformedLinksAreSkipped(t *testing.T) {
	body := strings.Join([]string{
		"ss://@:",
		"vmess://!!!notbase64",
		"vless://uuid@host",
		"trojan://pw@ok.example.com:443#Good",
	}, "\n")
	sub, err := Parse([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if len(sub.Nodes) != 1 || sub.Nodes[0].Name != "Good" || len(sub.Warnings) != 3 {
		t.Errorf("nodes=%v warnings=%v", nodeNames(sub), sub.Warnings)
	}
}

func TestParseAs(t *testing.T) {
	if _, err := ParseAs("nope", nil); err == nil {
		t.Error("expected unknown format error")
	}
	if _, err := ParseAs("clash", fixture(t, "clash.yaml")); err != nil {
		t.Error(err)
	}
}

func FuzzParse(f *testing.F) {
	for _, name := range []string{"uri-list.txt", "uri-list.b64", "clash.yaml"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "subscriptions", name))
		if err == nil {
			f.Add(b)
		}
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Parse(data)
	})
}
