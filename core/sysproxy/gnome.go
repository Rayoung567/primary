package sysproxy

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// gnomeManager uses gsettings (GNOME and compatible desktops such as
// Cinnamon, Budgie, Unity and Pantheon, which share the schema).
type gnomeManager struct {
	run execFunc
}

func (gnomeManager) Name() string { return "gsettings" }

const gsProxy = "org.gnome.system.proxy"

func (g gnomeManager) Enable(s Settings) ([]byte, error) {
	if _, err := g.run("gsettings", "list-keys", gsProxy); err != nil {
		return nil, fmt.Errorf("%w: gsettings schema %s unavailable (not a GNOME-based desktop?)", ErrUnsupported, gsProxy)
	}
	prev, err := g.run("gsettings", "get", gsProxy, "mode")
	if err != nil {
		return nil, err
	}
	snap, err := json.Marshal(map[string]string{"mode": strings.TrimSpace(string(prev))})
	if err != nil {
		return nil, err
	}
	port := strconv.Itoa(s.Port)
	for _, sub := range []string{"http", "https", "socks"} {
		schema := gsProxy + "." + sub
		if _, err := g.run("gsettings", "set", schema, "host", s.Host); err != nil {
			return nil, err
		}
		if _, err := g.run("gsettings", "set", schema, "port", port); err != nil {
			return nil, err
		}
	}
	if _, err := g.run("gsettings", "set", gsProxy, "mode", "manual"); err != nil {
		return nil, err
	}
	return snap, nil
}

func (g gnomeManager) Restore(snapshot []byte) error {
	var snap map[string]string
	if err := json.Unmarshal(snapshot, &snap); err != nil {
		return fmt.Errorf("corrupt system proxy snapshot: %w", err)
	}
	mode := snap["mode"]
	if mode == "" {
		mode = "none"
	}
	_, err := g.run("gsettings", "set", gsProxy, "mode", mode)
	return err
}
