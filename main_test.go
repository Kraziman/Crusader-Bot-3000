package main

import (
	"io"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const guild = "123456789012345678"

func TestConfig(t *testing.T) {
	c := Config{Guild: guild, Language: "EN"}
	if !c.valid() {
		t.Fatal("valid guild rejected")
	}
	c.Entry = guild
	if c.valid() {
		t.Fatal("half pair")
	}
	c.Voice = guild
	if c.valid() {
		t.Fatal("duplicate id")
	}
	c.Voice = "123456789012345671"
	c.Entry = "123456789012345672"
	if !c.valid() {
		t.Fatal("valid pair")
	}
	c.Staff = "oops"
	c.Tickets = "123456789012345673"
	if c.valid() {
		t.Fatal("invalid role")
	}
}
func TestLocalConsole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	a, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://127.0.0.1:38764"
	request := func(key, site string) int {
		r := httptest.NewRequest("POST", origin+"/save", strings.NewReader(`{"Guild":"123456789012345678","Language":"BG","Token":"never-save"}`))
		r.Header.Set("X-Session", key)
		r.Header.Set("Origin", site)
		w := httptest.NewRecorder()
		a.handler(origin, "ok")(w, r)
		res := w.Result()
		body, _ := io.ReadAll(res.Body)
		if strings.Contains(string(body), "never-save") {
			t.Fatal("token echoed")
		}
		return res.StatusCode
	}
	if request("", origin) != 403 || request("ok", "https://example.com") != 403 || request("ok", origin) != 200 {
		t.Fatal("request checks")
	}
	var raw string
	if a.db.QueryRow("select body from settings").Scan(&raw) != nil || strings.Contains(raw, "never-save") {
		t.Fatal("unsafe save")
	}
	a.db.Close()
	b, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer b.db.Close()
	if b.cfg.Guild != guild || b.cfg.Language != "BG" || b.live != nil {
		t.Fatal("restore")
	}
}
func TestOwnership(t *testing.T) {
	a, err := openDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	s := Session{db: a.db, Config: Config{Guild: guild, Language: "BG"}}
	if s.remember("voice", 10, 20, "30") != nil || s.remember("voice", 10, 21, "30") == nil {
		t.Fatal("duplicate")
	}
	if c, err := s.lookup("voice", 10); err != nil || c != 20 {
		t.Fatal("lookup")
	}
	if _, err := s.lookup("ticket", 10); err == nil {
		t.Fatal("kind isolation")
	}
	s.Guild = "123456789012345679"
	if _, err := s.lookup("voice", 10); err == nil {
		t.Fatal("guild isolation")
	}
	if s.tr("A", "B") != "B" {
		t.Fatal("language")
	}
}
func TestGrace(t *testing.T) {
	now := time.Now()
	s := Session{empty: map[ID]time.Time{}}
	if s.expired(1, false, now) || s.expired(1, false, now.Add(59*time.Second)) || !s.expired(1, false, now.Add(time.Minute)) || s.expired(1, true, now.Add(80*time.Second)) || s.expired(1, false, now.Add(90*time.Second)) {
		t.Fatal("grace period")
	}
}
