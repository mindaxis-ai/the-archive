package main

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	defaultKBID   = 1
	defaultKBName = "默认知识库"
)

const (
	statusPending = "pending"
	statusRunning = "running"
	statusOK      = "ok"
	statusFailed  = "failed"
)

type KnowledgeBase struct {
	ID          int    `json:"ID"`
	Name        string `json:"Name"`
	Description string `json:"Description"`
	Created     string `json:"Created"`
	Updated     string `json:"Updated"`
	DocCount    int    `json:"DocCount"`
	ReadyCount  int    `json:"ReadyCount"`
	BlockCount  int    `json:"BlockCount"`
}

func (a *App) migrateKBAndStatus() error {
	now := time.Now().Format("2006-01-02 15:04:05")
	if _, err := a.db.Exec(`
		CREATE TABLE IF NOT EXISTS knowledge_bases(
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			description TEXT NOT NULL DEFAULT '',
			created TEXT NOT NULL,
			updated TEXT NOT NULL
		)`); err != nil {
		return err
	}
	if _, err := a.db.Exec(
		`INSERT OR IGNORE INTO knowledge_bases(id, name, description, created, updated) VALUES(?, ?, ?, ?, ?)`,
		defaultKBID, defaultKBName, "导入文档默认关联此知识库，可随时关联到多个知识库", now, now,
	); err != nil {
		return err
	}

	cols := map[string]bool{}
	rows, err := a.db.Query("PRAGMA table_info(docs)")
	if err != nil {
		return err
	}
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		cols[name] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	alters := []struct {
		col string
		sql string
	}{
		{"kb_id", fmt.Sprintf("ALTER TABLE docs ADD COLUMN kb_id INTEGER NOT NULL DEFAULT %d", defaultKBID)},
		{"parse_status", "ALTER TABLE docs ADD COLUMN parse_status TEXT NOT NULL DEFAULT 'ok'"},
		{"chunk_status", "ALTER TABLE docs ADD COLUMN chunk_status TEXT NOT NULL DEFAULT 'ok'"},
		{"embed_status", "ALTER TABLE docs ADD COLUMN embed_status TEXT NOT NULL DEFAULT 'pending'"},
		{"last_error", "ALTER TABLE docs ADD COLUMN last_error TEXT NOT NULL DEFAULT ''"},
		{"parse_engine", fmt.Sprintf("ALTER TABLE docs ADD COLUMN parse_engine TEXT NOT NULL DEFAULT '%s'", engineDefault)},
	}
	for _, al := range alters {
		if !cols[al.col] {
			if _, err := a.db.Exec(al.sql); err != nil {
				return err
			}
		}
	}

	bcols := map[string]bool{}
	brows, err := a.db.Query("PRAGMA table_info(blocks)")
	if err != nil {
		return err
	}
	for brows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if err := brows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			brows.Close()
			return err
		}
		bcols[name] = true
	}
	brows.Close()
	if err := brows.Err(); err != nil {
		return err
	}
	for _, al := range []struct{ col, sql string }{
		{"parent_id", "ALTER TABLE blocks ADD COLUMN parent_id INTEGER NOT NULL DEFAULT 0"},
		{"level", "ALTER TABLE blocks ADD COLUMN level INTEGER NOT NULL DEFAULT 0"},
	} {
		if !bcols[al.col] {
			if _, err := a.db.Exec(al.sql); err != nil {
				return err
			}
		}
	}
	if _, err := a.db.Exec(`
		CREATE TABLE IF NOT EXISTS settings(
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS kb_docs(
			kb_id INTEGER NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,
			doc_id INTEGER NOT NULL REFERENCES docs(id) ON DELETE CASCADE,
			PRIMARY KEY(kb_id, doc_id)
		);
		CREATE INDEX IF NOT EXISTS kb_docs_doc_idx ON kb_docs(doc_id);
		CREATE TABLE IF NOT EXISTS mcp_shares(
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			kb_ids TEXT NOT NULL DEFAULT '[]',
			created TEXT NOT NULL
		);
	`); err != nil {
		return err
	}
	// 将旧版 docs.kb_id 关系平滑回填到 kb_docs
	if _, err := a.db.Exec(`
		INSERT OR IGNORE INTO kb_docs(kb_id, doc_id)
		SELECT CASE WHEN d.kb_id > 0 AND EXISTS(SELECT 1 FROM knowledge_bases k WHERE k.id=d.kb_id) THEN d.kb_id ELSE ? END, d.id
		FROM docs d
		WHERE NOT EXISTS (SELECT 1 FROM kb_docs kd WHERE kd.doc_id = d.id)
	`, defaultKBID); err != nil {
		return err
	}
	return nil
}

func (a *App) kbExists(id int) bool {
	var n int
	return a.db.QueryRow("SELECT count(*) FROM knowledge_bases WHERE id=?", id).Scan(&n) == nil && n == 1
}

func (a *App) docKBsMap() (map[int][]int, map[int][]string, error) {
	rows, err := a.db.Query(`
		SELECT kd.doc_id, kb.id, kb.name
		FROM kb_docs kd
		JOIN knowledge_bases kb ON kb.id = kd.kb_id
		ORDER BY CASE WHEN kb.id=1 THEN 0 ELSE 1 END, kb.id ASC`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	idMap := map[int][]int{}
	nameMap := map[int][]string{}
	for rows.Next() {
		var docID, kbID int
		var name string
		if err := rows.Scan(&docID, &kbID, &name); err != nil {
			return nil, nil, err
		}
		idMap[docID] = append(idMap[docID], kbID)
		nameMap[docID] = append(nameMap[docID], name)
	}
	return idMap, nameMap, rows.Err()
}

func (a *App) ListKBs() ([]KnowledgeBase, error) {
	rows, err := a.db.Query(`
		SELECT kb.id, kb.name, kb.description, kb.created, kb.updated,
			COUNT(DISTINCT d.id) AS doc_count,
			COUNT(DISTINCT CASE WHEN d.parse_status='ok' AND d.chunk_status='ok' THEN d.id END) AS ready_count,
			COUNT(b.id) AS block_count
		FROM knowledge_bases kb
		LEFT JOIN kb_docs kd ON kd.kb_id = kb.id
		LEFT JOIN docs d ON d.id = kd.doc_id
		LEFT JOIN blocks b ON b.doc = d.id AND b.ver = d.ver AND b.level = 0 AND d.parse_status='ok' AND d.chunk_status='ok'
		GROUP BY kb.id
		ORDER BY CASE WHEN kb.id=1 THEN 0 ELSE 1 END, kb.id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []KnowledgeBase{}
	for rows.Next() {
		var kb KnowledgeBase
		if err := rows.Scan(&kb.ID, &kb.Name, &kb.Description, &kb.Created, &kb.Updated, &kb.DocCount, &kb.ReadyCount, &kb.BlockCount); err != nil {
			return nil, err
		}
		out = append(out, kb)
	}
	return out, rows.Err()
}

func (a *App) CreateKB(name, description string) (KnowledgeBase, error) {
	name = strings.TrimSpace(name)
	description = strings.TrimSpace(description)
	if name == "" || len([]rune(name)) > 60 {
		return KnowledgeBase{}, errors.New("知识库名称需为 1–60 个字符")
	}
	if len([]rune(description)) > 200 {
		return KnowledgeBase{}, errors.New("知识库简介不能超过 200 个字符")
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	res, err := a.db.Exec("INSERT INTO knowledge_bases(name, description, created, updated) VALUES(?,?,?,?)", name, description, now, now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return KnowledgeBase{}, errors.New("已存在同名知识库")
		}
		return KnowledgeBase{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return KnowledgeBase{}, err
	}
	return KnowledgeBase{ID: int(id), Name: name, Description: description, Created: now, Updated: now}, nil
}

func (a *App) UpdateKB(id int, name, description string) error {
	name = strings.TrimSpace(name)
	description = strings.TrimSpace(description)
	if name == "" || len([]rune(name)) > 60 {
		return errors.New("知识库名称需为 1–60 个字符")
	}
	if len([]rune(description)) > 200 {
		return errors.New("知识库简介不能超过 200 个字符")
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	res, err := a.db.Exec("UPDATE knowledge_bases SET name=?, description=?, updated=? WHERE id=?", name, description, now, id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return errors.New("已存在同名知识库")
		}
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("知识库不存在")
	}
	a.refreshBridgeKBNames()
	return nil
}

func (a *App) DeleteKB(id int) error {
	if id == defaultKBID {
		return errors.New("默认知识库不可删除")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.kbExists(id) {
		return errors.New("知识库不存在")
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM kb_docs WHERE kb_id=?", id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM knowledge_bases WHERE id=?", id); err != nil {
		return err
	}
	// 仅属于被删知识库的文档自动保留关联到默认知识库，避免变成孤儿
	if _, err := tx.Exec(`
		INSERT OR IGNORE INTO kb_docs(kb_id, doc_id)
		SELECT ?, d.id FROM docs d
		WHERE NOT EXISTS (SELECT 1 FROM kb_docs kd WHERE kd.doc_id = d.id)
	`, defaultKBID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	a.removeKBFromBridge(id)
	return nil
}

// SetDocKBs 设置某份文档关联的知识库列表（多对多，保留文档唯一一份向量）。
func (a *App) SetDocKBs(docID int, kbIDs []int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	var n int
	if err := a.db.QueryRow("SELECT count(*) FROM docs WHERE id=?", docID).Scan(&n); err != nil || n == 0 {
		return errors.New("文档不存在")
	}
	seen := map[int]bool{}
	valid := []int{}
	for _, kbID := range kbIDs {
		if kbID <= 0 || seen[kbID] {
			continue
		}
		if !a.kbExists(kbID) {
			return errors.New("目标知识库不存在")
		}
		seen[kbID] = true
		valid = append(valid, kbID)
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM kb_docs WHERE doc_id=?", docID); err != nil {
		return err
	}
	for _, kbID := range valid {
		if _, err := tx.Exec("INSERT OR IGNORE INTO kb_docs(kb_id, doc_id) VALUES(?,?)", kbID, docID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetKBDocs 批量设置某个知识库下关联的文档列表（不影响文档在其他知识库的关联，也不动向量）。
func (a *App) SetKBDocs(kbID int, docIDs []int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.kbExists(kbID) {
		return errors.New("知识库不存在")
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM kb_docs WHERE kb_id=?", kbID); err != nil {
		return err
	}
	seen := map[int]bool{}
	for _, docID := range docIDs {
		if docID <= 0 || seen[docID] {
			continue
		}
		seen[docID] = true
		if _, err := tx.Exec("INSERT OR IGNORE INTO kb_docs(kb_id, doc_id) VALUES(?,?)", kbID, docID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MoveDoc 保留兼容：将文档设为仅关联指定知识库。
func (a *App) MoveDoc(docID, kbID int) error {
	return a.SetDocKBs(docID, []int{kbID})
}

func (a *App) ImportToKB(kbID int) (Report, error) {
	if kbID <= 0 || !a.kbExists(kbID) {
		kbID = defaultKBID
	}
	paths, e := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "添加本地资料",
		Filters: []runtime.FileFilter{{DisplayName: "文档与图片", Pattern: "*.txt;*.md;*.markdown;*.pdf;*.png;*.jpg;*.jpeg;*.webp"}},
	})
	if e != nil {
		return Report{}, e
	}
	var r Report
	for _, p := range paths {
		name := filepath.Base(p)
		err := a.importFileToKB(kbID, p)
		if err != nil {
			r.Errors = append(r.Errors, name+" · "+err.Error())
		} else {
			r.Names = append(r.Names, name)
		}
	}
	return r, nil
}

func (a *App) ExamplesToKB(kbID int) error {
	if kbID <= 0 || !a.kbExists(kbID) {
		kbID = defaultKBID
	}
	for _, d := range samples {
		if e := a.storeInKB(kbID, "sample:/"+d[0], []byte(d[1])); e != nil {
			return e
		}
	}
	return nil
}

func (a *App) recordDocFailure(kbID int, path, parseSt, chunkSt, errMsg string) {
	now := time.Now().Format("2006-01-02 15:04:05")
	name := filepath.Base(path)
	var id int
	err := a.db.QueryRow("SELECT id FROM docs WHERE path=?", path).Scan(&id)
	if err == sql.ErrNoRows {
		res, e := a.db.Exec(
			`INSERT INTO docs(path, name, hash, ver, updated, note, kb_id, parse_status, chunk_status, embed_status, last_error)
			 VALUES(?, ?, '', 0, ?, '', ?, ?, ?, ?, ?)`,
			path, name, now, kbID, parseSt, chunkSt, statusPending, errMsg,
		)
		if e == nil {
			if newID, e2 := res.LastInsertId(); e2 == nil {
				_, _ = a.db.Exec("INSERT OR IGNORE INTO kb_docs(kb_id, doc_id) VALUES(?,?)", kbID, newID)
			}
		}
		return
	}
	if err == nil {
		_, _ = a.db.Exec(
			`UPDATE docs SET updated=?, parse_status=?, chunk_status=?, last_error=? WHERE id=?`,
			now, parseSt, chunkSt, errMsg, id,
		)
		if kbID > 0 {
			_, _ = a.db.Exec("INSERT OR IGNORE INTO kb_docs(kb_id, doc_id) VALUES(?,?)", kbID, id)
		}
	}
}
