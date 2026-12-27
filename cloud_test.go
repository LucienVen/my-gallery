package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gallery/internal/catalog"
	"gallery/internal/publish"
	"gallery/internal/store"
)

// 测试只使用内存对象和临时 SQLite，不读取用户环境或连接云端。
type fakeCloud struct {
	data       []byte
	objects    map[string][]byte
	fail, mode string
	puts       int
	onPut      func()
}

func (f *fakeCloud) Read() ([]byte, error) {
	if f.mode == "offline" {
		return nil, io.EOF
	}
	return f.data, nil
}
func (f *fakeCloud) Replace(before, after []byte) error {
	if f.mode == "conflict" || !bytes.Equal(before, f.data) {
		return store.Conflict
	}
	if f.mode == "before" {
		return io.EOF
	}
	f.data = after
	if f.mode == "unknown" {
		f.mode = "offline"
		return io.EOF
	}
	if f.mode == "lost" {
		return io.EOF
	}
	return nil
}
func (f *fakeCloud) Stat(k string) (int64, string, error) {
	b, ok := f.objects[k]
	if !ok {
		return 0, "", os.ErrNotExist
	}
	return int64(len(b)), fmt.Sprintf("%x", sha256.Sum256(b)), nil
}
func (f *fakeCloud) Put(k string, r *os.File, digest string) error {
	if f.onPut != nil {
		f.onPut()
		f.onPut = nil
	}
	if strings.HasSuffix(k, f.fail) && f.fail != "" {
		return io.EOF
	}
	if _, exists := f.objects[k]; exists {
		return os.ErrExist
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	f.objects[k] = b
	f.puts++
	return nil
}
func (f *fakeCloud) Public(url string) bool {
	_, ok := f.objects[strings.TrimPrefix(url, "https://test.invalid/")]
	return ok && strings.HasPrefix(url, "https://test.invalid/gallery/")
}
func (f *fakeCloud) Open(k string) (io.ReadCloser, error) {
	b, ok := f.objects[k]
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

func TestCloudWorkflow(t *testing.T) {
	f := &fakeCloud{objects: map[string][]byte{}, data: []byte(`{"schemaVersion":2,"revision":0,"site":{"name":"山外","layout":"archive"},"series":[],"featuredSeriesIds":[]}`)}
	c := &publish.Cloud{Base: "https://test.invalid/gallery/", Files: f, Objects: f}
	open := func() *store.Store {
		c.Root = t.TempDir()
		db, err := store.Open(filepath.Join(c.Root, "db"), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	db := open()
	a := app{dir: c.Root, drafts: db, cloud: c, password: "temporary-test"}
	h := a.routes()
	call := func(path, body string, want int) []byte {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if want != 401 {
			r.SetBasicAuth("admin", a.password)
		}
		r.Header.Set("X-Gallery", "admin")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s got %d want %d: %s", path, w.Code, want, w.Body.String())
		}
		return w.Body.Bytes()
	}
	save := func(version int64, edit store.Edit) {
		if err := db.Save(version, edit); err != nil {
			t.Fatal(err)
		}
	}
	id, create := store.Create("系列")
	save(1, create)
	save(2, store.AddPhoto(id, "p-one", "a-one", 2026, 8))
	save(3, store.AddPhoto(id, "p-hidden", "a-hidden", 2026, 8))
	hide := true
	save(4, store.PhotoPatch{IDs: []string{"p-hidden"}, Hidden: &hide}.Apply(id))
	dir := filepath.Join(c.Root, "media", "a-one")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"original", "display", "thumb"} {
		if err := os.WriteFile(filepath.Join(dir, v+".jpg"), []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	req := func(v, rev int) string {
		return fmt.Sprintf(`{"scope":"series","seriesId":%q,"draftVersion":%d,"expectedRevision":%d}`, id, v, rev)
	}
	const post = "/api/v1/publish"
	preview := call("/api/v1/preview", req(5, 0), 200)
	if f.puts != 0 || !bytes.Contains(preview, []byte("/api/v1/photos/p-one/display")) {
		t.Fatal("preview")
	}
	f.onPut = func() {
		call("/api/v1/publish/progress", "", 200)
		call("/api/v1/series", `{"draftVersion":5,"data":{"name":"仅草稿"}}`, 201)
	}
	f.fail = "thumb.jpg"
	call(post, req(5, 0), 502)
	if f.puts != 2 || len(f.objects) != 2 {
		t.Fatal("partial upload")
	}
	call(post, req(5, 0), 409)
	f.fail = ""
	f.mode = "before"
	call(post, req(6, 0), 502)
	f.mode = "conflict"
	call(post, req(6, 0), 409)
	f.mode = "lost"
	call(post, req(6, 0), 200)
	call(post, req(6, 0), 409)
	if string(f.objects["originals/a-one/original.jpg"]) != "original" || f.puts != 3 || bytes.Contains(f.data, []byte("original")) || bytes.Contains(f.data, []byte("hidden")) || !bytes.Contains(f.data, []byte(c.Base)) {
		t.Fatal("公开隔离或重试错误")
	}
	note := "第二版"
	save(6, store.SeriesPatch{Note: &note}.Apply(id))
	f.mode = "unknown"
	call(post, req(7, 1), 502)
	call("/gallery.json", "", 500)
	f.mode = ""
	call(post, req(7, 1), 409)
	if f.puts != 3 {
		t.Fatal("重复上传")
	}
	m, err := c.Read()
	if err != nil || m.Revision != 2 || m.Series[0].Note != note {
		t.Fatal("回读失败", err)
	}
	db = open()
	a.dir, a.drafts = c.Root, db
	h = a.routes()
	restore := `{"scope":"restore","draftVersion":1,"expectedRevision":2}`
	call("/api/v1/restore/preview", restore, 200)
	original := f.data
	m.Revision++
	f.data, _ = json.Marshal(m)
	call("/api/v1/restore/confirm", restore, 409)
	f.data = original
	key := "gallery/a-one-thumb.jpg"
	thumb := f.objects[key]
	delete(f.objects, key)
	call("/api/v1/restore/confirm", restore, 502)
	f.objects[key] = thumb
	call("/api/v1/restore/confirm", restore, 200)
	d, err := db.Snapshot()
	if err != nil || len(d.Series) != 1 || d.Series[0].ID != id || len(d.Series[0].Photos) != 1 || !d.Series[0].Photos[0].HasOriginal {
		t.Fatal("恢复失败", err)
	}
	call("/api/v1/photos/p-one/original", "", 401)
	for _, v := range []string{"original", "display", "thumb"} {
		if string(call("/api/v1/photos/p-one/"+v, "", 200)) != v {
			t.Fatal(v)
		}
	}
	call(post, req(2, 2), 200)
	var live catalog.Manifest
	if json.Unmarshal(f.data, &live) != nil || live.Revision != 3 || f.puts != 3 {
		t.Fatal("恢复后发布")
	}
	for _, bad := range []string{"{}", strings.Replace(string(f.data), c.Base, "https://other.invalid/", 1), strings.Replace(string(f.data), "a-one-display.jpg", "original.jpg", 1)} {
		f.data = []byte(bad)
		call("/gallery.json", "", 500)
	}
}

func TestCloudConfig(t *testing.T) {
	a := app{dir: t.TempDir()}
	t.Setenv("GALLERY_PUBLISH_TARGET", "local")
	if a.configureTarget() != nil || a.cloud != nil {
		t.Fatal("默认目标")
	}
	t.Setenv("GALLERY_PUBLISH_TARGET", "cloud")
	t.Setenv("GALLERY_DRAFTS", "sample")
	if a.configureTarget() == nil {
		t.Fatal("禁止在样例模式打开云端")
	}
	t.Setenv("GALLERY_DRAFTS", "empty")
	t.Setenv("OSS_REGION", "")
	if a.configureTarget() == nil {
		t.Fatal("缺少配置不能启用云端")
	}
}
