//go:build windows

package pmi

import (
	"os"
	"os/exec"
	"syscall"
	"time"
)

const (
	createNewProcessGroup = 0x00000200
	detachedProcess       = 0x00000008
)

// detach 用 DETACHED_PROCESS + 新进程组，避免内核跟着 GUI 一起被关掉。
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup | detachedProcess}
}

// isAdmin 恒返回 false：Windows 上不去猜令牌，TUN 一律走 UAC 提权（已提权时也无害）。
func isAdmin() bool { return false }

func killPID(pid int) {
	p, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	_ = p.Kill()
	time.Sleep(300 * time.Millisecond)
}
