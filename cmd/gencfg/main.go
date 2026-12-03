// cmd/gencfg 把一份订阅生成三份配置到指定目录，供 CI 用真内核校验。
//
// 用独立命令而不是"靠测试的副作用写文件"：go test 会缓存结果，
// 命中缓存时不执行测试体，文件就不会被写出（CI 上踩过这个坑）。
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/kongjie0325-art/proxy-mac-intel/internal/pmi"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "用法: gencfg <订阅文件> <输出目录> [mode]")
		os.Exit(2)
	}
	src, outDir := os.Args[1], os.Args[2]
	mode := "rule"
	if len(os.Args) > 3 {
		mode = os.Args[3]
	}
	body, err := os.ReadFile(src)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读订阅失败: %v\n", err)
		os.Exit(1)
	}
	nodes, err := pmi.ParseSubscription(body)
	if err != nil {
		fmt.Fprintf(os.Stderr, "解析订阅失败: %v\n", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "建目录失败: %v\n", err)
		os.Exit(1)
	}

	y, err := pmi.EmitMihomo(nodes, mode)
	if err != nil {
		fmt.Fprintf(os.Stderr, "生成 mihomo 配置失败: %v\n", err)
		os.Exit(1)
	}
	sb, err := pmi.EmitSingbox(nodes, "AUTO", mode)
	if err != nil {
		fmt.Fprintf(os.Stderr, "生成 sing-box 配置失败: %v\n", err)
		os.Exit(1)
	}
	xr, err := pmi.EmitXray(nodes, "AUTO", mode)
	if err != nil {
		fmt.Fprintf(os.Stderr, "生成 Xray 配置失败: %v\n", err)
		os.Exit(1)
	}

	files := map[string][]byte{
		"mihomo.yaml":  []byte(y),
		"singbox.json": sb,
		"xray.json":    xr,
	}
	for name, data := range files {
		p := filepath.Join(outDir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "写 %s 失败: %v\n", p, err)
			os.Exit(1)
		}
		fmt.Printf("wrote %-14s %6d bytes\n", name, len(data))
	}
	fmt.Printf("节点数 %d，模式 %s\n", len(nodes), mode)
}
