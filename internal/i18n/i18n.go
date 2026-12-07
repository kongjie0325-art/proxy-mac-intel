// Package i18n 提供中英双语支持：内嵌语言包、运行时切换、按环境自动识别。
//
// 设计要点：
//   - 语言包以 JSON 内嵌进二进制，运行时不依赖任何外部文件；
//   - 缺失的键回落到英文，再回落到键名本身，保证永远不会输出空字符串；
//   - 语言选择优先级：用户显式设置（配置文件 / --lang）> 环境变量 > 系统 Locale > 英文。
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"
)

//go:embed locales/*.json
var localeFS embed.FS

// 支持的语言标识。
const (
	EN       = "en"
	ZHCN     = "zh-CN"
	Fallback = EN
)

var (
	mu      sync.RWMutex
	current = Fallback
	pinned  bool // 显式指定（--lang / 面板选择）后，不再被环境或配置覆盖
	bundles = map[string]map[string]string{}
)

func init() {
	entries, err := localeFS.ReadDir("locales")
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := localeFS.ReadFile("locales/" + e.Name())
		if err != nil {
			continue
		}
		m := map[string]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			continue
		}
		bundles[strings.TrimSuffix(e.Name(), ".json")] = m
	}
}

// Available 返回已内嵌的语言标识（英文在前）。
func Available() []string {
	out := make([]string, 0, len(bundles))
	for k := range bundles {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i] == Fallback {
			return true
		}
		if out[j] == Fallback {
			return false
		}
		return out[i] < out[j]
	})
	return out
}

// Normalize 把各种写法（zh、zh_CN、zh-Hans-CN、en_US…）归一成受支持的标识。
// 无法识别时返回空字符串，交由调用方决定回落策略。
func Normalize(tag string) string {
	t := strings.ToLower(strings.TrimSpace(tag))
	if t == "" {
		return ""
	}
	t = strings.ReplaceAll(t, "_", "-")
	switch {
	case strings.HasPrefix(t, "zh"):
		return ZHCN
	case strings.HasPrefix(t, "en"):
		return EN
	}
	return ""
}

// SetLang 设置当前语言；无法识别时回落到英文。
// 返回真正生效的语言标识。
func SetLang(tag string) string {
	mu.Lock()
	defer mu.Unlock()
	if n := Normalize(tag); n != "" {
		current = n
	} else {
		current = Fallback
	}
	return current
}

// PinLang 显式指定语言：优先级最高，调用后 DetectEnvironment/配置都不再覆盖。
func PinLang(tag string) string {
	mu.Lock()
	pinned = true
	mu.Unlock()
	return SetLang(tag)
}

// Pinned 报告当前语言是否由显式指定锁定。
func Pinned() bool {
	mu.RLock()
	defer mu.RUnlock()
	return pinned
}

// Lang 返回当前语言标识。
func Lang() string {
	mu.RLock()
	defer mu.RUnlock()
	return current
}

// DetectEnvironment 按环境变量与系统 Locale 猜测语言，不看用户配置。
func DetectEnvironment() string {
	for _, k := range []string{"PMI_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			// en_US.UTF-8 / zh_CN.UTF-8 这类值取语言段即可
			if i := strings.IndexAny(v, ".@"); i > 0 {
				v = v[:i]
			}
			if n := Normalize(v); n != "" {
				return n
			}
		}
	}
	if runtime.GOOS == "darwin" {
		// macOS 上 LANG 常常是空的，系统语言在 AppleLocale 里（如 en_CN / zh_CN）
		if out, err := exec.Command("defaults", "read", "-g", "AppleLocale").Output(); err == nil {
			if n := Normalize(string(out)); n != "" {
				return n
			}
		}
		if out, err := exec.Command("defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				if n := Normalize(strings.Trim(line, " \t(),\"")); n != "" {
					return n
				}
			}
		}
	}
	return Fallback
}

// T 按当前语言翻译 key；args 非空时用 fmt.Sprintf 填充占位符。
func T(key string, args ...any) string {
	mu.RLock()
	cur, fb := current, Fallback
	bundleCur, bundleFb := bundles[cur], bundles[fb]
	mu.RUnlock()

	s, ok := bundleCur[key]
	if !ok || s == "" {
		if v, ok2 := bundleFb[key]; ok2 && v != "" {
			s = v
		} else {
			s = key
		}
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

// Bundle 返回「当前语言 + 英文兜底」合并后的键值表，供前端内嵌使用。
func Bundle() map[string]string {
	mu.RLock()
	defer mu.RUnlock()
	out := make(map[string]string, len(bundles[Fallback]))
	for k, v := range bundles[Fallback] {
		out[k] = v
	}
	for k, v := range bundles[current] {
		out[k] = v
	}
	return out
}
