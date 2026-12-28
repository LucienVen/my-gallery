//go:build linux

package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// 只模拟 GitHub 响应，目录交换和排他锁使用真实 Linux 系统调用。
func fixture(v version) map[string]string {
	m := map[string]string{}
	m[api+"/actions/workflows/visitor.yml/runs?branch=main&head_sha="+v.sha+"&per_page=10"] = fmt.Sprintf(`{"workflow_runs":[{
 "run_number":%d,"run_attempt":%d,"head_sha":%q,"head_branch":"main",
 "head_repository":{"full_name":"LucienVen/my-gallery"},
 "path":".github/workflows/visitor.yml","event":"push",
 "status":"completed","conclusion":"success"}]}`, v.run, v.attempt, v.sha)
	ref := fmt.Sprintf(`{"object":{"type":"commit","sha":%q}}`, v.sha)
	m[api+"/git/ref/heads/main"] = ref
	m[api+"/git/ref/tags/"+v.tag] = ref
	var assets []string
	sums := ""
	for _, name := range append(names, "SHA256SUMS") {
		data := name + v.tag
		if name == "SHA256SUMS" {
			data = sums
		} else {
			m["https://raw.githubusercontent.com/"+repo+"/"+v.sha+"/public/"+name] = data
			sums += fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(data)), name)
		}
		m["https://github.com/"+repo+"/releases/download/"+v.tag+"/"+name] = data
		assets = append(assets, fmt.Sprintf(`{"name":%q,"size":%d,"state":"uploaded"}`, name, len(data)))
	}
	m[api+"/releases/tags/"+v.tag] = fmt.Sprintf(`{"tag_name":%q,"prerelease":true,"assets":[%s]}`, v.tag, strings.Join(assets, ","))
	return m
}

func TestDeploy(t *testing.T) {
	dir := t.TempDir()
	sha := strings.Repeat("a", 40)
	a, _ := parse("visitor-1-1-" + sha)
	b, _ := parse("visitor-2-1-" + sha)
	for _, bad := range []string{"", a.tag + "\n", "../" + a.tag, a.tag + ";id", "visitor-0-1-" + sha} {
		if _, err := parse(bad); err == nil {
			t.Fatal("accepted invalid input")
		}
	}
	run := func(v version, match, from, to string) error {
		m := fixture(v)
		return activate(dir, func(url string) ([]byte, error) {
			data, ok := m[url]
			if !ok {
				t.Fatalf("unexpected URL %s", url)
			}
			if match != "" && strings.Contains(url, match) {
				data = strings.ReplaceAll(data, from, to)
			}
			return []byte(data), nil
		}, v)
	}
	check := func(path string, v version) {
		t.Helper()
		for _, name := range append(names, ".version") {
			want := name + v.tag
			if name == ".version" {
				want = v.tag
			}
			got, err := os.ReadFile(filepath.Join(path, name))
			if err != nil || string(got) != want {
				t.Fatal("wrong live content", name, err)
			}
		}
	}
	live := filepath.Join(dir, "live")
	if err := run(a, "", "", ""); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][3]string{
		{"/runs?", "success", "failure"},
		{"/runs?", "visitor.yml", "other.yml"},
		{"/runs?", repo, "fork"},
		{"/git/ref/tags", sha, "bad"},
		{"/heads/main", sha, "bad"},
		{"/releases/tags", "style.css", "other.css"},
		{"/releases/tags", `"size":`, `"size":9999999`},
		{"raw.githubusercontent.com", "visitor", "xxxxxxx"},
		{"/download/", "visitor", "xxxxxxx"},
		{"SHA256SUMS", "index", "other"},
	} {
		if run(b, c[0], c[1], c[2]) == nil {
			t.Fatal("accepted mutation", c)
		}
		check(live, a)
	}
	lock, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if unix.Flock(int(lock.Fd()), unix.LOCK_EX) != nil || run(b, "", "", "") == nil {
		t.Fatal("lock")
	}
	lock.Close()
	if err := run(b, "", "", ""); err != nil {
		t.Fatal(err)
	}
	if run(b, "", "", "") == nil || run(a, "", "", "") == nil {
		t.Fatal("replay")
	}
	check(live, b)
	prior, _ := filepath.Glob(filepath.Join(dir, "before-*"))
	if len(prior) != 1 {
		t.Fatal("previous version missing")
	}
	check(prior[0], a)
}
