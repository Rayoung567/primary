// Package storage persists profiles (subscriptions) and runtime state on the
// local disk. Files are written atomically and readable only by the owner
// because profile URLs usually contain an access token.
package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"github.com/Rayoung567/primary/core/ir"
)

// EnvHome overrides the data directory.
const EnvHome = "PRIMARY_HOME"

// ErrNotFound is returned when a profile does not exist.
var ErrNotFound = errors.New("not found")

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// ValidateName reports whether name is usable as a profile name.
func ValidateName(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("invalid profile name %q (use letters, digits, '.', '_' and '-', max 64 characters)", name)
	}
	return nil
}

// Profile is one imported subscription together with its last successfully
// parsed content. Keeping Subscription around gives failed updates something
// to fall back to.
type Profile struct {
	Name string `json:"name"`
	// URL is the subscription URL; empty for profiles imported from a file.
	URL       string `json:"url,omitempty"`
	UserAgent string `json:"user_agent,omitempty"`
	ETag      string `json:"etag,omitempty"`
	// Selected is the chosen node name, or "" / "auto" for automatic.
	Selected  string    `json:"selected,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
	// LastError is the error of the most recent failed update, if any.
	LastError string `json:"last_error,omitempty"`
	// CheckedAt is the time of the last update attempt, successful or not;
	// scheduled updates use it so that a failing provider is not hammered.
	CheckedAt    time.Time        `json:"checked_at,omitempty"`
	Subscription *ir.Subscription `json:"subscription"`
}

// State is global settings and runtime information.
type State struct {
	Active string `json:"active,omitempty"` // active profile name
	// ListenPort and ControllerPort are the local proxy and API ports.
	ListenPort     int    `json:"listen_port,omitempty"`
	ControllerPort int    `json:"controller_port,omitempty"`
	Secret         string `json:"secret,omitempty"` // controller secret
	// Tun records whether the core was last prepared with TUN mode.
	Tun bool `json:"tun,omitempty"`
}

// Store is a data directory.
type Store struct {
	Dir string
}

// DefaultDir returns the data directory: $PRIMARY_HOME or the user config
// directory joined with "primary".
func DefaultDir() (string, error) {
	if d := os.Getenv(EnvHome); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine config directory (set %s): %w", EnvHome, err)
	}
	return filepath.Join(base, "primary"), nil
}

// Open opens (creating if needed) the store at dir. An empty dir means
// DefaultDir.
func Open(dir string) (*Store, error) {
	if dir == "" {
		var err error
		if dir, err = DefaultDir(); err != nil {
			return nil, err
		}
	}
	s := &Store{Dir: dir}
	for _, d := range []string{s.Dir, s.profilesDir(), s.RunDir(), s.BinDir()} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) profilesDir() string { return filepath.Join(s.Dir, "profiles") }

// RunDir holds the generated config, pid file and log of the running core.
func (s *Store) RunDir() string { return filepath.Join(s.Dir, "run") }

// BinDir is searched for a sing-box binary.
func (s *Store) BinDir() string { return filepath.Join(s.Dir, "bin") }

// ConfigPath is the generated sing-box configuration.
func (s *Store) ConfigPath() string { return filepath.Join(s.RunDir(), "config.json") }

// PIDPath is the pid file of the background core.
func (s *Store) PIDPath() string { return filepath.Join(s.RunDir(), "core.pid") }

// LogPath is the log file of the background core.
func (s *Store) LogPath() string { return filepath.Join(s.RunDir(), "core.log") }

func (s *Store) profilePath(name string) string {
	return filepath.Join(s.profilesDir(), name+".json")
}

// SaveProfile writes p atomically.
func (s *Store) SaveProfile(p *Profile) error {
	if err := ValidateName(p.Name); err != nil {
		return err
	}
	return writeJSON(s.profilePath(p.Name), p)
}

// LoadProfile reads a profile.
func (s *Store) LoadProfile(name string) (*Profile, error) {
	if err := ValidateName(name); err != nil {
		return nil, err
	}
	var p Profile
	if err := readJSON(s.profilePath(name), &p); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("profile %q: %w", name, ErrNotFound)
		}
		return nil, fmt.Errorf("profile %q: %w", name, err)
	}
	return &p, nil
}

// DeleteProfile removes a profile.
func (s *Store) DeleteProfile(name string) error {
	if err := ValidateName(name); err != nil {
		return err
	}
	if err := os.Remove(s.profilePath(name)); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("profile %q: %w", name, ErrNotFound)
		}
		return err
	}
	return nil
}

// ListProfiles returns all profiles sorted by name. Unreadable profile files
// are skipped.
func (s *Store) ListProfiles() ([]*Profile, error) {
	entries, err := os.ReadDir(s.profilesDir())
	if err != nil {
		return nil, err
	}
	var out []*Profile
	for _, e := range entries {
		name, ok := cutSuffix(e.Name(), ".json")
		if !ok || e.IsDir() {
			continue
		}
		if p, err := s.LoadProfile(name); err == nil {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// LoadState reads the state file; a missing file yields an empty State.
func (s *Store) LoadState() (*State, error) {
	var st State
	err := readJSON(filepath.Join(s.Dir, "state.json"), &st)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("state: %w", err)
	}
	return &st, nil
}

// SaveState writes the state file.
func (s *Store) SaveState(st *State) error {
	return writeJSON(filepath.Join(s.Dir, "state.json"), st)
}

func cutSuffix(s, suffix string) (string, bool) {
	if len(s) > len(suffix) && s[len(s)-len(suffix):] == suffix {
		return s[:len(s)-len(suffix)], true
	}
	return s, false
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// WriteFileAtomic writes data to path via a temp file and rename, with 0600
// permissions.
func WriteFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, append(b, '\n'))
}
