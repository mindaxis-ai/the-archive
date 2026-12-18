package main

import (
	"context"
	"encoding/binary"
	"bytes"
	"math"
	"testing"
)

func TestSQLiteVecKNNAndLifecycle(t *testing.T) {
	a := setup(t)
	ver, err := a.vecVersion()
	if err != nil || ver == "" {
		t.Fatalf("sqlite-vec extension not loaded: ver=%q err=%v", ver, err)
	}

	if err := a.store("alpha.md", []byte("第一份文档内容")); err != nil {
		t.Fatal(err)
	}
	if err := a.store("beta.md", []byte("第二份文档内容")); err != nil {
		t.Fatal(err)
	}
	docs, err := a.List(Config{})
	if err != nil || len(docs) != 2 {
		t.Fatalf("unexpected docs: %+v err=%v", docs, err)
	}
	var alphaID, betaID int
	for _, d := range docs {
		if d.Name == "alpha.md" {
			alphaID = d.ID
		} else if d.Name == "beta.md" {
			betaID = d.ID
		}
	}
	alphaBlocks, err := a.Read(alphaID, 0)
	if err != nil || len(alphaBlocks) != 1 {
		t.Fatal(err, alphaBlocks)
	}
	betaBlocks, err := a.Read(betaID, 0)
	if err != nil || len(betaBlocks) != 1 {
		t.Fatal(err, betaBlocks)
	}

	cfg := Config{URL: "http://127.0.0.1:1234/v1/embeddings", Model: "test-embed", Enabled: true}
	modelKey := cfg.key()
	tbl, err := a.ensureVecTable(modelKey, 3)
	if err != nil {
		t.Fatal(err)
	}

	tx, err := a.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	err = a.upsertVecBatch(tx, tbl, modelKey,
		[]Block{alphaBlocks[0], betaBlocks[0]},
		[][]float32{{1, 0, 0}, {0, 1, 0}},
	)
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// 全局检索：查询向量 [0.99, 0.1, 0] 应优先命中 alpha
	hits, err := a.searchVecKNN(context.Background(), modelKey, 0, []float32{0.995, 0.1, 0}, 10)
	if err != nil || len(hits) != 2 {
		t.Fatalf("unexpected knn hits: %+v err=%v", hits, err)
	}
	if hits[0].Doc != alphaID || math.Abs(hits[0].Similarity-0.995) > 0.01 {
		t.Fatalf("expected alpha top hit, got %+v", hits[0])
	}

	// 单文档范围过滤：只搜 beta
	scoped, err := a.searchVecKNN(context.Background(), modelKey, betaID, []float32{1, 0, 0}, 10)
	if err != nil || len(scoped) != 1 || scoped[0].Doc != betaID {
		t.Fatalf("unexpected scoped hits: %+v err=%v", scoped, err)
	}

	// 维度不匹配报错
	if _, err := a.searchVecKNN(context.Background(), modelKey, 0, []float32{1, 0}, 10); err == nil {
		t.Fatalf("expected dimension mismatch error")
	}

	// 更新 alpha 文档版本后，旧版本向量应自动从 vec0 移除
	if err := a.store("alpha.md", []byte("第一份文档更新后的内容")); err != nil {
		t.Fatal(err)
	}
	afterUpdate, err := a.searchVecKNN(context.Background(), modelKey, 0, []float32{1, 0, 0}, 10)
	if err != nil || len(afterUpdate) != 1 || afterUpdate[0].Doc != betaID {
		t.Fatalf("expected old alpha vector cleared after update, got %+v err=%v", afterUpdate, err)
	}

	// 删除 beta 后应无残留向量
	if err := a.Delete(betaID); err != nil {
		t.Fatal(err)
	}
	afterDelete, err := a.searchVecKNN(context.Background(), modelKey, 0, []float32{0, 1, 0}, 10)
	if err != nil || len(afterDelete) != 0 {
		t.Fatalf("expected 0 hits after delete, got %+v err=%v", afterDelete, err)
	}
}

func TestSQLiteVecLegacyBackfill(t *testing.T) {
	a := setup(t)
	if err := a.store("legacy.md", []byte("历史版本写入的旧向量数据")); err != nil {
		t.Fatal(err)
	}
	docs, err := a.List(Config{})
	if err != nil || len(docs) != 1 {
		t.Fatal(err, docs)
	}
	blocks, err := a.Read(docs[0].ID, 0)
	if err != nil || len(blocks) != 1 {
		t.Fatal(err, blocks)
	}

	cfg := Config{URL: "http://127.0.0.1:1234/v1/embeddings", Model: "legacy-model", Enabled: true}
	buf := new(bytes.Buffer)
	_ = binary.Write(buf, binary.LittleEndian, []float32{0, 0, 1})
	if _, err := a.db.Exec("INSERT INTO vectors(block,model,vec) VALUES(?,?,?)", blocks[0].ID, cfg.key(), buf.Bytes()); err != nil {
		t.Fatal(err)
	}

	hits, err := a.searchVecKNN(context.Background(), cfg.key(), 0, []float32{0, 0, 1}, 5)
	if err != nil || len(hits) != 1 || math.Abs(hits[0].Similarity-1.0) > 0.001 {
		t.Fatalf("legacy backfill failed: hits=%+v err=%v", hits, err)
	}
}
