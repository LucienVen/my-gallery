package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"testing"
)

func TestWorkflow(t *testing.T) {
	a := &app{dir: t.TempDir(), password: "temporary-test"}
	if err := a.load(); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"OSS_REGION", "OSS_BUCKET", "OSS_ACCESS_KEY_ID", "OSS_ACCESS_KEY_SECRET", "OSS_PUBLIC_URL"} {
		t.Setenv(key, "")
	}
	if err := a.storage(); err != nil {
		t.Fatal(err)
	}
	h := a.routes()
	do := func(method, path string, body []byte, ct string, auth, header bool, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		if auth {
			r.SetBasicAuth("admin", a.password)
		}
		if header {
			r.Header.Set("X-Gallery", "admin")
		}
		r.Header.Set("Content-Type", ct)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: %d want %d", path, w.Code, want)
		}
		return w.Body.Bytes()
	}
	for _, path := range []string{"/", "/gallery.json", "/images/coast.jpg", "/gallery.js", "/style.css"} {
		do("GET", path, nil, "", false, false, 200)
	}
	for _, path := range []string{"/admin", "/admin.js", "/admin.css"} {
		do("GET", path, nil, "", false, false, 401)
		do("GET", path, nil, "", true, false, 200)
	}
	do("GET", "/.env", nil, "", false, false, 404)
	do("PUT", "/api/gallery", nil, "", true, false, 403)
	do("POST", "/api/upload", nil, "", false, true, 401)
	do("POST", "/api/upload", nil, "", true, true, 400)
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	jpg, _ := os.ReadFile("public/images/sail.jpg")
	for _, key := range []string{"file", "thumb"} {
		f, _ := m.CreateFormFile(key, "demo.jpg")
		f.Write(jpg)
	}
	m.Close()
	var photo Work
	if err := json.Unmarshal(do("POST", "/api/upload", body.Bytes(), m.FormDataContentType(), true, true, 200), &photo); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(jpg, do("GET", "/images/"+photo.File, nil, "", false, false, 200)) {
		t.Fatal("image mismatch")
	}
	c := a.catalog
	photo.Title = "花"
	photo.Note = "下雨了。\n花还在。"
	photo.Cover = true
	photo.Category = "新分类"
	photo.Year = 2026
	c.Works = []Work{photo}
	c.Layout = "portfolio"
	save := func(want int) {
		b, _ := json.Marshal(c)
		do("PUT", "/api/gallery", b, "application/json", true, true, want)
	}
	save(400)
	c.Categories = []string{photo.Category}
	second := photo
	second.ID = "duplicate-cover"
	c.Works = append(c.Works, second)
	save(400)
	c.Works = c.Works[:1]
	save(200)
	save(409)
	restart := &app{dir: a.dir}
	if err := restart.load(); err != nil || restart.catalog.Works[0] != photo || restart.catalog.Layout != "portfolio" {
		t.Fatal("persistence", err)
	}
}
