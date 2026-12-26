package main

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE settings(k INTEGER PRIMARY KEY, body TEXT); INSERT INTO settings VALUES(1,'{"Guild":"123456789012345678","Language":"BG"}');CREATE TABLE owned(g TEXT,kind TEXT,owner TEXT,channel TEXT UNIQUE,parent TEXT,PRIMARY KEY(g,kind,owner));INSERT INTO owned VALUES('123456789012345678','ticket','1','2','3');`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	a, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	s := Session{Config: a.cfg, db: a.db}
	var journal string
	a.db.QueryRow("PRAGMA journal_mode").Scan(&journal)
	if x, e := s.lookup("ticket", 1); e != nil || x != 2 || a.cfg.Language != "BG" || journal != "wal" {
		t.Fatal("upgrade lost state", x, e, journal)
	}
	if err = migrate(a.db); err != nil {
		t.Fatal(err)
	}
	a.db.Exec("PRAGMA user_version=999")
	if migrate(a.db) == nil {
		t.Fatal("downgrade permitted")
	}
}
