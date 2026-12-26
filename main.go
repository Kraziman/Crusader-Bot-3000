package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/snowflake/v2"
	"io"
	"log/slog"
	_ "modernc.org/sqlite"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var page string

type Config struct{ Guild, Voice, Entry, Tickets, Staff, Language string }
type App struct {
	sync.Mutex
	db   *sql.DB
	cfg  Config
	live *Session
	done chan struct{}
}

func id(s string) snowflake.ID {
	v, err := snowflake.Parse(s)
	if err != nil {
		return 0
	}
	return v
}
func (c Config) valid() bool {
	if c.Language != "EN" && c.Language != "BG" || c.Guild == "" || (c.Entry == "") != (c.Voice == "") || c.Tickets != "" && c.Staff == "" {
		return false
	}
	seen := map[string]bool{}
	for _, v := range []string{c.Guild, c.Entry, c.Voice, c.Tickets, c.Staff} {
		if v == "" {
			continue
		}
		if len(v) < 16 || id(v) == 0 || id(v).String() != v || seen[v] {
			return false
		}
		seen[v] = true
	}
	return true
}
func openDB(path string) (*App, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(schema + "CREATE TABLE IF NOT EXISTS settings(k INTEGER PRIMARY KEY, body TEXT); CREATE TABLE IF NOT EXISTS owned(g TEXT,kind TEXT,owner TEXT,channel TEXT UNIQUE,parent TEXT,PRIMARY KEY(g,kind,owner));")
	if err != nil {
		return nil, err
	}
	a := &App{db: db, cfg: Config{Language: "EN"}, done: make(chan struct{})}
	var body string
	err = db.QueryRow("SELECT body FROM settings WHERE k=1").Scan(&body)
	if err == sql.ErrNoRows {
		return a, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(body), &a.cfg)
	}
	return a, err
}
func (a *App) stop() {
	if a.live != nil {
		a.live.cancel()
		a.live.c.Close(context.Background())
		a.live = nil
	}
}
func (a *App) start(token string) string {
	if token == "" {
		token = os.Getenv("DISCORD_TOKEN")
	}
	if !a.cfg.valid() || token == "" {
		return "Enter a bot token and save a valid server ID first."
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Session{Config: a.cfg, db: a.db, cancel: cancel, started: time.Now(), empty: map[snowflake.ID]time.Time{}}
	c, err := disgo.New(token, bot.WithGatewayConfigOpts(gateway.WithIntents(intents()...)), bot.WithCacheConfigOpts(cache.WithCaches(cache.FlagRoles, cache.FlagVoiceStates, cache.FlagGuilds, cache.FlagChannels)), bot.WithEventListenerFunc(s.join), bot.WithEventListenerFunc(s.message), bot.WithEventListenerFunc(s.modal), bot.WithEventListenerFunc(s.button), bot.WithEventListenerFunc(s.command), bot.WithEventListenerFunc(s.voice), bot.WithEventListenerFunc(s.deleted))
	if err != nil {
		cancel()
		return "Invalid bot token."
	}
	s.c = c
	timeout, end := context.WithTimeout(ctx, 20*time.Second)
	defer end()
	if err = c.OpenGateway(timeout); err != nil {
		cancel()
		c.Close(context.Background())
		return "Login failed. Check bot credentials and network."
	}
	a.live = s
	go s.feeds(ctx)
	go s.background(ctx)
	go s.clean(ctx)
	return "Gateway started. Run checks before publishing commands."
}
func (a *App) handler(origin, key string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-ancestors 'none'; form-action 'none'")
		if "http://"+r.Host != origin {
			http.Error(w, "Forbidden", 403)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, strings.ReplaceAll(page, "SESSION_KEY", key))
			return
		}
		if r.Method != "POST" || r.Header.Get("Origin") != origin || r.Header.Get("X-Session") != key {
			http.Error(w, "Forbidden", 403)
			return
		}
		a.Lock()
		defer a.Unlock()
		var in struct {
			Config
			Token string
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in) != nil {
			http.Error(w, "Invalid input", 400)
			return
		}
		msg := ""
		switch r.URL.Path {
		case "/save":
			if a.live != nil {
				msg = "Stop first."
			} else if !in.Config.valid() {
				msg = "Use unique Discord IDs. Voice requires both IDs. Tickets require staff."
			} else {
				b, _ := json.Marshal(in.Config)
				if _, err := a.db.Exec("INSERT OR REPLACE INTO settings VALUES(1,?)", string(b)); err != nil {
					msg = "Save failed."
				} else {
					a.cfg = in.Config
					msg = "Configuration saved locally."
				}
			}
		case "/start":
			if a.live == nil {
				msg = a.start(strings.TrimSpace(in.Token))
			}
		case "/check", "/publish":
			if a.live != nil {
				msg = a.live.check(r.URL.Path == "/publish")
			}
		case "/stop":
			a.stop()
			msg = "Bot stopped."
		case "/quit":
			a.stop()
			select {
			case <-a.done:
			default:
				close(a.done)
			}
			msg = "Application closed."
		case "/state":
		default:
			http.NotFound(w, r)
			return
		}
		status := "Offline"
		detail := "No gateway session"
		if a.live != nil {
			status = "Running"
			detail = time.Since(a.live.started).Round(time.Second).String() + " uptime"
			if _, ok := a.live.c.Caches.Guild(id(a.cfg.Guild)); !ok || a.live.c.Gateway.Status() != gateway.StatusReady {
				status = "Waiting for server"
			}
			if v := a.live.notice.Load(); v != nil {
				detail += " · " + v.(string)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"settings": a.cfg, "status": status, "detail": detail, "message": msg})
	}
}
func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	root, err := os.UserConfigDir()
	if err != nil {
		panic(err)
	}
	root = filepath.Join(root, "CrusaderBot3000")
	if err = os.MkdirAll(root, 0700); err != nil {
		panic(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:38764")
	if err != nil {
		fmt.Println("Port 38764 is already in use. If the bot is open, visit http://127.0.0.1:38764")
		return
	}
	a, err := openDB(filepath.Join(root, "desktop.db"))
	if err != nil {
		panic(err)
	}
	defer a.db.Close()
	url := "http://" + listener.Addr().String()
	server := http.Server{Handler: a.handler(url, rand.Text()), ReadTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second}
	go func() { <-a.done; server.Shutdown(context.Background()) }()
	fmt.Println("Crusader Bot 3000", url, " • Use Quit to close.")
	if runtime.GOOS == "windows" && os.Getenv("CB_HEADLESS") == "" {
		if exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start() != nil {
			fmt.Println("Open the address above.")
		}
	}
	server.Serve(listener)
}
