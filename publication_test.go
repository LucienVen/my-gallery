package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gallery/internal/catalog"
	publishModel "gallery/internal/publish"
	"gallery/internal/store"
)

func TestPublication(t *testing.T) {
	root := t.TempDir()
	seed, err := os.ReadFile("public/gallery.json")
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(filepath.Join(root, "draft.sqlite"), seed)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := app{drafts: db, dir: root, password: "temporary-test"}
	h := a.routes()
	call := func(method, path string, body []byte, want int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if want != 401 {
			req.SetBasicAuth("admin", a.password)
		}
		if want != 403 {
			req.Header.Set("X-Gallery", "admin")
		}
		if bytes.HasPrefix(body, []byte{255, 216}) {
			req.Header.Set("Content-Type", "image/jpeg")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s got %d want %d", path, w.Code, want)
		}
		return w.Body.Bytes()
	}
	snapshot := func() store.Draft {
		d, e := db.Snapshot()
		if e != nil {
			t.Fatal(e)
		}
		return d
	}
	live := func() catalog.Manifest {
		m, e := (catalog.Reader{}).Decode(call("GET", "/gallery.json", nil, 200))
		if e != nil {
			t.Fatal(e)
		}
		return m
	}
	save := func(edit store.Edit) {
		t.Helper()
		if e := db.Save(snapshot().Version, edit); e != nil {
			t.Fatal(e)
		}
	}
	request := func(scope, id string) []byte {
		return []byte(fmt.Sprintf(`{"scope":"%s","seriesId":"%s","draftVersion":%d,"expectedRevision":%d}`, scope, id, snapshot().Version, live().Revision))
	}
	post := func(action string, b []byte, status int) []byte {
		t.Helper()
		return call("POST", "/api/v1/"+action, b, status)
	}
	publish := func(scope, id string) { t.Helper(); post("publish", request(scope, id), 200) }
	d := snapshot()
	first, second := d.Series[0].ID, d.Series[1].ID
	note := "未发布的第二组"
	save(store.SeriesPatch{Note: &note}.Apply(second))
	r := request("series", first)
	post("publish", r, 401)
	post("publish", r, 403)
	post("preview", r, 200)
	if len(live().Series) != 0 {
		t.Fatal("preview leaked")
	}
	post("publish", r, 200)
	post("publish", r, 409)
	if len(live().Series) != 1 || bytes.Contains(call("GET", "/gallery.json", nil, 200), []byte(note)) {
		t.Fatal("other draft published")
	}
	call("DELETE", "/api/v1/series/"+first, []byte(fmt.Sprintf(`{"draftVersion":%d}`, d.Version+1)), 422)
	publish("series", second)
	publish("navigation", "")
	old := live()
	change := "第二组又有修改"
	save(store.SeriesPatch{Note: &change}.Apply(second))
	cover := "rain"
	save(store.SeriesPatch{Cover: &cover}.Apply(first))
	hide := true
	save(store.PhotoPatch{IDs: []string{"train"}, Hidden: &hide}.Apply(first))
	publish("series", first)
	m := live()
	if !reflect.DeepEqual(m.Series[1], old.Series[1]) || len(m.Series[0].Photos) != 2 || m.Series[0].Photos[0].ID != "coast" || m.Series[0].CoverID != "rain" {
		t.Fatal("isolation")
	}
	ids := []string{second, first}
	for _, g := range d.Series[2:] {
		ids = append(ids, g.ID)
	}
	save(store.Order("", ids))
	publish("order", "")
	if live().Series[0].ID != second || live().FeaturedSeriesIDs[0] != second {
		t.Fatal("order")
	}
	old = live()
	save(store.Navigation([]string{first}))
	site := d.Site
	site.Name = "新站点"
	save(store.Site(site))
	publish("site", "")
	if live().Site.Name != site.Name || !reflect.DeepEqual(live().Series, old.Series) || len(live().FeaturedSeriesIDs) != 2 {
		t.Fatal("site")
	}
	publish("navigation", "")
	if len(live().FeaturedSeriesIDs) != 1 {
		t.Fatal("nav")
	}
	stale := request("restore", "")
	post("restore/preview", stale, 200)
	publish("withdraw", first)
	post("restore/confirm", stale, 409)
	if len(live().FeaturedSeriesIDs) != 0 || len(snapshot().Series) != 5 {
		t.Fatal("withdraw")
	}
	jpg, err := os.ReadFile("public/images/coast.jpg")
	if err != nil {
		t.Fatal(err)
	}
	post(fmt.Sprintf("series/%s/photos?year=2026&draftVersion=%d&uploadId=00112233445566778899aabbccddeeff", first, snapshot().Version), jpg, 201)
	p := snapshot().Series[1].Photos[3]
	ref := "/images/" + p.AssetID + "-display.jpg"
	call("GET", ref, nil, 404)
	post("preview", request("series", first), 200)
	call("GET", ref, nil, 404)
	publish("series", first)
	call("GET", ref, nil, 200)
	call("GET", "/images/"+p.AssetID+"-original.jpg", nil, 404)
	old = live()
	// 换用独立空库，只通过公开清单重建。原图按资产 ID 重新关联。
	fresh, err := store.Open(filepath.Join(root, "fresh.sqlite"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	a.drafts = fresh
	h = a.routes()
	freshRequest := []byte(fmt.Sprintf(`{"scope":"restore","draftVersion":1,"expectedRevision":%d}`, old.Revision))
	post("restore/preview", freshRequest, 200)
	post("restore/confirm", freshRequest, 200)
	call("GET", "/api/v1/photos/"+p.ID+"/original", nil, 200)
	freshDraft, err := fresh.Publication()
	if err != nil || !reflect.DeepEqual(freshDraft.Navigation, old.FeaturedSeriesIDs) || !reflect.DeepEqual(freshDraft.Site, old.Site) {
		t.Fatal("fresh restore", err)
	}
	for i, g := range freshDraft.Series {
		if !reflect.DeepEqual(publishModel.Project(g), old.Series[i]) {
			t.Fatal("fresh series")
		}
	}
	a.drafts = db
	h = a.routes()
	file := filepath.Join(root, "published", "images", p.AssetID+"-display.jpg")
	stat, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	publish("series", first)
	again, _ := os.Stat(file)
	if !os.SameFile(stat, again) {
		t.Fatal("copied again")
	}
	before := snapshot()
	restore := request("restore", "")
	post("restore/preview", restore, 200)
	post("restore/confirm", restore, 200)
	after := snapshot()
	if len(after.Series) != 2 || after.Version != before.Version+1 || !after.Series[1].Photos[2].HasOriginal {
		t.Fatal("restore")
	}
	publish("series", first)
	if !reflect.DeepEqual(live().Series, old.Series) {
		t.Fatal("roundtrip")
	}
	publish("withdraw", first)
	call("GET", ref, nil, 404)
	if _, err = os.Stat(file); err != nil {
		t.Fatal("asset deleted")
	}
	// 模拟发布缺少衍生图。失败后原清单不可变化。
	for _, path := range []string{file, filepath.Join(root, "media", p.AssetID, "display.jpg")} {
		if err = os.Rename(path, path+".missing"); err != nil {
			t.Fatal(err)
		}
	}
	old = live()
	post("publish", request("series", first), 422)
	if !reflect.DeepEqual(old, live()) {
		t.Fatal("failed publish changed live")
	}
	var cache map[string]any
	if json.Unmarshal(call("GET", "/api/v1/draft", nil, 200), &cache) != nil {
		t.Fatal("draft")
	}
}
