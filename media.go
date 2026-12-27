package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"gallery/internal/media"
	"gallery/internal/publish"
	"gallery/internal/store"
)

// 每个文件使用独立操作 ID，重试沿用同一 ID，数据库主键阻止重复入库。
var uploadID = regexp.MustCompile(`^[a-f0-9]{32}$`)

func mediaRoutes(mux *http.ServeMux, db *store.Store, root string, cloud *publish.Cloud) {
	// 单管理员容器只允许一张图在解码，其他请求等待或随连接取消。
	slot := make(chan struct{}, 1)
	mux.HandleFunc("POST /api/v1/series/{id}/photos", func(w http.ResponseWriter, r *http.Request) {
		prefix := "a-"
		switch r.Header.Get("Content-Type") {
		case "image/jpeg":
		case "image/png":
			prefix = "a-png-"
		case "image/webp":
			prefix = "a-webp-"
		default:
			draftError(w, store.Invalid)
			return
		}
		q := r.URL.Query()
		version, _ := strconv.ParseInt(q.Get("draftVersion"), 10, 64)
		year, _ := strconv.Atoi(q.Get("year"))
		key := q.Get("uploadId")
		if version < 1 || year < 1800 || year > 9999 || !uploadID.MatchString(key) {
			draftError(w, store.Invalid)
			return
		}
		if r.ContentLength > media.MaxBytes {
			draftError(w, &http.MaxBytesError{Limit: media.MaxBytes})
			return
		}
		select {
		case slot <- struct{}{}:
			defer func() { <-slot }()
		case <-r.Context().Done():
			return
		}
		asset := prefix + rand.Text()
		dir := filepath.Join(root, asset)
		if err := os.MkdirAll(root, 0700); err != nil {
			draftError(w, err)
			return
		}
		if err := os.Mkdir(dir, 0700); err != nil {
			draftError(w, err)
			return
		}
		committed := false
		defer func() {
			if !committed {
				os.RemoveAll(dir)
			}
		}()
		size, err := media.Prepare(dir, media.OriginalName(asset), http.MaxBytesReader(w, r.Body, media.MaxBytes))
		if errors.Is(err, media.Invalid) {
			draftError(w, store.Invalid)
			return
		}
		if err != nil {
			draftError(w, err)
			return
		}
		id := "p-" + key
		if err = db.Save(version, store.AddPhoto(r.PathValue("id"), id, asset, year, size)); err != nil {
			draftError(w, err)
			return
		}
		committed = true
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"id": id, "draftVersion": version + 1})
	})
	mux.HandleFunc("GET /api/v1/photos/{id}/{variant}", func(w http.ResponseWriter, r *http.Request) {
		variant := r.PathValue("variant")
		switch variant {
		case "original", "display", "thumb":
		default:
			http.NotFound(w, r)
			return
		}
		asset, err := db.MediaAsset(r.PathValue("id"))
		if err != nil {
			draftError(w, err)
			return
		}
		if !filepath.IsLocal(asset) || filepath.Base(asset) != asset || asset == "." {
			http.NotFound(w, r)
			return
		}
		name := media.FileName(asset, variant)
		w.Header().Set("Content-Type", media.ContentType(name))
		w.Header().Set("Cache-Control", "private, no-store")
		file := filepath.Join(root, asset, name)
		if _, err := os.Stat(file); cloud != nil && errors.Is(err, os.ErrNotExist) {
			body, err := cloud.Objects.Open(publish.Key(asset, variant))
			if err != nil {
				http.Error(w, "云端图片读取失败", 502)
				return
			}
			defer body.Close()
			if _, err = io.Copy(w, body); err != nil {
				panic(http.ErrAbortHandler)
			}
			return
		}
		http.ServeFile(w, r, file)
	})
}
