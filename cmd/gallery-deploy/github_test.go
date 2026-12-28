//go:build linux

package main

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// 使用虚拟时钟，不联网、不等待真实退避时间。
func TestDownload(t *testing.T) {
	original := http.DefaultTransport
	defer func() { http.DefaultTransport = original }()
	for _, tc := range []struct {
		name     string
		code     int
		failure  error
		attempts int
		reason   string
	}{
		{"reset", 0, syscall.ECONNRESET, 3, "connection reset"},
		{"certificate", 0, &tls.CertificateVerificationError{}, 1, "TLS certificate"},
		{"temporary", 503, nil, 3, "HTTP 503"},
		{"missing", 404, nil, 1, "HTTP 404"},
		{"quota", 429, nil, 1, "HTTP 429"},
		{"redirect", 302, nil, 1, "redirect denied"},
		{"recovery", 200, nil, 2, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				count := 0
				start := time.Now()
				http.DefaultTransport = testTransport(func(r *http.Request) (*http.Response, error) {
					count++
					if r.Header.Get("Accept") != "application/vnd.github.raw+json" || r.URL.Host != "api.github.com" {
						t.Fatal("wrong Contents request")
					}
					if tc.failure != nil {
						return nil, tc.failure
					}
					if tc.code == 200 && count == 1 {
						return nil, syscall.ECONNRESET
					}
					h := http.Header{}
					if tc.code == 302 {
						h.Set("Location", "https://release-assets.githubusercontent.com/private?sig=sensitive")
					}
					return &http.Response{StatusCode: tc.code, Header: h, Body: io.NopCloser(strings.NewReader("content"))}, nil
				})
				data, err := download(t.Context())(api + "/contents/public/gallery.js?ref=sensitive")
				if count != tc.attempts || time.Since(start) != []time.Duration{0, 0, time.Second, 3 * time.Second}[tc.attempts] {
					t.Fatalf("attempts %d duration %s", count, time.Since(start))
				}
				if tc.reason == "" {
					if err != nil || string(data) != "content" {
						t.Fatal(err)
					}
				} else if err == nil || !strings.Contains(err.Error(), tc.reason) || !strings.Contains(err.Error(), "Contents API gallery.js") || strings.Contains(err.Error(), "sensitive") {
					t.Fatalf("unsafe or missing diagnostic: %v", err)
				}
			})
		})
	}
	synctest.Test(t, func(t *testing.T) {
		count := 0
		http.DefaultTransport = testTransport(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Accept") != "" {
				t.Fatal("unexpected raw Accept on metadata")
			}
			count++
			return nil, syscall.ECONNRESET
		})
		ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
		defer cancel()
		if _, err := download(ctx)(api + "/git/ref/heads/main"); err == nil || count != 1 {
			t.Fatal("deadline ignored")
		}
	})
}
