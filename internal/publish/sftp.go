package publish

import (
	"bytes"
	"crypto/rand"
	"io"
	"net"
	"os"
	"path"
	"time"

	"gallery/internal/store"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

const MaxManifest = 8 << 20

// SFTP 仅接受固定主机身份和专用密钥，不执行远程命令。
type SFTP struct {
	addr, dir string
	config    *ssh.ClientConfig
}

func NewSFTP(addr, dir, user, keyFile, hosts string) (*SFTP, error) {
	key, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, err
	}
	signer, err := ssh.ParsePrivateKey(key)
	if err != nil {
		return nil, err
	}
	verify, err := knownhosts.New(hosts)
	if err != nil {
		return nil, err
	}
	return &SFTP{addr, dir, &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)}, HostKeyCallback: verify}}, nil
}

func (s *SFTP) session(run func(*sftp.Client) error) error {
	conn, err := net.DialTimeout("tcp", s.addr, 10*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err = conn.SetDeadline(time.Now().Add(time.Minute)); err != nil {
		return err
	}
	ch, channels, requests, err := ssh.NewClientConn(conn, s.addr, s.config)
	if err != nil {
		return err
	}
	client := ssh.NewClient(ch, channels, requests)
	defer client.Close()
	fs, err := sftp.NewClient(client)
	if err != nil {
		return err
	}
	defer fs.Close()
	return run(fs)
}

func readFile(fs *sftp.Client, name string) ([]byte, error) {
	f, err := fs.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxManifest+1))
	if len(data) > MaxManifest {
		return nil, Unavailable
	}
	return data, err
}

func (s *SFTP) Read() ([]byte, error) {
	var data []byte
	err := s.session(func(fs *sftp.Client) error {
		var err error
		data, err = readFile(fs, path.Join(s.dir, "gallery.json"))
		return err
	})
	return data, err
}

func (s *SFTP) Replace(before, after []byte) error {
	return s.session(func(fs *sftp.Client) error {
		return replaceFile(fs, s.dir, before, after)
	})
}

// 仅支持单写者和 POSIX 替换。禁止先删除正式文件。
func replaceFile(fs *sftp.Client, dir string, before, after []byte) error {
	if _, ok := fs.HasExtension("posix-rename@openssh.com"); !ok {
		return Unavailable
	}
	tmp := path.Join(dir, ".stage-"+rand.Text())
	dst := path.Join(dir, "gallery.json")
	f, err := fs.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY)
	if err != nil {
		return err
	}
	defer fs.Remove(tmp)
	_, err = f.Write(after)
	if closeErr := f.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	if err = fs.Chmod(tmp, 0644); err != nil {
		return err
	}
	actual, err := readFile(fs, dst)
	if err != nil {
		return err
	}
	if !bytes.Equal(actual, before) {
		return store.Conflict
	}
	return fs.PosixRename(tmp, dst)
}
