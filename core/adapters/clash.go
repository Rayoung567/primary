package adapters

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Rayoung567/primary/core/ir"
)

// clashAdapter parses Clash / mihomo YAML. Only the proxies are converted;
// proxy-groups, rules and providers are reported as warnings.
type clashAdapter struct{}

type clashDoc struct {
	Proxies        []map[string]any `yaml:"proxies"`
	ProxyGroups    []any            `yaml:"proxy-groups"`
	Rules          []any            `yaml:"rules"`
	ProxyProviders map[string]any   `yaml:"proxy-providers"`
}

func (clashAdapter) Name() string { return "clash" }

func (clashAdapter) Sniff(body []byte) bool {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] == '{' || !bytes.Contains(body, []byte("proxies")) {
		return false
	}
	var doc clashDoc
	if err := yaml.Unmarshal(body, &doc); err != nil {
		return false
	}
	return len(doc.Proxies) > 0
}

func (clashAdapter) Parse(body []byte) (*ir.Subscription, error) {
	var doc clashDoc
	if err := yaml.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}
	if len(doc.Proxies) == 0 {
		return nil, fmt.Errorf("no proxies in document")
	}
	sub := ir.New("clash")
	for i, p := range doc.Proxies {
		node, err := clashProxy(p)
		if err != nil {
			sub.Warnf("skipped proxy #%d (%s): %v", i+1, anyString(p["type"]), err)
			continue
		}
		sub.AddNode(*node)
	}
	if len(doc.ProxyGroups) > 0 {
		sub.Warnf("ignored %d proxy-groups (not converted in this version)", len(doc.ProxyGroups))
	}
	if len(doc.Rules) > 0 {
		sub.Warnf("ignored %d rules (not converted in this version)", len(doc.Rules))
	}
	if len(doc.ProxyProviders) > 0 {
		sub.Warnf("ignored %d proxy-providers (remote providers are not fetched)", len(doc.ProxyProviders))
	}
	if len(sub.Nodes) == 0 {
		return nil, fmt.Errorf("no usable proxies found (%d skipped)", len(sub.Warnings))
	}
	return sub, nil
}

func clashProxy(p map[string]any) (*ir.Node, error) {
	port, ok := anyInt(p["port"])
	if !ok {
		return nil, fmt.Errorf("invalid port")
	}
	server := anyString(p["server"])
	n := &ir.Node{
		Name:   firstNonEmpty(anyString(p["name"]), server+":"+strconv.Itoa(port)),
		Server: server,
		Port:   port,
	}
	typ := strings.ToLower(anyString(p["type"]))
	switch typ {
	case "ss":
		n.Protocol = ir.ProtocolShadowsocks
		n.Shadowsocks = &ir.Shadowsocks{
			Method:   anyString(p["cipher"]),
			Password: anyString(p["password"]),
		}
		clashSSPlugin(n.Shadowsocks, p)
		return n, nil
	case "vmess":
		n.Protocol = ir.ProtocolVMess
		aid, _ := anyInt(p["alterId"])
		n.VMess = &ir.VMess{
			UUID:     anyString(p["uuid"]),
			Security: firstNonEmpty(anyString(p["cipher"]), "auto"),
			AlterID:  aid,
		}
	case "vless":
		n.Protocol = ir.ProtocolVLESS
		n.VLESS = &ir.VLESS{
			UUID:           anyString(p["uuid"]),
			Flow:           anyString(p["flow"]),
			PacketEncoding: anyString(p["packet-encoding"]),
		}
	case "trojan":
		n.Protocol = ir.ProtocolTrojan
		n.Trojan = &ir.Trojan{Password: anyString(p["password"])}
	case "hysteria2", "hy2":
		n.Protocol = ir.ProtocolHysteria2
		n.Hysteria2 = &ir.Hysteria2{
			Password:     anyString(p["password"]),
			UpMbps:       mbps(p["up"]),
			DownMbps:     mbps(p["down"]),
			ObfsPassword: anyString(p["obfs-password"]),
		}
		if obfs := anyString(p["obfs"]); obfs != "" && obfs != "none" {
			n.Hysteria2.Obfs = obfs
		} else {
			n.Hysteria2.ObfsPassword = ""
		}
	default:
		return nil, fmt.Errorf("unsupported proxy type %q", typ)
	}

	var err error
	if n.Transport, err = clashTransport(p); err != nil {
		return nil, err
	}
	n.TLS = clashTLS(p, n.Protocol)
	return n, nil
}

// clashSSPlugin maps Clash's plugin / plugin-opts to a SIP003 plugin string.
func clashSSPlugin(ss *ir.Shadowsocks, p map[string]any) {
	plugin := anyString(p["plugin"])
	if plugin == "" {
		return
	}
	opts, _ := p["plugin-opts"].(map[string]any)
	var parts []string
	switch plugin {
	case "obfs", "simple-obfs", "obfs-local":
		ss.Plugin = "obfs-local"
		if v := anyString(opts["mode"]); v != "" {
			parts = append(parts, "obfs="+v)
		}
		if v := anyString(opts["host"]); v != "" {
			parts = append(parts, "obfs-host="+v)
		}
	case "v2ray-plugin":
		ss.Plugin = "v2ray-plugin"
		if v := anyString(opts["mode"]); v != "" {
			parts = append(parts, "mode="+v)
		}
		if anyBool(opts["tls"]) {
			parts = append(parts, "tls")
		}
		if v := anyString(opts["host"]); v != "" {
			parts = append(parts, "host="+v)
		}
		if v := anyString(opts["path"]); v != "" {
			parts = append(parts, "path="+v)
		}
	default:
		ss.Plugin = plugin
		keys := make([]string, 0, len(opts))
		for k := range opts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			parts = append(parts, k+"="+anyString(opts[k]))
		}
	}
	ss.PluginOpts = strings.Join(parts, ";")
}

var digits = regexp.MustCompile(`\d+`)

// mbps parses Clash bandwidth values such as 100, "100" or "100 Mbps".
func mbps(v any) int {
	if n, ok := anyInt(v); ok {
		return n
	}
	if m := digits.FindString(anyString(v)); m != "" {
		n, _ := strconv.Atoi(m)
		return n
	}
	return 0
}

func clashTLS(p map[string]any, proto ir.Protocol) *ir.TLS {
	reality, _ := p["reality-opts"].(map[string]any)
	enabled := anyBool(p["tls"]) || proto == ir.ProtocolTrojan || proto == ir.ProtocolHysteria2 || reality != nil
	if !enabled {
		return nil
	}
	t := &ir.TLS{
		ServerName:  firstNonEmpty(anyString(p["servername"]), anyString(p["sni"])),
		Insecure:    anyBool(p["skip-cert-verify"]),
		Fingerprint: firstNonEmpty(anyString(p["client-fingerprint"]), anyString(p["fingerprint"])),
	}
	switch a := p["alpn"].(type) {
	case []any:
		for _, v := range a {
			t.ALPN = append(t.ALPN, anyString(v))
		}
	case string:
		t.ALPN = splitList(a)
	}
	if reality != nil {
		t.Reality = &ir.Reality{
			PublicKey: anyString(reality["public-key"]),
			ShortID:   anyString(reality["short-id"]),
		}
		if t.Fingerprint == "" {
			t.Fingerprint = "chrome"
		}
	}
	return t
}

func clashTransport(p map[string]any) (*ir.Transport, error) {
	switch network := strings.ToLower(anyString(p["network"])); network {
	case "", "tcp":
		return nil, nil
	case "ws", "websocket":
		opts, _ := p["ws-opts"].(map[string]any)
		t := &ir.Transport{Type: ir.TransportWS, Path: anyString(opts["path"])}
		if h, ok := opts["headers"].(map[string]any); ok {
			for k, v := range h {
				if strings.EqualFold(k, "host") {
					t.Host = anyString(v)
				} else {
					if t.Headers == nil {
						t.Headers = map[string]string{}
					}
					t.Headers[k] = anyString(v)
				}
			}
		}
		if ed, ok := anyInt(opts["max-early-data"]); ok && ed > 0 {
			t.MaxEarlyData = ed
			t.EarlyDataHeader = firstNonEmpty(anyString(opts["early-data-header-name"]), "Sec-WebSocket-Protocol")
		}
		if t.MaxEarlyData == 0 {
			t.Path, t.MaxEarlyData, t.EarlyDataHeader = splitEarlyData(t.Path)
		}
		return t, nil
	case "grpc":
		opts, _ := p["grpc-opts"].(map[string]any)
		return &ir.Transport{Type: ir.TransportGRPC, ServiceName: anyString(opts["grpc-service-name"])}, nil
	case "h2", "http":
		key := "h2-opts"
		if network == "http" {
			key = "http-opts"
		}
		opts, _ := p[key].(map[string]any)
		t := &ir.Transport{Type: ir.TransportHTTP, Path: firstPath(opts["path"])}
		switch h := opts["host"].(type) {
		case []any:
			if len(h) > 0 {
				t.Host = anyString(h[0])
			}
		case string:
			t.Host = h
		}
		return t, nil
	case "httpupgrade":
		opts, _ := p["http-upgrade-opts"].(map[string]any)
		return &ir.Transport{Type: ir.TransportHTTPUpgrade, Path: anyString(opts["path"]), Host: anyString(opts["host"])}, nil
	default:
		return nil, fmt.Errorf("unsupported network %q", url.QueryEscape(network))
	}
}

// firstPath returns a path from a string or the first element of a list
// (Clash's http-opts uses a list).
func firstPath(v any) string {
	if l, ok := v.([]any); ok {
		if len(l) == 0 {
			return ""
		}
		return anyString(l[0])
	}
	return anyString(v)
}
