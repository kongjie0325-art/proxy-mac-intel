//go:build !darwin && !windows

package main

import (
	"log"
)

// runTray 在无托盘支持的平台上降级为"只有面板"。
// Linux 上 fyne.io/systray 需要 GTK 头文件与 cgo，这里不引入，保持零依赖构建。
func runTray(h trayHandlers) {
	log.Printf("当前平台没有内置托盘，直接用浏览器面板即可；Ctrl+C 退出。")
	select {}
}
