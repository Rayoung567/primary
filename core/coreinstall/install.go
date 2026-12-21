// Package coreinstall downloads the sing-box release binary for the current
// platform and verifies it against a SHA-256 checksum before installing it.
package coreinstall

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Defaults.
const (
	DefaultAPIBase = "https://api.github.com/repos/SagerNet/sing-box"
	// maxDownload bounds the archive size; real releases are ~30 MB.
	maxDownload = 200 << 20
	// maxBinary bounds the extracted binary.
	maxBinary = 300 << 20
)

// Options configures Install.
type Options struct {
	// Version is a release such as "1.12.12" or "v1.12.12"; empty means the
	// latest stable release.
	Version string
	// Dir is the directory the binary is installed into.
	Dir string
	// SHA256 overrides the checksum published by the release API. Use it to
	// pin a known-good digest.
	SHA256 string
	// OS and Arch default to the current platform.
	OS, Arch string
	// APIBase defaults to DefaultAPIBase.
	APIBase string
	// Client defaults to a client with a generous timeout.
	Client *http.Client
	// allowHTTP permits non-https URLs (tests only).
	allowHTTP bool
}

// Result describes an installed binary.
type Result struct {
	Version string
	Path    string
	SHA256  string // digest of the downloaded archive
	Asset   string
}

type release struct {
	TagName string  `json:"tag_name"`
	Assets  []asset `json:"assets"`
}

type asset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"` // "sha256:<hex>"
	Size   int64  `json:"size"`
}

// BinaryName is the file name of the installed binary.
func BinaryName(goos string) string {
	if goos == "windows" {
		return "sing-box.exe"
	}
	return "sing-box"
}

// AssetName returns the release asset name for a version and platform, or an
// error when no official build exists for it.
func AssetName(version, goos, goarch string) (string, error) {
	version = strings.TrimPrefix(version, "v")
	switch goos {
	case "linux", "darwin", "windows":
	default:
		return "", fmt.Errorf("no sing-box release build for OS %q", goos)
	}
	switch goarch {
	case "amd64", "arm64":
	case "386":
	default:
		return "", fmt.Errorf("no sing-box release build for architecture %q", goarch)
	}
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("sing-box-%s-%s-%s%s", version, goos, goarch, ext), nil
}

// Install downloads, verifies and installs sing-box into opts.Dir.
func Install(ctx context.Context, opts Options) (*Result, error) {
	if opts.Dir == "" {
		return nil, errors.New("install directory not set")
	}
	if opts.OS == "" {
		opts.OS = runtime.GOOS
	}
	if opts.Arch == "" {
		opts.Arch = runtime.GOARCH
	}
	if opts.APIBase == "" {
		opts.APIBase = DefaultAPIBase
	}
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: 10 * time.Minute}
	}

	rel, err := fetchRelease(ctx, opts)
	if err != nil {
		return nil, err
	}
	version := strings.TrimPrefix(rel.TagName, "v")
	name, err := AssetName(version, opts.OS, opts.Arch)
	if err != nil {
		return nil, err
	}
	var a *asset
	for i := range rel.Assets {
		if rel.Assets[i].Name == name {
			a = &rel.Assets[i]
		}
	}
	if a == nil {
		return nil, fmt.Errorf("release %s has no asset %s", rel.TagName, name)
	}

	want, err := expectedDigest(opts.SHA256, a.Digest)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if err := checkURL(a.URL, opts.allowHTTP); err != nil {
		return nil, err
	}

	if err := os.MkdirAll(opts.Dir, 0o755); err != nil {
		return nil, err
	}
	archive, err := os.CreateTemp(opts.Dir, ".download-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()

	got, err := download(ctx, opts.Client, a.URL, archive)
	if err != nil {
		return nil, err
	}
	if got != want {
		return nil, fmt.Errorf("checksum mismatch for %s: expected %s, got %s; refusing to install", name, want, got)
	}

	tmpBin, err := extractBinary(archive, name, BinaryName(opts.OS), opts.Dir)
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmpBin)
	dest := filepath.Join(opts.Dir, BinaryName(opts.OS))
	if err := os.Rename(tmpBin, dest); err != nil {
		return nil, err
	}
	return &Result{Version: version, Path: dest, SHA256: got, Asset: name}, nil
}

func fetchRelease(ctx context.Context, opts Options) (*release, error) {
	endpoint := strings.TrimRight(opts.APIBase, "/") + "/releases/latest"
	if opts.Version != "" {
		endpoint = strings.TrimRight(opts.APIBase, "/") + "/releases/tags/v" + url.PathEscape(strings.TrimPrefix(opts.Version, "v"))
	}
	if err := checkURL(endpoint, opts.allowHTTP); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "primary")
	resp, err := opts.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching release information: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("sing-box release %q not found", opts.Version)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("fetching release information: %s", resp.Status)
	}
	var rel release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("decoding release information: %w", err)
	}
	if rel.TagName == "" {
		return nil, errors.New("release information has no tag")
	}
	return &rel, nil
}

func checkURL(raw string, allowHTTP bool) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("invalid URL %q", raw)
	}
	if u.Scheme != "https" && !(allowHTTP && u.Scheme == "http") {
		return fmt.Errorf("refusing non-HTTPS URL %q", raw)
	}
	return nil
}

// expectedDigest picks the checksum to enforce: an explicit override wins,
// otherwise the digest published with the release asset. Installing without
// a checksum is never allowed.
func expectedDigest(override, published string) (string, error) {
	d := override
	if d == "" {
		rest, ok := strings.CutPrefix(published, "sha256:")
		if !ok {
			return "", errors.New("the release publishes no SHA-256 digest for this file; pass --sha256 to verify it yourself")
		}
		d = rest
	}
	d = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(d)), "sha256:")
	if b, err := hex.DecodeString(d); err != nil || len(b) != sha256.Size {
		return "", errors.New("invalid SHA-256 digest")
	}
	return d, nil
}

func download(ctx context.Context, client *http.Client, rawURL string, dst io.Writer) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "primary")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("downloading: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("downloading: %s", resp.Status)
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h), io.LimitReader(resp.Body, maxDownload+1))
	if err != nil {
		return "", fmt.Errorf("downloading: %w", err)
	}
	if n > maxDownload {
		return "", fmt.Errorf("download exceeds %d bytes", maxDownload)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// extractBinary copies the sing-box executable out of the archive into a new
// temporary file in dir and returns its path. Only the single expected file
// is read; archive paths are never used to build output paths.
func extractBinary(archive *os.File, archiveName, binName, dir string) (string, error) {
	var src io.Reader
	var closeSrc func()
	var err error
	if strings.HasSuffix(archiveName, ".zip") {
		src, closeSrc, err = zipEntry(archive, binName)
	} else {
		src, closeSrc, err = tarEntry(archive, binName)
	}
	if err != nil {
		return "", err
	}
	defer closeSrc()

	out, err := os.CreateTemp(dir, ".extract-*")
	if err != nil {
		return "", err
	}
	n, err := io.Copy(out, io.LimitReader(src, maxBinary+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxBinary {
		err = fmt.Errorf("binary exceeds %d bytes", maxBinary)
	}
	if err == nil {
		err = os.Chmod(out.Name(), 0o755)
	}
	if err != nil {
		os.Remove(out.Name())
		return "", err
	}
	return out.Name(), nil
}

func tarEntry(f *os.File, binName string) (io.Reader, func(), error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, nil, err
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, nil, fmt.Errorf("opening archive: %w", err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			gz.Close()
			return nil, nil, fmt.Errorf("%s not found in archive", binName)
		}
		if err != nil {
			gz.Close()
			return nil, nil, fmt.Errorf("reading archive: %w", err)
		}
		if h.Typeflag == tar.TypeReg && path.Base(h.Name) == binName {
			return tr, func() { gz.Close() }, nil
		}
	}
}

func zipEntry(f *os.File, binName string) (io.Reader, func(), error) {
	st, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	zr, err := zip.NewReader(f, st.Size())
	if err != nil {
		return nil, nil, fmt.Errorf("opening archive: %w", err)
	}
	for _, e := range zr.File {
		if !e.FileInfo().IsDir() && path.Base(strings.ReplaceAll(e.Name, `\`, "/")) == binName {
			rc, err := e.Open()
			if err != nil {
				return nil, nil, err
			}
			return rc, func() { rc.Close() }, nil
		}
	}
	return nil, nil, fmt.Errorf("%s not found in archive", binName)
}
