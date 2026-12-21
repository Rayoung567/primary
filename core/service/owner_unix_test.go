//go:build !windows

package service

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestChownTreeDoesNotFollowSymlinks(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "a", "b"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a", "b", "f"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "a", "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(root, "dirlink")); err != nil {
		t.Fatal(err)
	}
	// Changing to our own uid/gid is allowed without privileges and still
	// exercises the traversal.
	if err := chownTree(root, os.Getuid(), os.Getgid()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal(err)
	}
	if err := chownTree(filepath.Join(root, "dirlink"), os.Getuid(), os.Getgid()); err == nil {
		t.Error("a symlink as the root of the walk must be refused")
	} else if err != syscall.ELOOP && err != syscall.ENOTDIR {
		t.Errorf("unexpected error %v", err)
	}
}
