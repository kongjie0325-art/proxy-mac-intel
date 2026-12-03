//go:build darwin

package pmi

import (
	"fmt"
	"os/exec"
	"strings"
)

// ReadClipboard 读系统剪切板文本（macOS: pbpaste）。
func ReadClipboard() (string, error) {
	out, err := exec.Command("pbpaste").Output()
	if err != nil {
		return "", fmt.Errorf("读取剪切板失败: %w", err)
	}
	s := strings.TrimSpace(string(out))
	if s == "" {
		return "", fmt.Errorf("剪切板是空的")
	}
	return s, nil
}
