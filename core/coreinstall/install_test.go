package coreinstall

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const fakeBinary = "#!/bin/sh\necho fake sing-box\n"

func makeTarGz(t *testing.T, entryName string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range []struct{ name, body string }{{"sing-box-x/LICENSE", "license"}, {entryName, fakeBinary}} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(f.body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func makeZip(t *testing.T, entryName string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create(entryName)
	_, _ = w.Write([]byte(fakeBinary))
	zw.Close()
	return buf.Bytes()
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

type fakeRelease struct {
	srv     *httptest.Server
	archive []byte
	digest  string // as published ("" = none)
	tag     string
	asset   string
}

func newFakeRelease(t *testing.T, tag, asset string, archive []byte) *fakeRelease {
	t.Helper()
	fr := &fakeRelease{archive: archive, digest: "sha256:" + sum(archive), tag: tag, asset: asset}
	mux := http.NewServeMux()
	serve := func(w http.ResponseWriter, r *http.Request) {
		rel := map[string]any{"tag_name": fr.tag, "assets": []map[string]any{
			{"name": fr.asset, "browser_download_url": fr.srv.URL + "/dl/" + fr.asset, "digest": fr.digest},
			{"name": "unrelated.apk", "browser_download_url": fr.srv.URL + "/dl/other", "digest": "sha256:00"},
		}}
		_ = json.NewEncoder(w).Encode(rel)
	}
	mux.HandleFunc("/repo/releases/latest", serve)
	mux.HandleFunc("/repo/releases/tags/v"+strings.TrimPrefix(tag, "v"), serve)
	mux.HandleFunc("/dl/", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(fr.archive) })
	fr.srv = httptest.NewServer(mux)
	t.Cleanup(fr.srv.Close)
	return fr
}

func (fr *fakeRelease) opts(dir string) Options {
	return Options{Dir: dir, OS: "linux", Arch: "amd64", APIBase: fr.srv.URL + "/repo", allowHTTP: true}
}

func TestInstallLatestVerifiesAndExtracts(t *testing.T) {
	fr := newFakeRelease(t, "v1.12.12", "sing-box-1.12.12-linux-amd64.tar.gz", makeTarGz(t, "sing-box-1.12.12-linux-amd64/sing-box"))
	dir := t.TempDir()
	res, err := Install(context.Background(), fr.opts(dir))
	if err != nil {
		t.Fatal(err)
	}
	if res.Version != "1.12.12" || res.Path != filepath.Join(dir, "sing-box") || res.SHA256 != sum(fr.archive) {
		t.Errorf("result = %+v", res)
	}
	b, err := os.ReadFile(res.Path)
	if err != nil || string(b) != fakeBinary {
		t.Errorf("binary content = %q, %v", b, err)
	}
	if fi, _ := os.Stat(res.Path); runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("binary not executable: %v", fi.Mode())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("temp files left behind: %v", entries)
	}
}

func TestInstallSpecificVersionAndWindowsZip(t *testing.T) {
	fr := newFakeRelease(t, "v1.13.0", "sing-box-1.13.0-windows-amd64.zip", makeZip(t, "sing-box-1.13.0-windows-amd64/sing-box.exe"))
	o := fr.opts(t.TempDir())
	o.OS, o.Version = "windows", "1.13.0"
	res, err := Install(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(res.Path) != "sing-box.exe" || res.Version != "1.13.0" {
		t.Errorf("result = %+v", res)
	}
}

func TestInstallRejectsChecksumMismatch(t *testing.T) {
	fr := newFakeRelease(t, "v1.12.12", "sing-box-1.12.12-linux-amd64.tar.gz", makeTarGz(t, "sing-box"))
	fr.digest = "sha256:" + strings.Repeat("ab", 32)
	dir := t.TempDir()
	_, err := Install(context.Background(), fr.opts(dir))
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("err = %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("files left after failed verification: %v", entries)
	}
}

func TestInstallRequiresChecksum(t *testing.T) {
	archive := makeTarGz(t, "sing-box")
	fr := newFakeRelease(t, "v1.12.12", "sing-box-1.12.12-linux-amd64.tar.gz", archive)
	fr.digest = ""
	dir := t.TempDir()
	if _, err := Install(context.Background(), fr.opts(dir)); err == nil || !strings.Contains(err.Error(), "--sha256") {
		t.Fatalf("install without any checksum must fail, got %v", err)
	}
	o := fr.opts(dir)
	o.SHA256 = "SHA256:" + strings.ToUpper(sum(archive))
	if _, err := Install(context.Background(), o); err != nil {
		t.Fatalf("explicit checksum: %v", err)
	}
	o.SHA256 = "not-hex"
	if _, err := Install(context.Background(), o); err == nil {
		t.Error("malformed checksum accepted")
	}
}

func TestInstallExplicitChecksumOverridesPublished(t *testing.T) {
	archive := makeTarGz(t, "sing-box")
	fr := newFakeRelease(t, "v1.12.12", "sing-box-1.12.12-linux-amd64.tar.gz", archive)
	o := fr.opts(t.TempDir())
	o.SHA256 = strings.Repeat("00", 32)
	if _, err := Install(context.Background(), o); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Errorf("pinned wrong checksum should fail, got %v", err)
	}
}

func TestInstallErrors(t *testing.T) {
	fr := newFakeRelease(t, "v1.12.12", "sing-box-1.12.12-linux-amd64.tar.gz", makeTarGz(t, "sing-box"))

	o := fr.opts(t.TempDir())
	o.Arch = "arm64"
	if _, err := Install(context.Background(), o); err == nil || !strings.Contains(err.Error(), "no asset") {
		t.Errorf("missing asset: %v", err)
	}
	o = fr.opts(t.TempDir())
	o.OS = "plan9"
	if _, err := Install(context.Background(), o); err == nil {
		t.Error("unsupported OS accepted")
	}
	o = fr.opts(t.TempDir())
	o.Version = "9.9.9"
	if _, err := Install(context.Background(), o); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("unknown version: %v", err)
	}
	o = fr.opts(t.TempDir())
	o.allowHTTP = false
	if _, err := Install(context.Background(), o); err == nil || !strings.Contains(err.Error(), "non-HTTPS") {
		t.Errorf("http accepted: %v", err)
	}
	bad := newFakeRelease(t, "v1.12.12", "sing-box-1.12.12-linux-amd64.tar.gz", makeTarGz(t, "something-else"))
	if _, err := Install(context.Background(), bad.opts(t.TempDir())); err == nil || !strings.Contains(err.Error(), "not found in archive") {
		t.Errorf("archive without binary: %v", err)
	}
}

func TestAssetName(t *testing.T) {
	cases := []struct{ v, os, arch, want string }{
		{"v1.14.10", "linux", "amd64", "sing-box-1.14.10-linux-amd64.tar.gz"},
		{"1.12.12", "darwin", "arm64", "sing-box-1.12.12-darwin-arm64.tar.gz"},
		{"1.12.12", "windows", "amd64", "sing-box-1.12.12-windows-amd64.zip"},
	}
	for _, c := range cases {
		if got, err := AssetName(c.v, c.os, c.arch); err != nil || got != c.want {
			t.Errorf("AssetName(%v) = %q, %v", c, got, err)
		}
	}
	if _, err := AssetName("1.0.0", "linux", "mips"); err == nil {
		t.Error("unsupported arch accepted")
	}
}
