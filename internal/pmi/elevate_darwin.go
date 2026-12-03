//go:build darwin

package pmi

import (
	"fmt"
	"os/exec"
	"strings"
)

// startElevated 用 osascript 弹系统授权框，以管理员身份拉起内核（TUN 必需）。
// 用 shell 包一层是为了把子进程 PID 落到 pidfile，好在 down 时精确杀。
func startElevated(bin string, args []string, logFile, pidFile string) error {
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	parts := []string{q(bin)}
	for _, a := range args {
		parts = append(parts, q(a))
	}
	cmdline := fmt.Sprintf("nohup %s > %s 2>&1 & echo $! > %s",
		strings.Join(parts, " "), q(logFile), q(pidFile))
	script := fmt.Sprintf(`do shell script "%s" with administrator privileges`,
		strings.ReplaceAll(cmdline, `"`, `\"`))
	out, err := exec.Command("osascript", "-e", script).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "User canceled") || strings.Contains(msg, "-128") {
			return fmt.Errorf("已取消授权（TUN 需要管理员权限；也可在终端跑 sudo pmi up --tun）")
		}
		return fmt.Errorf("提权失败: %v %s", err, msg)
	}
	return nil
}

// killElevated 杀掉以 root 起的内核（用户态进程无法直接 SIGTERM root 进程）。
func killElevated(pid int) error {
	script := fmt.Sprintf(`do shell script "kill -9 %d 2>/dev/null; true" with administrator privileges`, pid)
	out, err := exec.Command("osascript", "-e", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("停止内核失败: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
