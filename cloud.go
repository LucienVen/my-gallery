package main

import (
	"errors"
	"net"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"

	"gallery/internal/media"
	"gallery/internal/publish"
)

// 云端仅允许显式启用，单独的数据目录防止本机模拟库被误发布。
func (a *app) configureTarget() error {
	get := os.Getenv
	switch get("GALLERY_PUBLISH_TARGET") {
	case "", "local":
		return nil
	case "cloud":
	default:
		return errors.New("未知发布目标")
	}
	invalid := errors.New("云端配置无效，请检查草稿模式、OSS、SFTP 和只读密钥挂载")
	if get("GALLERY_DRAFTS") != "empty" {
		return invalid
	}
	for _, k := range strings.Fields("OSS_REGION OSS_PRIVATE_BUCKET OSS_PUBLIC_BUCKET OSS_ACCESS_KEY_ID OSS_ACCESS_KEY_SECRET OSS_PUBLIC_URL GALLERY_SFTP_HOST GALLERY_SFTP_DIR GALLERY_SFTP_USER GALLERY_SFTP_KEY_FILE GALLERY_SFTP_KNOWN_HOSTS") {
		if strings.TrimSpace(get(k)) == "" {
			return invalid
		}
	}
	base := strings.TrimRight(get("OSS_PUBLIC_URL"), "/")
	u, err := url.Parse(base)
	dir := get("GALLERY_SFTP_DIR")
	private, public := get("OSS_PRIVATE_BUCKET"), get("OSS_PUBLIC_BUCKET")
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || strings.ContainsAny(base, "?#") {
		return invalid
	}
	if private == public || !regexp.MustCompile(`^[a-z0-9-]+$`).MatchString(get("OSS_REGION")) {
		return invalid
	}
	if !path.IsAbs(dir) || path.Clean(dir) != dir || dir == "/" {
		return invalid
	}
	port := get("GALLERY_SFTP_PORT")
	if port == "" {
		port = "22"
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return invalid
	}
	files, err := publish.NewSFTP(net.JoinHostPort(get("GALLERY_SFTP_HOST"), port), dir, get("GALLERY_SFTP_USER"), get("GALLERY_SFTP_KEY_FILE"), get("GALLERY_SFTP_KNOWN_HOSTS"))
	if err != nil {
		return invalid
	}
	objects, err := media.NewOSS(get("OSS_REGION"), get("OSS_ACCESS_KEY_ID"), get("OSS_ACCESS_KEY_SECRET"), private, public)
	if err != nil {
		return invalid
	}
	a.dir = path.Join(a.dir, "cloud")
	a.cloud = &publish.Cloud{Root: a.dir, Base: base + "/gallery/", Files: files, Objects: objects}
	return nil
}
