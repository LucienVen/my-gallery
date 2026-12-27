package media

import "strings"

// 新格式在资产 ID 中保留类型标记，恢复时无需向公开清单加入私有路径。
// 旧 ID 的随机部分不含连字符，继续按 JPEG 读取。
func OriginalName(id string) string {
	switch {
	case strings.HasPrefix(id, "a-png-"):
		return "original.png"
	case strings.HasPrefix(id, "a-webp-"):
		return "original.webp"
	default:
		return "original.jpg"
	}
}

func FileName(id, variant string) string {
	if variant == "original" {
		return OriginalName(id)
	}
	return variant + ".jpg"
}

func ContentType(name string) string {
	switch {
	case strings.HasSuffix(name, ".png"):
		return "image/png"
	case strings.HasSuffix(name, ".webp"):
		return "image/webp"
	default:
		return "image/jpeg"
	}
}
