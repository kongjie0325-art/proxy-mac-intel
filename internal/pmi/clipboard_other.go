//go:build !darwin && !windows

package pmi

import (
	"fmt"
	"os/exec"
	"strings"
)

// ReadClipboard 在 Linux/其它系统上尝试常见剪切板工具。
func ReadClipboard() (string, error) {
	candidates := [][]string{
		{"wl-paste", "--no-newline"},
		{"xclip", "-selection", "clipboard", "-o"},
		{"xsel", "--clipboard", "--output"},
	}
	var lastErr error
	for _, c := range candidates {
		if _, err := exec.LookPath(c[0]); err != nil {
			lastErr = err
			continue
		}
		out, err := exec.Command(c[0], c[1:]...).Output()
		if err != nil {
			lastErr = err
			continue
		}
		s := strings.TrimSpace(string(out))
		if s != "" {
			return s, nil
		}
	}
	return "", fmt.Errorf("剪切板不可用（没装 wl-paste/xclip/xsel）: %v", lastErr)
}
