package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
)

func (a *app) storage() error {
	region, bucket := os.Getenv("OSS_REGION"), os.Getenv("OSS_BUCKET")
	id, key := os.Getenv("OSS_ACCESS_KEY_ID"), os.Getenv("OSS_ACCESS_KEY_SECRET")
	domain := strings.TrimRight(os.Getenv("OSS_PUBLIC_URL"), "/")
	if region+bucket+id+key+domain == "" {
		a.store = func(name string, b []byte) error { return os.WriteFile(filepath.Join(a.dir, "images", name), b, 0644) }
		return nil
	}
	if region == "" || bucket == "" || id == "" || key == "" {
		return errors.New("OSS 配置不完整")
	}
	endpoint := "oss-" + region + ".aliyuncs.com"
	if domain == "" {
		domain = "https://" + bucket + "." + endpoint
	}
	if !strings.HasPrefix(domain, "https://") || !validPath(domain) {
		return errors.New("OSS_PUBLIC_URL 必须为 HTTPS 地址")
	}
	client, err := oss.New("https://"+endpoint, id, key, oss.Region(region), oss.AuthVersion(oss.AuthV4), oss.Timeout(10, 60))
	if err != nil {
		return err
	}
	remote, err := client.Bucket(bucket)
	if err != nil {
		return err
	}
	a.prefix = domain + "/gallery/"
	a.store = func(name string, b []byte) error {
		return remote.PutObject("gallery/"+name, bytes.NewReader(b), oss.ContentType("image/jpeg"))
	}
	return nil
}

// The browser exports two display JPEGs. Original files stay on the photographer's device.
func (a *app) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		http.Error(w, "图片无效或超过 12 MB", 400)
		return
	}
	defer r.MultipartForm.RemoveAll()
	id := randomID()
	files := map[string][]byte{}
	for field, max := range map[string]int{"file": 3000, "thumb": 1200} {
		f, _, err := r.FormFile(field)
		if err != nil {
			http.Error(w, "缺少图片", 400)
			return
		}
		b, err := io.ReadAll(f)
		f.Close()
		cfg, bad := jpeg.DecodeConfig(bytes.NewReader(b))
		if err != nil || bad != nil || cfg.Width > max || cfg.Height > max {
			http.Error(w, "JPEG 尺寸或格式错误", 400)
			return
		}
		files[field] = b
	}
	result := map[string]string{"id": id}
	for _, field := range []string{"file", "thumb"} {
		name := id + "-" + field + ".jpg"
		if err := a.store(name, files[field]); err != nil {
			http.Error(w, "图片写入失败，请检查存储配置", 502)
			return
		}
		result[field] = a.prefix + name
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
