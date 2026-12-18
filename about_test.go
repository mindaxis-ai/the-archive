package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAppVersion(t *testing.T) {
	origV, origC, origD := appVersion, appCommit, appBuildDate
	t.Cleanup(func() {
		appVersion, appCommit, appBuildDate = origV, origC, origD
	})

	a := &App{}
	appVersion, appCommit, appBuildDate = "0.2.0", "abc1234", "2026-12-18T14:00:00Z"
	got := a.Version()
	if got.Version != "0.2.0" || got.Commit != "abc1234" || got.BuildDate != "2026-12-18T14:00:00Z" {
		t.Fatalf("unexpected version info: %+v", got)
	}

	appVersion = ""
	if got := a.Version(); got.Version != "dev" {
		t.Fatalf("expected fallback dev, got %q", got.Version)
	}
}

func TestValidateExternalURL(t *testing.T) {
	valid := []string{
		"https://mindaxis-ai.pages.dev/the-archive/",
		"https://github.com/mindaxis-ai/the-archive",
		"http://example.com/path",
	}
	for _, u := range valid {
		if err := validateExternalURL(u); err != nil {
			t.Errorf("expected valid url %q, got error: %v", u, err)
		}
	}
	invalid := []string{
		"",
		"   ",
		"javascript:alert(1)",
		"file:///etc/passwd",
		"https://",
		"not-a-url",
	}
	for _, u := range invalid {
		if err := validateExternalURL(u); err == nil {
			t.Errorf("expected invalid url %q to fail", u)
		}
	}
}

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v0.3.0", "0.2.0", true},
		{"0.2.1", "v0.2.0", true},
		{"v1.0.0", "0.9.9", true},
		{"v0.2.0", "0.2.0", false},
		{"v0.1.9", "0.2.0", false},
		{"v0.3.0-beta.1", "0.2.0", false},
		{"v0.2.0", "0.2.0-rc.1", true},
		{"v0.3.0", "dev", false},
		{"invalid", "0.2.0", false},
	}
	for _, tc := range cases {
		if got := isNewerVersion(tc.latest, tc.current); got != tc.want {
			t.Errorf("isNewerVersion(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}

func TestSelectReleaseAsset(t *testing.T) {
	rel := &ReleaseInfo{
		Assets: []ReleaseAsset{
			{Name: "TheArchive-mac-arm64.zip", Size: 100},
			{Name: "TheArchive-mac-x64.zip", Size: 101},
			{Name: "TheArchive-Setup.exe", Size: 102},
		},
	}
	if a := selectReleaseAsset(rel, "darwin", "arm64"); a == nil || a.Name != "TheArchive-mac-arm64.zip" {
		t.Fatalf("unexpected darwin/arm64 asset: %+v", a)
	}
	if a := selectReleaseAsset(rel, "darwin", "amd64"); a == nil || a.Name != "TheArchive-mac-x64.zip" {
		t.Fatalf("unexpected darwin/amd64 asset: %+v", a)
	}
	if a := selectReleaseAsset(rel, "windows", "amd64"); a == nil || a.Name != "TheArchive-Setup.exe" {
		t.Fatalf("unexpected windows/amd64 asset: %+v", a)
	}
	if a := selectReleaseAsset(rel, "linux", "amd64"); a != nil {
		t.Fatalf("expected nil for linux, got %+v", a)
	}
}

func TestCheckUpdate(t *testing.T) {
	origAPI, origV, origRepo := githubAPIBase, appVersion, updateRepo
	t.Cleanup(func() {
		githubAPIBase, appVersion, updateRepo = origAPI, origV, origRepo
	})

	a := &App{}
	appVersion = "dev"
	res, err := a.CheckUpdate()
	if err != nil || res.Enabled {
		t.Fatalf("dev build should disable update: res=%+v err=%v", res, err)
	}

	var wantAsset string
	switch {
	case runtime.GOOS == "darwin" && runtime.GOARCH == "arm64":
		wantAsset = "TheArchive-mac-arm64.zip"
	case runtime.GOOS == "darwin":
		wantAsset = "TheArchive-mac-x64.zip"
	case runtime.GOOS == "windows":
		wantAsset = "TheArchive-Setup.exe"
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/mindaxis-ai/the-archive/releases/latest" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.3.0",
			"body":     "## 更新内容\n- 新增关于与自动更新",
			"html_url": "https://github.com/mindaxis-ai/the-archive/releases/tag/v0.3.0",
			"assets": []map[string]any{
				{"name": wantAsset, "browser_download_url": "https://example.com/" + wantAsset, "size": 12345},
			},
		})
	}))
	defer srv.Close()

	githubAPIBase = srv.URL
	appVersion = "0.2.0"
	updateRepo = "mindaxis-ai/the-archive"

	res, err = a.CheckUpdate()
	if err != nil {
		t.Fatalf("CheckUpdate failed: %v", err)
	}
	if !res.Enabled || !res.HasUpdate || res.LatestVersion != "v0.3.0" || res.AssetName != wantAsset || res.AssetSize != 12345 {
		t.Fatalf("unexpected CheckUpdate result: %+v", res)
	}

	appVersion = "0.3.0"
	res, err = a.CheckUpdate()
	if err != nil || !res.Enabled || res.HasUpdate {
		t.Fatalf("expected latest version: res=%+v err=%v", res, err)
	}

	// API 403 限流时自动回退到 githubWebBase 的 302 跳转解析
	origWeb := githubWebBase
	t.Cleanup(func() { githubWebBase = origWeb })
	rateLimitedAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer rateLimitedAPI.Close()
	webSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mindaxis-ai/the-archive/releases/latest" {
			http.Redirect(w, r, "/mindaxis-ai/the-archive/releases/tag/v0.4.0", http.StatusFound)
			return
		}
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", "54321")
			w.WriteHeader(http.StatusOK)
			return
		}
		http.NotFound(w, r)
	}))
	defer webSrv.Close()
	githubAPIBase = rateLimitedAPI.URL
	githubWebBase = webSrv.URL
	appVersion = "0.3.0"
	res, err = a.CheckUpdate()
	if err != nil || !res.Enabled || !res.HasUpdate || res.LatestVersion != "v0.4.0" || res.AssetSize != 54321 {
		t.Fatalf("web fallback failed: res=%+v err=%v", res, err)
	}
}

func TestDownloadAndVerifyChecksums(t *testing.T) {
	payload := []byte("fake archive binary payload for sha256 verification")
	sum := fmt.Sprintf("%x", sha256.Sum256(payload))

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	dst := filepath.Join(t.TempDir(), "TheArchive-mac-arm64.zip")
	var lastPct int
	err := downloadAsset(context.Background(), ReleaseAsset{
		Name: "TheArchive-mac-arm64.zip",
		URL:  srv.URL,
		Size: int64(len(payload)),
	}, dst, func(pct int) { lastPct = pct })
	if err != nil {
		t.Fatalf("downloadAsset failed: %v", err)
	}
	if lastPct != 100 {
		t.Fatalf("expected final progress 100, got %d", lastPct)
	}

	checksums := fmt.Sprintf("%s  *./TheArchive-mac-arm64.zip\n", sum)
	if err := verifyChecksums(dst, "TheArchive-mac-arm64.zip", strings.NewReader(checksums)); err != nil {
		t.Fatalf("verifyChecksums failed: %v", err)
	}
	if err := verifyChecksums(dst, "TheArchive-mac-arm64.zip", bytes.NewReader([]byte("deadbeef  TheArchive-mac-arm64.zip\n"))); err == nil {
		t.Fatalf("expected mismatch error")
	}
	if _, err := os.Stat(dst); err != nil {
		t.Fatalf("expected downloaded file to exist: %v", err)
	}
}
