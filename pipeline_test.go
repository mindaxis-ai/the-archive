package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSettingsPersistence(t *testing.T) {
	a := setup(t)
	s, err := a.GetSettings()
	if err != nil || len(s.Providers) < 2 {
		t.Fatalf("unexpected default settings: %+v err=%v", s, err)
	}
	s.MinerUEnabled = true
	s.MinerUURL = "http://127.0.0.1:8000/file_parse"
	s.Providers[1].Enabled = true
	s.VLM = ModelRef{ProviderID: "bailian", ModelID: "qwen-vl-max"}
	s.Embed = ModelRef{ProviderID: "bailian", ModelID: "text-embedding-v4"}
	if err := a.SaveSettings(s); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}
	got, err := a.GetSettings()
	if err != nil || !got.MinerUEnabled || got.VLM.ModelID != "qwen-vl-max" || got.Embed.ModelID != "text-embedding-v4" {
		t.Fatalf("persisted settings mismatch: %+v err=%v", got, err)
	}
}

func TestParseFallbackChain(t *testing.T) {
	// 1. MinerU 可用时优先使用 MinerU（支持表格转 HTML）
	mineruOK := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"md_content": "# 财报摘要\n\n<table><tr><th>项目</th><th>金额</th></tr><tr><td>营收</td><td>100万</td></tr></table>",
		})
	}))
	defer mineruOK.Close()

	s := defaultAppSettings()
	s.MinerUEnabled = true
	s.MinerUURL = mineruOK.URL
	text, _, engine, note, err := parseWithFallback(context.Background(), "report.pdf", []byte("%PDF-1.4 fake"), s)
	if err != nil || engine != engineMinerU || note != "" || !strings.Contains(text, "<table>") {
		t.Fatalf("MinerU parse failed: engine=%q note=%q text=%q err=%v", engine, note, text, err)
	}

	// 2. MinerU 失败时自动降级到 VLM（图片提取与表格转 HTML）
	mineruFail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer mineruFail.Close()

	vlmOK := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": "架构图说明：包含 <table><tr><td>节点A</td></tr></table>"}},
			},
		})
	}))
	defer vlmOK.Close()

	s.MinerUURL = mineruFail.URL
	s.Providers[0].Enabled = true
	s.Providers[0].BaseURL = vlmOK.URL
	s.VLM = ModelRef{ProviderID: s.Providers[0].ID, ModelID: "qwen-vl"}
	text, _, engine, note, err = parseWithFallback(context.Background(), "diagram.png", []byte{0x89, 0x50, 0x4e, 0x47}, s)
	if err != nil || engine != engineVLM || !strings.Contains(note, "MinerU 降级") || !strings.Contains(text, "<table>") {
		t.Fatalf("VLM fallback failed: engine=%q note=%q text=%q err=%v", engine, note, text, err)
	}

	// 3. 图片文件既无 MinerU 又无 VLM 时给出清晰错误提示
	sNone := defaultAppSettings()
	if _, _, _, _, err := parseWithFallback(context.Background(), "diagram.png", []byte{0x89, 0x50}, sNone); err == nil {
		t.Fatalf("expected error for image without MinerU/VLM")
	}
}

func TestParentChildChunkingAndRetrieval(t *testing.T) {
	a := setup(t)
	// 构造一段超过 240 字的长段落（触发同一父块拆成多个子块）
	part1 := "【第一部分】藏经阁采用父子切分策略：子块用于精确检索定位。" + strings.Repeat("甲", 180)
	part2 := "【第二部分】父块保留完整上下文，避免问答断章取义。关键词火星探测器。" + strings.Repeat("乙", 120)
	docText := "# 切分规范\n\n" + part1 + part2

	if err := a.store("chunking.md", []byte(docText)); err != nil {
		t.Fatal(err)
	}
	docs, err := a.List(Config{})
	if err != nil || len(docs) != 1 || docs[0].Count < 2 {
		t.Fatalf("expected >=2 child chunks, got %+v err=%v", docs, err)
	}

	var parentCount int
	if err := a.db.QueryRow("SELECT count(*) FROM blocks WHERE doc=? AND level=1", docs[0].ID).Scan(&parentCount); err != nil || parentCount != 1 {
		t.Fatalf("expected 1 parent block, got %d err=%v", parentCount, err)
	}

	// 检索子块2中的“火星探测器”，命中结果应带回包含第一部分的完整父块 ParentBody
	res, err := a.Search("火星探测器", "local", 0, Config{})
	if err != nil || len(res.Hits) == 0 {
		t.Fatalf("expected hit for child keyword, got %+v err=%v", res, err)
	}
	if res.Hits[0].ParentID <= 0 || !strings.Contains(res.Hits[0].ParentBody, "【第一部分】") || !strings.Contains(res.Hits[0].ParentBody, "火星探测器") {
		t.Fatalf("expected full parent context in ParentBody, got %+v", res.Hits[0])
	}
}
