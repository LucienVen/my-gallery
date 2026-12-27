package catalog

import (
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func sample(t *testing.T) Manifest {
	t.Helper()
	data, err := os.ReadFile("../../public/gallery.json")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	r := Reader{NewID: func() string { n++; return strconv.Itoa(n) }}
	m, err := r.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestSeed(t *testing.T) {
	m := sample(t)
	want := []string{"街头 coast train rain", "静物 cosmos flowers", "人像 wind", "建筑 wall", "风光 sail ocean leaves dawn"}
	var got []string
	for _, s := range m.Series {
		if s.CoverID != s.Photos[0].ID {
			t.Fatal(s.Name)
		}
		row := s.Name
		for _, p := range s.Photos {
			row += " " + p.ID
			if p.Display != "./images/"+p.ID+".jpg" || p.Thumb != p.Display {
				t.Fatal(p.ID)
			}
		}
		got = append(got, row)
	}
	if !reflect.DeepEqual(got, want) || m.Revision != 1 || len(m.FeaturedSeriesIDs) != 5 {
		t.Fatal(got)
	}
}

func TestRoundTrip(t *testing.T) {
	m := sample(t)
	a, b := &m.Series[0], &m.Series[1]
	a.Name = "改名"
	a.Photos[0].Title = ""
	a.Note = "第一段。\n\n第二段。\n山外。"
	a.CoverID = a.Photos[2].ID
	m.FeaturedSeriesIDs = []string{b.ID, a.ID, b.ID}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	got, err := (Reader{}).Decode(data)
	m.FeaturedSeriesIDs = []string{a.ID, b.ID}
	if err != nil || !reflect.DeepEqual(got, m) {
		t.Fatal("往返不一致", err)
	}
}

const oldJSON = `{"base":"./images/","layout":"archive","name":"山外","categories":["空","山 海"],"works":[
{"id":"1","category":"山 海","file":"1.jpg","title":"一","year":1800},
{"id":"2","category":"山 海","file":"2.jpg","title":"二","year":2020},
{"id":"3","category":"山 海","file":"3.jpg","title":"三","year":9999,"cover":true}]}`

func TestLegacy(t *testing.T) {
	r := Reader{PublicBase: "https://cdn.example/gallery/"}
	for _, layout := range []string{"archive", "grid", "single", "book", "portfolio"} {
		data := strings.Replace(oldJSON, "archive", layout, 1)
		data = strings.Replace(data, "3.jpg", r.PublicBase+"3.jpg", 1)
		m, err := r.Decode([]byte(data))
		if err != nil || len(m.Series) != 1 || m.Site.Layout != layout {
			t.Fatal(layout, err)
		}
		s := m.Series[0]
		if s.Name != "山 海" || s.CoverID != "3" || s.Photos[0].ID != "1" || s.Photos[2].Display != r.PublicBase+"3.jpg" {
			t.Fatal(s)
		}
	}
	for _, bad := range []string{
		strings.Replace(oldJSON, "一", " ", 1),
		strings.Replace(oldJSON, "1.jpg", "../1.jpg", 1),
		strings.Replace(oldJSON, `"year":1800`, `"cover":true,"year":1800`, 1),
		strings.Replace(oldJSON, `"空"`, `" 山 海 "`, 1),
		strings.Replace(oldJSON, `"category":"山 海"`, `"category":"未知"`, 1),
		`{"schemaVersion":null,` + oldJSON[1:], oldJSON + "{}",
	} {
		if _, err := r.Decode([]byte(bad)); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestInvalid(t *testing.T) {
	for name, change := range map[string]func(*Manifest){
		"version":    func(m *Manifest) { m.SchemaVersion = 3 },
		"cover":      func(m *Manifest) { m.Series[0].CoverID = "wind" },
		"empty":      func(m *Manifest) { m.Series[0].Photos = nil },
		"series":     func(m *Manifest) { m.Series[0].ID = m.Series[1].ID },
		"photo":      func(m *Manifest) { m.Series[0].Photos[1].ID = "wind" },
		"year":       func(m *Manifest) { m.Series[0].Photos[0].Year = 1799 },
		"navigation": func(m *Manifest) { m.FeaturedSeriesIDs = []string{"unknown"} },
	} {
		t.Run(name, func(t *testing.T) {
			m := sample(t)
			change(&m)
			data, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := (Reader{}).Decode(data); err == nil {
				t.Fatal("未拒绝非法清单")
			}
		})
	}
}

func TestPublicOnly(t *testing.T) {
	r := Reader{PublicBase: "https://cdn.example/gallery/"}
	for _, ref := range []string{"./images/../private/a.jpg", "./images/%2e%2e/a.jpg", "https://cdn.example/private/a.jpg", r.PublicBase + "a.jpg?signature=x", "https://user@cdn.example/gallery/a.jpg", "https://other.example/gallery/a.jpg"} {
		if r.public(ref) {
			t.Fatal(ref)
		}
	}
	empty := `{"schemaVersion":2,"revision":0,"site":{"name":"山外","layout":"archive"},"series":[],"featuredSeriesIds":[]}`
	if _, err := r.Decode([]byte(empty)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Decode([]byte(`{"originalKey":"private",` + empty[1:])); err == nil {
		t.Fatal("接受了私有字段")
	}
}
