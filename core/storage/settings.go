package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Traffic capture modes.
const (
	ModeProxy  = "proxy"  // local HTTP/SOCKS listener only
	ModeSystem = "system" // also point the OS proxy settings at it
	ModeTun    = "tun"    // capture everything with a TUN device
)

// DefaultAutoUpdateHours is the subscription refresh interval of a fresh
// installation.
const DefaultAutoUpdateHours = 12

// Settings are user preferences shared by the front ends. They live in their
// own file so that they survive profile changes and can be edited by hand.
type Settings struct {
	// Mode is how traffic reaches the proxy: ModeProxy, ModeSystem or ModeTun.
	Mode string `json:"mode"`
	// AutoUpdateHours is the interval for refreshing subscriptions that have
	// a URL; 0 turns scheduled updates off.
	AutoUpdateHours int `json:"auto_update_hours"`
	// CloseToTray keeps the desktop app running in the tray when its window
	// is closed.
	CloseToTray bool `json:"close_to_tray"`
}

// DefaultSettings returns the settings of a fresh installation.
func DefaultSettings() Settings {
	return Settings{Mode: ModeProxy, AutoUpdateHours: DefaultAutoUpdateHours, CloseToTray: true}
}

// Validate normalises and checks the values.
func (s *Settings) Validate() error {
	if s.Mode == "" {
		s.Mode = ModeProxy
	}
	switch s.Mode {
	case ModeProxy, ModeSystem, ModeTun:
	default:
		return fmt.Errorf("unknown mode %q (want %s, %s or %s)", s.Mode, ModeProxy, ModeSystem, ModeTun)
	}
	if s.AutoUpdateHours < 0 || s.AutoUpdateHours > 24*30 {
		return fmt.Errorf("auto-update interval must be between 0 and %d hours", 24*30)
	}
	return nil
}

func (s *Store) settingsPath() string { return filepath.Join(s.Dir, "settings.json") }

// LoadSettings reads the settings; a missing file yields the defaults and
// missing keys keep their default value.
func (s *Store) LoadSettings() (*Settings, error) {
	st := DefaultSettings()
	b, err := os.ReadFile(s.settingsPath())
	if errors.Is(err, fs.ErrNotExist) {
		return &st, nil
	}
	if err != nil {
		return nil, fmt.Errorf("settings: %w", err)
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, fmt.Errorf("settings: %w", err)
	}
	if err := st.Validate(); err != nil {
		return nil, fmt.Errorf("settings: %w", err)
	}
	return &st, nil
}

// SaveSettings validates and writes the settings.
func (s *Store) SaveSettings(st *Settings) error {
	if err := st.Validate(); err != nil {
		return err
	}
	return writeJSON(s.settingsPath(), st)
}
