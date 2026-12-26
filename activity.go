package main

import (
	"context"

	"fmt"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"strings"
	"time"
)

func (s *Session) personal(a call, k, op, tail string) string {
	u := a.u.String()
	switch k {
	case "profile":
		switch op {
		case "forget":
			if tail != "confirm" {
				return help[k]
			}
			if !s.forget(u) {
				return failed
			}
			return "Personal counters, preferences and reminders removed. Staff cases are separate."
		case "games":
			s.put("games:"+u, clip(tail, 200))
		case "stats":
			if a.staff {
				return s.overview()
			}
			return s.stats("")
		case "leaderboard":
			if s.get("cfg:xp") != "on" {
				return denied
			}
			rows, e := s.db.Query("SELECT u,sum(xp) FROM activity WHERE g=? AND day>=date('now','-29 days') GROUP BY u ORDER BY sum(xp) DESC LIMIT 10", s.Guild)
			if e != nil {
				return failed
			}
			defer rows.Close()
			out := "XP • 30 days"
			for rows.Next() {
				var name string
				var xp int
				rows.Scan(&name, &xp)
				out += fmt.Sprintf("\n<@%s> %d", name, xp)
			}
			return out
		}
		return s.stats(u) + "\nGames: " + s.get("games:"+u)
	case "notify":
		switch op {
		case "on", "off":
			key := strings.ToLower(tail)
			if !has([]string{"events", "news", "twitch", "releases"}, key) && !strings.HasPrefix(key, "game:") {
				return help[k]
			}
			s.put("sub:"+u+":"+key, op)
			if op == "off" {
				s.db.Exec("DELETE FROM deliveries WHERE g=? AND u=? AND status='pending' AND k LIKE 'feed:%'", s.Guild, u)
			}
		case "quiet":
			var a, b int
			if _, err := fmt.Sscan(tail, &a, &b); err != nil || a < 0 || b < 0 || a > 23 || b > 23 || a == b {
				return help[k]
			}
			s.put("quiet:"+u, tail)
		case "digest", "instant":
			s.put("digest:"+u, op)
		case "clear":
			s.put("quiet:"+u, "")
		default:
			return help[k]
		}
		return "Preferences saved."
	case "remind":
		if num(op) < 1 || num(op) > 525600 || tail == "" {
			return help[k]
		}
		if !s.cool("remind:"+u, 5) {
			return denied
		}
		s.enqueue(fmt.Sprint(time.Now().UnixNano()), u, clip(tail, 800), time.Now().Unix()+int64(num(op))*60)
		return "Reminder queued."
	case "news":
		if op == "get" {
			return s.get("tag:" + tail)
		}
		if !a.admin {
			return denied
		}
		key := "draft:" + u
		switch op {
		case "tag":
			name, text, ok := strings.Cut(tail, " ")
			if !ok {
				return help[k]
			}
			s.put("tag:"+name, clip(text, 900))
			return "Saved."
		case "edit":
			mid, body, ok := strings.Cut(tail, " ")
			if !ok || body == "" || id(s.get("news:"+mid)) == 0 || s.get("news:"+mid) != s.get("cfg:news") {
				return denied
			}
			if s.edit(id(s.get("cfg:news")), id(mid), body) != nil {
				return failed
			}
			s.audit(a.u, "edit announcement", mid, "")
			return "Edited."
		case "preview":
			s.put(key, clip(tail, 1400))
			return "Preview\n" + tail
		case "publish", "schedule":
			body := s.get(key)
			if body == "" || id(s.get("cfg:news")) == 0 {
				return "Set the news channel and preview a message first."
			}
			if op == "schedule" && (num(tail) < 1 || num(tail) > 525600) {
				return help[k]
			}
			if op == "publish" {
				tail = "0"
			}
			s.enqueue(fmt.Sprint(time.Now().UnixNano()), "news", body, time.Now().Unix()+int64(num(tail))*60)
			s.put(key, "")
			return "Queued."
		}
	}
	return help[k]
}
func (s *Session) forget(u string) bool {
	tx, e := s.db.Begin()
	if e != nil {
		return false
	}
	defer tx.Rollback()
	for _, q := range []string{"DELETE FROM activity WHERE g=? AND u=?", "DELETE FROM deliveries WHERE g=? AND u=?", "DELETE FROM state WHERE g=? AND k IN ('games:'||?2,'quiet:'||?2,'digest:'||?2,'cool:xp:'||?2,'draft:'||?2) OR g=?1 AND k LIKE 'sub:'||?2||':%'"} {
		if _, e = tx.Exec(q, s.Guild, u); e != nil {
			return false
		}
	}
	return tx.Commit() == nil
}
func (s *Session) enqueue(key, u, body string, due int64) {
	_, e := s.db.Exec("INSERT OR IGNORE INTO deliveries(g,k,u,body,due) VALUES(?,?,?,?,?)", s.Guild, key, u, body, due)
	if e != nil {
		s.notice.Store("Cannot save delivery")
	}
}
func (s *Session) broadcast(topic, key, body string, due int64) {
	for _, v := range s.keys("sub:") {
		p := strings.SplitN(v, ":", 3)
		if len(p) == 3 && p[2] == topic && s.get(v) == "on" {
			s.enqueue("feed:"+topic+":"+key, p[1], body, due)
		}
	}
}
func (s *Session) dm(u ID, text string) error {
	ch, e := s.c.Rest.CreateDMChannel(u)
	if e != nil {
		return e
	}
	_, e = s.send(ch.ID(), text)
	return e
}
func quiet(x string, hour int) bool {
	var a, b int
	if _, e := fmt.Sscan(x, &a, &b); e != nil {
		return false
	}
	return a < b && hour >= a && hour < b || a > b && (hour >= a || hour < b)
}

type delivery struct{ k, u, body string }

func (s *Session) deliver(now time.Time) {
	rows, e := s.db.Query("SELECT k,u,body FROM deliveries WHERE g=? AND status='pending' AND due<=? ORDER BY due LIMIT 100", s.Guild, now.Unix())
	if e != nil {
		return
	}
	var q []delivery
	for rows.Next() {
		var x delivery
		if rows.Scan(&x.k, &x.u, &x.body) == nil {
			q = append(q, x)
		}
	}
	rows.Close()
	for _, x := range s.digest(now, q) {
		if quiet(s.get("quiet:"+x.u), now.Hour()) {
			s.db.Exec("UPDATE deliveries SET due=? WHERE g=? AND k=? AND u=?", now.Unix()+600, s.Guild, x.k, x.u)
			continue
		}
		r, e := s.db.Exec("UPDATE deliveries SET status='sending' WHERE g=? AND k=? AND u=? AND status='pending'", s.Guild, x.k, x.u)
		if e != nil {
			continue
		}
		if n, _ := r.RowsAffected(); n != 1 {
			continue
		}
		if x.u == "news" {
			var m ID
			m, e = s.send(id(s.get("cfg:news")), x.body)
			if e == nil {
				s.put("news:"+m.String(), s.get("cfg:news"))
			}
			if e == nil {
				s.broadcast("news", x.k, x.body, now.Unix())
			}
		} else {
			e = s.dm(id(x.u), x.body)
		}
		status := "sent"
		if e != nil {
			status = "failed"
			s.notice.Store("Delivery failed. Check bot permissions or DMs.")
		}
		s.db.Exec("UPDATE deliveries SET status=?,body='' WHERE g=? AND k=? AND u=?", status, s.Guild, x.k, x.u)
	}
}
func (s *Session) count(u, ch string, msg, voice int) {
	if !has(strings.Split(s.get("cfg:activity"), ","), ch) {
		return
	}
	xp := 0
	if s.get("cfg:xp") == "on" && s.cool("xp:"+u, 60) {
		xp = 1
	}
	s.db.Exec("INSERT INTO activity VALUES(?,?,?,date('now'),?,?,?) ON CONFLICT(g,u,ch,day) DO UPDATE SET msg=msg+excluded.msg,voice=voice+excluded.voice,xp=xp+excluded.xp", s.Guild, u, ch, msg, voice, xp)
}
func (s *Session) message(e *events.GuildMessageCreate) {
	if e.GuildID == id(s.Guild) && s.public(e.ChannelID) && !e.Message.Author.Bot && e.Message.WebhookID == nil {
		s.count(e.Message.Author.ID.String(), e.ChannelID.String(), 1, 0)
	}
}
func (s *Session) stats(u string) string {
	out := "Observed activity only • offline time excluded"
	if u == "" {
		if g, ok := s.c.Caches.Guild(id(s.Guild)); ok {
			out += fmt.Sprintf("\nMembers: %d", g.MemberCount)
		}
	}
	for _, days := range []int{7, 30} {
		var active, msg, voice, xp int
		s.db.QueryRow("SELECT count(distinct u),coalesce(sum(msg),0),coalesce(sum(voice),0),coalesce(sum(xp),0) FROM activity WHERE g=? AND (u=?2 OR ?2='') AND day>=date('now',?)", s.Guild, u, fmt.Sprintf("-%d days", days-1)).Scan(&active, &msg, &voice, &xp)
		out += fmt.Sprintf("\n%d days • %d active • %d messages • %d voice min • %d XP", days, active, msg, voice, xp)
	}
	return out
}
func (s *Session) minute(now time.Time) {
	g, ok := s.c.Caches.Guild(id(s.Guild))
	if !ok || s.c.Gateway.Status() != gateway.StatusReady {
		return
	}
	groups := map[ID][]ID{}
	for v := range s.c.Caches.VoiceStates(id(s.Guild)) {
		if v.ChannelID != nil && s.human(v.UserID) && !v.SelfDeaf && !v.GuildDeaf && (g.AfkChannelID == nil || *v.ChannelID != *g.AfkChannelID) {
			groups[*v.ChannelID] = append(groups[*v.ChannelID], v.UserID)
		}
	}
	for ch, users := range groups {
		if len(users) > 1 && s.public(ch) {
			for _, u := range users {
				s.count(u.String(), ch.String(), 0, 1)
			}
		}
	}
	s.work.Lock()
	s.parties(now.Unix())
	s.statusPanel()
	s.reconcile()
	s.work.Unlock()
	s.deliver(now.UTC())
	days := num(s.get("cfg:retention"))
	if days < 1 || days > 365 {
		days = 30
	}
	s.db.Exec("DELETE FROM cases WHERE g=? AND created<unixepoch()-?", s.Guild, days*86400)
	s.db.Exec("DELETE FROM activity WHERE g=? AND day<date('now','-29 days')", s.Guild)
	s.db.Exec("DELETE FROM deliveries WHERE g=? AND status!='pending' AND due<unixepoch()-2592000", s.Guild)
	s.db.Exec("DELETE FROM state WHERE g=? AND ((k LIKE 'cool:%' OR k LIKE 'pending:%') AND updated<unixepoch()-86400 OR k LIKE 'party:%' AND updated<unixepoch()-2592000 AND json_extract(v,'$.Closed')=1)", s.Guild)
}
func (s *Session) background(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.minute(now)
		}
	}
}
