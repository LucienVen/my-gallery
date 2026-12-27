package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gallery/internal/publish"
	"gallery/internal/store"
)

type Work struct {
	ID       string `json:"id"`
	File     string `json:"file"`
	Thumb    string `json:"thumb,omitempty"`
	Note     string `json:"note,omitempty"`
	Cover    bool   `json:"cover,omitempty"`
	Title    string `json:"title"`
	Category string `json:"category"`
	Place    string `json:"place"`
	Year     int    `json:"year"`
}
type Catalog struct {
	Revision   int      `json:"revision"`
	Name       string   `json:"name"`
	Latin      string   `json:"latin"`
	About      string   `json:"about"`
	Layout     string   `json:"layout"`
	Base       string   `json:"base"`
	Categories []string `json:"categories"`
	Works      []Work   `json:"works"`
}

func validPath(s string) bool {
	u, err := url.Parse(s)
	if err != nil || s == "" {
		return false
	}
	if u.Scheme == "https" && u.Host != "" {
		return true
	}
	return u.Scheme == "" && u.Host == "" && !strings.HasPrefix(s, "/") && !strings.ContainsAny(u.Path, "\\:") && !strings.Contains(u.Path, "..")
}
func (c Catalog) valid() bool {
	switch c.Layout {
	case "archive", "book", "portfolio", "grid", "single":
	default:
		return false
	}
	if c.Base != "./images/" || strings.TrimSpace(c.Name) == "" || c.Works == nil || c.Categories == nil {
		return false
	}
	cats, ids := map[string]bool{}, map[string]bool{}
	for _, v := range c.Categories {
		if strings.TrimSpace(v) == "" || cats[v] {
			return false
		}
		cats[v] = true
	}
	covers := map[string]bool{}
	for _, v := range c.Works {
		if v.Cover {
			if covers[v.Category] {
				return false
			}
			covers[v.Category] = true
		}
		if v.ID == "" || ids[v.ID] || !cats[v.Category] || strings.TrimSpace(v.Title) == "" || v.Year < 1800 || v.Year > 9999 || !validPath(v.File) || (v.Thumb != "" && !validPath(v.Thumb)) {
			return false
		}
		ids[v.ID] = true
	}
	return true
}

type app struct {
	drafts        *store.Store
	cloud         *publish.Cloud
	mu            sync.Mutex
	catalog       Catalog
	dir, password string
	store         func(string, []byte) error
	prefix        string
}

func (a *app) load() error {
	if err := os.MkdirAll(filepath.Join(a.dir, "images"), 0755); err != nil {
		return err
	}
	b, err := os.ReadFile(filepath.Join(a.dir, "gallery.json"))
	if errors.Is(err, os.ErrNotExist) {
		b, err = os.ReadFile("public/gallery.json")
	}
	if err != nil {
		return err
	}
	if err = json.Unmarshal(b, &a.catalog); err != nil {
		return err
	}
	if !a.catalog.valid() {
		return errors.New("作品清单格式错误")
	}
	return nil
}
func (a *app) save(w http.ResponseWriter, r *http.Request) {
	var c Catalog
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if err != nil || json.Unmarshal(b, &c) != nil || !c.valid() {
		http.Error(w, "请检查作品标题、年份、系列封面和布局", 400)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if c.Revision != a.catalog.Revision {
		http.Error(w, "其他页面已更新，请刷新后重新编辑", 409)
		return
	}
	c.Revision++
	b, _ = json.MarshalIndent(c, "", "  ")
	dst := filepath.Join(a.dir, "gallery.json")
	if os.WriteFile(dst+".tmp", b, 0600) != nil || os.Rename(dst+".tmp", dst) != nil {
		http.Error(w, "清单保存失败，请检查数据目录权限", 500)
		return
	}
	a.catalog = c
	json.NewEncoder(w).Encode(c.Revision)
}
func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	local := publish.Local{Root: a.dir}
	var target publish.Target = local
	if a.cloud != nil {
		target = a.cloud
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "public/index.html") })
	for _, name := range []string{"style.css", "gallery.js"} {
		mux.Handle("GET /"+name, http.FileServer(http.Dir("public")))
	}
	mux.HandleFunc("GET /images/{file}", func(w http.ResponseWriter, r *http.Request) {
		f := r.PathValue("file")
		if !filepath.IsLocal(f) || strings.ContainsAny(f, "/\\") || !strings.HasSuffix(f, ".jpg") {
			http.NotFound(w, r)
			return
		}
		if a.cloud != nil {
			http.NotFound(w, r)
			return
		}
		if a.drafts != nil {
			m, err := local.Read()
			if err != nil {
				http.Error(w, "清单读取失败", 500)
				return
			}
			ref := "./images/" + f
			for _, g := range m.Series {
				for _, p := range g.Photos {
					if ref == p.Display || ref == p.Thumb {
						w.Header().Set("Cache-Control", "no-cache")
						http.ServeFile(w, r, local.Image(f))
						return
					}
				}
			}
			// 仅项目种子目录可供未发布的旧样例使用。
			http.ServeFile(w, r, filepath.Join("public", "images", f))
			return
		}
		path := filepath.Join(a.dir, "images", f)
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			path = filepath.Join("public/images", f)
		}
		http.ServeFile(w, r, path)
	})
	mux.HandleFunc("GET /gallery.json", func(w http.ResponseWriter, r *http.Request) {
		if a.drafts != nil {
			if a.cloud != nil {
				w.Header().Set("X-Gallery-Target", "cloud")
			}
			m, err := target.Read()
			if err != nil {
				http.Error(w, "清单读取失败", 500)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			json.NewEncoder(w).Encode(m)
			return
		}
		a.mu.Lock()
		c := a.catalog
		a.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(c)
	})
	admin := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			user, password, ok := r.BasicAuth()
			if !ok || user != "admin" || a.password == "" || subtle.ConstantTimeCompare([]byte(password), []byte(a.password)) != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="Shanwai"`)
				http.Error(w, "需要登录", 401)
				return
			}
			if r.Method != "GET" && r.Header.Get("X-Gallery") != "admin" {
				http.Error(w, "请求无效", 403)
				return
			}
			h(w, r)
		}
	}
	for _, name := range []string{"admin", "admin.js", "admin.css"} {
		mux.HandleFunc("GET /"+name, admin(func(w http.ResponseWriter, r *http.Request) {
			file := name
			if name == "admin" {
				file = "admin.html"
			}
			if a.drafts != nil {
				w.Header().Set("Cache-Control", "no-store")
				if name == "admin" {
					file = "index.html"
				}
				http.ServeFile(w, r, "admin/dist/"+file)
				return
			}
			http.ServeFile(w, r, "public/"+file)
		}))
	}
	if a.drafts != nil {
		mux.HandleFunc("/api/v1/", admin(draftRoutes(a.drafts, a.dir, target).ServeHTTP))
	} else {
		mux.HandleFunc("PUT /api/gallery", admin(a.save))
		mux.HandleFunc("POST /api/upload", admin(a.upload))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		ancestors := "'none'"
		if a.drafts != nil && r.URL.Path == "/" && r.URL.RawQuery == "draft-preview" {
			ancestors = "'self'"
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' https: blob:; frame-ancestors "+ancestors+"; base-uri 'none'")
		mux.ServeHTTP(w, r)
	})
}
func randomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func main() {
	a := &app{dir: "data", password: os.Getenv("ADMIN_PASSWORD")}
	if len(a.password) < 12 {
		log.Fatal("请设置至少 12 位 ADMIN_PASSWORD")
	}
	if err := a.configureTarget(); err != nil {
		log.Fatal(err)
	}
	if err := a.load(); err != nil {
		log.Fatal(err)
	}
	if mode := os.Getenv("GALLERY_DRAFTS"); mode != "" {
		var seed []byte
		var err error
		switch mode {
		case "sample":
			seed, err = os.ReadFile("public/gallery.json")
		case "empty":
		default:
			log.Fatal("GALLERY_DRAFTS 仅支持 empty 或 sample")
		}
		if err != nil {
			log.Fatal(err)
		}
		a.drafts, err = store.Open(filepath.Join(a.dir, "drafts.sqlite"), seed)
		if err != nil {
			log.Fatal(err)
		}
		defer a.drafts.Close()
	} else if err := a.storage(); err != nil {
		log.Fatal(err)
	}
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8090"
	}
	log.Println("gallery", addr)
	s := http.Server{Addr: addr, Handler: a.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 2 * time.Minute, WriteTimeout: 3 * time.Minute, IdleTimeout: 1 * time.Minute}
	log.Fatal(s.ListenAndServe())
}
