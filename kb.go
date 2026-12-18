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
		defaultKBID, defaultKBName, "未分组文档默认归属此知识库", now, now,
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
	}
	for _, al := range alters {
		if !cols[al.col] {
			if _, err := a.db.Exec(al.sql); err != nil {
				return err
			}
		}
	}
	if _, err := a.db.Exec("UPDATE docs SET kb_id=? WHERE kb_id IS NULL OR kb_id<=0 OR NOT EXISTS (SELECT 1 FROM knowledge_bases k WHERE k.id=docs.kb_id)", defaultKBID); err != nil {
		return err
	}
	if _, err := a.db.Exec("CREATE INDEX IF NOT EXISTS docs_kb_idx ON docs(kb_id)"); err != nil {
		return err
	}
	if _, err := a.db.Exec(`
		CREATE TABLE IF NOT EXISTS mcp_shares(
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			kb_ids TEXT NOT NULL DEFAULT '[]',
			created TEXT NOT NULL
		)`); err != nil {
		return err
	}
	return nil
}

func (a *App) kbExists(id int) bool {
	var n int
	return a.db.QueryRow("SELECT count(*) FROM knowledge_bases WHERE id=?", id).Scan(&n) == nil && n == 1
}

func (a *App) ListKBs() ([]KnowledgeBase, error) {
	rows, err := a.db.Query(`
		SELECT kb.id, kb.name, kb.description, kb.created, kb.updated,
			COUNT(DISTINCT d.id) AS doc_count,
			COUNT(DISTINCT CASE WHEN d.parse_status='ok' AND d.chunk_status='ok' THEN d.id END) AS ready_count,
			COUNT(b.id) AS block_count
		FROM knowledge_bases kb
		LEFT JOIN docs d ON d.kb_id = kb.id
		LEFT JOIN blocks b ON b.doc = d.id AND b.ver = d.ver AND d.parse_status='ok' AND d.chunk_status='ok'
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
	if _, err := tx.Exec("UPDATE docs SET kb_id=? WHERE kb_id=?", defaultKBID, id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM knowledge_bases WHERE id=?", id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	a.removeKBFromBridge(id)
	return nil
}

// MoveDoc 将单份文档归属到指定知识库（一对多）。
func (a *App) MoveDoc(docID, kbID int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.kbExists(kbID) {
		return errors.New("目标知识库不存在")
	}
	res, err := a.db.Exec("UPDATE docs SET kb_id=? WHERE id=?", kbID, docID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("文档不存在")
	}
	return nil
}

// SetKBDocs 批量管理某个知识库下的文档（一对多：选中的归入此库，取消选中的移回默认知识库）。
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

	if kbID != defaultKBID {
		if _, err := tx.Exec("UPDATE docs SET kb_id=? WHERE kb_id=?", defaultKBID, kbID); err != nil {
			return err
		}
	}
	seen := map[int]bool{}
	for _, docID := range docIDs {
		if docID <= 0 || seen[docID] {
			continue
		}
		seen[docID] = true
		if _, err := tx.Exec("UPDATE docs SET kb_id=? WHERE id=?", kbID, docID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (a *App) ImportToKB(kbID int) (Report, error) {
	if kbID <= 0 || !a.kbExists(kbID) {
		kbID = defaultKBID
	}
	paths, e := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "添加本地资料",
		Filters: []runtime.FileFilter{{DisplayName: "文档", Pattern: "*.txt;*.md;*.markdown;*.pdf"}},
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
		_, _ = a.db.Exec(
			`INSERT INTO docs(path, name, hash, ver, updated, note, kb_id, parse_status, chunk_status, embed_status, last_error)
			 VALUES(?, ?, '', 0, ?, '', ?, ?, ?, ?, ?)`,
			path, name, now, kbID, parseSt, chunkSt, statusPending, errMsg,
		)
		return
	}
	if err == nil {
		_, _ = a.db.Exec(
			`UPDATE docs SET updated=?, parse_status=?, chunk_status=?, last_error=? WHERE id=?`,
			now, parseSt, chunkSt, errMsg, id,
		)
	}
}
