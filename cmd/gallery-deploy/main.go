//go:build linux

// 独立受限发布程序。只从标准输入接收一个版本号，不接受路径或 URL。
package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// 安装时由管理员通过 -ldflags 指定独立前端目录。
var root string

// 版本标记与三个文件一起切换。候选目录在交换后保存被替换的前版。
func activate(dir string, get fetch, v version) error {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil || real != dir || !filepath.IsAbs(dir) || dir == "/" {
		return errors.New("invalid root")
	}
	lock, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		return errors.New("busy")
	}
	live := filepath.Join(dir, "live")
	info, err := os.Lstat(live)
	first := os.IsNotExist(err)
	if !first {
		if err != nil || !info.IsDir() {
			return errors.New("invalid live directory")
		}
		b, err := os.ReadFile(filepath.Join(live, ".version"))
		old, e := parse(string(b))
		if err != nil || e != nil || v.run < old.run || (v.run == old.run && (v.sha != old.sha || v.attempt <= old.attempt)) {
			return errors.New("invalid state or stale version")
		}
	}
	data, err := verifiedFiles(get, v)
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(dir, "before-"+v.tag+"-")
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(stage, name), data[name], 0644); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(stage, ".version"), []byte(v.tag), 0600); err != nil {
		return err
	}
	if err := os.Chmod(stage, 0755); err != nil {
		return err
	}
	flags := uint(unix.RENAME_EXCHANGE)
	if first {
		flags = unix.RENAME_NOREPLACE
	}
	return unix.Renameat2(unix.AT_FDCWD, stage, unix.AT_FDCWD, live, flags)
}

func main() {
	unix.Umask(0022)
	b, err := io.ReadAll(io.LimitReader(os.Stdin, 80))
	v, e := parse(string(b))
	checkOnly := len(os.Args) == 2 && os.Args[1] == "--check"
	if err != nil || e != nil || (len(os.Args) != 1 && !checkOnly) {
		fmt.Fprintln(os.Stderr, "invalid request")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	get := download(ctx)
	// 只读模式供管理员安装前使用，输出摘要供本地基准比对，不进入启用目录。
	if checkOnly {
		data, err := verifiedFiles(get, v)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		for _, name := range names {
			fmt.Printf("%x  %s\n", sha256.Sum256(data[name]), name)
		}
		return
	}
	if err := activate(root, get, v); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("activated", v.tag)
}
