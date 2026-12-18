package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	_ "github.com/mattn/go-sqlite3"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	db     *sql.DB
	ctx    context.Context
	mu     sync.Mutex
	bridge bridgeState
}

func (a *App) start(ctx context.Context) { a.ctx = ctx }

type Document struct {
	ID, Version, Count, Ready int
	Name, Kind, Date, Note    string
}
type Block struct {
	ID, Doc, Version, Seq, Page, Line int
	Title, Section, Body              string
}
type Report struct{ Names, Errors []string }

func openDB(root string) (*App, error) {
	initSQLiteVec()
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	db, e := sql.Open("sqlite3", filepath.Join(root, "library.sqlite")+"?_journal_mode=WAL&_foreign_keys=on&_busy_timeout=3000")
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`
 CREATE TABLE IF NOT EXISTS docs(id INTEGER PRIMARY KEY AUTOINCREMENT,path TEXT UNIQUE,name TEXT,hash TEXT,ver INTEGER,updated TEXT,note TEXT);
 CREATE TABLE IF NOT EXISTS blocks(id INTEGER PRIMARY KEY AUTOINCREMENT,doc INTEGER REFERENCES docs ON DELETE CASCADE,ver INTEGER,seq INTEGER,page INTEGER,line INTEGER,heading TEXT,body TEXT);
 CREATE INDEX IF NOT EXISTS docblocks ON blocks(doc,ver,seq);
 CREATE VIRTUAL TABLE IF NOT EXISTS words USING fts5(title,body);
 CREATE TABLE IF NOT EXISTS vectors(block INTEGER REFERENCES blocks ON DELETE CASCADE,model TEXT,vec BLOB,PRIMARY KEY(block,model));
 CREATE TABLE IF NOT EXISTS vec_models(model TEXT PRIMARY KEY,tbl TEXT NOT NULL,dim INTEGER NOT NULL);
 CREATE TRIGGER IF NOT EXISTS cleanup AFTER DELETE ON blocks BEGIN DELETE FROM words WHERE rowid=old.id; END;`)
	if e != nil {
		db.Close()
		return nil, e
	}
	return &App{db: db}, nil
}
func (a *App) List(cfg Config) ([]Document, error) {
	rows, e := a.db.Query(`SELECT d.id,d.ver,d.name,d.updated,d.note,count(b.id),count(v.block) FROM docs d JOIN blocks b ON d.id=b.doc AND d.ver=b.ver LEFT JOIN vectors v ON v.block=b.id AND v.model=? GROUP BY d.id ORDER BY d.updated DESC,d.id DESC`, cfg.key())
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Document{}
	for rows.Next() {
		var d Document
		if e = rows.Scan(&d.ID, &d.Version, &d.Name, &d.Date, &d.Note, &d.Count, &d.Ready); e != nil {
			return nil, e
		}
		d.Kind = strings.ToUpper(strings.TrimPrefix(filepath.Ext(d.Name), "."))
		out = append(out, d)
	}
	return out, rows.Err()
}
func (a *App) Import() (Report, error) {
	paths, e := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "添加本地资料", Filters: []runtime.FileFilter{{DisplayName: "文档", Pattern: "*.txt;*.md;*.markdown;*.pdf"}}})
	if e != nil {
		return Report{}, e
	}
	var r Report
	for _, p := range paths {
		name := filepath.Base(p)
		err := a.importFile(p)
		if err != nil {
			r.Errors = append(r.Errors, name+" · "+err.Error())
		} else {
			r.Names = append(r.Names, name)
		}
	}
	return r, nil
}
func (a *App) importFile(p string) error {
	info, e := os.Stat(p)
	if e != nil || !info.Mode().IsRegular() {
		return errors.New("无法读取源文件")
	}
	if info.Size() > 32<<20 {
		return errors.New("首版仅支持 32 MiB 以内的文件")
	}
	data, e := os.ReadFile(p)
	if e != nil {
		return e
	}
	return a.store(p, data)
}
func (a *App) Refresh(id int) error {
	var path string
	if e := a.db.QueryRow("SELECT path FROM docs WHERE id=?", id).Scan(&path); e != nil {
		return e
	}
	if strings.HasPrefix(path, "sample:") {
		return errors.New("示例资料无需更新")
	}
	return a.importFile(path)
}
func (a *App) Delete(id int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.deleteDocVectors(id); err != nil {
		return err
	}
	_, e := a.db.Exec("DELETE FROM docs WHERE id=?", id)
	return e
}
func (a *App) Examples() error {
	for _, d := range samples {
		if e := a.store("sample:/"+d[0], []byte(d[1])); e != nil {
			return e
		}
	}
	return nil
}
func (a *App) store(path string, data []byte) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	name := filepath.Base(path)
	var id, ver int
	var old string
	err := a.db.QueryRow("SELECT id,ver,hash FROM docs WHERE path=?", path).Scan(&id, &ver, &old)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if old == hash {
		return nil
	}
	chunks, note, err := parse(name, data)
	if err != nil {
		return err
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ver++
	now := time.Now().Format("2006-01-02 15:04:05")
	if id == 0 {
		res, e := tx.Exec("INSERT INTO docs(path,name,hash,ver,updated,note) VALUES(?,?,?,?,?,?)", path, name, hash, ver, now, note)
		if e != nil {
			return e
		}
		n, e := res.LastInsertId()
		if e != nil {
			return e
		}
		id = int(n)
	} else if _, err = tx.Exec("UPDATE docs SET hash=?,ver=?,updated=?,note=? WHERE id=?", hash, ver, now, note, id); err != nil {
		return err
	}
	for i, c := range chunks {
		res, e := tx.Exec("INSERT INTO blocks(doc,ver,seq,page,line,heading,body) VALUES(?,?,?,?,?,?,?)", id, ver, i+1, c.Page, c.Line, c.Section, c.Body)
		if e != nil {
			return e
		}
		n, e := res.LastInsertId()
		if e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO words(rowid,title,body) VALUES(?,?,?)", n, tokens(name+" "+c.Section), tokens(c.Body)); e != nil {
			return e
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if ver > 1 {
		if err := a.deleteDocVectors(id); err != nil {
			return err
		}
	}
	return nil
}

var wordRE = regexp.MustCompile("[一-鿿]+|[a-zA-Z0-9_]+")

func tokens(text string) string {
	var out []string
	for _, w := range wordRE.FindAllString(strings.ToLower(text), -1) {
		r := []rune(w)
		if unicode.Is(unicode.Han, r[0]) {
			if len(r) == 1 {
				out = append(out, w)
			}
			for i := 1; i < len(r); i++ {
				out = append(out, string(r[i-1:i+1]))
			}
		} else {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}
func parse(name string, data []byte) ([]Block, string, error) {
	ext := strings.ToLower(filepath.Ext(name))
	text := string(data)
	if ext == ".pdf" {
		exe, err := exec.LookPath("pdftotext")
		if err != nil {
			exe = "/opt/homebrew/bin/pdftotext"
			if _, err = os.Stat(exe); err != nil {
				return nil, "", errors.New("缺少 pdftotext，请安装 Poppler")
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, "-layout", "-enc", "UTF-8", "-", "-")
		cmd.Stdin = strings.NewReader(text)
		buf, e := cmd.Output()
		if e != nil {
			return nil, "", errors.New("PDF 解析失败，请确认未加密且文件完整")
		}
		text = strings.TrimSuffix(string(buf), "\f")
	} else if ext != ".txt" && ext != ".md" && ext != ".markdown" {
		return nil, "", errors.New("不支持此格式")
	}
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return nil, "", errors.New("请转换成 UTF-8 文本")
	}
	if len(text) > 8<<20 {
		return nil, "", errors.New("正文超过 8 MiB，请分卷导入")
	}
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	pages := []string{text}
	if ext == ".pdf" {
		pages = strings.Split(text, "\f")
	}
	var out []Block
	empty := 0
	for p, page := range pages {
		if strings.TrimSpace(page) == "" {
			empty++
			continue
		}
		section, body := "", ""
		start := 1
		flush := func() {
			rest := []rune(strings.TrimSpace(body))
			line := start
			for len(rest) > 0 {
				n := min(len(rest), 540)
				b := Block{Body: string(rest[:n]), Section: section, Line: line}
				if ext == ".pdf" {
					b.Page = p + 1
				}
				out = append(out, b)
				if n == len(rest) {
					break
				}
				line += strings.Count(string(rest[:n-60]), "\n")
				rest = rest[n-60:]
			}
			body = ""
		}
		fence := false
		for i, l := range strings.Split(page, "\n") {
			trimmed := strings.TrimSpace(l)
			if strings.HasPrefix(trimmed, "```") {
				fence = !fence
			}
			if !fence && strings.HasPrefix(trimmed, "#") && strings.HasPrefix(strings.TrimLeft(trimmed, "#"), " ") {
				flush()
				section = strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			}
			if !fence && trimmed == "" {
				flush()
				continue
			}
			if body == "" {
				start = i + 1
			}
			body += l + "\n"
			if len(body) > 16384 {
				flush()
			}
		}
		flush()
	}
	if len(out) == 0 {
		return nil, "", errors.New("未检测到文字，扫描件需要 OCR")
	}
	if len(out) > 12000 {
		return nil, "", errors.New("段落超过 12000，请拆分文件")
	}
	note := ""
	if empty > 0 {
		note = fmt.Sprintf("%d 页无文本，可能需要 OCR", empty)
	}
	return out, note, nil
}

const columns = "b.id,b.doc,b.ver,b.seq,b.page,b.line,d.name,b.heading,b.body"

type scanner interface{ Scan(...any) error }

func readBlock(s scanner, b *Block, rest ...any) error {
	return s.Scan(append([]any{&b.ID, &b.Doc, &b.Version, &b.Seq, &b.Page, &b.Line, &b.Title, &b.Section, &b.Body}, rest...)...)
}
func (a *App) Read(id, version int) ([]Block, error) {
	rows, e := a.db.Query("SELECT "+columns+" FROM blocks b JOIN docs d ON d.id=b.doc WHERE doc=? AND b.ver=CASE WHEN ?=0 THEN d.ver ELSE ? END ORDER BY seq", id, version, version)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var blocks []Block
	for rows.Next() {
		var b Block
		if e = readBlock(rows, &b); e != nil {
			return nil, e
		}
		blocks = append(blocks, b)
	}
	return blocks, rows.Err()
}
