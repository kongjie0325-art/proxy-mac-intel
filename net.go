package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

func httpGet(rawURL string) ([]byte, bool, error) {
	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	// 部分订阅站按 UA 返回不同格式，用常见客户端 UA
	req.Header.Set("User-Agent", "ClashMetaForAndroid/2.11.5 pmi/"+version)
	c := &http.Client{Timeout: 45 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("拉取订阅失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, false, fmt.Errorf("订阅返回 HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, false, err
	}
	return b, false, nil
}

// ---- mihomo external-controller ----

func mihomoAPI(path string) ([]byte, error) {
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d%s", apiPort, path))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

func mihomoSelected() (string, error) {
	b, err := mihomoAPI("/proxies/PROXY")
	if err != nil {
		return "", err
	}
	var v struct {
		Now string `json:"now"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return "", err
	}
	return v.Now, nil
}

func mihomoDelay(name string) (int, error) {
	c := &http.Client{Timeout: 6 * time.Second}
	u := fmt.Sprintf("http://127.0.0.1:%d/proxies/%s/delay?timeout=5000&url=http://www.gstatic.com/generate_204",
		apiPort, urlEncodePath(name))
	resp, err := c.Get(u)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	var v struct {
		Delay int    `json:"delay"`
		Msg   string `json:"message"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return 0, err
	}
	if v.Delay == 0 {
		return 0, fmt.Errorf("%s", defaultStr(v.Msg, "超时"))
	}
	return v.Delay, nil
}

func urlEncodePath(s string) string {
	const hex = "0123456789ABCDEF"
	var b []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b = append(b, c)
		} else {
			b = append(b, '%', hex[c>>4], hex[c&0xf])
		}
	}
	return string(b)
}
