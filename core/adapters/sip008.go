package adapters

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"strconv"

	"github.com/Rayoung567/primary/core/ir"
)

// sip008Adapter parses SIP008 online configuration delivery documents
// (Shadowsocks only).
type sip008Adapter struct{}

type sip008Doc struct {
	Version        int            `json:"version"`
	Servers        []sip008Server `json:"servers"`
	BytesUsed      *int64         `json:"bytes_used"`
	BytesRemaining *int64         `json:"bytes_remaining"`
}

type sip008Server struct {
	ID         string `json:"id"`
	Remarks    string `json:"remarks"`
	Server     string `json:"server"`
	ServerPort any    `json:"server_port"`
	Password   string `json:"password"`
	Method     string `json:"method"`
	Plugin     string `json:"plugin"`
	PluginOpts string `json:"plugin_opts"`
}

func (sip008Adapter) Name() string { return "sip008" }

func (sip008Adapter) Sniff(body []byte) bool {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}
	var probe struct {
		Version int               `json:"version"`
		Servers []json.RawMessage `json:"servers"`
	}
	return json.Unmarshal(trimmed, &probe) == nil && probe.Version == 1 && len(probe.Servers) > 0
}

func (sip008Adapter) Parse(body []byte) (*ir.Subscription, error) {
	var doc sip008Doc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if doc.Version != 1 {
		return nil, fmt.Errorf("unsupported SIP008 version %d", doc.Version)
	}
	sub := ir.New("sip008")
	for i, s := range doc.Servers {
		port, ok := anyInt(s.ServerPort)
		if !ok {
			sub.Warnf("skipped server #%d: invalid server_port", i+1)
			continue
		}
		sub.AddNode(ir.Node{
			Name:     firstNonEmpty(s.Remarks, net.JoinHostPort(s.Server, strconv.Itoa(port))),
			Protocol: ir.ProtocolShadowsocks,
			Server:   s.Server,
			Port:     port,
			Shadowsocks: &ir.Shadowsocks{
				Method:     s.Method,
				Password:   s.Password,
				Plugin:     normalizeSSPlugin(s.Plugin),
				PluginOpts: s.PluginOpts,
			},
		})
	}
	if doc.BytesUsed != nil {
		sub.Meta.Download = *doc.BytesUsed
		if doc.BytesRemaining != nil {
			sub.Meta.Total = *doc.BytesUsed + *doc.BytesRemaining
		}
	}
	if len(sub.Nodes) == 0 {
		return nil, fmt.Errorf("no usable servers found (%d skipped)", len(sub.Warnings))
	}
	return sub, nil
}
