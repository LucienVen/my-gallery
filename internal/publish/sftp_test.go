package publish

import (
	"crypto/ed25519"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gallery/internal/store"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestCloudSFTP(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "gallery.json")
	if err := os.WriteFile(file, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	a.SetDeadline(time.Now().Add(5 * time.Second))
	srv, err := sftp.NewServer(b)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	go srv.Serve()
	fs, err := sftp.NewClientPipe(a, a)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	if err = replaceFile(fs, dir, []byte("stale"), []byte("bad")); err != store.Conflict {
		t.Fatal(err)
	}
	if err = replaceFile(fs, dir, []byte("old"), []byte("new")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	entries, _ := os.ReadDir(dir)
	if err != nil || string(data) != "new" || len(entries) != 1 {
		t.Fatal("替换或清理失败", err)
	}
}

// 只使用临时生成的密钥，核对 known_hosts 能拒绝不同主机身份。
func TestCloudHostIdentity(t *testing.T) {
	dir := t.TempDir()
	host, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(private, "test")
	if err != nil {
		t.Fatal(err)
	}
	key, hosts := filepath.Join(dir, "key"), filepath.Join(dir, "known_hosts")
	if err = os.WriteFile(key, pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatal(err)
	}
	trusted, err := ssh.NewPublicKey(host)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(hosts, []byte(knownhosts.Line([]string{"test.invalid"}, trusted)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	client, err := NewSFTP("test.invalid:22", "/site", "test", key, hosts)
	if err != nil {
		t.Fatal(err)
	}
	check := client.config.HostKeyCallback
	addr := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 22}
	if err = check(client.addr, addr, trusted); err != nil {
		t.Fatal(err)
	}
	other, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	unknown, err := ssh.NewPublicKey(other)
	if err != nil {
		t.Fatal(err)
	}
	if check(client.addr, addr, unknown) == nil {
		t.Fatal("接受了错误的主机身份")
	}
}
