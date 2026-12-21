package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// EnvBinary names the environment variable that points at a sing-box binary.
const EnvBinary = "PRIMARY_SINGBOX"

// MinVersion is the oldest sing-box the generated configuration supports
// (the DNS server format with explicit types arrived in 1.12).
const MinVersion = "1.12.0"

// startupGrace is how long Start waits to notice an immediately crashing core.
const startupGrace = 1500 * time.Millisecond

// SingBox runs the sing-box binary as a child process.
type SingBox struct {
	Binary string
}

var _ Core = (*SingBox)(nil)

// Locate finds a sing-box binary: explicit path, $PRIMARY_SINGBOX, binDir,
// then PATH.
func Locate(explicit, binDir string) (string, error) {
	if explicit != "" {
		return resolve(explicit)
	}
	if env := os.Getenv(EnvBinary); env != "" {
		return resolve(env)
	}
	name := "sing-box"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if binDir != "" {
		p := filepath.Join(binDir, name)
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p, nil
		}
	}
	if p, err := exec.LookPath("sing-box"); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("sing-box not found: install it, put it in %s, or set --core / %s", binDir, EnvBinary)
}

func resolve(p string) (string, error) {
	if strings.ContainsRune(p, filepath.Separator) {
		if fi, err := os.Stat(p); err != nil || fi.IsDir() {
			return "", fmt.Errorf("sing-box binary %q not found", p)
		}
		return p, nil
	}
	found, err := exec.LookPath(p)
	if err != nil {
		return "", fmt.Errorf("sing-box binary %q not found in PATH", p)
	}
	return found, nil
}

func (s *SingBox) Name() string { return "sing-box" }

var versionRe = regexp.MustCompile(`(?m)^sing-box version (\S+)`)

func (s *SingBox) Version(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, s.Binary, "version").Output()
	if err != nil {
		return "", fmt.Errorf("running %s version: %w", s.Binary, err)
	}
	m := versionRe.FindSubmatch(out)
	if m == nil {
		return "", fmt.Errorf("unexpected output from %s version", s.Binary)
	}
	return string(m[1]), nil
}

// EnsureSupported returns an error when the installed sing-box is older than
// MinVersion, otherwise its version.
func (s *SingBox) EnsureSupported(ctx context.Context) (string, error) {
	v, err := s.Version(ctx)
	if err != nil {
		return "", err
	}
	ok, err := VersionAtLeast(v, MinVersion)
	if err != nil {
		return v, err
	}
	if !ok {
		return v, fmt.Errorf("sing-box %s is too old; version %s or newer is required", v, MinVersion)
	}
	return v, nil
}

func (s *SingBox) Check(ctx context.Context, configPath string) error {
	cmd := exec.CommandContext(ctx, s.Binary, "check", "-c", configPath)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("sing-box rejected the configuration: %s", strings.TrimSpace(stripANSI(out.String())))
	}
	return nil
}

func (s *SingBox) Run(ctx context.Context, configPath string, stdout, stderr io.Writer) error {
	cmd := exec.CommandContext(ctx, s.Binary, "run", "-c", configPath)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.Cancel = func() error { return interrupt(cmd.Process) }
	cmd.WaitDelay = 10 * time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		// Shutdown was requested; a non-zero exit after the signal is expected.
		return nil
	}
	return err
}

func (s *SingBox) Start(configPath, logPath, pidPath string) (int, error) {
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return 0, err
	}
	defer logFile.Close()

	cmd := exec.Command(s.Binary, "run", "-c", configPath)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("starting %s: %w", s.Binary, err)
	}
	pid := cmd.Process.Pid

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		return 0, fmt.Errorf("sing-box exited immediately (%v); see %s", err, logPath)
	case <-time.After(startupGrace):
	}
	if err := WritePID(pidPath, PIDFile{PID: pid, Config: configPath}); err != nil {
		_ = cmd.Process.Kill()
		return 0, err
	}
	return pid, nil
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }

// VersionAtLeast reports whether version (e.g. "1.12.3", "1.13.0-beta.2" or
// "v1.12") is >= min. Pre-release suffixes are ignored.
func VersionAtLeast(version, min string) (bool, error) {
	a, err := parseVersion(version)
	if err != nil {
		return false, err
	}
	b, err := parseVersion(min)
	if err != nil {
		return false, err
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i], nil
		}
	}
	return true, nil
}

func parseVersion(v string) ([3]int, error) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return out, errors.New("unrecognized version " + strconv.Quote(v))
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, errors.New("unrecognized version " + strconv.Quote(v))
		}
		out[i] = n
	}
	return out, nil
}
