package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// 构建期可通过 -ldflags "-X main.appVersion=... -X main.appCommit=... -X main.appBuildDate=... -X main.updateRepo=..." 注入。
var (
	appVersion   = "0.3.1"
	appCommit    = ""
	appBuildDate = ""
	updateRepo   = "mindaxis-ai/the-archive"
)

const releasesPageFallback = "https://github.com/mindaxis-ai/the-archive/releases"

var (
	errUpdateDisabled  = errors.New("当前构建未启用自动更新")
	errAppTranslocated = errors.New("当前应用正处于 macOS 隔离运行目录")
)

// VersionInfo 应用版本与构建信息。
type VersionInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"buildDate"`
}

// ReleaseAsset 单个 GitHub Release 附件。
type ReleaseAsset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Size int64  `json:"size"`
}

// ReleaseInfo GitHub 最新 Release 精简信息。
type ReleaseInfo struct {
	Version string         `json:"version"`
	Notes   string         `json:"notes"`
	PageURL string         `json:"page_url"`
	Assets  []ReleaseAsset `json:"assets"`
}

// UpdateCheckResult 检查更新结果（供前端 UpdateDialog 使用）。
type UpdateCheckResult struct {
	Enabled        bool   `json:"enabled"`
	HasUpdate      bool   `json:"has_update"`
	LatestVersion  string `json:"latest_version"`
	CurrentVersion string `json:"current_version"`
	Notes          string `json:"notes"`
	PageURL        string `json:"page_url"`
	AssetName      string `json:"asset_name"`
	AssetSize      int64  `json:"asset_size"`
}

// 可在单元测试中替换为 httptest 服务器地址。
var (
	githubAPIBase = "https://api.github.com"
	githubWebBase = "https://github.com"
)

// updateProgress: 0..100 下载中；110 待重启；-1 错误。
var (
	updateProgress atomic.Int32
	updateRunning  atomic.Bool
)

// Version 返回当前版本与构建信息。
func (a *App) Version() VersionInfo {
	v := strings.TrimSpace(appVersion)
	if v == "" {
		v = "dev"
	}
	return VersionInfo{
		Version:   v,
		Commit:    strings.TrimSpace(appCommit),
		BuildDate: strings.TrimSpace(appBuildDate),
	}
}

func validateExternalURL(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return errors.New("链接为空")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("非法链接：%w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("仅支持 http/https 链接：%q", u.Scheme)
	}
	if u.Host == "" {
		return errors.New("链接缺少主机名")
	}
	return nil
}

// OpenExternal 使用系统默认浏览器打开外部链接（避免 WKWebView 下 target="_blank" 失效）。
func (a *App) OpenExternal(raw string) error {
	if err := validateExternalURL(raw); err != nil {
		return err
	}
	if a.ctx == nil {
		return errors.New("应用上下文未就绪，无法打开外部链接")
	}
	wailsruntime.BrowserOpenURL(a.ctx, raw)
	return nil
}

type parsedSemver struct {
	major, minor, patch int
	prerelease          string
}

func parseSemver(v string) (parsedSemver, bool) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	if v == "" {
		return parsedSemver{}, false
	}
	// 忽略 build metadata (+...)
	if idx := strings.IndexByte(v, '+'); idx >= 0 {
		v = v[:idx]
	}
	var pre string
	if idx := strings.IndexByte(v, '-'); idx >= 0 {
		pre = v[idx+1:]
		v = v[:idx]
		if pre == "" {
			return parsedSemver{}, false
		}
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return parsedSemver{}, false
	}
	nums := [3]int{}
	for i, p := range parts {
		if p == "" || (len(p) > 1 && p[0] == '0') {
			return parsedSemver{}, false
		}
		for j := 0; j < len(p); j++ {
			if p[j] < '0' || p[j] > '9' {
				return parsedSemver{}, false
			}
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return parsedSemver{}, false
		}
		nums[i] = n
	}
	return parsedSemver{major: nums[0], minor: nums[1], patch: nums[2], prerelease: pre}, true
}

// isNewerVersion 判断 latest 是否严格高于 current；忽略 prerelease 或非法版本号。
func isNewerVersion(latest, current string) bool {
	l, okL := parseSemver(latest)
	c, okC := parseSemver(current)
	if !okL || !okC || l.prerelease != "" {
		return false
	}
	if l.major != c.major {
		return l.major > c.major
	}
	if l.minor != c.minor {
		return l.minor > c.minor
	}
	if l.patch != c.patch {
		return l.patch > c.patch
	}
	// 同主次修订号时，正式版高于预发布版
	return c.prerelease != ""
}

func fetchLatestRelease(ctx context.Context) (*ReleaseInfo, error) {
	if _, ok := parseSemver(appVersion); !ok {
		return nil, errUpdateDisabled
	}
	repo := strings.TrimSpace(updateRepo)
	if repo == "" {
		return nil, errUpdateDisabled
	}
	endpoint := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(githubAPIBase, "/"), repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "TheArchive-Desktop/"+appVersion)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("检查更新失败，无法连接 GitHub：%w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("仓库 %s 暂未发布任何正式版本", repo)
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		// 匿名 API 触发限流（常见于共享出口 IP），回退到无 API 配额限制的 releases/latest 跳转解析
		return fetchLatestReleaseViaWeb(ctx, repo)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub 返回异常状态 HTTP %d", resp.StatusCode)
	}

	var raw struct {
		TagName string `json:"tag_name"`
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
			Size               int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("解析版本信息失败：%w", err)
	}

	out := &ReleaseInfo{
		Version: raw.TagName,
		Notes:   raw.Body,
		PageURL: raw.HTMLURL,
	}
	for _, item := range raw.Assets {
		out.Assets = append(out.Assets, ReleaseAsset{
			Name: item.Name,
			URL:  item.BrowserDownloadURL,
			Size: item.Size,
		})
	}
	return out, nil
}

// fetchLatestReleaseViaWeb 通过 github.com/<repo>/releases/latest 的 302 跳转解析最新 tag，
// 避免在共享出口 IP 下被 api.github.com 60次/小时匿名限流卡住。
func fetchLatestReleaseViaWeb(ctx context.Context, repo string) (*ReleaseInfo, error) {
	latestURL := fmt.Sprintf("%s/%s/releases/latest", strings.TrimRight(githubWebBase, "/"), repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "TheArchive-Desktop/"+appVersion)

	noRedirect := &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := noRedirect.Do(req)
	if err != nil {
		return nil, fmt.Errorf("检查更新失败，无法连接 GitHub：%w", err)
	}
	resp.Body.Close()

	loc := resp.Header.Get("Location")
	if resp.StatusCode/100 != 3 || !strings.Contains(loc, "/releases/tag/") {
		if resp.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("仓库 %s 暂未发布任何正式版本", repo)
		}
		return nil, fmt.Errorf("GitHub 返回异常状态 HTTP %d", resp.StatusCode)
	}
	parts := strings.Split(loc, "/releases/tag/")
	tag := strings.TrimSpace(strings.Split(parts[len(parts)-1], "?")[0])
	if tag == "" {
		return nil, errors.New("无法解析最新版本号")
	}

	pageURL := loc
	if strings.HasPrefix(pageURL, "/") {
		pageURL = strings.TrimRight(githubWebBase, "/") + pageURL
	}
	dlBase := fmt.Sprintf("%s/%s/releases/download/%s", strings.TrimRight(githubWebBase, "/"), repo, tag)
	out := &ReleaseInfo{
		Version: tag,
		PageURL: pageURL,
		Assets: []ReleaseAsset{
			{Name: "checksums.txt", URL: dlBase + "/checksums.txt"},
		},
	}
	for _, name := range []string{"TheArchive-mac-arm64.zip", "TheArchive-mac-x64.zip", "TheArchive-Setup.exe"} {
		out.Assets = append(out.Assets, ReleaseAsset{
			Name: name,
			URL:  dlBase + "/" + name,
		})
	}
	// 为当前平台资产尝试探测文件大小（失败不影响后续下载）
	if asset := selectReleaseAsset(out, runtime.GOOS, runtime.GOARCH); asset != nil {
		headReq, err := http.NewRequestWithContext(ctx, http.MethodHead, asset.URL, nil)
		if err == nil {
			headReq.Header.Set("User-Agent", "TheArchive-Desktop/"+appVersion)
			headClient := &http.Client{Timeout: 10 * time.Second}
			if hResp, err := headClient.Do(headReq); err == nil {
				if hResp.StatusCode == http.StatusOK && hResp.ContentLength > 0 {
					asset.Size = hResp.ContentLength
				}
				hResp.Body.Close()
			}
		}
	}
	return out, nil
}

// selectReleaseAsset 按目标平台匹配安装包附件。
// 命名约定：
//   - darwin/arm64   → TheArchive-mac-arm64.zip
//   - darwin/amd64   → TheArchive-mac-x64.zip
//   - windows/amd64  → TheArchive-Setup.exe
func selectReleaseAsset(r *ReleaseInfo, goos, goarch string) *ReleaseAsset {
	if r == nil {
		return nil
	}
	want := ""
	switch {
	case goos == "darwin" && goarch == "arm64":
		want = "TheArchive-mac-arm64.zip"
	case goos == "darwin" && (goarch == "amd64" || goarch == "x86_64"):
		want = "TheArchive-mac-x64.zip"
	case goos == "windows" && (goarch == "amd64" || goarch == "x86_64"):
		want = "TheArchive-Setup.exe"
	}
	if want == "" {
		return nil
	}
	for i := range r.Assets {
		if r.Assets[i].Name == want {
			return &r.Assets[i]
		}
	}
	return nil
}

// CheckUpdate 检查 GitHub Releases 是否有新版本。
func (a *App) CheckUpdate() (UpdateCheckResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	rel, err := fetchLatestRelease(ctx)
	if err != nil {
		if errors.Is(err, errUpdateDisabled) {
			return UpdateCheckResult{
				Enabled:        false,
				HasUpdate:      false,
				CurrentVersion: appVersion,
				Notes:          "开发构建未启用更新",
				PageURL:        releasesPageFallback,
			}, nil
		}
		return UpdateCheckResult{}, err
	}

	res := UpdateCheckResult{
		Enabled:        true,
		HasUpdate:      isNewerVersion(rel.Version, appVersion),
		LatestVersion:  rel.Version,
		CurrentVersion: appVersion,
		Notes:          rel.Notes,
		PageURL:        rel.PageURL,
	}
	if asset := selectReleaseAsset(rel, runtime.GOOS, runtime.GOARCH); asset != nil {
		res.AssetName = asset.Name
		res.AssetSize = asset.Size
	}
	return res, nil
}

// UpdateProgress 返回更新进度（0..100 下载中，110 待重启，-1 失败）。
func (a *App) UpdateProgress() int {
	return int(updateProgress.Load())
}

// ApplyUpdate 下载、校验并原位替换当前应用，成功后退出进程由更新脚本拉起新版。
func (a *App) ApplyUpdate() (string, error) {
	if !updateRunning.CompareAndSwap(false, true) {
		return "", errors.New("已有更新任务正在进行")
	}
	defer updateRunning.Store(false)
	updateProgress.Store(0)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	rel, err := fetchLatestRelease(ctx)
	if err != nil {
		updateProgress.Store(-1)
		return "", err
	}
	if !isNewerVersion(rel.Version, appVersion) {
		return "已是最新版本，无需更新", nil
	}
	asset := selectReleaseAsset(rel, runtime.GOOS, runtime.GOARCH)
	if asset == nil {
		updateProgress.Store(-1)
		return "", errors.New("当前平台暂无自动更新安装包，请点击手动下载")
	}
	if err := validateUpdateTarget(); err != nil {
		updateProgress.Store(-1)
		if errors.Is(err, errAppTranslocated) {
			return "", errors.New("当前藏经阁未安装到“应用程序”目录，无法自动更新。请退出应用，将“The Archive.app”拖入“应用程序”后重新打开，再检查更新。")
		}
		return "", err
	}

	var checksums *ReleaseAsset
	for i := range rel.Assets {
		if rel.Assets[i].Name == "checksums.txt" {
			checksums = &rel.Assets[i]
			break
		}
	}
	if checksums == nil {
		updateProgress.Store(-1)
		return "", errors.New("本次发布缺少 checksums.txt 校验文件，请改为手动下载")
	}
	checksumBody, err := fetchChecksums(ctx, checksums.URL)
	if err != nil {
		updateProgress.Store(-1)
		return "", fmt.Errorf("获取校验文件失败：%w", err)
	}

	tmpDir, err := os.MkdirTemp("", "the-archive-update-*")
	if err != nil {
		updateProgress.Store(-1)
		return "", fmt.Errorf("创建临时目录失败：%w", err)
	}
	handedOff := false
	defer func() {
		if !handedOff {
			os.RemoveAll(tmpDir)
		}
	}()

	assetPath := filepath.Join(tmpDir, asset.Name)
	progressFn := func(pct int) { updateProgress.Store(int32(pct)) }
	if err := downloadAsset(ctx, *asset, assetPath, progressFn); err != nil {
		updateProgress.Store(-1)
		return "", err
	}
	if err := verifyChecksums(assetPath, asset.Name, bytes.NewReader(checksumBody)); err != nil {
		updateProgress.Store(-1)
		return "", err
	}

	updateProgress.Store(110)
	cleanup := func() {
		a.StopBridge()
		if a.db != nil {
			_ = a.db.Close()
		}
	}
	if err := applyAndRestart(ctx, assetPath, cleanup); err != nil {
		updateProgress.Store(-1)
		return "", err
	}
	handedOff = true
	return "更新已就绪，应用即将重启", nil
}

type downloadStatusError int

func (e downloadStatusError) Error() string {
	return fmt.Sprintf("下载更新包失败（HTTP %d）", e)
}

func retryableDownload(err error) bool {
	var status downloadStatusError
	if errors.As(err, &status) {
		return status == http.StatusTooManyRequests || status >= 500
	}
	var netErr *net.OpError
	return errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) || errors.As(err, &netErr)
}

func downloadAsset(ctx context.Context, a ReleaseAsset, dst string, progress func(pct int)) error {
	for attempt := 0; ; attempt++ {
		err := downloadAssetOnce(ctx, a, dst, progress)
		if err == nil || attempt == 2 || ctx.Err() != nil || !retryableDownload(err) {
			return err
		}
		timer := time.NewTimer(time.Duration(attempt+1) * 300 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		if progress != nil {
			progress(0)
		}
	}
}

func downloadAssetOnce(ctx context.Context, a ReleaseAsset, dst string, progress func(pct int)) error {
	if a.URL == "" {
		return errors.New("更新包下载地址为空")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "TheArchive-Desktop/"+appVersion)
	client := &http.Client{Timeout: 30 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("下载更新包失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return downloadStatusError(resp.StatusCode)
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		f.Close()
		if !ok {
			os.Remove(dst)
		}
	}()

	total := resp.ContentLength
	if total < 0 {
		total = a.Size
	}
	var written int64
	buf := make([]byte, 64*1024)
	lastPct := -1
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return fmt.Errorf("写入更新包失败：%w", werr)
			}
			written += int64(n)
			if progress != nil && total > 0 {
				pct := min(99, int(written*100/total))
				if pct != lastPct {
					lastPct = pct
					progress(pct)
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return fmt.Errorf("读取更新包失败：%w", rerr)
		}
	}
	if (total > 0 && written != total) || (a.Size > 0 && written != a.Size) {
		return fmt.Errorf("更新包大小不匹配：%w", io.ErrUnexpectedEOF)
	}
	if progress != nil {
		progress(100)
	}
	ok = true
	return nil
}

func fetchChecksums(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "TheArchive-Desktop/"+appVersion)
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	const limit = 64 << 10
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if len(body) == 0 || len(body) > limit {
		return nil, errors.New("checksums.txt 大小无效")
	}
	return body, nil
}

func verifyChecksums(assetPath, assetName string, checksumsBody io.Reader) error {
	f, err := os.Open(assetPath)
	if err != nil {
		return fmt.Errorf("打开更新包失败：%w", err)
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("计算校验和失败：%w", err)
	}
	actual := fmt.Sprintf("%x", h.Sum(nil))

	body, err := io.ReadAll(checksumsBody)
	if err != nil {
		return fmt.Errorf("读取校验文件失败：%w", err)
	}

	wantName := filepath.Base(assetName)
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		sum, name := fields[0], strings.TrimPrefix(fields[1], "*")
		if filepath.Base(name) != wantName {
			continue
		}
		if !strings.EqualFold(sum, actual) {
			return fmt.Errorf("更新包 SHA256 校验失败")
		}
		return nil
	}
	return fmt.Errorf("checksums.txt 中未找到 %s 的校验记录", wantName)
}
