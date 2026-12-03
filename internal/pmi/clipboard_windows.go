//go:build windows

package pmi

import (
	"fmt"
	"os/exec"
	"strings"
)

// ReadClipboard 读系统剪切板文本（Windows: PowerShell Get-Clipboard）。
func ReadClipboard() (string, error) {
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", "Get-Clipboard -Raw").Output()
	if err != nil {
		// 老系统上 powershell 可能被限制，退回 cmd 的 clip 无读取能力，直接报错
		return "", fmt.Errorf("读取剪切板失败: %w", err)
	}
	s := strings.TrimSpace(strings.ReplaceAll(string(out), "\r\n", "\n"))
	if s == "" {
		return "", fmt.Errorf("剪切板是空的")
	}
	return s, nil
}
