//go:build !windows

package runner

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func interrupt(p *os.Process) error { return p.Signal(syscall.SIGTERM) }

func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// processLooksLike guards against PID reuse: it checks that the process
// command line mentions the config file we started it with. When the command
// line cannot be read it gives the benefit of the doubt.
func processLooksLike(pid int, config string) bool {
	if config == "" {
		return true
	}
	cmdline := ""
	if b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline"); err == nil {
		cmdline = strings.ReplaceAll(string(b), "\x00", " ")
	} else if out, err := exec.Command("ps", "-o", "command=", "-p", strconv.Itoa(pid)).Output(); err == nil {
		cmdline = string(out)
	} else {
		return true
	}
	return strings.Contains(cmdline, config)
}
