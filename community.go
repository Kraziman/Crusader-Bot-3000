package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	d "github.com/disgoorg/disgo/discord"
	"slices"
	"sort"
	"strings"
	"time"
)

type Party struct {
	Host, Channel, Message, Event ID
	Title, Mode, Location         string
	Until                         int64
	Repeat                        int
	Slots                         map[string]int
	Queue                         map[string][]string
	Closed                        bool
	Room                          ID
}

func slots(x string) map[string]int {
	m := map[string]int{}
	for _, p := range strings.Split(x, ",") {
		k, v, _ := strings.Cut(strings.ToLower(strings.TrimSpace(p)), ":")
		if len(k) < 1 || len(k) > 20 || len(strings.Fields(k)) != 1 || num(v) < 1 || num(v) > 99 || m[k] != 0 || len(m) >= 5 {
			return nil
		}
		m[k] = num(v)
	}
	return m
}
func (p *Party) change(user, op, role string) bool {
	if p.Closed {
		return false
	}
	if op == "leave" {
		for k, q := range p.Queue {
			if i := slices.Index(q, user); i >= 0 {
				p.Queue[k] = slices.Delete(q, i, i+1)
				return true
			}
		}
		return false
	}
	if op != "join" || p.Slots[role] == 0 {
		return false
	}
	for _, q := range p.Queue {
		if has(q, user) {
			return false
		}
	}
	p.Queue[role] = append(p.Queue[role], user)
	return true
}
func (p *Party) card(key string) (string, []d.LayoutComponent) {
	out := fmt.Sprintf("**%s** • %s • host <@%s>\nRegistration ends <t:%d:R>", p.Title, p.Mode, p.Host, p.Until)
	if p.Event != 0 {
		out += fmt.Sprintf("\nEvent %s • %s", p.Event, p.Location)
	}
	if p.Room != 0 {
		out += "\n<#" + p.Room.String() + ">"
	}
	if p.Closed {
		return out + "\n**Closed**", nil
	}
	var keys []string
	for k := range p.Slots {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b []d.ActionRowSubComponent
	for _, k := range keys {
		n := p.Slots[k]
		q := p.Queue[k]
		label := "Join "
		if len(q) >= n {
			label = "Waitlist "
		}
		out += fmt.Sprintf("\n%s %d/%d · waiting %d", k, min(len(q), n), n, max(0, len(q)-n))
		for _, u := range q[:min(6, len(q), n)] {
			out += " <@" + u + ">"
		}
		b = append(b, button(label+k, "party join "+key+" "+k))
	}
	return out, []d.LayoutComponent{d.NewActionRow(b...), d.NewActionRow(button("Leave", "party leave "+key), button("Link room", "party voice "+key), button("Close", "party close "+key))}
}
func (s *Session) postParty(p *Party, key string) string {
	if p.Location != "" {
		start := time.Unix(p.Until, 0).UTC()
		end := start.Add(2 * time.Hour)
		event, err := s.c.Rest.CreateGuildScheduledEvent(id(s.Guild), d.GuildScheduledEventCreate{Name: p.Title, EntityType: d.ScheduledEventEntityTypeExternal, PrivacyLevel: d.ScheduledEventPrivacyLevelGuildOnly, ScheduledStartTime: start, ScheduledEndTime: &end, EntityMetaData: &d.EntityMetaData{Location: p.Location}})
		if err != nil {
			return failed
		}
		p.Event = event.ID
	}
	body, rows := p.card(key)
	m, e := s.send(p.Channel, body, rows...)
	if e != nil {
		return failed
	}
	p.Message = m
	if !s.save("party:"+key, p) {
		return failed
	}
	topic := "game:" + strings.ToLower(p.Title)
	if p.Event != 0 {
		topic = "events"
	}
	s.broadcast(topic, key, body, time.Now().Unix())
	return "Published • " + key
}
func (s *Session) community(a call, k, op, tail string) string {
	if k == "suggest" {
		return s.suggest(a, op, tail)
	}
	ch := id(s.get("cfg:party"))
	if ch == 0 {
		return "Set the party channel in /setup."
	}
	now := time.Now().Unix()
	if op == "create" {
		v := strings.Split(tail, "|")
		for i := range v {
			v[i] = strings.TrimSpace(v[i])
		}
		if len(v) < 4 || len(v[0]) < 1 || len(v[0]) > 80 || slots(v[2]) == nil {
			return help[k]
		}
		p := Party{Host: a.u, Channel: ch, Title: v[0], Mode: v[1], Slots: slots(v[2]), Queue: map[string][]string{}}
		if k == "event" {
			if !a.staff || num(v[1]) <= int(now)+60 || v[3] == "" || num(part(v, 4)) < 0 || num(part(v, 4)) > 365 {
				return denied
			}
			p.Until = int64(num(v[1]))
			p.Location = v[3]
			p.Mode = "Event"
			p.Repeat = num(part(v, 4))
		} else {
			if num(v[3]) < 1 || num(v[3]) > 1440 {
				return help[k]
			}
			p.Until = now + 60*int64(num(v[3]))
		}
		if !s.cool("party:"+a.u.String(), 30) {
			return "Please wait 30 seconds."
		}
		return s.postParty(&p, rand.Text()[:14])
	}
	key, role, _ := strings.Cut(tail, " ")
	var p Party
	if json.Unmarshal([]byte(s.get("party:"+key)), &p) != nil {
		return help[k]
	}
	if p.Closed || p.Until <= now {
		return "Registration closed."
	}
	switch op {
	case "voice":
		if a.u != p.Host {
			return denied
		}
		c, e := s.lookup("voice", a.u)
		if e != nil || !s.managed(c) {
			return "Join your Voice Hub entry first."
		}
		p.Room = c
	case "close", "cancel":
		if a.u != p.Host && !a.staff {
			return denied
		}
		if op == "cancel" && p.Event != 0 {
			if !a.staff || s.c.Rest.DeleteGuildScheduledEvent(id(s.Guild), p.Event) != nil {
				return failed
			}
		}
		p.Closed = true
		p.Repeat = 0
	default:
		if !p.change(a.u.String(), op, role) {
			return "Check the slot name or your existing registration."
		}
	}
	if !s.save("party:"+key, p) {
		return failed
	}
	body, rows := p.card(key)
	if s.edit(p.Channel, p.Message, body, rows...) != nil {
		return "Saved. The post needs a refresh."
	}
	return body
}
func (s *Session) parties(now int64) {
	for _, k := range s.keys("party:") {
		var p Party
		if json.Unmarshal([]byte(s.get(k)), &p) != nil || p.Closed {
			continue
		}
		if p.Event != 0 && p.Until-now <= 900 && p.Until > now {
			for role, q := range p.Queue {
				for _, u := range q[:min(len(q), p.Slots[role])] {
					if s.get("sub:"+u+":events") == "on" {
						s.enqueue("start:"+k, u, "Starts soon: "+p.Title, now)
					}
				}
			}
		}
		if p.Until > now {
			continue
		}
		p.Closed = true
		if !s.save(k, p) {
			continue
		}
		body, _ := p.card(k[6:])
		s.edit(p.Channel, p.Message, body)
		if p.Repeat > 0 {
			for p.Until <= now+120 {
				p.Until += int64(p.Repeat * 86400)
			}
			p.Queue = map[string][]string{}
			p.Closed = false
			p.Room = 0
			s.postParty(&p, rand.Text()[:14])
		}
	}
}
func (s *Session) suggest(a call, op, tail string) string {
	ch := id(s.get("cfg:ideas"))
	if ch == 0 {
		return "Set the ideas channel first."
	}
	if op == "post" && tail != "" {
		if !s.cool("idea:"+a.u.String(), 60) {
			return denied
		}
		body := "**Suggestion** • <@" + a.u.String() + ">\n" + clip(tail, 900)
		m, e := s.send(ch, body)
		if e != nil {
			return failed
		}
		s.put("idea:"+m.String(), body)
		s.c.Rest.AddReaction(ch, m, "👍")
		s.c.Rest.AddReaction(ch, m, "👎")
		return "Submitted • " + m.String()
	}
	if op == "status" && a.staff {
		v := strings.SplitN(tail, " ", 3)
		if len(v) != 3 || !has([]string{"Reviewing", "Planned", "Done", "Declined"}, v[1]) {
			return help["suggest"]
		}
		body := s.get("idea:" + v[0])
		if body == "" || s.edit(ch, id(v[0]), body+"\n**"+v[1]+"** "+v[2]) != nil {
			return failed
		}
		return "Updated."
	}
	return help["suggest"]
}
