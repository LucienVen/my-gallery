package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"

	"gallery/internal/catalog"
	"gallery/internal/publish"
	"gallery/internal/store"
)

// 所有草稿接口复用原有管理员认证。请求版本与业务字段一同提交。
func draftRoutes(db *store.Store, root string, destination publish.Target) http.Handler {
	mux := http.NewServeMux()
	cloud, _ := destination.(*publish.Cloud)
	var writes, publication sync.Mutex
	mediaRoutes(mux, db, filepath.Join(root, "media"), cloud)
	publicationRoutes(mux, db, destination, cloud)
	read := func(w http.ResponseWriter, r *http.Request) {
		d, err := db.Snapshot()
		if err != nil {
			draftError(w, err)
			return
		}
		out := map[string]any{"draftVersion": d.Version}
		switch r.Pattern {
		case "GET /api/v1/draft":
			json.NewEncoder(w).Encode(d)
			return
		case "GET /api/v1/series":
			out["series"] = d.Series
		case "GET /api/v1/series/{id}":
			for _, s := range d.Series {
				if s.ID == r.PathValue("id") {
					out["series"] = s
					break
				}
			}
			if out["series"] == nil {
				draftError(w, store.Missing)
				return
			}
		case "GET /api/v1/site":
			out["site"] = d.Site
		case "GET /api/v1/navigation":
			out["ids"] = d.Navigation
		case "GET /api/v1/trash":
			out["trash"] = d.Trash
		}
		json.NewEncoder(w).Encode(out)
	}
	for _, path := range []string{"draft", "series", "series/{id}", "site", "navigation", "trash"} {
		mux.HandleFunc("GET /api/v1/"+path, read)
	}
	write := func(w http.ResponseWriter, r *http.Request) {
		target := r.PathValue("id")
		var req struct {
			Version int64           `json:"draftVersion"`
			Data    json.RawMessage `json:"data"`
		}
		if !decodeDraft(w, http.MaxBytesReader(w, r.Body, 2<<20), &req) {
			return
		}
		version := req.Version
		if version < 1 {
			draftError(w, store.Invalid)
			return
		}
		if len(req.Data) == 0 {
			req.Data = json.RawMessage("{}")
		}
		var edit store.Edit
		var id string
		parse := func(dst any) bool {
			if string(req.Data) == "null" {
				draftError(w, store.Invalid)
				return false
			}
			return decodeDraft(w, bytes.NewReader(req.Data), dst)
		}
		switch r.Pattern {
		case "POST /api/v1/series":
			var p createBody
			if !parse(&p) {
				return
			}
			id, edit = store.Create(p.Name)
		case "PATCH /api/v1/series/{id}":
			var p store.SeriesPatch
			if !parse(&p) {
				return
			}
			edit = p.Apply(target)
		case "PATCH /api/v1/series/{id}/photos":
			var p store.PhotoPatch
			if !parse(&p) {
				return
			}
			edit = p.Apply(target)
		case "PUT /api/v1/site":
			var site catalog.Site
			if !parse(&site) {
				return
			}
			edit = store.Site(site)
		case "PUT /api/v1/navigation", "PUT /api/v1/series/order", "PUT /api/v1/series/{id}/photos/order":
			var p idsBody
			if !parse(&p) {
				return
			}
			if r.Pattern == "PUT /api/v1/navigation" {
				edit = store.Navigation(p.IDs)
			} else {
				edit = store.Order(target, p.IDs)
			}
		case "POST /api/v1/trash/{id}/restore", "DELETE /api/v1/trash/{id}":
			var p trashBody
			if !parse(&p) {
				return
			}
			if r.Method == "DELETE" {
				edit = store.Purge(p.Kind, target, p.Confirm)
			} else {
				edit = store.Restore(p.Kind, target)
			}
		case "DELETE /api/v1/series/{id}", "DELETE /api/v1/photos/{id}":
			if !parse(&struct{}{}) {
				return
			}
			if r.Pattern == "DELETE /api/v1/series/{id}" {
				live, err := destination.Read()
				if err != nil {
					draftError(w, err)
					return
				}
				if publishedGroup(live, target) {
					draftError(w, store.Invalid)
					return
				}
				edit = store.Remove("series", target)
			} else {
				edit = store.Remove("photo", target)
			}
		default:
			http.NotFound(w, r)
			return
		}
		if err := db.Save(version, edit); err != nil {
			draftError(w, err)
			return
		}
		result := map[string]any{"draftVersion": version + 1}
		if id != "" {
			result["id"] = id
			w.WriteHeader(http.StatusCreated)
		}
		json.NewEncoder(w).Encode(result)
	}
	for _, pattern := range []string{"POST /series", "PATCH /series/{id}", "DELETE /series/{id}", "PUT /series/order",
		"PATCH /series/{id}/photos", "PUT /series/{id}/photos/order", "DELETE /photos/{id}",
		"POST /trash/{id}/restore", "DELETE /trash/{id}", "PUT /site", "PUT /navigation"} {
		method, path, _ := strings.Cut(pattern, " ")
		mux.HandleFunc(method+" /api/v1"+path, write)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "GET" && r.Method != "HEAD" {
			// 慢速发布只与恢复及整组删除互斥，普通编辑仍由 SQLite 版本保护。
			lock := &writes
			if r.URL.Path == "/api/v1/publish" || r.URL.Path == "/api/v1/preview" || strings.HasPrefix(r.URL.Path, "/api/v1/restore/") || r.Method == "DELETE" && strings.HasPrefix(r.URL.Path, "/api/v1/series/") {
				lock = &publication
			}
			lock.Lock()
			defer lock.Unlock()
		}
		mux.ServeHTTP(w, r)
	})
}

type createBody struct {
	Name string `json:"name"`
}
type idsBody struct {
	IDs []string `json:"ids"`
}
type trashBody struct {
	Kind    string `json:"kind"`
	Confirm bool   `json:"confirm"`
}

func decodeDraft(w http.ResponseWriter, src io.Reader, dst any) bool {
	dec := json.NewDecoder(src)
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	if err == nil {
		err = dec.Decode(new(any))
		if err == io.EOF {
			return true
		}
	}
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		draftError(w, limit)
	} else {
		draftError(w, store.Invalid)
	}
	return false
}

func draftError(w http.ResponseWriter, err error) {
	status := 500
	message := "草稿存储失败"
	var limit *http.MaxBytesError
	switch {
	case err == publish.Unavailable || err == publish.Unknown:
		status = 502
		message = err.Error()
	case err == store.Conflict:
		status = 409
		message = err.Error()
	case err == store.Invalid:
		status = 422
		message = err.Error()
	case err == store.Missing:
		status = 404
		message = err.Error()
	case errors.As(err, &limit):
		status = 413
		message = "请求过大"
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"code": status, "message": message})
}
