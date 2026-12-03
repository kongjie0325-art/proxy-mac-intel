//go:build !darwin && !windows

package pmi

import "fmt"

// startElevated Linux/其它平台不做自动提权：提示用户用 sudo 跑 CLI。
func startElevated(bin string, args []string, logFile, pidFile string) error {
	return fmt.Errorf("TUN 需要 root：请用 sudo pmi up --tun")
}

func killElevated(pid int) error {
	return fmt.Errorf("需要 root 才能停止该内核进程：sudo kill -9 %d", pid)
}
