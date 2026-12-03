package main

// trayHandlers 是托盘需要回调的能力集合，具体实现按平台分文件。
type trayHandlers struct {
	Open    func()
	Quit    func()
	Version string
}
