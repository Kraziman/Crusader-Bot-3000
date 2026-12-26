package main

import (
	"fmt"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"os"
	"strings"
	"time"
)

func intents() []gateway.Intents {
	x := []gateway.Intents{gateway.IntentGuilds, gateway.IntentGuildMessages, gateway.IntentGuildVoiceStates}
	if os.Getenv("CB_JOIN_ALERTS") == "1" {
		x = append(x, gateway.IntentGuildMembers)
	}
	if os.Getenv("CB_TRANSCRIPTS") == "1" {
		x = append(x, gateway.IntentMessageContent)
	}
	return x
}
func (s *Session) join(e *events.GuildMemberJoin) {
	if e.GuildID != id(s.Guild) || os.Getenv("CB_JOIN_ALERTS") != "1" {
		return
	}
	s.work.Lock()
	defer s.work.Unlock()
	now := time.Now().Unix()
	s.joins = append(s.joins, now)
	for len(s.joins) > 0 && s.joins[0] < now-60 {
		s.joins = s.joins[1:]
	}
	if len(s.joins) >= 8 && s.cool("joins", 120) {
		s.audit(0, "join burst", "server", fmt.Sprintf("%d joins in 60 seconds", len(s.joins)))
		s.notice.Store("Join burst detected. Review staff cases.")
	}
}
func (s *Session) overview() string {
	out := s.stats("")
	for _, v := range []string{"day", "ch"} {
		rows, e := s.db.Query("SELECT "+v+",sum(msg),sum(voice) FROM activity WHERE g=? AND day>=date('now','-6 days') GROUP BY "+v+" ORDER BY sum(msg)+sum(voice) DESC LIMIT 5", s.Guild)
		if e != nil {
			continue
		}
		for rows.Next() {
			var name string
			var m, t int
			if rows.Scan(&name, &m, &t) == nil {
				if v == "ch" {
					name = "<#" + name + ">"
				}
				out += fmt.Sprintf("\n%s • %d messages • %d min", name, m, t)
			}
		}
		rows.Close()
	}
	return out
}
func (s *Session) statusPanel() {
	ch := id(s.get("cfg:status"))
	if ch == 0 || !s.cool("status", 900) {
		return
	}
	key := "status:" + ch.String()
	body := s.stats("")
	if m := id(s.get(key)); m != 0 {
		if s.edit(ch, m, body) != nil {
			s.notice.Store("Status post unavailable. Check channel access.")
		}
		return
	}
	if m, e := s.send(ch, body); e == nil {
		s.put(key, m.String())
	}
}
func (s *Session) reconcile() {
	if _, ok := s.c.Caches.Guild(id(s.Guild)); !ok || !s.cool("reconcile", 600) {
		return
	}
	all, e := s.c.Rest.GetGuildChannels(id(s.Guild))
	if e != nil {
		return
	}
	seen := map[ID]bool{}
	for _, c := range all {
		seen[c.ID()] = true
	}
	rows, e := s.db.Query("SELECT channel FROM owned WHERE g=?", s.Guild)
	if e != nil {
		return
	}
	var gone []string
	for rows.Next() {
		var x string
		if rows.Scan(&x) == nil && !seen[id(x)] {
			gone = append(gone, x)
		}
	}
	rows.Close()
	for _, x := range gone {
		if _, ok := s.c.Caches.Channel(id(x)); ok {
			continue
		}
		if !s.cool("missing:"+x, 86400) {
			continue
		}
		s.notice.Store("Owned channel missing or inaccessible. Check ID " + x)
		s.audit(0, "missing channel", x, "Review access before clearing ownership.")
	}
}
func (s *Session) diagnose() string {
	out := ""
	for _, k := range strings.Fields("party ideas news live activity xp retention stream categories links status recruit highlights") {
		if x := s.get("cfg:" + k); x != "" {
			out += "\n" + k + " • " + clip(x, 100)
		}
	}
	var n int
	s.db.QueryRow("SELECT count(*) FROM deliveries WHERE g=? AND status in ('failed','sending')", s.Guild).Scan(&n)
	return out + fmt.Sprintf("\nUnconfirmed deliveries: %d", n)
}
