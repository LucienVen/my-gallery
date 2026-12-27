package main

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"gallery/internal/store"
)

// 仅在显式调用时启动浏览器。自动分配回环地址，不连接已有服务。
func TestAdminBrowser(t *testing.T) {
	if os.Getenv("GALLERY_BROWSER_TEST") != "1" {
		t.Skip("run scripts/check-browser.sh")
	}
	seed, err := os.ReadFile("public/gallery.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "drafts.sqlite"), seed)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := app{dir: dir, password: randomID(), drafts: db}
	if err = a.load(); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(a.routes())
	defer server.Close()
	cmd := exec.Command("node", "admin/browser.mjs")
	cmd.Env = append(os.Environ(), "TEST_URL="+server.URL, "TEST_AUTH="+a.password)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err = cmd.Run(); err != nil {
		t.Fatal(err)
	}
}
