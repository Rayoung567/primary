package sysproxy

import (
	"encoding/json"
	"fmt"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

const inetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

type windowsManager struct{}

func newPlatform(execFunc) (Manager, error) { return windowsManager{}, nil }

func (windowsManager) Name() string { return "registry" }

type winSnapshot struct {
	Enable      uint32 `json:"enable"`
	HaveServer  bool   `json:"have_server"`
	Server      string `json:"server,omitempty"`
	HaveOver    bool   `json:"have_override"`
	Override    string `json:"override,omitempty"`
	HaveEnabled bool   `json:"have_enable"`
}

func (windowsManager) Enable(s Settings) ([]byte, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetSettingsKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()

	var snap winSnapshot
	if v, _, err := k.GetIntegerValue("ProxyEnable"); err == nil {
		snap.Enable, snap.HaveEnabled = uint32(v), true
	}
	if v, _, err := k.GetStringValue("ProxyServer"); err == nil {
		snap.Server, snap.HaveServer = v, true
	}
	if v, _, err := k.GetStringValue("ProxyOverride"); err == nil {
		snap.Override, snap.HaveOver = v, true
	}
	b, err := json.Marshal(snap)
	if err != nil {
		return nil, err
	}

	// A bare host:port is used for every protocol; the mixed inbound accepts
	// plain HTTP proxy requests and CONNECT.
	if err := k.SetStringValue("ProxyServer", fmt.Sprintf("%s:%d", s.Host, s.Port)); err != nil {
		return nil, err
	}
	if !snap.HaveOver {
		if err := k.SetStringValue("ProxyOverride", "<local>"); err != nil {
			return nil, err
		}
	}
	if err := k.SetDWordValue("ProxyEnable", 1); err != nil {
		return b, err
	}
	notifyChange()
	return b, nil
}

func (windowsManager) Restore(snapshot []byte) error {
	var snap winSnapshot
	if err := json.Unmarshal(snapshot, &snap); err != nil {
		return fmt.Errorf("corrupt system proxy snapshot: %w", err)
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, inetSettingsKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if snap.HaveServer {
		err = k.SetStringValue("ProxyServer", snap.Server)
	} else {
		err = deleteValue(k, "ProxyServer")
	}
	if err == nil {
		if snap.HaveOver {
			err = k.SetStringValue("ProxyOverride", snap.Override)
		} else {
			err = deleteValue(k, "ProxyOverride")
		}
	}
	if err == nil {
		err = k.SetDWordValue("ProxyEnable", snap.Enable)
	}
	notifyChange()
	return err
}

func deleteValue(k registry.Key, name string) error {
	if err := k.DeleteValue(name); err != nil && err != registry.ErrNotExist {
		return err
	}
	return nil
}

// notifyChange tells WinINet consumers (browsers, etc.) to re-read the
// settings.
func notifyChange() {
	proc := syscall.NewLazyDLL("wininet.dll").NewProc("InternetSetOptionW")
	const settingsChanged, refresh = 39, 37
	proc.Call(0, settingsChanged, 0, 0)
	proc.Call(0, refresh, 0, 0)
}
