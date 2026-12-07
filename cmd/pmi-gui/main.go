// Package main —— pmi-gui
//
// 桌面端外壳：菜单栏(macOS)/托盘(Windows)图标 + 本地 Web 面板。
// 面板与内核之间只通过本机 127.0.0.1 通信，带一次性 token 校验，
// 避免任何网页（含恶意页面）能调用本机的代理开关。
package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/kongjie0325-art/proxy-mac-intel/internal/i18n"
	"github.com/kongjie0325-art/proxy-mac-intel/internal/pmi"
)

//go:embed ui
var uiFS embed.FS

var (
	token   string
	baseURL string
	mu      sync.Mutex
)

func main() {
	// 先按配置/环境确定语言，flag 的帮助文案才跟着变
	_ = pmi.Snapshot()
	lang := flag.String("lang", "", "interface language: en | zh-CN (default: auto)")
	port := flag.Int("port", 0, i18n.T("gui.flag.port"))
	openBrowser := flag.Bool("open", true, i18n.T("gui.flag.open"))
	trayFlag := flag.Bool("tray", true, i18n.T("gui.flag.tray"))
	flag.Parse()
	if *lang != "" {
		if n, err := pmi.SetLang(*lang); err != nil {
			log.Printf("%v", err)
		} else {
			log.Printf(i18n.T("cli.lang.set"), n)
		}
	}

	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		log.Fatalf(i18n.T("gui.err.token"), err)
	}
	token = hex.EncodeToString(b)

	ln, err := listen(*port)
	if err != nil {
		log.Fatalf(i18n.T("gui.err.listen"), err)
	}
	baseURL = fmt.Sprintf("http://127.0.0.1:%d", ln.Addr().(*net.TCPAddr).Port)

	mux := http.NewServeMux()
	registerAPI(mux)
	static, _ := fs.Sub(uiFS, "ui")
	mux.Handle("/", http.FileServer(http.FS(static)))

	srv := &http.Server{Handler: guard(mux), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf(i18n.T("gui.err.serve"), err)
		}
	}()
	log.Printf(i18n.T("gui.log.panel"), baseURL, token)

	open := func() { openPanel(baseURL, token) }
	if *openBrowser {
		go func() { time.Sleep(300 * time.Millisecond); open() }()
	}
	if *trayFlag {
		runTray(trayHandlers{
			Open:    open,
			Quit:    func() { os.Exit(0) },
			Version: pmi.Snapshot().Version,
		})
		return
	}
	select {}
}

func listen(port int) (net.Listener, error) {
	for i := 0; i < 20; i++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port+i))
		if err == nil {
			return ln, nil
		}
	}
	return nil, fmt.Errorf(i18n.T("gui.err.no_port"), port)
}

// guard 做三件事：只认 127.0.0.1 的 Host（防 DNS rebinding）、token 校验、CORS 关闭。
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil || (host != "127.0.0.1" && host != "localhost") {
			http.Error(w, i18n.T("api.err.not_local"), http.StatusForbidden)
			return
		}
		if t := r.URL.Query().Get("t"); t == token {
			http.SetCookie(w, &http.Cookie{
				Name: "pmi_token", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode,
			})
			u := *r.URL
			q := u.Query()
			q.Del("t")
			u.RawQuery = q.Encode()
			http.Redirect(w, r, u.String(), http.StatusFound)
			return
		}
		if c, err := r.Cookie("pmi_token"); err != nil || c.Value != token {
			http.Error(w, i18n.T("api.err.unauthorized"), http.StatusUnauthorized)
			return
		}
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func registerAPI(mux *http.ServeMux) {
	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(w http.ResponseWriter, err error) {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
	}
	okNode := func(w http.ResponseWriter, n int, extra map[string]any) {
		res := map[string]any{"ok": true, "nodes": n}
		for k, v := range extra {
			res[k] = v
		}
		writeJSON(w, res)
	}

	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		v := pmi.Snapshot()
		writeJSON(w, map[string]any{
			"ok": true, "status": v,
			"cores": pmi.SupportedCores(),
			"log":   tailLines(pmi.LogText(40), 12),
		})
	})

	mux.HandleFunc("/api/nodes", func(w http.ResponseWriter, r *http.Request) {
		nodes, err := pmi.ListNodes()
		if err != nil {
			writeJSON(w, map[string]any{"ok": true, "nodes": []any{}, "note": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "nodes": nodes})
	})

	mux.HandleFunc("/api/up", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Tun bool `json:"tun"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if err := pmi.Up(body.Tun); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "status": pmi.Snapshot()})
	})

	mux.HandleFunc("/api/down", func(w http.ResponseWriter, r *http.Request) {
		if err := pmi.Down(); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "status": pmi.Snapshot()})
	})

	mux.HandleFunc("/api/core", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Core string `json:"core"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if err := pmi.SetCore(body.Core); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "status": pmi.Snapshot()})
	})

	mux.HandleFunc("/api/mode", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Mode string `json:"mode"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if err := pmi.SetMode(body.Mode); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "status": pmi.Snapshot()})
	})

	mux.HandleFunc("/api/node", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if err := pmi.SetNode(body.Name); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "status": pmi.Snapshot()})
	})

	mux.HandleFunc("/api/import", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text string `json:"text"`
			URL  string `json:"url"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		var (
			n   int
			err error
		)
		if body.URL != "" {
			n, err = pmi.ApplySource(body.URL)
		} else {
			n, err = pmi.ApplyText(body.Text)
		}
		if err != nil {
			fail(w, err)
			return
		}
		okNode(w, n, map[string]any{"status": pmi.Snapshot()})
	})

	mux.HandleFunc("/api/import/clipboard", func(w http.ResponseWriter, r *http.Request) {
		n, preview, err := pmi.ApplyClipboard()
		if err != nil {
			fail(w, err)
			return
		}
		okNode(w, n, map[string]any{"preview": preview, "status": pmi.Snapshot()})
	})

	mux.HandleFunc("/api/import/qr", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(16 << 20); err != nil {
			fail(w, fmt.Errorf(i18n.T("api.err.image_read"), err))
			return
		}
		f, _, err := r.FormFile("image")
		if err != nil {
			fail(w, fmt.Errorf("%s", i18n.T("api.err.image_missing")))
			return
		}
		defer f.Close()
		img, err := io.ReadAll(io.LimitReader(f, 16<<20))
		if err != nil {
			fail(w, err)
			return
		}
		n, text, err := pmi.ApplyQRImage(img)
		if err != nil {
			fail(w, err)
			return
		}
		okNode(w, n, map[string]any{"decoded": truncate(text, 200), "status": pmi.Snapshot()})
	})

	mux.HandleFunc("/api/test", func(w http.ResponseWriter, r *http.Request) {
		res, err := pmi.TestAll()
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "delays": res})
	})

	// /api/i18n 把当前语言的键值表交给前端，前端只做 data-i18n 替换。
	mux.HandleFunc("/api/i18n", func(w http.ResponseWriter, r *http.Request) {
		// ?lang= 允许前端在首屏带上上次选的语言（本地存储优先于自动识别）
		if q := r.URL.Query().Get("lang"); q != "" {
			_, _ = pmi.SetLang(q)
		}
		writeJSON(w, map[string]any{
			"ok": true, "lang": pmi.CurrentLang(), "available": pmi.AvailableLangs(),
			"strings": i18n.Bundle(),
		})
	})

	// /api/lang 切换语言并持久化（面板上的语言选择器用）
	mux.HandleFunc("/api/lang", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Lang string `json:"lang"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		n, err := pmi.SetLang(body.Lang)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "lang": n, "strings": i18n.Bundle()})
	})

	mux.HandleFunc("/api/log", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"ok": true, "log": pmi.LogText(200)})
	})

	mux.HandleFunc("/api/webdav/upload", func(w http.ResponseWriter, r *http.Request) {
		var body pmi.WebDAVConfig
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			fail(w, err)
			return
		}
		pass := r.Header.Get("X-Backup-Pass")
		url, size, err := pmi.WebDAVUpload(body, pass)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "url": url, "bytes": size})
	})

	mux.HandleFunc("/api/webdav/restore", func(w http.ResponseWriter, r *http.Request) {
		var body pmi.WebDAVConfig
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			fail(w, err)
			return
		}
		pass := r.Header.Get("X-Backup-Pass")
		n, url, err := pmi.WebDAVDownload(body, pass)
		if err != nil {
			fail(w, err)
			return
		}
		okNode(w, n, map[string]any{"url": url, "status": pmi.Snapshot()})
	})
}

func openPanel(base, tok string) {
	url := fmt.Sprintf("%s/?t=%s", base, tok)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		log.Printf(i18n.T("gui.log.no_browser"), url)
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func tailLines(s string, n int) string {
	parts := strings.Split(strings.TrimSpace(s), "\n")
	if len(parts) > n {
		parts = parts[len(parts)-n:]
	}
	return strings.Join(parts, "\n")
}
