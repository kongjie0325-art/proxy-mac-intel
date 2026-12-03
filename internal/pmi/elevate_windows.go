//go:build windows

package pmi

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// startElevated 用 PowerShell 的 -Verb RunAs 触发 UAC，以管理员身份拉起内核（TUN 必需）。
func startElevated(bin string, args []string, logFile, pidFile string) error {
	quoted := make([]string, 0, len(args))
	for _, a := range args {
		quoted = append(quoted, "'"+strings.ReplaceAll(a, "'", "''")+"'")
	}
	ps := fmt.Sprintf(
		`$p = Start-Process -FilePath '%s' -ArgumentList %s -PassThru -Verb RunAs `+
			`-RedirectStandardError '%s' -RedirectStandardOutput '%s' -WindowStyle Hidden; `+
			`$p.Id | Out-File -Encoding ascii '%s'`,
		strings.ReplaceAll(bin, "'", "''"),
		strings.Join(quoted, ","),
		strings.ReplaceAll(logFile, "'", "''"),
		strings.ReplaceAll(logFile, "'", "''"),
		strings.ReplaceAll(pidFile, "'", "''"),
	)
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(strings.ToLower(msg), "canceled") || strings.Contains(msg, "0x800704c7") {
			return fmt.Errorf("已取消 UAC 授权（TUN 需要管理员权限）")
		}
		return fmt.Errorf("提权失败: %v %s", err, msg)
	}
	return nil
}

// killElevated 用一条提权命令结束内核进程。
func killElevated(pid int) error {
	ps := fmt.Sprintf(`Start-Process -FilePath 'taskkill' -ArgumentList '/F','/PID','%s' -Verb RunAs -WindowStyle Hidden -Wait`, strconv.Itoa(pid))
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps).CombinedOutput()
	if err != nil {
		return fmt.Errorf("停止内核失败: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
