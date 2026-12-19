package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	sqlite_vec "github.com/asg017/sqlite-vec-go-bindings/cgo"
)

var (
	initVecOnce  sync.Once
	vecIdentRule = regexp.MustCompile(`^vec_[0-9a-f]{16}$`)
)

func initSQLiteVec() {
	initVecOnce.Do(func() {
		sqlite_vec.Auto()
	})
}

func vecTableName(modelKey string) (string, error) {
	if len(modelKey) < 16 {
		return "", errors.New("无效的向量模型标识")
	}
	name := "vec_" + modelKey[:16]
	if !vecIdentRule.MatchString(name) {
		return "", errors.New("无效的向量表名称")
	}
	return name, nil
}

func (a *App) vecVersion() (string, error) {
	var v string
	if err := a.db.QueryRow("SELECT vec_version()").Scan(&v); err != nil {
		return "", err
	}
	return v, nil
}

func (a *App) ensureVecTable(modelKey string, dim int) (string, error) {
	if dim <= 0 || dim > 16384 {
		return "", errors.New("向量维度异常")
	}
	var tbl string
	var existingDim int
	err := a.db.QueryRow("SELECT tbl, dim FROM vec_models WHERE model=?", modelKey).Scan(&tbl, &existingDim)
	if err == nil {
		if existingDim != dim {
			return "", errors.New("模型维度已变化，请更换模型标识后重新索引")
		}
		if !vecIdentRule.MatchString(tbl) {
			return "", errors.New("无效的向量表名称")
		}
		return tbl, nil
	}
	if err != sql.ErrNoRows {
		return "", err
	}

	tbl, err = vecTableName(modelKey)
	if err != nil {
		return "", err
	}
	createSQL := fmt.Sprintf(
		"CREATE VIRTUAL TABLE IF NOT EXISTS %s USING vec0(block_id INTEGER PRIMARY KEY, doc_id INTEGER, embedding FLOAT[%d] distance_metric=cosine)",
		tbl, dim,
	)
	if _, err := a.db.Exec(createSQL); err != nil {
		return "", err
	}
	if _, err := a.db.Exec("INSERT OR REPLACE INTO vec_models(model, tbl, dim) VALUES(?,?,?)", modelKey, tbl, dim); err != nil {
		return "", err
	}
	return tbl, nil
}

// syncVecBackfill 确保当前模型的 vec0 虚表已建好；若存在旧版 vectors BLOB 数据则自动回填。
func (a *App) syncVecBackfill(modelKey string) (string, int, error) {
	var tbl string
	var dim int
	err := a.db.QueryRow("SELECT tbl, dim FROM vec_models WHERE model=?", modelKey).Scan(&tbl, &dim)
	if err == nil {
		if !vecIdentRule.MatchString(tbl) {
			return "", 0, errors.New("无效的向量表名称")
		}
		return tbl, dim, nil
	}
	if err != sql.ErrNoRows {
		return "", 0, err
	}

	rows, err := a.db.Query(`
		SELECT b.id, b.doc, v.vec
		FROM vectors v
		JOIN blocks b ON v.block = b.id
		JOIN docs d ON d.id = b.doc AND d.ver = b.ver
		WHERE v.model = ?`, modelKey)
	if err != nil {
		return "", 0, err
	}
	defer rows.Close()

	type rowItem struct {
		blockID int
		docID   int
		blob    []byte
	}
	var items []rowItem
	for rows.Next() {
		var it rowItem
		if err := rows.Scan(&it.blockID, &it.docID, &it.blob); err != nil {
			return "", 0, err
		}
		if len(it.blob) == 0 || len(it.blob)%4 != 0 {
			continue
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return "", 0, err
	}
	if len(items) == 0 {
		return "", 0, sql.ErrNoRows
	}

	dim = len(items[0].blob) / 4
	tbl, err = a.ensureVecTable(modelKey, dim)
	if err != nil {
		return "", 0, err
	}
	tx, err := a.db.Begin()
	if err != nil {
		return "", 0, err
	}
	defer tx.Rollback()

	delSQL := fmt.Sprintf("DELETE FROM %s WHERE block_id=?", tbl)
	insSQL := fmt.Sprintf("INSERT INTO %s(block_id, doc_id, embedding) VALUES(?,?,?)", tbl)
	for _, it := range items {
		if len(it.blob) != dim*4 {
			continue
		}
		if _, err := tx.Exec(delSQL, it.blockID); err != nil {
			return "", 0, err
		}
		if _, err := tx.Exec(insSQL, it.blockID, it.docID, it.blob); err != nil {
			return "", 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", 0, err
	}
	return tbl, dim, nil
}

func (a *App) upsertVecBatch(tx *sql.Tx, tbl, modelKey string, batch []Block, vecs [][]float32) error {
	if !vecIdentRule.MatchString(tbl) {
		return errors.New("无效的向量表名称")
	}
	delSQL := fmt.Sprintf("DELETE FROM %s WHERE block_id=?", tbl)
	insSQL := fmt.Sprintf("INSERT INTO %s(block_id, doc_id, embedding) VALUES(?,?,?)", tbl)
	for i, b := range batch {
		blob, err := sqlite_vec.SerializeFloat32(vecs[i])
		if err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT OR REPLACE INTO vectors(block,model,vec) VALUES(?,?,?)", b.ID, modelKey, blob); err != nil {
			return err
		}
		if _, err := tx.Exec(delSQL, b.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(insSQL, b.ID, b.Doc, blob); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) deleteDocVectorsForModel(docID int, modelKey string) error {
	var tbl string
	err := a.db.QueryRow("SELECT tbl FROM vec_models WHERE model=?", modelKey).Scan(&tbl)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if !vecIdentRule.MatchString(tbl) {
		return nil
	}
	_, err = a.db.Exec(fmt.Sprintf("DELETE FROM %s WHERE doc_id=?", tbl), docID)
	return err
}

func (a *App) deleteDocVectors(docID int) error {
	rows, err := a.db.Query("SELECT tbl FROM vec_models")
	if err != nil {
		return err
	}
	var tables []string
	for rows.Next() {
		var tbl string
		if err := rows.Scan(&tbl); err != nil {
			rows.Close()
			return err
		}
		if vecIdentRule.MatchString(tbl) {
			tables = append(tables, tbl)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, tbl := range tables {
		if _, err := a.db.Exec(fmt.Sprintf("DELETE FROM %s WHERE doc_id=?", tbl), docID); err != nil {
			return err
		}
	}
	return nil
}

func kbFilterSQL(kbIDs []int) (string, []any) {
	if len(kbIDs) == 0 {
		return "", nil
	}
	holders := make([]string, len(kbIDs))
	args := make([]any, len(kbIDs))
	for i, id := range kbIDs {
		holders[i] = "?"
		args[i] = id
	}
	return " AND EXISTS (SELECT 1 FROM kb_docs kd WHERE kd.doc_id = d.id AND kd.kb_id IN (" + strings.Join(holders, ",") + "))", args
}

func (a *App) searchVecKNN(ctx context.Context, modelKey string, scope int, queryVec []float32, limit int) ([]Hit, error) {
	return a.searchVecKNNInKBs(ctx, modelKey, nil, scope, queryVec, limit)
}

func (a *App) searchVecKNNInKBs(ctx context.Context, modelKey string, kbIDs []int, scope int, queryVec []float32, limit int) ([]Hit, error) {
	tbl, dim, err := a.syncVecBackfill(modelKey)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("所选范围尚未建立此模型的向量索引")
		}
		return nil, err
	}
	if dim != len(queryVec) {
		return nil, errors.New("模型维度已变化，请更换模型标识后重新索引")
	}
	qBlob, err := sqlite_vec.SerializeFloat32(queryVec)
	if err != nil {
		return nil, err
	}

	kbClause, kbArgs := kbFilterSQL(kbIDs)
	var query string
	var args []any
	if scope == 0 {
		k := limit
		if len(kbIDs) > 0 && k < 160 {
			k = 160
		}
		query = fmt.Sprintf(`
			SELECT %s, knn.distance
			FROM (
				SELECT block_id, distance
				FROM %s
				WHERE embedding MATCH ? AND k = ?
			) knn
			JOIN blocks b ON b.id = knn.block_id
			JOIN docs d ON d.id = b.doc AND d.ver = b.ver
			WHERE b.level=0 AND d.parse_status='ok' AND d.chunk_status='ok'%s
			ORDER BY knn.distance ASC, b.id ASC
			LIMIT ?`, columns, tbl, kbClause)
		args = append([]any{qBlob, k}, kbArgs...)
		args = append(args, limit)
	} else {
		query = fmt.Sprintf(`
			SELECT %s, knn.distance
			FROM (
				SELECT block_id, distance
				FROM %s
				WHERE doc_id = ? AND embedding MATCH ? AND k = ?
			) knn
			JOIN blocks b ON b.id = knn.block_id
			JOIN docs d ON d.id = b.doc AND d.ver = b.ver
			WHERE b.level=0 AND d.parse_status='ok' AND d.chunk_status='ok'%s
			ORDER BY knn.distance ASC, b.id ASC
			LIMIT ?`, columns, tbl, kbClause)
		args = append([]any{scope, qBlob, limit}, kbArgs...)
		args = append(args, limit)
	}

	rows, err := a.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Hit
	for rows.Next() {
		var h Hit
		var dist float64
		if err := readBlock(rows, &h.Block, &dist); err != nil {
			return nil, err
		}
		sim := 1.0 - dist
		if sim > 1 {
			sim = 1
		} else if sim < -1 {
			sim = -1
		}
		h.Similarity = sim
		out = append(out, h)
	}
	return out, rows.Err()
}
