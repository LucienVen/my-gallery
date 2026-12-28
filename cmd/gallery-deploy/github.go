//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	repo        = "LucienVen/my-gallery"
	api         = "https://api.github.com/repos/" + repo
	limit       = 1 << 20 // 单文件及单次元数据响应上限
	maxAttempts = 3       // 首次请求失败后最多再试两次，仍受整次发布超时约束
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

var redirectDenied = errors.New("redirect denied")

// 只输出固定阶段、文件名和错误类别，不透传包含签名跳转地址的底层错误。
func networkFailure(err error) (bool, error) {
	var cert *tls.CertificateVerificationError
	var dns *net.DNSError
	var netErr net.Error
	switch {
	case errors.Is(err, redirectDenied):
		return false, redirectDenied
	case errors.As(err, &cert):
		return false, errors.New("TLS certificate verification failed")
	case errors.As(err, &dns):
		return dns.IsTimeout || dns.IsTemporary, errors.New("DNS lookup failed")
	case errors.Is(err, syscall.ECONNRESET):
		return true, errors.New("connection reset by peer")
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return true, errors.New("connection closed early")
	case errors.As(err, &netErr) && netErr.Timeout():
		return true, errors.New("request timed out")
	case errors.Is(err, syscall.ECONNREFUSED):
		return true, errors.New("connection refused")
	default:
		return false, errors.New("HTTPS transport failed")
	}
}

func readOnce(client *http.Client, req *http.Request) ([]byte, bool, error) {
	res, err := client.Do(req)
	if err != nil {
		retry, reason := networkFailure(err)
		return nil, retry, reason
	}
	defer res.Body.Close()
	if code := res.StatusCode; code != http.StatusOK {
		retry := code == 408 || code == 500 || code == 502 || code == 503 || code == 504
		return nil, retry && res.Header.Get("Retry-After") == "", fmt.Errorf("HTTP %d", code)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		retry, reason := networkFailure(err)
		return nil, retry, reason
	}
	if len(data) == 0 || len(data) > limit {
		return nil, false, errors.New("invalid response size")
	}
	return data, false, nil
}

func stage(u *url.URL) string {
	switch {
	case strings.Contains(u.Path, "/contents/public/"):
		return "Contents API " + path.Base(u.Path)
	case strings.Contains(u.Path, "/releases/download/"):
		return "Release download " + path.Base(u.Path)
	case strings.Contains(u.Path, "/actions/"):
		return "Actions runs"
	case strings.Contains(u.Path, "/git/ref/"):
		return "Git ref " + path.Base(u.Path)
	default:
		return "Release metadata"
	}
}

func download(ctx context.Context) fetch {
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		u := req.URL
		if via[0].URL.Host != "github.com" || len(via) > 3 || u.Scheme != "https" || u.User != nil || (u.Host != "release-assets.githubusercontent.com" && u.Host != "objects.githubusercontent.com") {
			return redirectDenied
		}
		return nil
	}}
	return func(url string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return nil, errors.New("invalid request URL")
		}
		if strings.HasPrefix(url, api+"/contents/public/") {
			req.Header.Set("Accept", "application/vnd.github.raw+json")
		}
		for attempt := 1; ; attempt++ {
			data, retry, err := readOnce(&client, req)
			if err == nil {
				return data, nil
			}
			if !retry || attempt == maxAttempts || ctx.Err() != nil {
				return nil, fmt.Errorf("%s (%s, attempt %d/%d): %w", stage(req.URL), req.URL.Host, attempt, maxAttempts, err)
			}
			select {
			case <-ctx.Done():
				return nil, fmt.Errorf("%s: %w", stage(req.URL), ctx.Err())
			case <-time.After(time.Duration(attempt) * time.Second):
			}
		}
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
		source, err := get(api + "/contents/public/" + name + "?ref=" + v.sha)
		if err != nil {
			return nil, err
		}
		if string(source) != string(data) {
			return nil, fmt.Errorf("Contents API: source mismatch for %s", name)
		}
		sums += fmt.Sprintf("%x  %s\n", sha256.Sum256(data), name)
		result[name] = data
	}
	return result, nil
}

// 安装预检和正式发布使用同一条验证链。完成全部下载后再确认 main。
func verifiedFiles(get fetch, v version) (map[string][]byte, error) {
	if err := verify(get, v); err != nil {
		return nil, err
	}
	data, err := files(get, v)
	if err != nil {
		return nil, err
	}
	// 最后一次读取 main，防止排队期间新提交被旧版本覆盖。
	var head struct{ Object struct{ SHA string } }
	if err := metadata(get, "/git/ref/heads/main", &head); err != nil {
		return nil, err
	}
	if head.Object.SHA != v.sha {
		return nil, errors.New("main advanced")
	}

	return data, nil
}
