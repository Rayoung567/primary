// Package ir defines the protocol-agnostic intermediate representation (IR)
// that every subscription format is converted into and that every output
// (sing-box config, later mihomo config or the project's own subscription
// format) is generated from.
//
// The types are JSON-serializable so they can double as the cache format and
// as the basis of the project's own subscription format. Unknown fields are
// ignored on decode and original, unmapped fields can be preserved in Extra.
package ir

import (
	"fmt"
	"time"
)

// Version is the current IR schema version.
const Version = 1

// Protocol identifies the proxy protocol of a Node.
type Protocol string

const (
	ProtocolShadowsocks Protocol = "shadowsocks"
	ProtocolVMess       Protocol = "vmess"
	ProtocolVLESS       Protocol = "vless"
	ProtocolTrojan      Protocol = "trojan"
	ProtocolHysteria2   Protocol = "hysteria2"
)

// Subscription is the result of parsing one subscription document.
type Subscription struct {
	Version int    `json:"version"`
	Format  string `json:"format,omitempty"` // adapter that produced it, e.g. "clash"
	Meta    Meta   `json:"meta"`
	Nodes   []Node `json:"nodes"`
	// Groups and Rules are part of the schema so that richer formats can be
	// carried later; the Phase 1 adapters only fill Nodes.
	Groups   []Group  `json:"groups,omitempty"`
	Rules    []Rule   `json:"rules,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

// Meta is subscription-level metadata, usually taken from HTTP response
// headers rather than from the body.
type Meta struct {
	Name                string `json:"name,omitempty"`
	WebPage             string `json:"web_page,omitempty"`
	UpdateIntervalHours int    `json:"update_interval_hours,omitempty"`
	Upload              int64  `json:"upload,omitempty"`
	Download            int64  `json:"download,omitempty"`
	Total               int64  `json:"total,omitempty"`  // 0 means unlimited/unknown
	Expire              int64  `json:"expire,omitempty"` // unix seconds, 0 means never/unknown
}

// ExpireTime returns the expiry as a time and whether one is set.
func (m Meta) ExpireTime() (time.Time, bool) {
	if m.Expire <= 0 {
		return time.Time{}, false
	}
	return time.Unix(m.Expire, 0), true
}

// Group is a named collection of nodes (reserved for later phases).
type Group struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"` // "selector" | "urltest"
	Members []string `json:"members"`
}

// Rule is a routing rule (reserved for later phases).
type Rule struct {
	Type     string `json:"type"`
	Value    string `json:"value"`
	Outbound string `json:"outbound"`
}

// Node is one proxy server. Common fields live on Node; protocol-specific
// fields live in exactly one of the protocol option structs.
type Node struct {
	Name     string   `json:"name"`
	Protocol Protocol `json:"protocol"`
	Server   string   `json:"server"`
	Port     int      `json:"port"`

	Shadowsocks *Shadowsocks `json:"shadowsocks,omitempty"`
	VMess       *VMess       `json:"vmess,omitempty"`
	VLESS       *VLESS       `json:"vless,omitempty"`
	Trojan      *Trojan      `json:"trojan,omitempty"`
	Hysteria2   *Hysteria2   `json:"hysteria2,omitempty"`

	TLS       *TLS       `json:"tls,omitempty"`
	Transport *Transport `json:"transport,omitempty"`

	// Extra keeps source fields the adapter did not map, for round-tripping
	// and diagnostics. It is never used by the compiler.
	Extra map[string]any `json:"extra,omitempty"`
}

// Shadowsocks options.
type Shadowsocks struct {
	Method     string `json:"method"`
	Password   string `json:"password"`
	Plugin     string `json:"plugin,omitempty"`
	PluginOpts string `json:"plugin_opts,omitempty"`
}

// VMess options.
type VMess struct {
	UUID     string `json:"uuid"`
	Security string `json:"security,omitempty"` // auto, aes-128-gcm, ...
	AlterID  int    `json:"alter_id,omitempty"`
}

// VLESS options.
type VLESS struct {
	UUID           string `json:"uuid"`
	Flow           string `json:"flow,omitempty"`
	PacketEncoding string `json:"packet_encoding,omitempty"`
}

// Trojan options.
type Trojan struct {
	Password string `json:"password"`
}

// Hysteria2 options.
type Hysteria2 struct {
	Password     string `json:"password"`
	UpMbps       int    `json:"up_mbps,omitempty"`
	DownMbps     int    `json:"down_mbps,omitempty"`
	Obfs         string `json:"obfs,omitempty"` // "salamander" or empty
	ObfsPassword string `json:"obfs_password,omitempty"`
}

// TLS describes the TLS layer of a node.
type TLS struct {
	ServerName  string   `json:"server_name,omitempty"`
	Insecure    bool     `json:"insecure,omitempty"`
	ALPN        []string `json:"alpn,omitempty"`
	Fingerprint string   `json:"fingerprint,omitempty"` // uTLS client fingerprint
	Reality     *Reality `json:"reality,omitempty"`
}

// Reality holds REALITY parameters.
type Reality struct {
	PublicKey string `json:"public_key"`
	ShortID   string `json:"short_id,omitempty"`
}

// TransportType is a V2Ray-style stream transport.
type TransportType string

const (
	TransportWS          TransportType = "ws"
	TransportGRPC        TransportType = "grpc"
	TransportHTTP        TransportType = "http" // HTTP/2 ("h2")
	TransportHTTPUpgrade TransportType = "httpupgrade"
)

// Transport describes the stream transport. Plain TCP is represented by a nil
// *Transport.
type Transport struct {
	Type        TransportType     `json:"type"`
	Host        string            `json:"host,omitempty"`
	Path        string            `json:"path,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	ServiceName string            `json:"service_name,omitempty"` // grpc
	// MaxEarlyData and EarlyDataHeader configure WebSocket early data.
	MaxEarlyData    int    `json:"max_early_data,omitempty"`
	EarlyDataHeader string `json:"early_data_header,omitempty"`
}

// Validate checks that a node has the fields every consumer relies on.
func (n *Node) Validate() error {
	if n.Server == "" {
		return fmt.Errorf("node %q: missing server", n.Name)
	}
	if n.Port <= 0 || n.Port > 65535 {
		return fmt.Errorf("node %q: invalid port %d", n.Name, n.Port)
	}
	switch n.Protocol {
	case ProtocolShadowsocks:
		if n.Shadowsocks == nil || n.Shadowsocks.Method == "" {
			return fmt.Errorf("node %q: shadowsocks method missing", n.Name)
		}
	case ProtocolVMess:
		if n.VMess == nil || n.VMess.UUID == "" {
			return fmt.Errorf("node %q: vmess uuid missing", n.Name)
		}
	case ProtocolVLESS:
		if n.VLESS == nil || n.VLESS.UUID == "" {
			return fmt.Errorf("node %q: vless uuid missing", n.Name)
		}
	case ProtocolTrojan:
		if n.Trojan == nil || n.Trojan.Password == "" {
			return fmt.Errorf("node %q: trojan password missing", n.Name)
		}
	case ProtocolHysteria2:
		if n.Hysteria2 == nil {
			return fmt.Errorf("node %q: hysteria2 options missing", n.Name)
		}
	default:
		return fmt.Errorf("node %q: unsupported protocol %q", n.Name, n.Protocol)
	}
	return nil
}

// Warnf appends a formatted warning to the subscription.
func (s *Subscription) Warnf(format string, args ...any) {
	s.Warnings = append(s.Warnings, fmt.Sprintf(format, args...))
}

// AddNode validates n and appends it, or records a warning when it is invalid.
func (s *Subscription) AddNode(n Node) {
	if err := n.Validate(); err != nil {
		s.Warnf("skipped: %v", err)
		return
	}
	s.Nodes = append(s.Nodes, n)
}

// New returns an empty subscription for the given format.
func New(format string) *Subscription {
	return &Subscription{Version: Version, Format: format}
}
