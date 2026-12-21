// Package service holds the application logic shared by every front end (the
// CLI today, the desktop app later): importing and updating profiles,
// compiling configuration and managing the core process. Front ends should
// stay thin wrappers around it.
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/Rayoung567/primary/core/adapters"
	"github.com/Rayoung567/primary/core/compile"
	"github.com/Rayoung567/primary/core/coreinstall"
	"github.com/Rayoung567/primary/core/fetch"
	"github.com/Rayoung567/primary/core/ir"
	"github.com/Rayoung567/primary/core/runner"
	"github.com/Rayoung567/primary/core/storage"
)

// Defaults for the local listeners.
const (
	DefaultListenAddr     = "127.0.0.1"
	DefaultListenPort     = 7890
	DefaultControllerPort = 9090
)

// Service is the facade over storage, fetching, compiling and running.
type Service struct {
	Store *storage.Store
	// SpawnSupervisor, when set, starts the watcher that restores the system
	// proxy if the background core dies. The command line front end sets it.
	SpawnSupervisor func() error
}

// New opens the data directory (empty means the default location).
func New(dir string) (*Service, error) {
	st, err := storage.Open(dir)
	if err != nil {
		return nil, err
	}
	return &Service{Store: st}, nil
}

// ImportOptions configures Import.
type ImportOptions struct {
	UserAgent string
	// Format forces an adapter by name instead of auto-detection.
	Format string
	// Client overrides the HTTP client.
	Client *http.Client
}

func isURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// Import adds or replaces a profile from a subscription URL or a local file.
// The first profile imported becomes the active one.
func (s *Service) Import(ctx context.Context, name, source string, opts ImportOptions) (*storage.Profile, error) {
	if err := storage.ValidateName(name); err != nil {
		return nil, err
	}
	p := &storage.Profile{Name: name, UserAgent: opts.UserAgent}
	if old, err := s.Store.LoadProfile(name); err == nil {
		p.Selected = old.Selected
	}
	if isURL(source) {
		p.URL = source
		if _, err := s.refresh(ctx, p, opts.Format, opts.Client, false); err != nil {
			return nil, err
		}
	} else {
		body, err := os.ReadFile(source)
		if err != nil {
			return nil, err
		}
		sub, err := parseBody(body, opts.Format)
		if err != nil {
			return nil, err
		}
		p.Subscription = sub
		p.UpdatedAt = time.Now().UTC()
	}
	if p.Subscription.Meta.Name == "" {
		p.Subscription.Meta.Name = name
	}
	if err := s.Store.SaveProfile(p); err != nil {
		return nil, err
	}
	st, err := s.Store.LoadState()
	if err != nil {
		return nil, err
	}
	if st.Active == "" {
		st.Active = name
		if err := s.Store.SaveState(st); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func parseBody(body []byte, format string) (*ir.Subscription, error) {
	if format != "" {
		return adapters.ParseAs(format, body)
	}
	return adapters.Parse(body)
}

// refresh fetches and parses p.URL and stores the result in p (but does not
// save it). When useETag is set a 304 leaves the subscription untouched and
// reports changed=false.
func (s *Service) refresh(ctx context.Context, p *storage.Profile, format string, client *http.Client, useETag bool) (changed bool, err error) {
	opts := fetch.Options{UserAgent: p.UserAgent, Client: client}
	if useETag && p.Subscription != nil {
		opts.ETag = p.ETag
	}
	res, err := fetch.Fetch(ctx, p.URL, opts)
	if err != nil {
		return false, err
	}
	if res.NotModified {
		p.UpdatedAt = time.Now().UTC()
		return false, nil
	}
	sub, err := parseBody(res.Body, format)
	if err != nil {
		return false, fmt.Errorf("parsing subscription from %s: %w", fetch.RedactURL(p.URL), err)
	}
	sub.Meta = res.Meta
	if sub.Meta.Name == "" && p.Subscription != nil {
		sub.Meta.Name = p.Subscription.Meta.Name
	}
	p.Subscription = sub
	p.ETag = res.ETag
	p.UpdatedAt = time.Now().UTC()
	return true, nil
}

// UpdateResult describes the outcome of updating one profile.
type UpdateResult struct {
	Name    string
	Changed bool
	Nodes   int
	// Skipped is set for profiles that were not fetched: no URL, or checked
	// recently enough (Fresh).
	Skipped bool
	Fresh   bool
	// Err is the failure, if any. The previous content stays in place.
	Err error
}

// UpdateOptions configures Update.
type UpdateOptions struct {
	// ViaProxy fetches through the running core's local proxy instead of
	// directly (useful when the provider's domain is blocked).
	ViaProxy bool
	Client   *http.Client
	// MinAge skips profiles that were checked more recently than this, so a
	// scheduler can call Update often without hitting providers every time.
	// Zero updates everything.
	MinAge time.Duration
	// Now overrides the clock (tests).
	Now func() time.Time
}

// Update refreshes the named profiles (all when names is empty). A failed
// update never replaces the last good subscription; the error is recorded on
// the profile and returned in the result.
func (s *Service) Update(ctx context.Context, names []string, opts UpdateOptions) ([]UpdateResult, error) {
	if len(names) == 0 {
		all, err := s.Store.ListProfiles()
		if err != nil {
			return nil, err
		}
		for _, p := range all {
			names = append(names, p.Name)
		}
	}
	now := opts.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	client := opts.Client
	if opts.ViaProxy {
		st, err := s.Store.LoadState()
		if err != nil {
			return nil, err
		}
		if run, _ := runner.Running(s.Store.PIDPath()); run == nil {
			return nil, errors.New("--via-proxy needs a running core (start it first)")
		}
		u, _ := url.Parse(fmt.Sprintf("http://%s:%d", DefaultListenAddr, orInt(st.ListenPort, DefaultListenPort)))
		client = &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(u)}}
	}

	var results []UpdateResult
	for _, name := range names {
		p, err := s.Store.LoadProfile(name)
		if err != nil {
			return nil, err
		}
		r := UpdateResult{Name: name}
		if p.URL == "" {
			r.Skipped = true
			results = append(results, r)
			continue
		}
		if opts.MinAge > 0 && now().Sub(latest(p.CheckedAt, p.UpdatedAt)) < opts.MinAge {
			r.Skipped, r.Fresh = true, true
			r.Nodes = len(p.Subscription.Nodes)
			results = append(results, r)
			continue
		}
		changed, err := s.refresh(ctx, p, "", client, true)
		p.CheckedAt = now()
		if err != nil {
			p.LastError = err.Error()
			r.Err = err
		} else {
			p.LastError = ""
			r.Changed = changed
		}
		r.Nodes = len(p.Subscription.Nodes)
		if err := s.Store.SaveProfile(p); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, nil
}

func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// Profile loads the named profile, or the active one when name is empty.
func (s *Service) Profile(name string) (*storage.Profile, error) {
	if name == "" {
		st, err := s.Store.LoadState()
		if err != nil {
			return nil, err
		}
		if st.Active == "" {
			return nil, errors.New("no profile imported yet; run `primary import <name> <url>`")
		}
		name = st.Active
	}
	return s.Store.LoadProfile(name)
}

// Use makes a profile the active one.
func (s *Service) Use(name string) error {
	if _, err := s.Store.LoadProfile(name); err != nil {
		return err
	}
	st, err := s.Store.LoadState()
	if err != nil {
		return err
	}
	st.Active = name
	return s.Store.SaveState(st)
}

// Remove deletes a profile; if it was active, another one (or none) becomes
// active.
func (s *Service) Remove(name string) error {
	if err := s.Store.DeleteProfile(name); err != nil {
		return err
	}
	st, err := s.Store.LoadState()
	if err != nil {
		return err
	}
	if st.Active == name {
		st.Active = ""
		if rest, _ := s.Store.ListProfiles(); len(rest) > 0 {
			st.Active = rest[0].Name
		}
		return s.Store.SaveState(st)
	}
	return nil
}

// ResolveNode maps user input (exact name, 1-based index or unique
// case-insensitive substring) to a node name; "auto" selects automatically.
func ResolveNode(sub *ir.Subscription, query string) (string, error) {
	if query == compile.SelectAuto {
		return compile.SelectAuto, nil
	}
	for _, n := range sub.Nodes {
		if n.Name == query {
			return n.Name, nil
		}
	}
	var idx int
	if _, err := fmt.Sscanf(query, "%d", &idx); err == nil && fmt.Sprint(idx) == query {
		if idx >= 1 && idx <= len(sub.Nodes) {
			return sub.Nodes[idx-1].Name, nil
		}
		return "", fmt.Errorf("node index %d out of range (1-%d)", idx, len(sub.Nodes))
	}
	var matches []string
	for _, n := range sub.Nodes {
		if strings.Contains(strings.ToLower(n.Name), strings.ToLower(query)) {
			matches = append(matches, n.Name)
		}
	}
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("no node matches %q", query)
	case 1:
		return matches[0], nil
	}
	return "", fmt.Errorf("%q is ambiguous: matches %s", query, strings.Join(matches, ", "))
}

// Select chooses a node of a profile (empty name = active). When the core is
// running with that profile the switch is applied live; applied reports it.
func (s *Service) Select(ctx context.Context, profile, query string) (node string, applied bool, err error) {
	p, err := s.Profile(profile)
	if err != nil {
		return "", false, err
	}
	node, err = ResolveNode(p.Subscription, query)
	if err != nil {
		return "", false, err
	}
	p.Selected = node
	if err := s.Store.SaveProfile(p); err != nil {
		return "", false, err
	}

	run, err := runner.Running(s.Store.PIDPath())
	if err != nil || run == nil {
		return node, false, err
	}
	st, err := s.Store.LoadState()
	if err != nil {
		return node, false, err
	}
	if st.Active != p.Name || st.Secret == "" {
		return node, false, nil
	}
	tag := compile.SelectAuto
	if node != compile.SelectAuto {
		names := make([]string, len(p.Subscription.Nodes))
		for i, n := range p.Subscription.Nodes {
			names[i] = n.Name
		}
		tags := compile.UniqueTags(names)
		for i, n := range names {
			if n == node {
				tag = tags[i]
				break
			}
		}
	}
	ctl := s.controller(st)
	if err := ctl.Select(ctx, compile.TagSelector, tag); err != nil {
		return node, false, fmt.Errorf("saved, but switching the running core failed: %w", err)
	}
	return node, true, nil
}

func (s *Service) controller(st *storage.State) *runner.Controller {
	return &runner.Controller{
		Addr:   fmt.Sprintf("127.0.0.1:%d", orInt(st.ControllerPort, DefaultControllerPort)),
		Secret: st.Secret,
	}
}

func orInt(v, def int) int {
	if v == 0 {
		return def
	}
	return v
}

func randomSecret() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// RunOptions configures preparing and starting the core.
type RunOptions struct {
	Profile string // empty = active
	// Core is an explicit sing-box binary path.
	Core           string
	ListenAddr     string
	ListenPort     int
	ControllerPort int
	// Tun captures all system traffic through a TUN device (needs
	// administrator privileges).
	Tun bool
	// SystemProxy points the OS proxy settings at the local proxy while the
	// core runs, and restores them afterwards.
	SystemProxy bool
}

func (o RunOptions) validate() error {
	if o.Tun && o.SystemProxy {
		return errors.New("--tun and --system-proxy are alternatives: TUN already captures all traffic")
	}
	return nil
}

// Prepared is a compiled and validated configuration ready to run.
type Prepared struct {
	Profile     *storage.Profile
	Core        *runner.SingBox
	CoreVersion string
	ConfigPath  string
	Output      *compile.Output
	ListenAddr  string
	ListenPort  int
	Tun         bool
	Warnings    []string
}

// Compile produces the sing-box config for a profile without touching the
// core or the run directory. The controller secret is a placeholder unless a
// real one is already stored.
func (s *Service) Compile(opts RunOptions) (*compile.Output, *storage.Profile, error) {
	p, err := s.Profile(opts.Profile)
	if err != nil {
		return nil, nil, err
	}
	st, err := s.Store.LoadState()
	if err != nil {
		return nil, nil, err
	}
	out, _, err := s.compileFor(p, st, opts)
	return out, p, err
}

func (s *Service) compileFor(p *storage.Profile, st *storage.State, opts RunOptions) (*compile.Output, []string, error) {
	var warnings []string
	selected := p.Selected
	if selected != "" && selected != compile.SelectAuto {
		found := false
		for _, n := range p.Subscription.Nodes {
			found = found || n.Name == selected
		}
		if !found {
			warnings = append(warnings, fmt.Sprintf("previously selected node %q no longer exists; using auto", selected))
			selected = ""
		}
	}
	listenPort := orInt(opts.ListenPort, orInt(st.ListenPort, DefaultListenPort))
	ctlPort := orInt(opts.ControllerPort, orInt(st.ControllerPort, DefaultControllerPort))
	secret := st.Secret
	if secret == "" {
		secret = "<generated on start>"
	}
	out, err := compile.SingBox(p.Subscription, compile.Options{
		ListenAddr:       orStr(opts.ListenAddr, DefaultListenAddr),
		ListenPort:       listenPort,
		ControllerAddr:   fmt.Sprintf("127.0.0.1:%d", ctlPort),
		ControllerSecret: secret,
		Selected:         selected,
		Tun:              opts.Tun,
	})
	return out, warnings, err
}

func orStr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// Prepare compiles the profile, writes the config into the run directory,
// locates the core and validates the config with it.
func (s *Service) Prepare(ctx context.Context, opts RunOptions) (*Prepared, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}
	if opts.Tun {
		if err := checkTunPrivileges(); err != nil {
			return nil, err
		}
	}
	p, err := s.Profile(opts.Profile)
	if err != nil {
		return nil, err
	}
	st, err := s.Store.LoadState()
	if err != nil {
		return nil, err
	}
	if st.Secret == "" {
		if st.Secret, err = randomSecret(); err != nil {
			return nil, err
		}
	}
	st.Active = p.Name
	st.Tun = opts.Tun
	st.ListenPort = orInt(opts.ListenPort, orInt(st.ListenPort, DefaultListenPort))
	st.ControllerPort = orInt(opts.ControllerPort, orInt(st.ControllerPort, DefaultControllerPort))

	out, warnings, err := s.compileFor(p, st, opts)
	if err != nil {
		return nil, err
	}
	bin, err := runner.Locate(opts.Core, s.Store.BinDir())
	if err != nil {
		return nil, err
	}
	core := &runner.SingBox{Binary: bin}
	version, err := core.EnsureSupported(ctx)
	if err != nil {
		return nil, err
	}

	cfgPath := s.Store.ConfigPath()
	if err := storage.WriteFileAtomic(cfgPath, out.Config); err != nil {
		return nil, err
	}
	if err := core.Check(ctx, cfgPath); err != nil {
		return nil, err
	}
	if err := s.Store.SaveState(st); err != nil {
		return nil, err
	}
	return &Prepared{
		Profile:     p,
		Core:        core,
		CoreVersion: version,
		ConfigPath:  cfgPath,
		Output:      out,
		ListenAddr:  orStr(opts.ListenAddr, DefaultListenAddr),
		ListenPort:  st.ListenPort,
		Tun:         opts.Tun,
		Warnings:    warnings,
	}, nil
}

// ErrAlreadyRunning is returned when a background core is already running.
var ErrAlreadyRunning = errors.New("core is already running (use `primary stop` or `primary restart`)")

// Start launches the core in the background.
func (s *Service) Start(ctx context.Context, opts RunOptions) (prep *Prepared, pid int, err error) {
	defer s.handBackOwnership()
	if run, err := runner.Running(s.Store.PIDPath()); err != nil {
		return nil, 0, err
	} else if run != nil {
		return nil, 0, fmt.Errorf("%w (pid %d)", ErrAlreadyRunning, run.PID)
	}
	s.cleanupStaleSystemProxy()
	_ = os.Remove(s.stoppingPath())
	prep, err = s.Prepare(ctx, opts)
	if err != nil {
		return nil, 0, err
	}
	s.clearExitState()
	pid, err = prep.Core.Start(prep.ConfigPath, s.Store.LogPath(), s.Store.PIDPath())
	if err != nil {
		return nil, 0, err
	}
	if opts.SystemProxy {
		if err := s.EnableSystemProxy(prep.ListenAddr, prep.ListenPort); err != nil {
			_, _ = s.Stop()
			return nil, 0, fmt.Errorf("could not set the system proxy (core stopped again): %w", err)
		}
	}
	return prep, pid, nil
}

// Run runs the core in the foreground until ctx is cancelled.
func (s *Service) Run(ctx context.Context, opts RunOptions, prepared func(*Prepared), stdout, stderr io.Writer) error {
	if run, err := runner.Running(s.Store.PIDPath()); err != nil {
		return err
	} else if run != nil {
		return fmt.Errorf("%w (pid %d)", ErrAlreadyRunning, run.PID)
	}
	s.cleanupStaleSystemProxy()
	prep, err := s.Prepare(ctx, opts)
	if err != nil {
		return err
	}
	if opts.SystemProxy {
		if err := s.EnableSystemProxy(prep.ListenAddr, prep.ListenPort); err != nil {
			return fmt.Errorf("could not set the system proxy: %w", err)
		}
		defer func() { _, _ = s.RestoreSystemProxy() }()
	}
	if prepared != nil {
		prepared(prep)
	}
	return prep.Core.Run(ctx, prep.ConfigPath, stdout, stderr)
}

// Stop stops the background core and restores the system proxy settings if
// this tool had changed them; false means there was nothing to stop.
func (s *Service) Stop() (bool, error) {
	defer s.handBackOwnership()
	// Tell the watcher this is deliberate before the core goes away.
	_ = os.WriteFile(s.stoppingPath(), nil, 0o600)
	stopped, err := runner.Stop(s.Store.PIDPath(), 10*time.Second)
	restored, rerr := s.RestoreSystemProxy()
	if err == nil && rerr != nil {
		err = fmt.Errorf("restoring system proxy: %w", rerr)
	}
	s.waitSupervisorGone(3 * time.Second)
	if !s.supervisorRunning() {
		_ = os.Remove(s.stoppingPath())
	}
	s.clearExitState()
	return stopped || restored, err
}

// Status is a snapshot for display.
type Status struct {
	Running    bool   `json:"running"`
	PID        int    `json:"pid,omitempty"`
	Profile    string `json:"profile,omitempty"`
	ListenAddr string `json:"listen_addr"`
	ListenPort int    `json:"listen_port"`
	// Selected is the stored selection of the active profile ("" = auto).
	Selected string `json:"selected,omitempty"`
	// Current is the outbound the running core reports using, if reachable.
	Current string   `json:"current,omitempty"`
	Meta    *ir.Meta `json:"meta,omitempty"`
	Nodes   int      `json:"nodes"`
	LogPath string   `json:"log_path"`
	// Tun and SystemProxy report how traffic is captured.
	Tun         bool `json:"tun"`
	SystemProxy bool `json:"system_proxy"`
	// StaleProxy means the system proxy still points at a core that is no
	// longer running, so the internet is broken until it is restored.
	StaleProxy bool `json:"stale_proxy,omitempty"`
	// CoreExited is set when the core went away without `stop`.
	CoreExited *ExitNote `json:"core_exited,omitempty"`
}

// Status reports the current state.
func (s *Service) Status(ctx context.Context) (*Status, error) {
	st, err := s.Store.LoadState()
	if err != nil {
		return nil, err
	}
	out := &Status{
		Profile:    st.Active,
		ListenAddr: DefaultListenAddr,
		ListenPort: orInt(st.ListenPort, DefaultListenPort),
		LogPath:    s.Store.LogPath(),

		SystemProxy: s.SystemProxyActive(),
	}
	if st.Active != "" {
		if p, err := s.Store.LoadProfile(st.Active); err == nil {
			out.Selected = p.Selected
			out.Meta = &p.Subscription.Meta
			out.Nodes = len(p.Subscription.Nodes)
		}
	}
	prev, _ := runner.ReadPID(s.Store.PIDPath())
	run, err := runner.Running(s.Store.PIDPath())
	if err != nil {
		return nil, err
	}
	if run == nil {
		_, markerErr := os.Stat(s.stoppingPath())
		if markerErr != nil && (prev != nil || out.SystemProxy) {
			s.noteExit()
		}
		out.StaleProxy = out.SystemProxy
		out.CoreExited = s.loadExitNote()
	}
	if run != nil {
		out.Running, out.PID = true, run.PID
		out.Tun = st.Tun
		if st.Secret != "" {
			if now, err := s.controller(st).Selected(ctx, compile.TagSelector); err == nil {
				out.Current = now
			}
		}
	}
	return out, nil
}

// Logs returns the last n lines of the background core's log.
func (s *Service) Logs(n int) (string, error) {
	b, err := os.ReadFile(s.Store.LogPath())
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if n > 0 && len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n"), nil
}

// InstallCore downloads sing-box (latest stable when version is empty) into
// the data directory's bin folder after verifying its SHA-256 checksum, then
// checks that it is a supported version.
func (s *Service) InstallCore(ctx context.Context, version, sha256 string) (*coreinstall.Result, error) {
	res, err := coreinstall.Install(ctx, coreinstall.Options{Version: version, SHA256: sha256, Dir: s.Store.BinDir()})
	if err != nil {
		return nil, err
	}
	core := &runner.SingBox{Binary: res.Path}
	if _, err := core.EnsureSupported(ctx); err != nil {
		return res, fmt.Errorf("installed %s but it is unusable: %w", res.Path, err)
	}
	return res, nil
}

// CoreInfo describes the sing-box that would be used.
type CoreInfo struct {
	Path    string `json:"path"`
	Version string `json:"version"`
	// Supported is false when the core is older than runner.MinVersion.
	Supported bool `json:"supported"`
}

// Core locates sing-box (explicit path, $PRIMARY_SINGBOX, data dir, PATH) and
// reports its version.
func (s *Service) Core(ctx context.Context, explicit string) (*CoreInfo, error) {
	bin, err := runner.Locate(explicit, s.Store.BinDir())
	if err != nil {
		return nil, err
	}
	v, err := (&runner.SingBox{Binary: bin}).Version(ctx)
	if err != nil {
		return nil, err
	}
	ok, _ := runner.VersionAtLeast(v, runner.MinVersion)
	return &CoreInfo{Path: bin, Version: v, Supported: ok}, nil
}

// ExportPrimary returns the profile as a document of the project's own
// subscription format.
func (s *Service) ExportPrimary(profile string) ([]byte, error) {
	p, err := s.Profile(profile)
	if err != nil {
		return nil, err
	}
	return adapters.MarshalPrimary(p.Subscription)
}
