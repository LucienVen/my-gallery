package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gallery/internal/store"
)

func TestDraftAPI(t *testing.T) {
	dir := t.TempDir()
	data, err := os.ReadFile("public/gallery.json")
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(filepath.Join(dir, "drafts.sqlite"), data)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := app{dir: dir, password: "temporary-test", drafts: db}
	if err = a.load(); err != nil {
		t.Fatal(err)
	}
	h := a.routes()
	call := func(method, path, body string, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if want != 401 {
			r.SetBasicAuth("admin", a.password)
		}
		if want != 403 {
			r.Header.Set("X-Gallery", "admin")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.Bytes()
	}
	const base = "/api/v1/"
	call("GET", base+"series", "", 401)
	for _, route := range []string{"/admin", "/admin.js", "/admin.css", base + "draft"} {
		call("GET", route, "", 401)
	}
	var snapshot store.Draft
	if err = json.Unmarshal(call("GET", base+"draft", "", 200), &snapshot); err != nil || len(snapshot.Series) != 5 || len(snapshot.Navigation) != 5 || snapshot.Site.Name != "山外" || snapshot.Version != 1 {
		t.Fatal("invalid draft snapshot", err)
	}
	call("POST", base+"series", "", 403)
	call("PUT", "/api/gallery", "{}", 404)
	call("POST", "/api/upload", "", 404)
	public := string(call("GET", "/gallery.json", "", 200))
	var d store.Draft
	if err = json.Unmarshal(call("GET", base+"series", "", 200), &d); err != nil || len(d.Series) != 5 || d.Version != 1 {
		t.Fatal(err)
	}
	id := d.Series[0].ID
	group := "series/" + id
	save := func(method, path string, v int, body string, want int) {
		t.Helper()
		raw := call(method, base+path, fmt.Sprintf(`{"draftVersion":%d,"data":%s}`, v, body), want)
		if want < 300 {
			var reply struct {
				Version int `json:"draftVersion"`
			}
			if json.Unmarshal(raw, &reply) != nil || reply.Version != v+1 {
				t.Fatal("version")
			}
		}
	}
	save("PATCH", group, 1, `{"note":"第一段\n\n第二段","coverId":"rain"}`, 200)
	save("PATCH", group, 1, `{"name":"过期"}`, 409)
	save("PATCH", group, 2, `{"hidden":true}`, 422)
	save("PATCH", group+"/photos", 2, `{"ids":["rain"],"hidden":true,"title":""}`, 200)
	save("PATCH", group, 3, `{"coverId":"rain"}`, 422)
	save("PUT", group+"/photos/order", 3, `{"ids":["train","coast","rain"]}`, 200)
	var result struct {
		Series store.Series `json:"series"`
	}
	if err = json.Unmarshal(call("GET", base+group, "", 200), &result); err != nil {
		t.Fatal(err)
	}
	g := result.Series
	if g.CoverID != "" || g.Photos[0].ID != "train" || !g.Photos[2].Hidden || g.Note != "第一段\n\n第二段" {
		t.Fatal("save")
	}
	save("DELETE", "photos/coast", 4, "{}", 200)
	save("POST", "trash/coast/restore", 5, `{"kind":"photo"}`, 200)
	save("PUT", "navigation", 6, `{"ids":[]}`, 200)
	save("PUT", "site", 7, `{"name":"本地","layout":"grid"}`, 200)
	save("POST", "series", 8, `{"name":" 新组 "}`, 201)
	save("POST", "series", 9, `{"name":"新组"}`, 422)
	save("DELETE", group, 9, "{}", 200)
	save("DELETE", "trash/"+id, 10, `{"kind":"series","confirm":true}`, 200)
	for _, path := range []string{"navigation", "site", "trash"} {
		call("GET", base+path, "", 200)
	}
	if string(call("GET", "/gallery.json", "", 200)) != public {
		t.Fatal("draft exposed")
	}
}
