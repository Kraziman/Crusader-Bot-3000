package main

import (
	"database/sql"
	"fmt"
)

func migrate(db *sql.DB) error {
	if _, err := db.Exec("PRAGMA busy_timeout=3000; PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;"); err != nil {
		return err
	}
	steps := []string{
		"CREATE TABLE IF NOT EXISTS settings(k INTEGER PRIMARY KEY, body TEXT); CREATE TABLE IF NOT EXISTS owned(g TEXT,kind TEXT,owner TEXT,channel TEXT UNIQUE,parent TEXT,PRIMARY KEY(g,kind,owner));",
		schema,
		"CREATE INDEX IF NOT EXISTS due_items ON deliveries(g,status,due); CREATE INDEX IF NOT EXISTS recent_cases ON cases(g,created); CREATE INDEX IF NOT EXISTS recent_activity ON activity(g,day);",
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version < 0 || version > len(steps) {
		return fmt.Errorf("unknown database version %d", version)
	}
	for i := version; i < len(steps); i++ {
		if _, err = tx.Exec(steps[i]); err != nil {
			return err
		}
		if _, err = tx.Exec(fmt.Sprintf("PRAGMA user_version=%d", i+1)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
