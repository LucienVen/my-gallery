package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"time"

	"gallery/internal/catalog"
	"gallery/internal/publish"
	"gallery/internal/store"
)

func publishedGroup(m catalog.Manifest, id string) bool {
	return slices.ContainsFunc(m.Series, func(s catalog.Series) bool { return s.ID == id })
}

// 读取版本、冻结草稿并构建预览或提交。恢复只允许单独的确认入口。
func publicationRoutes(mux *http.ServeMux, db *store.Store, target publish.Target, cloud *publish.Cloud) {
	reader := catalog.Reader{}
	if cloud != nil {
		reader.PublicBase = cloud.Base
		mux.HandleFunc("GET /api/v1/publish/progress", func(w http.ResponseWriter, r *http.Request) {
			step, _ := cloud.Progress.Load().(string)
			json.NewEncoder(w).Encode(step)
		})
	}
	handle := func(w http.ResponseWriter, r *http.Request) {
		var req publish.Request
		if !decodeDraft(w, http.MaxBytesReader(w, r.Body, 8192), &req) {
			return
		}
		restore := r.URL.Path == "/api/v1/restore/preview" || r.URL.Path == "/api/v1/restore/confirm"
		if restore != (req.Scope == "restore") {
			draftError(w, store.Invalid)
			return
		}
		live, err := target.Read()
		if err != nil {
			draftError(w, err)
			return
		}
		d, err := db.Publication()
		if err != nil {
			draftError(w, err)
			return
		}
		next, err := publish.Merge(live, d, req, reader)
		if err != nil {
			draftError(w, err)
			return
		}
		selected := ""
		if req.Scope == "series" {
			selected = req.SeriesID
		}
		if cloud != nil {
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(30 * time.Minute))
		}
		switch r.URL.Path {
		case "/api/v1/publish":
			if err = target.Commit(live, next, selected); err == nil {
				data, _ := json.Marshal(next)
				err = db.Cache(data, next.Revision)
				if err != nil && cloud != nil {
					err = publish.Unknown
				}
			}
		case "/api/v1/restore/confirm", "/api/v1/restore/preview":
			var originals map[string]int64
			if err = target.Resources(next, "", false); err == nil {
				originals, err = target.Originals(next)
			}
			w.Header().Set("X-Gallery-Originals", strconv.Itoa(len(originals)))
			if err == nil && r.URL.Path == "/api/v1/restore/confirm" {
				if err = publish.Verify(target, next); err != nil {
					draftError(w, err)
					return
				}
				data, _ := json.Marshal(next)
				err = db.Save(d.Version, store.RestorePublished(data, d.Version, next.Revision, originals, reader))
			}
		default:
			if cloud == nil || selected != "" {
				err = target.Resources(next, selected, false)
			}
			// 预览只在认证响应中替换选中系列的未公开资源，不写入任何公开目录。
			if selected != "" {
				for i, g := range next.Series {
					if g.ID != selected {
						continue
					}
					for j, p := range g.Photos {
						if cloud != nil || (p.Display == "./images/"+p.AssetID+"-display.jpg" && !publishedGroupWithAsset(live, p.AssetID)) {
							base := "/api/v1/photos/" + p.ID
							next.Series[i].Photos[j].Display = base + "/display"
							next.Series[i].Photos[j].Thumb = base + "/thumb"
						}
					}
				}
			}
		}
		if err != nil {
			draftError(w, err)
			return
		}
		json.NewEncoder(w).Encode(next)
	}
	for _, path := range []string{"preview", "publish", "restore/preview", "restore/confirm"} {
		mux.HandleFunc("POST /api/v1/"+path, handle)
	}
}

func publishedGroupWithAsset(m catalog.Manifest, id string) bool {
	for _, g := range m.Series {
		for _, p := range g.Photos {
			if p.AssetID == id {
				return true
			}
		}
	}
	return false
}
