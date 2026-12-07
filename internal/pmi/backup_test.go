package pmi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 备份在某密码下加密，必须能原样恢复；换错密码必须拒绝（而不是悄悄写入垃圾）。
func TestBackupRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	nodes, err := ParseSubscription([]byte(strings.Join(fixtures(), "\n")))
	if err != nil {
		t.Fatalf("fixtures 解析失败: %v", err)
	}
	if err := saveNodes(nodes); err != nil {
		t.Fatalf("saveNodes: %v", err)
	}
	st := loadState()
	st.Core, st.Mode, st.Selected["mihomo"] = "singbox", "global", "VLESS-WS"
	if err := saveState(st); err != nil {
		t.Fatalf("saveState: %v", err)
	}

	blob, err := ExportBackup("s3cret-pass")
	if err != nil {
		t.Fatalf("ExportBackup: %v", err)
	}
	if !strings.HasPrefix(string(blob[:5]), backupMagic) {
		t.Fatalf("备份缺少魔数头")
	}
	// 备份里绝不能出现明文凭据
	if strings.Contains(string(blob), "11111111-2222-3333-4444-555555555555") {
		t.Fatalf("备份里出现了明文 UUID —— 加密没生效")
	}

	// 清空现场，模拟新机器
	_ = os.Remove(nodesPath())
	_ = os.Remove(statePath())
	if _, err := loadNodes(); err == nil {
		t.Fatalf("现场没清干净")
	}

	n, err := ImportBackup(blob, "s3cret-pass")
	if err != nil {
		t.Fatalf("ImportBackup: %v", err)
	}
	if n != len(nodes) {
		t.Fatalf("恢复节点数不符: %d != %d", n, len(nodes))
	}
	got := loadState()
	if got.Core != "singbox" || got.Mode != "global" || got.Selected["mihomo"] != "VLESS-WS" {
		t.Fatalf("恢复的状态不对: %+v", got)
	}
	if _, err := os.Stat(configPathFor("singbox")); err != nil {
		t.Fatalf("恢复后没有重新生成配置: %v", err)
	}

	// 错误密码必须失败
	if _, err := ImportBackup(blob, "wrong-pass"); err == nil {
		t.Fatalf("错误密码竟然恢复成功")
	}
	// 短密码必须拒绝
	if _, err := ExportBackup("123"); err == nil {
		t.Fatalf("短密码应当被拒绝")
	}
}

// WebDAV 客户端要能真的 PUT/GET，且带上 Basic Auth。
func TestWebDAVUploadDownload(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	nodes, _ := ParseSubscription([]byte(strings.Join(fixtures(), "\n")))
	if err := saveNodes(nodes); err != nil {
		t.Fatal(err)
	}

	var stored []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "davuser" || p != "davpass" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.Method {
		case "MKCOL":
			w.WriteHeader(http.StatusCreated)
		case "PUT":
			buf := make([]byte, r.ContentLength)
			_, _ = r.Body.Read(buf)
			stored = buf
			w.WriteHeader(http.StatusCreated)
		case "GET":
			if stored == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(stored)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	cfg := WebDAVConfig{URL: srv.URL + "/dav/pmi", User: "davuser", Pass: "davpass", File: "unit-test"}
	url, size, err := WebDAVUpload(cfg, "backup-pass-1")
	if err != nil {
		t.Fatalf("上传失败: %v", err)
	}
	if size == 0 || !strings.HasSuffix(url, "unit-test.pmib") {
		t.Fatalf("上传返回值不对: url=%q size=%d", url, size)
	}

	_ = os.Remove(nodesPath())
	n, _, err := WebDAVDownload(cfg, "backup-pass-1")
	if err != nil {
		t.Fatalf("恢复失败: %v", err)
	}
	if n != len(nodes) {
		t.Fatalf("恢复节点数不符: %d != %d", n, len(nodes))
	}

	// 错误密码
	if _, _, err := WebDAVDownload(cfg, "nope-nope"); err == nil {
		t.Fatalf("错误密码应当失败")
	}
	// 错误账号
	bad := WebDAVConfig{URL: srv.URL, User: "x", Pass: "y", File: "unit-test"}
	if _, _, err := WebDAVDownload(bad, "backup-pass-1"); err == nil {
		t.Fatalf("错误账号应当失败")
	}
}

// 三种模式必须真的落到三份配置里。
func TestModesApplied(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	nodes, _ := ParseSubscription([]byte(strings.Join(fixtures(), "\n")))
	if err := saveNodes(nodes); err != nil {
		t.Fatal(err)
	}

	for _, mode := range []string{"rule", "global", "direct"} {
		st := loadState()
		st.Mode = mode
		if err := saveState(st); err != nil {
			t.Fatal(err)
		}
		if err := regen(); err != nil {
			t.Fatalf("regen(%s): %v", mode, err)
		}
		mih, err := os.ReadFile(configPathFor("mihomo"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(mih), "mode: "+mode) {
			t.Errorf("mihomo 配置没体现 mode=%s", mode)
		}
		sb, _ := os.ReadFile(configPathFor("singbox"))
		var sbj map[string]any
		if err := json.Unmarshal(sb, &sbj); err != nil {
			t.Fatalf("singbox 配置不是 JSON: %v", err)
		}
		final := sbj["route"].(map[string]any)["final"]
		want := map[string]string{"rule": "PROXY", "global": "PROXY", "direct": "direct"}[mode]
		if final != want {
			t.Errorf("singbox final(%s)=%v，期望 %s", mode, final, want)
		}
		xr, _ := os.ReadFile(configPathFor("xray"))
		var xrj map[string]any
		if err := json.Unmarshal(xr, &xrj); err != nil {
			t.Fatalf("xray 配置不是 JSON: %v", err)
		}
		rules := xrj["routing"].(map[string]any)["rules"].([]any)
		last := rules[len(rules)-1].(map[string]any)
		if mode == "direct" && last["outboundTag"] != "direct" {
			t.Errorf("xray direct 模式兜底出口应是 direct，实际 %v", last["outboundTag"])
		}
		if mode != "direct" && last["outboundTag"] == "direct" {
			t.Errorf("xray %s 模式兜底出口不该是 direct", mode)
		}
	}
}

func TestApplyTextImports(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	n, err := ApplyText(strings.Join(fixtures(), "\n"))
	if err != nil {
		t.Fatalf("ApplyText: %v", err)
	}
	if n != 8 {
		t.Fatalf("期望 8 个节点，实际 %d", n)
	}
	list, err := ListNodes()
	if err != nil || len(list) != 8 {
		t.Fatalf("ListNodes 不对: %v %d", err, len(list))
	}
	if v := Snapshot(); v.NodeCount != 8 {
		t.Fatalf("Snapshot.NodeCount=%d", v.NodeCount)
	}
	// Clash 订阅路径：返回解析出的可转换节点数（mihomo 独有类型跳过）
	clash := "proxies:\n" +
		"  - name: x\n    type: vless\n    server: 1.2.3.4\n    port: 443\n    uuid: u\n" +
		"  - name: o\n    type: openvpn\n    server: 5.6.7.8\n    port: 1194\n" +
		"proxy-groups: []\n"
	if n, err := ApplyText(clash); err != nil || n != 1 {
		t.Fatalf("Clash 订阅应解析出 1 个可转换节点，得到 %d, %v", n, err)
	}
	if !loadState().ClashSub {
		t.Fatalf("Clash 订阅应置位 ClashSub")
	}
	if list, err := ListNodes(); err != nil || len(list) != 1 {
		t.Fatalf("Clash 订阅节点列表应为 1，得到 %v %d", err, len(list))
	}
	// 一个可转换节点都没有：不报错，返回 0（只有 mihomo 能跑）
	onlyOvpn := "proxies:\n  - name: o\n    type: openvpn\n    server: 5.6.7.8\n    port: 1194\n"
	if n, err := ApplyText(onlyOvpn); err != nil || n != 0 {
		t.Fatalf("纯 openvpn 订阅应返回 0，得到 %d, %v", n, err)
	}
}

func TestAppDirWritable(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := ensureDir(); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if filepath.Dir(appDir()) != filepath.Join(dir, "") && !strings.HasPrefix(appDir(), dir) {
		t.Fatalf("appDir 没落在 XDG_CONFIG_HOME 下: %s", appDir())
	}
}
