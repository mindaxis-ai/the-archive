package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestKBCRUDAndMoveDoc(t *testing.T) {
	a := setup(t)

	kbs, err := a.ListKBs()
	if err != nil || len(kbs) != 1 || kbs[0].ID != defaultKBID {
		t.Fatalf("expected default KB, got %+v err=%v", kbs, err)
	}
	if err := a.DeleteKB(defaultKBID); err == nil {
		t.Fatalf("default KB must not be deletable")
	}

	kb, err := a.CreateKB("研发规范", "内部工程文档")
	if err != nil || kb.ID <= 1 {
		t.Fatalf("CreateKB failed: %+v err=%v", kb, err)
	}
	if _, err := a.CreateKB("研发规范", ""); err == nil {
		t.Fatalf("expected duplicate KB name error")
	}
	if err := a.UpdateKB(kb.ID, "工程规范", "更新后的简介"); err != nil {
		t.Fatalf("UpdateKB failed: %v", err)
	}

	if err := a.storeInKB(kb.ID, "arch.md", []byte("微服务拆分与灰度发布规范")); err != nil {
		t.Fatal(err)
	}
	if err := a.storeInKB(defaultKBID, "garden.md", []byte("银杏树秋季落叶养护")); err != nil {
		t.Fatal(err)
	}

	// 按知识库范围检索互不串库
	r, err := a.SearchInKB("灰度发布", "local", kb.ID, 0, Config{})
	if err != nil || len(r.Hits) != 1 {
		t.Fatalf("expected 1 hit in kb, got %+v err=%v", r, err)
	}
	r, err = a.SearchInKB("银杏", "local", kb.ID, 0, Config{})
	if err != nil || len(r.Hits) != 0 {
		t.Fatalf("expected 0 hits from other kb, got %+v err=%v", r, err)
	}

	// 删除知识库后，文档安全移回默认知识库
	if err := a.DeleteKB(kb.ID); err != nil {
		t.Fatalf("DeleteKB failed: %v", err)
	}
	docs, err := a.List(Config{})
	if err != nil || len(docs) != 2 {
		t.Fatalf("expected 2 docs preserved after DeleteKB, got %+v err=%v", docs, err)
	}
	for _, d := range docs {
		if len(d.KBIDs) != 1 || d.KBIDs[0] != defaultKBID {
			t.Fatalf("expected doc moved to default KB, got %+v", d)
		}
	}

	// 测试多对多关联：同一文档同时属于多个知识库
	kbA, _ := a.CreateKB("知识库A", "")
	kbB, _ := a.CreateKB("知识库B", "")
	if err := a.SetDocKBs(docs[0].ID, []int{kbA.ID, kbB.ID}); err != nil {
		t.Fatalf("SetDocKBs failed: %v", err)
	}
	if err := a.SetKBDocs(kbB.ID, []int{docs[0].ID, docs[1].ID}); err != nil {
		t.Fatalf("SetKBDocs failed: %v", err)
	}
	updatedDocs, _ := a.List(Config{})
	foundMulti := false
	for _, d := range updatedDocs {
		if d.ID == docs[0].ID && len(d.KBIDs) == 2 {
			foundMulti = true
		}
	}
	if !foundMulti {
		t.Fatalf("expected doc[0] linked to 2 KBs, got %+v", updatedDocs)
	}
}

func TestDocThreeStageStatus(t *testing.T) {
	a := setup(t)

	// 1. 解析失败（不支持的格式）
	if err := a.storeInKB(defaultKBID, "bad.exe", []byte("binary")); err == nil {
		t.Fatalf("expected parse error for unsupported extension")
	}
	// 2. 切块失败（空白文本）
	if err := a.storeInKB(defaultKBID, "empty.md", []byte("   \n\t  ")); err == nil {
		t.Fatalf("expected chunk error for empty text")
	}
	// 3. 正常文档
	if err := a.storeInKB(defaultKBID, "good.md", []byte("三审清样提交说明")); err != nil {
		t.Fatal(err)
	}

	docs, err := a.List(Config{})
	if err != nil || len(docs) != 3 {
		t.Fatalf("expected 3 docs including failed ones, got %+v err=%v", docs, err)
	}
	byName := map[string]Document{}
	for _, d := range docs {
		byName[d.Name] = d
	}
	if byName["bad.exe"].ParseStatus != statusFailed || byName["bad.exe"].ChunkStatus != statusPending || byName["bad.exe"].LastError == "" {
		t.Fatalf("unexpected bad.exe status: %+v", byName["bad.exe"])
	}
	if byName["empty.md"].ParseStatus != statusOK || byName["empty.md"].ChunkStatus != statusFailed || byName["empty.md"].LastError == "" {
		t.Fatalf("unexpected empty.md status: %+v", byName["empty.md"])
	}
	if byName["good.md"].ParseStatus != statusOK || byName["good.md"].ChunkStatus != statusOK || byName["good.md"].EmbedStatus != statusPending {
		t.Fatalf("unexpected good.md status: %+v", byName["good.md"])
	}

	// 4. 向量化失败与成功状态
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer failSrv.Close()
	badCfg := Config{URL: failSrv.URL, Model: "m1", Enabled: true}
	if _, err := a.Index(byName["good.md"].ID, badCfg); err == nil {
		t.Fatalf("expected embed error")
	}
	docs, _ = a.List(badCfg)
	for _, d := range docs {
		if d.Name == "good.md" && (d.EmbedStatus != statusFailed || d.LastError == "") {
			t.Fatalf("expected embed_status=failed, got %+v", d)
		}
	}

	var embedCalls int
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		embedCalls++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{"index": 0, "embedding": []float32{1, 0, 0}}},
		})
	}))
	defer okSrv.Close()
	okCfg := Config{URL: okSrv.URL, Model: "m1", Enabled: true}
	if n, err := a.Index(byName["good.md"].ID, okCfg); err != nil || n != 1 {
		t.Fatalf("Index failed: n=%d err=%v", n, err)
	}
	// 再次调用普通 Index 应直接跳过（新增 0 条、不再请求向量接口）
	if n, err := a.Index(byName["good.md"].ID, okCfg); err != nil || n != 0 {
		t.Fatalf("expected duplicate Index to be no-op: n=%d err=%v", n, err)
	}
	if embedCalls != 1 {
		t.Fatalf("expected 1 embed call before force rebuild, got %d", embedCalls)
	}
	// 强制重建应正常清除旧向量并重算
	if n, err := a.RebuildIndex(byName["good.md"].ID, okCfg); err != nil || n != 1 || embedCalls != 2 {
		t.Fatalf("RebuildIndex failed: n=%d calls=%d err=%v", n, embedCalls, err)
	}
	// 将已向量化文档追加关联到新知识库：同时属于两个知识库，共享同一份向量，不再重建
	kbTarget, err := a.CreateKB("天机", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.storeInKB(kbTarget.ID, "good.md", []byte("三审清样提交说明")); err != nil {
		t.Fatal(err)
	}
	rDenseDefault, err := a.SearchInKB("三审", "dense", defaultKBID, 0, okCfg)
	if err != nil || len(rDenseDefault.Hits) != 1 {
		t.Fatalf("expected existing vectors still searchable in default KB, got %+v err=%v", rDenseDefault, err)
	}
	rDenseTarget, err := a.SearchInKB("三审", "dense", kbTarget.ID, 0, okCfg)
	if err != nil || len(rDenseTarget.Hits) != 1 {
		t.Fatalf("expected existing vectors searchable in target KB, got %+v err=%v", rDenseTarget, err)
	}
	// 确认 vectors 表里只有唯一一份向量（不随知识库数翻倍）
	var vecCount int
	if err := a.db.QueryRow("SELECT count(*) FROM vectors WHERE model=?", okCfg.key()).Scan(&vecCount); err != nil || vecCount != 1 {
		t.Fatalf("expected single vector copy across multiple KBs, got count=%d err=%v", vecCount, err)
	}
	docs, _ = a.List(okCfg)
	for _, d := range docs {
		if d.Name == "good.md" && (len(d.KBIDs) != 2 || d.EmbedStatus != statusOK || d.LastError != "") {
			t.Fatalf("expected doc linked to 2 KBs with embed_status=ok, got %+v", d)
		}
	}
}

func TestMultiKBBridgeSharing(t *testing.T) {
	a := setup(t)
	kb1, _ := a.CreateKB("知识库一", "")
	kb2, _ := a.CreateKB("知识库二", "")
	kb3, _ := a.CreateKB("私密库", "")

	if err := a.storeInKB(kb1.ID, "a.md", []byte("火箭推进剂配方说明")); err != nil {
		t.Fatal(err)
	}
	if err := a.storeInKB(kb2.ID, "b.md", []byte("卫星轨道倾角计算")); err != nil {
		t.Fatal(err)
	}
	if err := a.storeInKB(kb3.ID, "c.md", []byte("私密财务审计底稿")); err != nil {
		t.Fatal(err)
	}

	p, err := a.listen([]int{kb1.ID, kb2.ID}, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer a.StopBridge()
	if len(p.KBIDs) != 2 || len(p.KBNames) != 2 {
		t.Fatalf("unexpected pairing: %+v", p)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	callSearch := func(q string) bundle {
		sess, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, &mcp.StreamableClientTransport{
			Endpoint:             p.Endpoint,
			DisableStandaloneSSE: true,
			MaxRetries:           -1,
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer sess.Close()
		res, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: "archive_search", Arguments: map[string]any{"query": q}})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var out bundle
		_ = json.Unmarshal(raw, &out)
		return out
	}

	if got := callSearch("推进剂"); got.Status != "ok" || len(got.Evidence) == 0 || got.Evidence[0].KBName != "知识库一" {
		t.Fatalf("expected hit in kb1, got %+v", got)
	}
	if got := callSearch("轨道倾角"); got.Status != "ok" || len(got.Evidence) == 0 || got.Evidence[0].KBName != "知识库二" {
		t.Fatalf("expected hit in kb2, got %+v", got)
	}
	if got := callSearch("财务审计"); got.Status != "empty" {
		t.Fatalf("unauthorized kb3 leaked: %+v", got)
	}
}

func TestLegacyDBMigration(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "library.sqlite")
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE docs(id INTEGER PRIMARY KEY AUTOINCREMENT,path TEXT UNIQUE,name TEXT,hash TEXT,ver INTEGER,updated TEXT,note TEXT);
		CREATE TABLE blocks(id INTEGER PRIMARY KEY AUTOINCREMENT,doc INTEGER REFERENCES docs ON DELETE CASCADE,ver INTEGER,seq INTEGER,page INTEGER,line INTEGER,heading TEXT,body TEXT);
		INSERT INTO docs(path,name,hash,ver,updated,note) VALUES('old.md','old.md','h1',1,'2026-01-01 00:00:00','');
		INSERT INTO blocks(doc,ver,seq,page,line,heading,body) VALUES(1,1,1,0,1,'','旧库迁移测试正文');
	`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	a, err := openDB(dir)
	if err != nil {
		t.Fatalf("openDB migration failed: %v", err)
	}
	defer a.db.Close()

	docs, err := a.List(Config{})
	if err != nil || len(docs) != 1 {
		t.Fatalf("unexpected migrated docs: %+v err=%v", docs, err)
	}
	if len(docs[0].KBIDs) != 1 || docs[0].KBIDs[0] != defaultKBID || docs[0].ParseStatus != statusOK || docs[0].ChunkStatus != statusOK {
		t.Fatalf("unexpected migrated doc fields: %+v", docs[0])
	}
}
