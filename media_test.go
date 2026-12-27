package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"gallery/internal/media"
	"gallery/internal/store"
)

func TestPhotoImport(t *testing.T) {
	dir := t.TempDir()
	seed, err := os.ReadFile("public/gallery.json")
	if err != nil {
		t.Fatal(err)
	}
	a := app{dir: dir, password: "isolated-test"}
	if err = a.load(); err != nil {
		t.Fatal(err)
	}
	open := func() {
		a.drafts, err = store.Open(filepath.Join(dir, "draft.sqlite"), seed)
		if err != nil {
			t.Fatal(err)
		}
	}
	open()
	defer func() { a.drafts.Close() }()
	id, add := store.Create("新系列")
	if err = a.drafts.Save(1, add); err != nil {
		t.Fatal(err)
	}
	h := a.routes()
	request := func(path string, data []byte, want int) []byte {
		t.Helper()
		method := "GET"
		if data != nil {
			method = "POST"
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(data))
		r.Header.Set("Content-Type", "image/jpeg")
		if want != 401 {
			r.SetBasicAuth("admin", a.password)
		}
		if want != 403 {
			r.Header.Set("X-Gallery", "admin")
		}
		if want == 413 {
			r.ContentLength = media.MaxBytes + 1
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: got %d want %d", path, w.Code, want)
		}
		return w.Body.Bytes()
	}
	jpg, err := os.ReadFile("public/images/coast.jpg")
	if err != nil {
		t.Fatal(err)
	}
	endpoint := func(v int) string {
		return fmt.Sprintf("/api/v1/series/%s/photos?year=2024&draftVersion=%d&uploadId=00112233445566778899aabbccddeeff", id, v)
	}
	request(endpoint(2), jpg, 401)
	request(endpoint(2), jpg, 403)
	request(endpoint(2), jpg, 413)
	request(endpoint(2), []byte("bad"), 422)
	request(endpoint(1), jpg, 409)
	request(endpoint(2), jpg, 201)
	request(endpoint(3), jpg, 422)
	dirs, err := os.ReadDir(filepath.Join(dir, "media"))
	if err != nil || len(dirs) != 1 {
		t.Fatal("orphan", err)
	}
	a.drafts.Close()
	open()
	h = a.routes()
	var d store.Draft
	data := request("/api/v1/draft", nil, 200)
	if bytes.Contains(data, []byte("original.jpg")) || json.Unmarshal(data, &d) != nil || d.Version != 3 {
		t.Fatal("snapshot")
	}
	s := d.Series[len(d.Series)-1]
	if len(s.Photos) != 1 {
		t.Fatal("duplicate")
	}
	p := s.Photos[0]
	if !p.HasOriginal || p.Title != "" || p.Year != 2024 || s.CoverID != p.ID {
		t.Fatal("fields")
	}
	base := "/api/v1/photos/" + p.ID + "/"
	for _, path := range []string{base + "original", p.Display, p.Thumb} {
		request(path, nil, 401)
	}
	if !bytes.Equal(request(base+"original", nil, 200), jpg) {
		t.Fatal("original changed")
	}
	for _, path := range []string{p.Display, p.Thumb} {
		if _, err = jpeg.Decode(bytes.NewReader(request(path, nil, 200))); err != nil {
			t.Fatal(err)
		}
	}
	request("/api/v1/photos/coast/original", nil, 404)
	request("/images/original.jpg", nil, 404)
	request("/media/"+p.AssetID+"/original.jpg", nil, 404)
	if bytes.Contains(request("/gallery.json", nil, 200), []byte(p.ID)) {
		t.Fatal("draft leaked")
	}
	if err = a.drafts.Save(3, store.Remove("photo", p.ID)); err != nil {
		t.Fatal(err)
	}
	request(base+"original", nil, 404)
}
