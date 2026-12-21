package adapters

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Rayoung567/primary/core/ir"
)

// singboxAdapter extracts the proxy outbounds of a sing-box JSON
// configuration (the "remote profile" format of sing-box clients). Selectors,
// urltest groups, routing and DNS sections are ignored.
type singboxAdapter struct{}

func (singboxAdapter) Name() string { return "singbox" }

func (singboxAdapter) Sniff(body []byte) bool {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}
	var probe struct {
		Outbounds []json.RawMessage `json:"outbounds"`
	}
	return json.Unmarshal(trimmed, &probe) == nil && len(probe.Outbounds) > 0
}

func (singboxAdapter) Parse(body []byte) (*ir.Subscription, error) {
	var doc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	sub := ir.New("singbox")
	var skipped []string
	for i, ob := range doc.Outbounds {
		typ := anyString(ob["type"])
		switch typ {
		case "direct", "block", "dns", "selector", "urltest":
			if typ == "selector" || typ == "urltest" {
				skipped = append(skipped, typ)
			}
			continue
		}
		node, err := singboxOutbound(ob)
		if err != nil {
			sub.Warnf("skipped outbound #%d (%s): %v", i+1, typ, err)
			continue
		}
		sub.AddNode(*node)
	}
	if len(skipped) > 0 {
		sub.Warnf("ignored %d selector/urltest outbound(s) (groups are not converted in this version)", len(skipped))
	}
	if len(sub.Nodes) == 0 {
		return nil, fmt.Errorf("no usable proxy outbounds found (%d skipped)", len(sub.Warnings))
	}
	return sub, nil
}

func singboxOutbound(ob map[string]any) (*ir.Node, error) {
	port, ok := anyInt(ob["server_port"])
	if !ok {
		return nil, fmt.Errorf("invalid server_port")
	}
	server := anyString(ob["server"])
	n := &ir.Node{
		Name:   firstNonEmpty(anyString(ob["tag"]), fmt.Sprintf("%s:%d", server, port)),
		Server: server,
		Port:   port,
	}
	switch typ := anyString(ob["type"]); typ {
	case "shadowsocks":
		n.Protocol = ir.ProtocolShadowsocks
		n.Shadowsocks = &ir.Shadowsocks{
			Method:     anyString(ob["method"]),
			Password:   anyString(ob["password"]),
			Plugin:     anyString(ob["plugin"]),
			PluginOpts: anyString(ob["plugin_opts"]),
		}
		return n, nil
	case "vmess":
		n.Protocol = ir.ProtocolVMess
		aid, _ := anyInt(ob["alter_id"])
		n.VMess = &ir.VMess{UUID: anyString(ob["uuid"]), Security: anyString(ob["security"]), AlterID: aid}
	case "vless":
		n.Protocol = ir.ProtocolVLESS
		n.VLESS = &ir.VLESS{UUID: anyString(ob["uuid"]), Flow: anyString(ob["flow"]), PacketEncoding: anyString(ob["packet_encoding"])}
	case "trojan":
		n.Protocol = ir.ProtocolTrojan
		n.Trojan = &ir.Trojan{Password: anyString(ob["password"])}
	case "hysteria2":
		n.Protocol = ir.ProtocolHysteria2
		up, _ := anyInt(ob["up_mbps"])
		down, _ := anyInt(ob["down_mbps"])
		h := &ir.Hysteria2{Password: anyString(ob["password"]), UpMbps: up, DownMbps: down}
		if obfs, ok := ob["obfs"].(map[string]any); ok {
			h.Obfs = anyString(obfs["type"])
			h.ObfsPassword = anyString(obfs["password"])
		}
		n.Hysteria2 = h
	default:
		return nil, fmt.Errorf("unsupported outbound type %q", typ)
	}
	n.TLS = singboxTLS(ob["tls"])
	if n.Protocol == ir.ProtocolHysteria2 && n.TLS == nil {
		n.TLS = &ir.TLS{}
	}
	var err error
	n.Transport, err = singboxTransport(ob["transport"])
	return n, err
}

func singboxTLS(v any) *ir.TLS {
	m, ok := v.(map[string]any)
	if !ok || !anyBool(m["enabled"]) {
		return nil
	}
	t := &ir.TLS{
		ServerName: anyString(m["server_name"]),
		Insecure:   anyBool(m["insecure"]),
	}
	switch a := m["alpn"].(type) {
	case []any:
		for _, x := range a {
			t.ALPN = append(t.ALPN, anyString(x))
		}
	case string:
		t.ALPN = splitList(a)
	}
	if u, ok := m["utls"].(map[string]any); ok && anyBool(u["enabled"]) {
		t.Fingerprint = anyString(u["fingerprint"])
	}
	if r, ok := m["reality"].(map[string]any); ok && anyBool(r["enabled"]) {
		t.Reality = &ir.Reality{PublicKey: anyString(r["public_key"]), ShortID: anyString(r["short_id"])}
	}
	return t
}

func singboxTransport(v any) (*ir.Transport, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, nil
	}
	typ := ir.TransportType(strings.ToLower(anyString(m["type"])))
	t := &ir.Transport{Type: typ, Path: anyString(m["path"])}
	headers := map[string]string{}
	if h, ok := m["headers"].(map[string]any); ok {
		for k, val := range h {
			if strings.EqualFold(k, "host") {
				t.Host = anyString(val)
			} else {
				headers[k] = anyString(val)
			}
		}
	}
	if len(headers) > 0 {
		t.Headers = headers
	}
	switch typ {
	case ir.TransportWS:
		if ed, ok := anyInt(m["max_early_data"]); ok && ed > 0 {
			t.MaxEarlyData = ed
			t.EarlyDataHeader = anyString(m["early_data_header_name"])
		}
	case ir.TransportGRPC:
		t.ServiceName = anyString(m["service_name"])
	case ir.TransportHTTP, ir.TransportHTTPUpgrade:
		switch h := m["host"].(type) {
		case []any:
			if len(h) > 0 {
				t.Host = anyString(h[0])
			}
		case string:
			t.Host = h
		}
	default:
		return nil, fmt.Errorf("unsupported transport %q", typ)
	}
	return t, nil
}
