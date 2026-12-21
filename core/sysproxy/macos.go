package sysproxy

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// macManager uses networksetup, applying the proxy to every enabled network
// service.
type macManager struct {
	run execFunc
}

func (macManager) Name() string { return "networksetup" }

type macProxy struct {
	Enabled bool   `json:"enabled"`
	Server  string `json:"server,omitempty"`
	Port    int    `json:"port,omitempty"`
}

type macService struct {
	Web    macProxy `json:"web"`
	Secure macProxy `json:"secure"`
	Socks  macProxy `json:"socks"`
}

// macKinds lists the proxy kinds with their networksetup verbs.
var macKinds = []struct {
	get, set, state string
	field           func(*macService) *macProxy
}{
	{"-getwebproxy", "-setwebproxy", "-setwebproxystate", func(s *macService) *macProxy { return &s.Web }},
	{"-getsecurewebproxy", "-setsecurewebproxy", "-setsecurewebproxystate", func(s *macService) *macProxy { return &s.Secure }},
	{"-getsocksfirewallproxy", "-setsocksfirewallproxy", "-setsocksfirewallproxystate", func(s *macService) *macProxy { return &s.Socks }},
}

func (m macManager) services() ([]string, error) {
	out, err := m.run("networksetup", "-listallnetworkservices")
	if err != nil {
		return nil, err
	}
	var names []string
	for i, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		// The first line is an explanatory notice; "*" marks disabled services.
		if i == 0 || line == "" || strings.HasPrefix(line, "*") {
			continue
		}
		names = append(names, line)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%w: no network services found", ErrUnsupported)
	}
	return names, nil
}

func parseMacProxy(out string) macProxy {
	var p macProxy
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "Enabled":
			p.Enabled = strings.EqualFold(v, "yes")
		case "Server":
			p.Server = v
		case "Port":
			p.Port, _ = strconv.Atoi(v)
		}
	}
	return p
}

func (m macManager) Enable(s Settings) ([]byte, error) {
	names, err := m.services()
	if err != nil {
		return nil, err
	}
	snap := map[string]*macService{}
	for _, name := range names {
		svc := &macService{}
		for _, k := range macKinds {
			out, err := m.run("networksetup", k.get, name)
			if err != nil {
				return nil, err
			}
			*k.field(svc) = parseMacProxy(string(out))
		}
		snap[name] = svc
	}
	b, err := json.Marshal(snap)
	if err != nil {
		return nil, err
	}
	port := strconv.Itoa(s.Port)
	for _, name := range names {
		for _, k := range macKinds {
			if _, err := m.run("networksetup", k.set, name, s.Host, port, "off"); err != nil {
				return b, err
			}
			if _, err := m.run("networksetup", k.state, name, "on"); err != nil {
				return b, err
			}
		}
	}
	return b, nil
}

func (m macManager) Restore(snapshot []byte) error {
	var snap map[string]*macService
	if err := json.Unmarshal(snapshot, &snap); err != nil {
		return fmt.Errorf("corrupt system proxy snapshot: %w", err)
	}
	var firstErr error
	for name, svc := range snap {
		for _, k := range macKinds {
			prev := k.field(svc)
			var err error
			if prev.Enabled && prev.Server != "" {
				_, err = m.run("networksetup", k.set, name, prev.Server, strconv.Itoa(prev.Port), "off")
				if err == nil {
					_, err = m.run("networksetup", k.state, name, "on")
				}
			} else {
				_, err = m.run("networksetup", k.state, name, "off")
			}
			if err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}
