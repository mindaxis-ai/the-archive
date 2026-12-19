package main

import (
	"database/sql"
	"encoding/json"
	"strings"
)

const (
	modelKindEmbedding = "embedding"
	modelKindLLM       = "llm"
	modelKindVLM       = "vlm"
	modelKindRerank    = "rerank"
)

// ModelEntry 单个供应商下配置的模型条目（区分 Embedding / LLM / VLM / Rerank；可独立覆盖 BaseURL 指向不同机器）。
type ModelEntry struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Kind    string `json:"kind"`
	BaseURL string `json:"baseURL,omitempty"`
}

// ModelProvider 模型供应商（一次配置 BaseURL + APIKey，其下所有模型复用）。
type ModelProvider struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Kind    string       `json:"kind"` // "lm" | "ali" | "openai"
	BaseURL string       `json:"baseURL"`
	APIKey  string       `json:"apiKey"`
	Enabled bool         `json:"enabled"`
	Models  []ModelEntry `json:"models"`
}

// ModelRef 指向某个供应商下的某个具体模型。
type ModelRef struct {
	ProviderID string `json:"providerID"`
	ModelID    string `json:"modelID"`
}

// AppSettings 持久化保存在 library.sqlite 的多供应商模型与解析路由配置。
type AppSettings struct {
	Providers     []ModelProvider `json:"providers"`
	Embed         ModelRef        `json:"embed"`
	LLM           ModelRef        `json:"llm"`
	VLM           ModelRef        `json:"vlm"`
	Rerank        ModelRef        `json:"rerank"`
	MinerUEnabled bool            `json:"mineruEnabled"`
	MinerUURL     string          `json:"mineruURL"`
	MinerUToken   string          `json:"mineruToken"`
}

func defaultAppSettings() AppSettings {
	return AppSettings{
		Providers: []ModelProvider{
			{
				ID:      "lm-studio",
				Name:    "LM Studio（本机）",
				Kind:    "lm",
				BaseURL: "http://127.0.0.1:1234/v1",
				Enabled: true,
				Models:  []ModelEntry{},
			},
			{
				ID:      "bailian",
				Name:    "阿里云百炼",
				Kind:    "ali",
				BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1",
				Enabled: false,
				Models: []ModelEntry{
					{ID: "text-embedding-v4", Kind: modelKindEmbedding},
					{ID: "qwen-plus", Kind: modelKindLLM},
					{ID: "qwen-vl-max", Kind: modelKindVLM},
					{ID: "qwen3-rerank", Kind: modelKindRerank},
				},
			},
		},
	}
}

func (s AppSettings) resolveRef(ref ModelRef) (*ModelProvider, string, string) {
	pid := strings.TrimSpace(ref.ProviderID)
	mid := strings.TrimSpace(ref.ModelID)
	if pid == "" || mid == "" {
		return nil, "", ""
	}
	for i := range s.Providers {
		p := &s.Providers[i]
		if p.ID != pid || !p.Enabled {
			continue
		}
		base := strings.TrimSpace(p.BaseURL)
		for _, m := range p.Models {
			if m.ID == mid && strings.TrimSpace(m.BaseURL) != "" {
				base = strings.TrimSpace(m.BaseURL)
				break
			}
		}
		if base != "" {
			return p, mid, base
		}
	}
	return nil, "", ""
}

func chatURLFromBase(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	return base + "/chat/completions"
}

func (s AppSettings) vlmTarget() (endpoint, key, model string, ok bool) {
	p, mid, base := s.resolveRef(s.VLM)
	if p == nil {
		return "", "", "", false
	}
	return chatURLFromBase(base), strings.TrimSpace(p.APIKey), mid, true
}

func (a *App) GetSettings() (AppSettings, error) {
	s := defaultAppSettings()
	var raw string
	err := a.db.QueryRow("SELECT value FROM settings WHERE key='model_config'").Scan(&raw)
	if err == sql.ErrNoRows {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return defaultAppSettings(), nil
	}
	if len(s.Providers) == 0 {
		s.Providers = defaultAppSettings().Providers
	}
	for i := range s.Providers {
		if s.Providers[i].Models == nil {
			s.Providers[i].Models = []ModelEntry{}
		}
	}
	return s, nil
}

func (a *App) SaveSettings(s AppSettings) error {
	if s.Providers == nil {
		s.Providers = []ModelProvider{}
	}
	for i := range s.Providers {
		if s.Providers[i].Models == nil {
			s.Providers[i].Models = []ModelEntry{}
		}
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = a.db.Exec("INSERT OR REPLACE INTO settings(key, value) VALUES('model_config', ?)", string(raw))
	return err
}
