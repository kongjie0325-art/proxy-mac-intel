//go:build !windows

package pmi

import (
	"os"
	"os/exec"
	"syscall"
	"time"
)

// detach 让内核进程脱离当前会话，父进程退出后继续运行。
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func isAdmin() bool { return os.Geteuid() == 0 }

func killPID(pid int) {
	_ = syscall.Kill(pid, syscall.SIGTERM)
	time.Sleep(300 * time.Millisecond)
	_ = syscall.Kill(pid, syscall.SIGKILL)
}
