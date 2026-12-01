package source

import (
	"bufio"
	"context"
	"os"
	"regexp"
	"strings"
	"unicode/utf16"
)

// sessionFields 从京东 App 的 Session Storage 日志里提取指纹 cookie。
// 京东 16.1.50 起把设备指纹从 WebView SQLite 搬到 Session Storage：
// 键为单字节 ASCII "map-0-<name>"，值为 UTF-16LE 字符串，中间夹 1-3 字节头。
func sessionFields(path string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	br := bufio.NewReader(f)
	buf := make([]byte, 1<<20)
	n, _ := br.Read(buf)
	data := buf[:n]

	// 预编译键名模式: map-0-<name>(3..60 字符)
	re := regexp.MustCompile("map-0-([A-Za-z0-9_%-]{3,60})")
	for _, loc := range re.FindAllSubmatchIndex(data, -1) {
		name := string(data[loc[2]:loc[3]])
		start := loc[1]
		best := ""
		// 跳过 0..3 字节头, 各试一次 UTF-16LE 解码
		for off := 0; off <= 3 && start+off < len(data); off++ {
			s := data[start+off:]
			// 取偶数长, 两两组成 uint16
			units := make([]uint16, 0, len(s)/2)
			for i := 0; i+1 < len(s); i += 2 {
				units = append(units, uint16(s[i])|uint16(s[i+1])<<8)
			}
			str := string(utf16.Decode(units))
			// 取开头连续可打印 ASCII
			v := leadingPrintable(str)
			if len(v) > len(best) {
				best = v
			}
		}
		if best != "" && name != "test" && !strings.HasPrefix(name, "__storage__") {
			if _, dup := out[name]; !dup {
				out[name] = best
			}
		}
	}
	return out
}

// leadingPrintable 返回 s 开头连续的可打印 ASCII(0x20..0x7e) 子串。
func leadingPrintable(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 0x20 && r <= 0x7e {
			b.WriteRune(r)
		} else {
			break
		}
	}
	if b.Len() < 4 {
		return ""
	}
	return b.String()
}

// sessionPathFromDB 由 Cookies 库路径推导 Session Storage 路径。
// /.../Default/Cookies -> /.../Default/Session Storage/000003.log
func sessionPathFromDB(dbPath string) string {
	dir := dbPath[:len(dbPath)-len("Cookies")]
	return dir + "Session Storage/000003.log"
}

// fetchSession 只读提取 Session Storage 指纹（不存在时返回空 map，不报错）。
func fetchSession(ctx context.Context, dbPath string) map[string]string {
	select {
	case <-ctx.Done():
		return map[string]string{}
	default:
	}
	return sessionFields(sessionPathFromDB(dbPath))
}
