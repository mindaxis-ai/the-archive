package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func setup(t *testing.T) *App {
	t.Helper()
	a, e := openDB(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { a.db.Close() })
	return a
}
func TestVersion(t *testing.T) {
	a := setup(t)
	for _, s := range []string{"电池回收", "电池回收", "银杏落叶"} {
		if e := a.store("manual.md", []byte(s)); e != nil {
			t.Fatal(e)
		}
	}
	cfg := Config{}
	list, e := a.List(cfg)
	if e != nil || len(list) != 1 || list[0].Version != 2 {
		t.Fatal(list, e)
	}
	old, e := a.Read(list[0].ID, 1)
	if e != nil || old[0].Body != "电池回收" {
		t.Fatal(e)
	}
	r, e := a.Search("电池", "local", 0, cfg)
	if e != nil || len(r.Hits) != 0 {
		t.Fatal(e, r)
	}
	r, e = a.Search("银杏", "local", 0, cfg)
	if e != nil || len(r.Hits) != 1 || r.Hits[0].Lex != 1 || r.Hits[0].Dense != 1 {
		t.Fatal(e, r)
	}
	if e = a.store("manual.md", nil); e == nil {
		t.Fatal("empty accepted")
	}
	if e = a.Delete(list[0].ID); e != nil {
		t.Fatal(e)
	}
	for _, table := range []string{"docs", "blocks", "words"} {
		var n int
		if err := a.db.QueryRow("select count(*) from " + table).Scan(&n); err != nil || n != 0 {
			t.Fatal(table, n, err)
		}
	}
}
func TestDemo(t *testing.T) {
	a := setup(t)
	if e := a.Examples(); e != nil {
		t.Fatal(e)
	}
	r, e := a.Search("三审", "local", 0, Config{})
	if e != nil || len(r.Hits) < 2 {
		t.Fatal(e, r)
	}
	t.Log(r.Hits[0])
	if e = a.store("中文.txt", []byte(strings.Repeat("文字", 350))); e != nil {
		t.Fatal(e)
	}
}
func TestHTTP(t *testing.T) {
	a := setup(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var x struct {
			Input     []string
			Documents []string
		}
		json.NewDecoder(r.Body).Decode(&x)
		switch r.URL.Path {
		case "/v1/models":
			fmt.Fprint(w, `{"data":[{"id":"demo"}]}`)
		case "/v1/embeddings":
			if len(x.Input) > 10 {
				t.Error("batch size")
			}
			items := []any{}
			for i, s := range x.Input {
				v := []int{0, 1}
				if strings.Contains(s, "语义") {
					v = []int{1, 0}
				}
				items = append(items, map[string]any{"index": i, "embedding": v})
			}
			json.NewEncoder(w).Encode(map[string]any{"data": items})
		case "/rerank":
			fmt.Fprint(w, `{"results":[{"index":1,"relevance_score":0.9},{"index":0,"relevance_score":0.2}]}`)
		case "/chat":
			fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"results\":[{\"index\":1,\"relevance_score\":0.9},{\"index\":0,\"relevance_score\":0.2}]}"}}]}`)
		}
	}))
	defer server.Close()
	c := Config{Enabled: true, URL: server.URL + "/v1/embeddings", Model: "demo", RankURL: server.URL + "/rerank", Rank: true, RankModel: "mock"}
	if e := a.store("a.txt", []byte("语义检索\n\n关键词检索")); e != nil {
		t.Fatal(e)
	}
	if ids, e := a.Models(server.URL+"/v1", ""); e != nil || len(ids) != 1 {
		t.Fatal(ids, e)
	}
	if n, e := a.Index(1, c); e != nil || n != 2 {
		t.Fatal(n, e)
	}
	if n, e := a.Index(1, c); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	for _, chat := range []bool{false, true} {
		if chat {
			c.RankURL = server.URL + "/chat"
			c.Chat = true
		}
		r, e := a.Search("语义", "hybrid", 0, c)
		if e != nil || len(r.Hits) != 2 || r.Hits[0].Seq != 2 || r.Hits[1].Dense != 1 || r.Warning != "" {
			t.Fatal(e, r)
		}
	}
	server.Close()
	r, e := a.Search("语义", "hybrid", 0, c)
	if e != nil || r.Warning == "" || r.Mode != "lex" {
		t.Fatal(r, e)
	}
	if endpointOK(c.URL, "sk-sp-test") == nil {
		t.Fatal("token plan accepted")
	}
}
func TestPDF(t *testing.T) {
	if _, e := exec.LookPath("cupsfilter"); e != nil {
		t.Skip()
	}
	path := filepath.Join(t.TempDir(), "paper.txt")
	os.WriteFile(path, []byte("first article\fsecond article"), 0600)
	data, e := exec.Command("cupsfilter", path).Output()
	if e != nil {
		t.Skip("PDF generator unavailable")
	}
	blocks, _, e := parse("paper.pdf", data)
	if e != nil || len(blocks) == 0 || blocks[0].Page != 1 {
		t.Fatal(blocks, e)
	}
	t.Log(blocks)
}
