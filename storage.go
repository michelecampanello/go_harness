package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Store struct {
	*sql.DB
	project string
}

func dataDir() (string, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "go-harness"), nil
}

func openStore(dir, project string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "sessions.db")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	f.Close()
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS sessions (
 id INTEGER PRIMARY KEY AUTOINCREMENT, project TEXT NOT NULL,
 title TEXT NOT NULL, state BLOB NOT NULL, updated INTEGER NOT NULL,
 revision INTEGER NOT NULL DEFAULT 1)`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db, project}, nil
}

// A single SQL statement commits a whole turn, including any tool calls.
func (db *Store) save(s *Session) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	if s.ID == 0 {
		res, err := db.Exec("INSERT INTO sessions(project,title,state,updated) VALUES(?,?,?,?)", db.project, s.Title, data, now)
		if err != nil {
			return err
		}
		s.ID, err = res.LastInsertId()
		s.Revision = 1
		return err
	}
	res, err := db.Exec("UPDATE sessions SET title=?,state=?,updated=?,revision=revision+1 WHERE id=? AND project=? AND revision=?", s.Title, data, now, s.ID, db.project, s.Revision)
	if err = checkChange(res, err); err == nil {
		s.Revision++
	}
	return err
}
func checkChange(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("sessione eliminata o modificata altrove, usa /sessions e /resume")
	}
	return nil
}
func (db *Store) load(id int64) (Session, error) {
	var s Session
	var data []byte
	err := db.QueryRow("SELECT title,state,revision FROM sessions WHERE id=? AND project=?", id, db.project).Scan(&s.Title, &data, &s.Revision)
	if err == sql.ErrNoRows {
		return s, fmt.Errorf("sessione %d assente in questo progetto", id)
	}
	if err != nil {
		return s, err
	}
	s.ID = id
	err = json.Unmarshal(data, &s)
	return s, err
}
func (db *Store) remove(s Session) error {
	return checkChange(db.Exec("DELETE FROM sessions WHERE project=? AND id=? AND revision=?", db.project, s.ID, s.Revision))
}
func (db *Store) list(active int64) error {
	rows, err := db.Query("SELECT id,title,updated FROM sessions WHERE project=? ORDER BY updated DESC,id DESC", db.project)
	if err != nil {
		return err
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var id, ms int64
		var title string
		if err := rows.Scan(&id, &title, &ms); err != nil {
			return err
		}
		found = true
		mark := " "
		if id == active {
			mark = "*"
		}
		fmt.Printf(" %s %4d   %s   %s\n", mark, id, time.UnixMilli(ms).Format("02/01/2006 15:04"), title)
	}
	if !found {
		fmt.Println("  Nessuna conversazione salvata per questo progetto.")
	}
	return rows.Err()
}
func titleFor(p string) string {
	r := []rune(strings.Join(strings.Fields(p), " "))
	if len(r) > 60 {
		return string(r[:59]) + "…"
	}
	return string(r)
}
