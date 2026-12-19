package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	engineMinerU  = "MinerU"
	engineVLM     = "VLM"
	engineDefault = "默认解析"
)

func isImageExt(ext string) bool {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp":
		return true
	}
	return false
}

func imageMime(ext string) string {
	switch ext {
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	default:
		return "image/jpeg"
	}
}

// parseWithFallback 按优先级执行文档解析与自动降级：
//   - PDF / 图片：MinerU（首选，含表格转 HTML 与版面还原）→ VLM（次选，视觉提取与表格转 HTML）→ 默认本地解析器（pdftotext）
//   - Markdown / TXT：直接走默认本地 UTF-8 解析器
func parseWithFallback(ctx context.Context, name string, data []byte, s AppSettings) (text string, isPDF bool, engine string, note string, err error) {
	ext := strings.ToLower(filepath.Ext(name))
	isPDF = ext == ".pdf"
	isImg := isImageExt(ext)

	if !isPDF && !isImg {
		txt, pdfFlag, e := extractText(name, data)
		return txt, pdfFlag, engineDefault, "", e
	}

	var reasons []string

	// 1. 首选：MinerU（推荐用于复杂 PDF / 表格转 HTML / 含图文档）
	if s.MinerUEnabled && strings.TrimSpace(s.MinerUURL) != "" {
		txt, e := parseViaMinerU(ctx, name, data, strings.TrimSpace(s.MinerUURL), strings.TrimSpace(s.MinerUToken))
		if e == nil && strings.TrimSpace(txt) != "" {
			return normalizeNewlines(txt), false, engineMinerU, "", nil
		}
		if e != nil {
			reasons = append(reasons, "MinerU 降级："+e.Error())
		} else {
			reasons = append(reasons, "MinerU 返回空内容，已降级")
		}
	}

	// 2. 次选：VLM 视觉多模态模型（提取图片内容、扫描件 OCR、表格转 HTML）
	if endpoint, key, vlmModel, ok := s.vlmTarget(); ok {
		var txt string
		var e error
		if isImg {
			txt, e = parseImageViaVLM(ctx, data, imageMime(ext), endpoint, key, vlmModel)
		} else {
			txt, e = parsePDFViaVLM(ctx, data, endpoint, key, vlmModel)
		}
		if e == nil && strings.TrimSpace(txt) != "" {
			return normalizeNewlines(txt), false, engineVLM, strings.Join(reasons, "；"), nil
		}
		if e != nil {
			reasons = append(reasons, "VLM 降级："+e.Error())
		} else {
			reasons = append(reasons, "VLM 返回空内容，已降级")
		}
	}

	// 3. 兜底：默认本地解析器（PDF 走 pdftotext；纯图片无法离线解析则提示配置 MinerU / VLM）
	if isImg {
		msg := "图片文件需要配置 MinerU 或 VLM 视觉模型才能提取内容"
		if len(reasons) > 0 {
			msg = strings.Join(reasons, "；")
		}
		return "", false, engineDefault, "", errors.New(msg)
	}
	txt, pdfFlag, e := extractText(name, data)
	if e != nil {
		if len(reasons) > 0 {
			return "", pdfFlag, engineDefault, "", fmt.Errorf("%s；默认解析失败：%w", strings.Join(reasons, "；"), e)
		}
		return "", pdfFlag, engineDefault, "", e
	}
	return txt, pdfFlag, engineDefault, strings.Join(reasons, "；"), nil
}

func normalizeNewlines(s string) string {
	return strings.ReplaceAll(strings.TrimPrefix(s, "\ufeff"), "\r\n", "\n")
}

func parseViaMinerU(ctx context.Context, name string, data []byte, endpoint, token string) (string, error) {
	if err := validateExternalURL(endpoint); err != nil {
		return "", errors.New("MinerU 地址无效")
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	_ = w.WriteField("return_md", "true")
	_ = w.WriteField("table_enable", "true")
	if err := w.Close(); err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	httpClient := &http.Client{Timeout: 120 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", errors.New("无法连接 MinerU 服务")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("MinerU 返回 HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return "", err
	}
	// 兼容 MinerU 常见 JSON 响应字段或纯文本 Markdown 响应
	var obj map[string]any
	if json.Unmarshal(raw, &obj) == nil {
		if md := extractStringField(obj, "md_content", "markdown", "content", "text"); md != "" {
			return md, nil
		}
		if results, ok := obj["results"].(map[string]any); ok {
			for _, v := range results {
				if m, ok := v.(map[string]any); ok {
					if md := extractStringField(m, "md_content", "markdown", "content", "text"); md != "" {
						return md, nil
					}
				}
			}
		}
		if dataMap, ok := obj["data"].(map[string]any); ok {
			if md := extractStringField(dataMap, "md_content", "markdown", "content", "text"); md != "" {
				return md, nil
			}
		}
		return "", errors.New("MinerU 响应中未找到解析文本")
	}
	return strings.TrimSpace(string(raw)), nil
}

func extractStringField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

const vlmExtractPrompt = "请完整提取图片中的全部文字与图表信息。若包含表格，请直接还原为规范的 HTML <table>...</table> 标签保留行列与合并单元格结构；若包含示意图或插图，请用简洁中文描述其关键信息。只输出整理后的 Markdown/HTML 内容，不要添加多余解释。"

func parseImageViaVLM(ctx context.Context, imgBytes []byte, mime, endpoint, key, model string) (string, error) {
	dataURL := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(imgBytes)
	payload := map[string]any{
		"messages": []map[string]any{
			{
				"role": "user",
				"content": []map[string]any{
					{"type": "text", "text": vlmExtractPrompt},
					{"type": "image_url", "image_url": map[string]string{"url": dataURL}},
				},
			},
		},
	}
	var reply struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := call(ctx, endpoint, key, model, payload, &reply); err != nil {
		return "", err
	}
	if len(reply.Choices) == 0 {
		return "", errors.New("VLM 未返回内容")
	}
	return strings.TrimSpace(reply.Choices[0].Message.Content), nil
}

func parsePDFViaVLM(ctx context.Context, pdfBytes []byte, endpoint, key, model string) (string, error) {
	exe, err := exec.LookPath("pdftoppm")
	if err != nil {
		exe = "/opt/homebrew/bin/pdftoppm"
		if _, err = os.Stat(exe); err != nil {
			return "", errors.New("缺少 pdftoppm（Poppler），无法将 PDF 渲染为图片供 VLM 解析")
		}
	}
	tmpDir, err := os.MkdirTemp("", "the-archive-vlm-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmpDir)

	pdfPath := filepath.Join(tmpDir, "input.pdf")
	if err := os.WriteFile(pdfPath, pdfBytes, 0o600); err != nil {
		return "", err
	}
	prefix := filepath.Join(tmpDir, "page")
	cmd := exec.CommandContext(ctx, exe, "-png", "-r", "144", "-f", "1", "-l", "20", pdfPath, prefix)
	if err := cmd.Run(); err != nil {
		return "", errors.New("PDF 渲染图片失败")
	}
	matches, err := filepath.Glob(prefix + "-*.png")
	if err != nil || len(matches) == 0 {
		return "", errors.New("未生成可解析的 PDF 页面图片")
	}
	sort.Strings(matches)

	var pages []string
	for i, imgPath := range matches {
		imgData, err := os.ReadFile(imgPath)
		if err != nil {
			return "", err
		}
		pageText, err := parseImageViaVLM(ctx, imgData, "image/png", endpoint, key, model)
		if err != nil {
			return "", fmt.Errorf("第 %d 页解析失败：%w", i+1, err)
		}
		if pageText != "" {
			pages = append(pages, fmt.Sprintf("## 第 %d 页\n\n%s", i+1, pageText))
		}
	}
	return strings.Join(pages, "\n\n"), nil
}
