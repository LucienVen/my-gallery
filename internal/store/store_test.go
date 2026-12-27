package store

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func openTest(t *testing.T, path string, seed []byte) *Store {
	t.Helper()
	s, err := Open(path, seed)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
func snapshot(t *testing.T, s *Store) Draft {
	t.Helper()
	d, err := s.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "draft.sqlite")
	data, err := os.ReadFile("../../public/gallery.json")
	if err != nil {
		t.Fatal(err)
	}
	seed := strings.Replace(string(data), `"categories": [`, `"categories": ["空组",`, 1)
	if _, err = Open(path, []byte("{")); err == nil {
		t.Fatal("invalid import")
	}
	s := openTest(t, path, []byte(seed))
	d := snapshot(t, s)
	if len(d.Series) != 6 || d.Series[0].Name != "空组" || len(d.Series[0].Photos) != 0 || len(d.Navigation) != 5 {
		t.Fatal("groups")
	}
	var n int
	if err = s.db.QueryRow("SELECT count(*) FROM assets WHERE original_key IS NULL").Scan(&n); err != nil || n != 11 {
		t.Fatal(n, err)
	}
	if _, err = s.db.Exec("INSERT INTO navigation VALUES('bad')"); err == nil {
		t.Fatal("foreign keys disabled")
	}
	g := d.Series[1]
	note := "第一段\n\n第二段"
	if err = s.Save(1, SeriesPatch{Note: &note}.Apply(g.ID)); err != nil {
		t.Fatal(err)
	}
	title := ""
	if err = s.Save(2, PhotoPatch{IDs: []string{"coast"}, Title: &title}.Apply(g.ID)); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, s)
	s.Close()
	s = openTest(t, path, []byte("ignored"))
	after := snapshot(t, s)
	if !reflect.DeepEqual(before, after) || after.Series[1].Note != note || after.Series[1].Photos[0].Title != "" {
		t.Fatal("restart changed draft")
	}
	for _, edit := range []Edit{
		SeriesPatch{Cover: &d.Series[2].Photos[0].ID}.Apply(g.ID),
		PhotoPatch{IDs: []string{"coast", "wind"}, Place: &note}.Apply(g.ID),
		Order(g.ID, []string{"rain", "coast", "rain"}),
		Order(g.ID, []string{"rain", "coast", "wind"}),
		Navigation([]string{g.ID, "unknown"}),
	} {
		if err = s.Save(3, edit); err != Invalid || !reflect.DeepEqual(before, snapshot(t, s)) {
			t.Fatal("rollback", err)
		}
	}
	if _, err = s.db.Exec("PRAGMA user_version=99"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err = Open(path, nil); err == nil {
		t.Fatal("unknown schema")
	}
}

func TestTrash(t *testing.T) {
	path := filepath.Join(t.TempDir(), "draft.sqlite")
	seed, err := os.ReadFile("../../public/gallery.json")
	if err != nil {
		t.Fatal(err)
	}
	s := openTest(t, path, seed)
	id := snapshot(t, s).Series[0].ID
	save := func(edit Edit, want error) {
		t.Helper()
		if err := s.Save(snapshot(t, s).Version, edit); err != want {
			t.Fatalf("got %v want %v", err, want)
		}
	}
	save(Remove("photo", "coast"), nil)
	d := snapshot(t, s)
	if d.Series[0].CoverID != "" || len(d.Trash) != 1 || d.Trash[0].Days != 30 {
		t.Fatal("trash")
	}
	save(Remove("series", id), nil)
	save(Restore("photo", "coast"), Missing)
	_, add := Create(" 街头 ")
	save(add, nil)
	save(Restore("series", id), Invalid)
	save(Remove("series", snapshot(t, s).Series[4].ID), nil)
	save(Restore("series", id), nil)
	if len(snapshot(t, s).Series[0].Photos) != 2 {
		t.Fatal("independent deletion lost")
	}
	save(Restore("photo", "coast"), nil)
	save(Remove("photo", "coast"), nil)
	save(Purge("photo", "coast", false), Invalid)
	save(Purge("photo", "coast", true), nil)
	save(Remove("series", id), nil)
	if _, err = s.db.Exec("UPDATE series SET deleted_at=? WHERE id=?", time.Now().Unix()-retention, id); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = openTest(t, path, nil)
	d = snapshot(t, s)
	if len(d.Trash) != 1 || len(d.Series) != 4 {
		t.Fatal("expiry", d.Trash)
	}
	var n int
	if err = s.db.QueryRow("SELECT count(*) FROM assets").Scan(&n); err != nil || n != 11 {
		t.Fatal("asset removed")
	}
}

func TestConcurrentSave(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "draft.sqlite"), nil)
	results := make(chan error, 2)
	for _, name := range []string{"甲", "乙"} {
		_, add := Create(name)
		go func() { results <- s.Save(1, add) }()
	}
	a, b := <-results, <-results
	if !(a == nil && b == Conflict || a == Conflict && b == nil) || len(snapshot(t, s).Series) != 1 {
		t.Fatal(a, b)
	}
}

func TestOrderAndNavigation(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "draft.sqlite"), nil)
	a, first := Create("甲")
	b, second := Create("乙")
	for i, edit := range []Edit{first, second, Navigation([]string{a, b}), Order("", []string{b, a})} {
		if err := s.Save(int64(i+1), edit); err != nil {
			t.Fatal(err)
		}
	}
	d := snapshot(t, s)
	if d.Series[0].ID != b || !reflect.DeepEqual(d.Navigation, []string{b, a}) {
		t.Fatal("order")
	}
	if err := s.Save(5, Order("", []string{a})); err != Invalid {
		t.Fatal("partial order")
	}
}
