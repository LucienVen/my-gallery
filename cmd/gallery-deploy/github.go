//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

const (
	repo  = "LucienVen/my-gallery"
	api   = "https://api.github.com/repos/" + repo
	limit = 1 << 20 // 单文件及单次元数据响应上限
)

var names = []string{"index.html", "style.css", "gallery.js"}
var pattern = regexp.MustCompile(`^visitor-([1-9][0-9]{0,9})-([1-9][0-9]{0,5})-([0-9a-f]{40})$`)

// 发布顺序以固定工作流的运行序号为主，同次重跑再比较尝试序号。
type version struct {
	tag, sha     string
	run, attempt int64
}

func parse(tag string) (version, error) {
	m := pattern.FindStringSubmatch(tag)
	if m == nil {
		return version{}, errors.New("invalid version")
	}
	n, _ := strconv.ParseInt(m[1], 10, 64)
	a, _ := strconv.ParseInt(m[2], 10, 64)
	return version{tag, m[3], n, a}, nil
}

type fetch func(string) ([]byte, error)

func download(ctx context.Context) fetch {
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		u := req.URL
		if len(via) > 3 || u.Scheme != "https" || u.User != nil || (u.Host != "release-assets.githubusercontent.com" && u.Host != "objects.githubusercontent.com") {
			return errors.New("redirect denied")
		}
		return nil
	}}
	return func(url string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return nil, err
		}
		res, err := client.Do(req)
		if err != nil {
			return nil, errors.New("download failed")
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return nil, fmt.Errorf("GitHub HTTP %d", res.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
		if err != nil || len(data) == 0 || len(data) > limit {
			return nil, errors.New("invalid response size")
		}
		return data, nil
	}
}

func metadata(get fetch, path string, out any) error {
	b, err := get(api + path)
	if err != nil {
		return err
	}
	if json.Unmarshal(b, out) != nil {
		return errors.New("invalid GitHub metadata")
	}
	return nil
}

type runInfo struct {
	Run     int64  `json:"run_number"`
	Attempt int64  `json:"run_attempt"`
	SHA     string `json:"head_sha"`
	Branch  string `json:"head_branch"`
	Source  struct {
		Name string `json:"full_name"`
	} `json:"head_repository"`
	Path, Event, Status, Conclusion string
}

// 只相信固定工作流的成功运行，且标签必须直接指向该提交。
func verify(get fetch, v version) error {
	var runs struct {
		Runs []runInfo `json:"workflow_runs"`
	}
	if err := metadata(get, "/actions/workflows/visitor.yml/runs?branch=main&head_sha="+v.sha+"&per_page=10", &runs); err != nil {
		return err
	}
	for _, r := range runs.Runs {
		if r.Run == v.run && r.Attempt == v.attempt && r.SHA == v.sha && r.Branch == "main" && r.Source.Name == repo &&
			r.Path == ".github/workflows/visitor.yml" && (r.Event == "push" || r.Event == "workflow_dispatch") && r.Status == "completed" && r.Conclusion == "success" {
			var ref struct{ Object struct{ Type, SHA string } }
			if err := metadata(get, "/git/ref/tags/"+v.tag, &ref); err != nil {
				return err
			}
			if ref.Object.Type == "commit" && ref.Object.SHA == v.sha {
				return nil
			}
		}
	}
	return errors.New("untrusted workflow or tag")
}

func files(get fetch, v version) (map[string][]byte, error) {
	var rel struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
		Assets            []struct {
			Name, State string
			Size        int
		}
	}
	if err := metadata(get, "/releases/tags/"+v.tag, &rel); err != nil {
		return nil, err
	}
	if rel.Tag != v.tag || rel.Draft || !rel.Prerelease || len(rel.Assets) != 4 {
		return nil, errors.New("invalid release")
	}
	sizes := map[string]int{}
	for _, a := range rel.Assets {
		if a.Size <= 0 || a.Size > limit || a.State != "uploaded" {
			return nil, errors.New("invalid asset")
		}
		sizes[a.Name] = a.Size
	}
	result := map[string][]byte{}
	sums := ""
	for _, name := range append(names, "SHA256SUMS") {
		if sizes[name] == 0 {
			return nil, errors.New("unexpected file list")
		}
		data, err := get("https://github.com/" + repo + "/releases/download/" + v.tag + "/" + name)
		if err != nil {
			return nil, err
		}
		if len(data) != sizes[name] {
			return nil, errors.New("size mismatch")
		}
		if name == "SHA256SUMS" {
			if string(data) != sums {
				return nil, errors.New("checksum mismatch")
			}
			break
		}
		source, err := get("https://raw.githubusercontent.com/" + repo + "/" + v.sha + "/public/" + name)
		if err != nil {
			return nil, err
		}
		if string(source) != string(data) {
			return nil, errors.New("source mismatch")
		}
		sums += fmt.Sprintf("%x  %s\n", sha256.Sum256(data), name)
		result[name] = data
	}
	return result, nil
}
