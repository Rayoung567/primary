//go:build !windows

package service

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// handBackOwnership gives files created while running as root (TUN needs an
// elevated start) back to the user who owns the data directory, so that the
// unprivileged CLI or desktop app can still read and update them. It does
// nothing for normal users or when the directory itself belongs to root.
func (s *Service) handBackOwnership() {
	if os.Geteuid() != 0 {
		return
	}
	fi, err := os.Stat(s.Store.Dir)
	if err != nil {
		return
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st.Uid == 0 {
		return
	}
	_ = chownTree(s.Store.Dir, int(st.Uid), int(st.Gid))
}

// chownTree changes ownership of dir and everything below it. Symbolic links
// are never followed (every step goes through a directory descriptor opened
// with O_NOFOLLOW), so a link planted in the tree cannot redirect the change
// to files elsewhere.
func chownTree(dir string, uid, gid int) error {
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	return chownFD(fd, uid, gid)
}

// chownFD takes ownership of fd and closes it.
func chownFD(fd, uid, gid int) error {
	f := os.NewFile(uintptr(fd), "dir")
	defer f.Close()
	if err := unix.Fchown(fd, uid, gid); err != nil {
		return err
	}
	entries, err := f.ReadDir(-1)
	if err != nil {
		return err
	}
	var first error
	for _, e := range entries {
		var err error
		if e.IsDir() {
			var sub int
			sub, err = unix.Openat(fd, e.Name(), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
			if err == nil {
				err = chownFD(sub, uid, gid)
			}
		} else {
			err = unix.Fchownat(fd, e.Name(), uid, gid, unix.AT_SYMLINK_NOFOLLOW)
		}
		if err != nil && first == nil {
			first = err
		}
	}
	return first
}
