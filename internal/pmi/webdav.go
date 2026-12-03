package pmi

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"
)

// ---------- 备份载荷 ----------

// Backup 是完整可恢复的配置快照。注意它包含节点凭据（UUID/密码），
// 所以落盘/上传前一律加密，且从不写日志。
type Backup struct {
	Version   string    `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	Host      string    `json:"host"`
	State     State     `json:"state"`
	Nodes     []Proxy   `json:"nodes,omitempty"`
	ClashSub  string    `json:"clash_sub,omitempty"`
}

const backupMagic = "PMIB1"

// ExportBackup 生成加密备份。passphrase 为空时拒绝（避免明文凭据离开本机）。
func ExportBackup(passphrase string) ([]byte, error) {
	if len(strings.TrimSpace(passphrase)) < 6 {
		return nil, fmt.Errorf("备份密码至少 6 位（备份里含节点凭据，必须加密）")
	}
	st := loadState()
	bk := Backup{Version: version, CreatedAt: time.Now().UTC(), State: st}
	if st.ClashSub {
		if b, err := readFileIfExists(clashSubPath()); err == nil {
			bk.ClashSub = string(b)
		}
	} else {
		nodes, err := loadNodes()
		if err != nil {
			return nil, err
		}
		bk.Nodes = nodes
	}
	raw, err := json.Marshal(bk)
	if err != nil {
		return nil, err
	}
	return sealBackup(raw, passphrase)
}

// ImportBackup 解密并落盘，返回恢复的节点数（Clash 订阅返回 -1）。
func ImportBackup(data []byte, passphrase string) (int, error) {
	raw, err := openBackup(data, passphrase)
	if err != nil {
		return 0, err
	}
	var bk Backup
	if err := json.Unmarshal(raw, &bk); err != nil {
		return 0, fmt.Errorf("备份内容损坏: %w", err)
	}
	if err := ensureDir(); err != nil {
		return 0, err
	}
	st := bk.State
	if st.Selected == nil {
		st.Selected = map[string]string{}
	}
	if bk.ClashSub != "" {
		if err := writeFile0600(clashSubPath(), []byte(bk.ClashSub)); err != nil {
			return 0, err
		}
		st.ClashSub = true
		st.Core = "mihomo"
		if err := saveState(st); err != nil {
			return 0, err
		}
		return -1, writeFile0600(configPathFor("mihomo"), []byte(bk.ClashSub))
	}
	if len(bk.Nodes) == 0 {
		return 0, fmt.Errorf("备份里没有节点")
	}
	st.ClashSub = false
	if err := saveNodes(bk.Nodes); err != nil {
		return 0, err
	}
	if err := saveState(st); err != nil {
		return 0, err
	}
	if err := regen(); err != nil {
		return 0, err
	}
	return len(bk.Nodes), nil
}

// ---------- 加密（PBKDF2-HMAC-SHA256 + AES-256-GCM，无外部依赖）----------

func sealBackup(plain []byte, passphrase string) ([]byte, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key := pbkdf2SHA256([]byte(passphrase), salt, 120000, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(plain); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(backupMagic)+16+len(nonce)+buf.Len()+16)
	out = append(out, backupMagic...)
	out = append(out, salt...)
	out = append(out, nonce...)
	return gcm.Seal(out, nonce, buf.Bytes(), []byte(backupMagic)), nil
}

func openBackup(data []byte, passphrase string) ([]byte, error) {
	if len(data) < len(backupMagic)+16+12+16 || string(data[:5]) != backupMagic {
		return nil, fmt.Errorf("不是 pmi 备份文件")
	}
	if len(strings.TrimSpace(passphrase)) < 6 {
		return nil, fmt.Errorf("备份密码至少 6 位")
	}
	salt := data[5:21]
	nonce := data[21:33]
	body := data[33:]
	key := pbkdf2SHA256([]byte(passphrase), salt, 120000, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	raw, err := gcm.Open(nil, nonce, body, []byte(backupMagic))
	if err != nil {
		return nil, fmt.Errorf("密码不对或备份已损坏")
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}

// pbkdf2SHA256 实现 RFC 2898，避免为了一个函数引入整包依赖。
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	h := sha256.New
	blocks := (keyLen + h().Size() - 1) / h().Size()
	out := make([]byte, 0, blocks*h().Size())
	var idx [4]byte
	for i := 1; i <= blocks; i++ {
		binary.BigEndian.PutUint32(idx[:], uint32(i))
		mac := hmac.New(h, password)
		mac.Write(salt)
		mac.Write(idx[:])
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for n := 2; n <= iter; n++ {
			mac = hmac.New(h, password)
			mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

// ---------- WebDAV ----------

// WebDAVConfig 是用户填的云端地址。密码只在内存里用，不写盘、不记日志。
type WebDAVConfig struct {
	URL  string `json:"url"`
	User string `json:"user"`
	Pass string `json:"pass"`
	File string `json:"file"`
}

func (c WebDAVConfig) fileURL() (string, error) {
	u := strings.TrimSpace(c.URL)
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return "", fmt.Errorf("WebDAV 地址要以 http:// 或 https:// 开头")
	}
	name := strings.TrimSpace(c.File)
	if name == "" {
		name = "pmi-backup.pmib"
	}
	if !strings.HasSuffix(name, ".pmib") {
		name += ".pmib"
	}
	u = strings.TrimRight(u, "/")
	if strings.HasSuffix(u, name) {
		return u, nil
	}
	return u + "/" + name, nil
}

func (c WebDAVConfig) do(method, url string, body []byte) (*http.Response, error) {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		return nil, err
	}
	if c.User != "" || c.Pass != "" {
		req.SetBasicAuth(c.User, c.Pass)
	}
	req.Header.Set("User-Agent", "pmi/"+version)
	if body != nil {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	cl := &http.Client{Timeout: 60 * time.Second}
	return cl.Do(req)
}

// WebDAVUpload 上传加密备份，返回远端地址。
func WebDAVUpload(c WebDAVConfig, passphrase string) (string, int, error) {
	data, err := ExportBackup(passphrase)
	if err != nil {
		return "", 0, err
	}
	u, err := c.fileURL()
	if err != nil {
		return "", 0, err
	}
	// 目录不存在先建（很多 WebDAV 服务不会自动建）
	dir := strings.TrimRight(u[:strings.LastIndex(u, "/")], "/")
	if resp, err := c.do("MKCOL", dir, nil); err == nil {
		resp.Body.Close()
	}
	resp, err := c.do("PUT", u, data)
	if err != nil {
		return "", 0, fmt.Errorf("上传失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", 0, fmt.Errorf("上传失败: HTTP %d（检查地址/账号/目录权限）", resp.StatusCode)
	}
	return u, len(data), nil
}

// WebDAVDownload 下载并恢复备份，返回节点数（Clash 订阅返回 -1）。
func WebDAVDownload(c WebDAVConfig, passphrase string) (int, string, error) {
	u, err := c.fileURL()
	if err != nil {
		return 0, "", err
	}
	resp, err := c.do("GET", u, nil)
	if err != nil {
		return 0, "", fmt.Errorf("下载失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return 0, u, fmt.Errorf("云端没有这个备份文件: %s", path.Base(u))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, u, fmt.Errorf("下载失败: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return 0, u, err
	}
	n, err := ImportBackup(data, passphrase)
	return n, u, err
}
