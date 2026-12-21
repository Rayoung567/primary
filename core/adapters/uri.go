package adapters

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/Rayoung567/primary/core/ir"
)

// parseShareLink parses one proxy share link.
func parseShareLink(link string) (*ir.Node, error) {
	i := strings.Index(link, "://")
	if i <= 0 {
		return nil, errors.New("not a URI")
	}
	switch strings.ToLower(link[:i]) {
	case "ss":
		return parseSS(link)
	case "vmess":
		return parseVMess(link)
	case "vless":
		return parseVLESS(link)
	case "trojan":
		return parseTrojan(link)
	case "hysteria2", "hy2":
		return parseHysteria2(link)
	default:
		return nil, fmt.Errorf("unsupported scheme %q", link[:i])
	}
}

// splitHostPort parses host and port, accepting bracketed IPv6.
func splitHostPort(hostport string) (string, int, error) {
	host, portStr, err := net.SplitHostPort(hostport)
	if err != nil {
		return "", 0, fmt.Errorf("bad host:port: %w", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return "", 0, fmt.Errorf("bad port %q", portStr)
	}
	return host, port, nil
}

func unescape(s string) string {
	if u, err := url.PathUnescape(s); err == nil {
		return u
	}
	return s
}

// parseSS handles SIP002 (ss://base64(method:pass)@host:port/?plugin=#name,
// also with a percent-encoded plain userinfo) and the legacy
// ss://base64(method:pass@host:port)#name form.
func parseSS(link string) (*ir.Node, error) {
	rest := strings.TrimPrefix(link, link[:strings.Index(link, "://")+3])
	var name string
	if i := strings.Index(rest, "#"); i >= 0 {
		name = unescape(rest[i+1:])
		rest = rest[:i]
	}
	var query string
	if i := strings.Index(rest, "?"); i >= 0 {
		query = rest[i+1:]
		rest = rest[:i]
	}
	rest = strings.TrimSuffix(rest, "/")

	var userinfo, hostport string
	if i := strings.LastIndex(rest, "@"); i >= 0 {
		userinfo, hostport = rest[:i], rest[i+1:]
		if !strings.Contains(userinfo, ":") {
			decoded, err := decodeBase64(userinfo)
			if err != nil {
				return nil, errors.New("invalid userinfo")
			}
			userinfo = string(decoded)
		} else {
			userinfo = unescape(userinfo)
		}
	} else {
		decoded, err := decodeBase64(rest)
		if err != nil {
			return nil, errors.New("invalid legacy payload")
		}
		at := strings.LastIndex(string(decoded), "@")
		if at < 0 {
			return nil, errors.New("invalid legacy payload")
		}
		userinfo, hostport = string(decoded[:at]), string(decoded[at+1:])
	}

	method, password, ok := strings.Cut(userinfo, ":")
	if !ok {
		return nil, errors.New("missing method or password")
	}
	host, port, err := splitHostPort(hostport)
	if err != nil {
		return nil, err
	}
	n := &ir.Node{
		Name:        firstNonEmpty(name, net.JoinHostPort(host, strconv.Itoa(port))),
		Protocol:    ir.ProtocolShadowsocks,
		Server:      host,
		Port:        port,
		Shadowsocks: &ir.Shadowsocks{Method: method, Password: password},
	}
	if query != "" {
		q, err := url.ParseQuery(query)
		if err == nil {
			if p := q.Get("plugin"); p != "" {
				name, opts, _ := strings.Cut(p, ";")
				n.Shadowsocks.Plugin = normalizeSSPlugin(name)
				n.Shadowsocks.PluginOpts = opts
			}
		}
	}
	return n, nil
}

func normalizeSSPlugin(name string) string {
	switch name {
	case "simple-obfs", "obfs":
		return "obfs-local"
	}
	return name
}

// parseVMess handles the v2rayN convention vmess://base64(json).
func parseVMess(link string) (*ir.Node, error) {
	payload := strings.TrimPrefix(link, link[:strings.Index(link, "://")+3])
	if i := strings.Index(payload, "#"); i >= 0 {
		payload = payload[:i]
	}
	raw, err := decodeBase64(payload)
	if err != nil {
		return nil, errors.New("invalid base64 payload")
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, errors.New("invalid JSON payload")
	}
	port, ok := anyInt(m["port"])
	if !ok {
		return nil, errors.New("invalid port")
	}
	server := anyString(m["add"])
	n := &ir.Node{
		Name:     firstNonEmpty(anyString(m["ps"]), net.JoinHostPort(server, strconv.Itoa(port))),
		Protocol: ir.ProtocolVMess,
		Server:   server,
		Port:     port,
	}
	aid, _ := anyInt(m["aid"])
	n.VMess = &ir.VMess{
		UUID:     anyString(m["id"]),
		Security: firstNonEmpty(anyString(m["scy"]), "auto"),
		AlterID:  aid,
	}

	q := url.Values{}
	netType := strings.ToLower(anyString(m["net"]))
	q.Set("type", netType)
	q.Set("host", anyString(m["host"]))
	if netType == "grpc" {
		q.Set("serviceName", anyString(m["path"]))
	} else {
		q.Set("path", anyString(m["path"]))
	}
	n.Transport, err = transportFromQuery(q)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(anyString(m["tls"]), "tls") {
		tq := url.Values{}
		tq.Set("security", "tls")
		tq.Set("sni", anyString(m["sni"]))
		tq.Set("alpn", anyString(m["alpn"]))
		tq.Set("fp", anyString(m["fp"]))
		n.TLS = tlsFromQuery(tq, "")
	}
	return n, nil
}

// parseURL parses a share link with a standard authority section.
func parseURL(link string) (*url.URL, string, int, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, "", 0, errors.New("malformed URI")
	}
	host := u.Hostname()
	if host == "" {
		return nil, "", 0, errors.New("missing host")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		return nil, "", 0, errors.New("missing or invalid port")
	}
	return u, host, port, nil
}

func parseVLESS(link string) (*ir.Node, error) {
	u, host, port, err := parseURL(link)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	if enc := q.Get("encryption"); enc != "" && enc != "none" {
		return nil, fmt.Errorf("unsupported vless encryption %q", enc)
	}
	n := &ir.Node{
		Name:     firstNonEmpty(u.Fragment, net.JoinHostPort(host, strconv.Itoa(port))),
		Protocol: ir.ProtocolVLESS,
		Server:   host,
		Port:     port,
		VLESS: &ir.VLESS{
			UUID:           u.User.Username(),
			Flow:           q.Get("flow"),
			PacketEncoding: q.Get("packetEncoding"),
		},
	}
	if n.Transport, err = transportFromQuery(q); err != nil {
		return nil, err
	}
	n.TLS = tlsFromQuery(q, "none")
	return n, nil
}

func parseTrojan(link string) (*ir.Node, error) {
	u, host, port, err := parseURL(link)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	n := &ir.Node{
		Name:     firstNonEmpty(u.Fragment, net.JoinHostPort(host, strconv.Itoa(port))),
		Protocol: ir.ProtocolTrojan,
		Server:   host,
		Port:     port,
		Trojan:   &ir.Trojan{Password: u.User.Username()},
	}
	if n.Transport, err = transportFromQuery(q); err != nil {
		return nil, err
	}
	n.TLS = tlsFromQuery(q, "tls")
	if n.TLS == nil {
		n.TLS = &ir.TLS{}
	}
	return n, nil
}

func parseHysteria2(link string) (*ir.Node, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, errors.New("malformed URI (port lists are not supported)")
	}
	host := u.Hostname()
	if host == "" {
		return nil, errors.New("missing host")
	}
	port := 443
	if p := u.Port(); p != "" {
		if port, err = strconv.Atoi(p); err != nil {
			return nil, errors.New("invalid port")
		}
	}
	q := u.Query()
	password := u.User.Username()
	if pw, ok := u.User.Password(); ok {
		password += ":" + pw
	}
	n := &ir.Node{
		Name:      firstNonEmpty(u.Fragment, net.JoinHostPort(host, strconv.Itoa(port))),
		Protocol:  ir.ProtocolHysteria2,
		Server:    host,
		Port:      port,
		Hysteria2: &ir.Hysteria2{Password: password},
		TLS: &ir.TLS{
			ServerName: q.Get("sni"),
			Insecure:   anyBool(q.Get("insecure")),
			ALPN:       splitList(q.Get("alpn")),
		},
	}
	if obfs := q.Get("obfs"); obfs != "" && obfs != "none" {
		n.Hysteria2.Obfs = obfs
		n.Hysteria2.ObfsPassword = q.Get("obfs-password")
	}
	if v, ok := anyInt(q.Get("upmbps")); ok {
		n.Hysteria2.UpMbps = v
	}
	if v, ok := anyInt(q.Get("downmbps")); ok {
		n.Hysteria2.DownMbps = v
	}
	return n, nil
}

// transportFromQuery builds a transport from V2Ray-style share link
// parameters (type, host, path, serviceName).
func transportFromQuery(q url.Values) (*ir.Transport, error) {
	switch typ := strings.ToLower(q.Get("type")); typ {
	case "", "tcp", "none":
		return nil, nil
	case "ws", "websocket":
		t := &ir.Transport{Type: ir.TransportWS, Host: q.Get("host"), Path: q.Get("path")}
		t.Path, t.MaxEarlyData, t.EarlyDataHeader = splitEarlyData(t.Path)
		return t, nil
	case "grpc":
		return &ir.Transport{Type: ir.TransportGRPC, ServiceName: q.Get("serviceName")}, nil
	case "h2", "http":
		return &ir.Transport{Type: ir.TransportHTTP, Host: q.Get("host"), Path: q.Get("path")}, nil
	case "httpupgrade":
		return &ir.Transport{Type: ir.TransportHTTPUpgrade, Host: q.Get("host"), Path: q.Get("path")}, nil
	default:
		return nil, fmt.Errorf("unsupported transport %q", typ)
	}
}

// splitEarlyData extracts the V2Ray-style "?ed=N" WebSocket early data
// parameter from a path.
func splitEarlyData(path string) (string, int, string) {
	p, query, ok := strings.Cut(path, "?")
	if !ok {
		return path, 0, ""
	}
	q, err := url.ParseQuery(query)
	if err != nil {
		return path, 0, ""
	}
	ed, ok := anyInt(q.Get("ed"))
	if !ok || ed <= 0 {
		return path, 0, ""
	}
	q.Del("ed")
	if enc := q.Encode(); enc != "" {
		p += "?" + enc
	}
	return p, ed, "Sec-WebSocket-Protocol"
}

// tlsFromQuery builds the TLS section from share link parameters;
// defaultSecurity applies when "security" is absent. It returns nil when TLS
// is disabled.
func tlsFromQuery(q url.Values, defaultSecurity string) *ir.TLS {
	security := strings.ToLower(firstNonEmpty(q.Get("security"), defaultSecurity))
	switch security {
	case "tls", "xtls", "reality":
	default:
		return nil
	}
	t := &ir.TLS{
		ServerName:  firstNonEmpty(q.Get("sni"), q.Get("peer")),
		Insecure:    anyBool(firstNonEmpty(q.Get("allowInsecure"), q.Get("insecure"))),
		ALPN:        splitList(q.Get("alpn")),
		Fingerprint: q.Get("fp"),
	}
	if security == "reality" {
		t.Reality = &ir.Reality{PublicKey: q.Get("pbk"), ShortID: q.Get("sid")}
		if t.Fingerprint == "" {
			t.Fingerprint = "chrome"
		}
	}
	return t
}
