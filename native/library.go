package main

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

type document struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content"`
	Version string `json:"version"`
}
type entry struct {
	document
	Rev         int64
	Changed     int64
	Dirty, Held bool
}

type library struct{ *sql.DB }

func openLibrary(dir string) (*library, error) {
	if dir == "" {
		return nil, errors.New("没有可用的本地目录")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "notebook.db")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	f.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`PRAGMA busy_timeout=5000; PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL;
 CREATE TABLE IF NOT EXISTS notes (
 id TEXT PRIMARY KEY,title TEXT NOT NULL,content TEXT NOT NULL,version TEXT NOT NULL DEFAULT '',
 rev INTEGER NOT NULL DEFAULT 1,changed INTEGER NOT NULL,dirty INTEGER NOT NULL DEFAULT 1,
 held INTEGER NOT NULL DEFAULT 0,sent BLOB);
 CREATE INDEX IF NOT EXISTS recent ON notes(changed DESC);
 CREATE TABLE IF NOT EXISTS binding(singleton INTEGER PRIMARY KEY CHECK(singleton=1), account TEXT NOT NULL, enabled INTEGER NOT NULL DEFAULT 0);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &library{db}, nil
}

// A revision guards against replacing a newer pull while the editor still
// displays an older document. The edit and its pending flag commit together.
func (l *library) save(n *entry) error {
	now := time.Now().UnixNano()
	if n.ID != "" {
		res, err := l.Exec(`UPDATE notes SET title=?, content=?, changed=?, dirty=1, rev=rev+1 WHERE id=? AND rev=?`, n.Title, n.Content, now, n.ID, n.Rev)
		if err != nil {
			return err
		}
		count, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if count == 1 {
			n.Rev++
			n.Changed = now
			n.Dirty = true
			return nil
		}
	}
	id := uuid.NewString()
	held := n.ID != "" || n.Held
	_, err := l.Exec(`INSERT INTO notes(id,title,content,changed,held) VALUES(?,?,?,?,?)`, id, n.Title, n.Content, now, held)
	if err != nil {
		return err
	}
	n.ID = id
	n.Rev = 1
	n.Changed = now
	n.Version = ""
	n.Held = held
	n.Dirty = true
	return nil
}
func (l *library) get(id string) (entry, error) {
	var n entry
	err := l.QueryRow(`SELECT id,title,content,version,rev,changed,dirty,held FROM notes WHERE id=?`, id).Scan(&n.ID, &n.Title, &n.Content, &n.Version, &n.Rev, &n.Changed, &n.Dirty, &n.Held)
	return n, err
}
func (l *library) list(search string, limit int) ([]entry, error) {
	rows, err := l.Query(`SELECT id,title,substr(content,1,88),changed,dirty,held FROM notes
 WHERE ?='' OR instr(lower(title),lower(?)) OR instr(lower(content),lower(?)) ORDER BY changed DESC LIMIT ?`, search, search, search, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []entry
	for rows.Next() {
		var n entry
		if err := rows.Scan(&n.ID, &n.Title, &n.Content, &n.Changed, &n.Dirty, &n.Held); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Binding is permanent, but resuming uploads is an independent opt-in.
func (l *library) setResume(enable bool) error {
	_, err := l.Exec(`UPDATE binding SET enabled=?`, enable)
	return err
}
func (l *library) resume() bool {
	var enabled bool
	return l.QueryRow(`SELECT enabled FROM binding`).Scan(&enabled) == nil && enabled
}
