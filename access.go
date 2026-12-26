package main

import (
	"encoding/json"
	"fmt"
	d "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/omit"
	"os"
	"slices"
	"strings"
	"time"
)

func (s *Session) owner(k string, ch ID) ID {
	var u string
	s.db.QueryRow("SELECT owner FROM owned WHERE g=? AND kind=? AND channel=?", s.Guild, k, ch.String()).Scan(&u)
	return id(u)
}
func (s *Session) transfer(ch, old, next ID) bool {
	r, e := s.db.Exec("UPDATE owned SET owner=? WHERE g=? AND channel=? AND kind='voice' AND owner=?", next.String(), s.Guild, ch.String(), old.String())
	if e != nil {
		return false
	}
	n, _ := r.RowsAffected()
	return n == 1
}
func (s *Session) room(a call, op, x string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.c.Caches.VoiceState(id(s.Guild), a.u)
	if !ok || v.ChannelID == nil {
		return "Join a temporary room first."
	}
	ch := *v.ChannelID
	owner := s.owner("voice", ch)
	if owner == 0 || !s.managed(ch) {
		return denied
	}
	target := id(x)
	if op == "claim" || op == "transfer" {
		if op == "transfer" && target == owner {
			return denied
		}
		if op == "claim" {
			if s.in(owner, ch) {
				return denied
			}
			target = a.u
		} else if owner != a.u || !s.in(target, ch) {
			return denied
		}
		if target == 0 || target == s.c.ApplicationID || !s.human(target) || !s.transfer(ch, owner, target) {
			return denied
		}
		if !s.memberAccess(ch, target, d.PermissionViewChannel|d.PermissionConnect, 0) {
			s.transfer(ch, target, owner)
			return failed
		}
		return "Room ownership updated."
	}
	if owner != a.u && !a.staff {
		return denied
	}
	var patch d.GuildVoiceChannelUpdate
	switch op {
	case "rename":
		if len([]rune(x)) < 2 || len([]rune(x)) > 90 {
			return help["room"]
		}
		patch.Name = &x
	case "limit":
		n := num(x)
		if n < 0 || n > 99 || fmt.Sprint(n) != x {
			return help["room"]
		}
		patch.UserLimit = &n
	case "invite", "block":
		if target == 0 || target == owner || target == s.c.ApplicationID {
			return denied
		}
		m, err := s.c.Rest.GetMember(id(s.Guild), target)
		if err != nil || m.User.Bot || slices.Contains(m.RoleIDs, id(s.Staff)) {
			return denied
		}
		if op == "block" {
			if s.Staff == "" || !s.belowBot(m) {
				return denied
			}
			if !s.memberAccess(ch, target, 0, d.PermissionViewChannel|d.PermissionConnect) {
				return failed
			}
			if s.in(target, ch) {
				if _, e := s.c.Rest.UpdateMember(id(s.Guild), target, d.MemberUpdate{ChannelID: omit.NewNilPtr[ID]()}); e != nil {
					return failed
				}
			}
		} else if !s.memberAccess(ch, target, d.PermissionViewChannel|d.PermissionConnect, 0) {
			return failed
		}
		return "Access updated."
	case "casual", "gaming", "public", "locked", "hidden", "stream":
		if s.Staff == "" {
			return "Configure a trusted staff role first."
		}
		if op == "stream" && s.get("cfg:stream") != "on" {
			return denied
		}
		rights := d.PermissionViewChannel | d.PermissionConnect
		var deny d.Permissions
		if op == "locked" {
			deny = d.PermissionConnect
		}
		if op == "hidden" || op == "stream" {
			deny = rights
		}
		parent, ok := s.c.Caches.Channel(id(s.Voice))
		if !ok {
			return failed
		}
		perms := []d.PermissionOverwrite{}
		for _, p := range parent.PermissionOverwrites() {
			if p.Type() != d.PermissionOverwriteTypeRole {
				continue
			}
			if p.ID() == id(s.Staff) {
				continue
			}
			if deny != 0 && p.ID() != id(s.Guild) {
				continue
			}
			if p.ID() != id(s.Guild) || deny == 0 {
				perms = append(perms, p)
			}
		}
		if deny != 0 {
			perms = append(perms, d.RolePermissionOverwrite{RoleID: id(s.Guild), Deny: deny})
		}
		perms = append(perms, d.RolePermissionOverwrite{RoleID: id(s.Staff), Allow: rights}, d.MemberPermissionOverwrite{UserID: owner, Allow: rights}, d.MemberPermissionOverwrite{UserID: s.c.ApplicationID, Allow: rights | d.PermissionManageChannels | d.PermissionMoveMembers})
		room, _ := s.c.Caches.Channel(ch)
		for _, p := range room.PermissionOverwrites() {
			if p.Type() == d.PermissionOverwriteTypeMember && p.ID() != owner && p.ID() != s.c.ApplicationID {
				perms = append(perms, p)
			}
		}
		patch.PermissionOverwrites = &perms
		if op == "casual" || op == "gaming" {
			n := map[string]int{"casual": 0, "gaming": 5}[op]
			patch.UserLimit = &n
		}
		if op == "stream" {
			warning := "LIVE • Streaming possible"
			patch.Name = &warning
			if _, err := s.send(ch, "Streaming may be active here. Check with the host before speaking."); err != nil {
				return failed
			}
		}
	default:
		return help["room"]
	}
	if _, err := s.c.Rest.UpdateChannel(ch, patch); err != nil {
		return failed
	}
	return "Room updated."
}
func (s *Session) memberAccess(ch, u ID, allow, deny d.Permissions) bool {
	return s.c.Rest.UpdatePermissionOverwrite(ch, u, d.MemberPermissionOverwriteUpdate{Allow: &allow, Deny: &deny}) == nil
}
func (s *Session) belowBot(m *d.Member) bool { _, top, safe := s.ranks(0, m); return safe && top > 0 }
func (s *Session) ranks(actor ID, target *d.Member) (int, int, bool) {
	g, ok := s.c.Caches.Guild(id(s.Guild))
	if !ok || target.User.ID == g.OwnerID {
		return 0, 0, false
	}
	roles, e := s.c.Rest.GetRoles(id(s.Guild))
	if e != nil {
		return 0, 0, false
	}
	self, e := s.c.Rest.GetMember(id(s.Guild), s.c.ApplicationID)
	if e != nil {
		return 0, 0, false
	}
	var caller *d.Member
	if actor != 0 {
		caller, e = s.c.Rest.GetMember(id(s.Guild), actor)
		if e != nil {
			return 0, 0, false
		}
	}
	a, b, t := 0, 0, 0
	for _, r := range roles {
		if slices.Contains(target.RoleIDs, r.ID) {
			if r.Permissions&d.PermissionAdministrator != 0 || r.ID == id(s.Staff) {
				return 0, 0, false
			}
			t = max(t, r.Position)
		}
		if slices.Contains(self.RoleIDs, r.ID) {
			b = max(b, r.Position)
		}
		if caller != nil && slices.Contains(caller.RoleIDs, r.ID) {
			a = max(a, r.Position)
		}
	}
	if actor == g.OwnerID {
		a = t + 1
	}
	return a - t, b - t, true
}
func (s *Session) support(a call, k, op, tail, x string) string {
	if s.Tickets == "" || s.Staff == "" {
		return denied
	}
	if k == "ticket" {
		cat, reason, ok := strings.Cut(x, "|")
		cat = strings.TrimSpace(cat)
		categories := s.get("cfg:categories")
		if categories == "" {
			categories = "help,bug,issue,project"
		}
		if !ok || !has(strings.Split(categories, ","), cat) || strings.TrimSpace(reason) == "" {
			return "Use CATEGORY | details. Choices: " + categories
		}
		if ch, e := s.lookup("ticket", a.u); e == nil {
			return "<#" + ch.String() + ">"
		}
		if !s.cool("ticket:"+a.u.String(), 60) {
			return "Please wait a minute."
		}
		out := s.ticket(a.u)
		ch, e := s.lookup("ticket", a.u)
		if e != nil {
			return out
		}
		n := s.audit(a.u, "ticket", ch.String(), cat)
		s.put("case:"+ch.String(), fmt.Sprintf("#%d • %s • Open", n, cat))
		if _, e = s.send(ch, fmt.Sprintf("Support #%d • %s\n%s", n, cat, reason), d.NewActionRow(button("Claim", "support claim"), button("Resolve", "resolve"), button("Reopen", "support reopen"))); e != nil {
			return out + " • Failed to publish details. Please post them directly."
		}
		return out
	}
	if !a.staff {
		return denied
	}
	if op == "panel" && a.admin {
		key := "panel:" + a.ch.String()
		text := "Need help? Select a category and describe your request."
		row := d.NewActionRow(button("Open ticket", "ticket"))
		if m := id(s.get(key)); m != 0 && s.edit(a.ch, m, text, row) == nil {
			return "Updated."
		}
		m, e := s.send(a.ch, text, row)
		if e != nil {
			return failed
		}
		s.put(key, m.String())
		return "Published."
	}
	if op == "inbox" {
		out := "Staff inbox"
		for _, key := range s.keys("case:") {
			out += "\n<#" + key[5:] + "> " + s.get(key)
		}
		return out
	}
	ch := a.ch
	u := s.owner("ticket", ch)
	archived := u == 0
	if archived {
		u = s.owner("closed:"+ch.String(), ch)
	}
	room, ok := s.c.Caches.Channel(ch)
	if !ok || room.GuildID() != id(s.Guild) || u == 0 || room.ParentID() == nil || *room.ParentID() != id(s.Tickets) {
		return denied
	}
	key := "case:" + ch.String()
	state := s.get(key)
	closed := strings.HasSuffix(state, "Closed")
	switch op {
	case "claim":
		if closed || strings.Contains(state, "Claimed") {
			return denied
		}
		s.put(key, state+" • Claimed "+a.u.String())
	case "add", "remove":
		t := id(tail)
		if closed || t == 0 || t == u || t == s.c.ApplicationID {
			return denied
		}
		if op == "add" {
			if !s.memberAccess(ch, t, d.PermissionViewChannel|d.PermissionReadMessageHistory|d.PermissionSendMessages, 0) {
				return failed
			}
		} else if s.c.Rest.DeletePermissionOverwrite(ch, t) != nil {
			return failed
		}
	case "close", "reopen":
		if op == "reopen" && archived {
			if _, err := s.lookup("ticket", u); err == nil {
				return "Resolve the current ticket before reopening this case."
			}
		}
		if op == "close" && (tail == "" || closed) || op == "reopen" && !closed {
			return denied
		}
		allow := d.PermissionReadMessageHistory | d.PermissionViewChannel
		deny := d.PermissionSendMessages | d.PermissionAddReactions | d.PermissionSendMessagesInThreads
		if op == "reopen" {
			allow |= d.PermissionSendMessages
			deny = 0
		}
		perms := []d.PermissionOverwrite{}
		for _, p := range room.PermissionOverwrites() {
			if p.Type() == d.PermissionOverwriteTypeMember && p.ID() != s.c.ApplicationID {
				p = d.MemberPermissionOverwrite{UserID: p.ID(), Allow: allow, Deny: deny}
			}
			perms = append(perms, p)
		}
		if _, e := s.c.Rest.UpdateChannel(ch, d.GuildTextChannelUpdate{PermissionOverwrites: &perms}); e != nil {
			return failed
		}
		kind := "closed:" + ch.String()
		if closed {
			kind = "ticket"
		}
		if _, err := s.db.Exec("UPDATE owned SET kind=? WHERE g=? AND channel=?", kind, s.Guild, ch.String()); err != nil {
			return failed
		}
		if closed {
			s.put(key, strings.TrimSuffix(state, " • Closed"))
		} else {
			s.put(key, state+" • Closed")
		}
	case "transcript":
		if !a.admin || os.Getenv("CB_TRANSCRIPTS") != "1" || s.get("cfg:retention") == "" {
			return "Explicit retention and Manage Server required."
		}
		messages, e := s.c.Rest.GetMessages(ch, 0, 0, 0, 50)
		if e != nil {
			return failed
		}
		out := "Private transcript • last 50 visible messages"
		for _, m := range messages {
			out += "\n" + m.Author.Username + ": " + m.Content
		}
		return out
	default:
		return help["support"]
	}
	s.audit(a.u, "support "+op, ch.String(), tail)
	return "Updated • " + s.get(key)
}

type pending struct {
	Action, Target, Reason string
	Until                  int64
}

func (s *Session) moderate(a call, op, arg, tail string) string {
	if !a.staff {
		return denied
	}
	key := "pending:" + a.u.String()
	if op == "cases" {
		rows, e := s.db.Query("SELECT n,action,target,actor,reason FROM cases WHERE g=? ORDER BY n DESC LIMIT 12", s.Guild)
		if e != nil {
			return failed
		}
		defer rows.Close()
		out := "Recent staff cases"
		for rows.Next() {
			var n int
			var k, t, u, r string
			if rows.Scan(&n, &k, &t, &u, &r) == nil {
				out += fmt.Sprintf("\n#%d %s %s by %s • %s", n, k, t, u, clip(r, 90))
			}
		}
		return out
	}
	if op == "cancel" {
		s.put(key, "")
		return "Cancelled."
	}
	if op != "confirm" {
		reason := strings.TrimSpace(strings.TrimPrefix(tail, arg))
		if !has([]string{"warn", "timeout", "ban", "unban"}, op) || id(arg) == 0 || reason == "" {
			return help["staff"]
		}
		s.save(key, pending{op, arg, reason, time.Now().Unix() + 60})
		return "Review " + op + " " + tail + " • /staff action:confirm within 60 seconds."
	}
	var p pending
	if json.Unmarshal([]byte(s.get(key)), &p) != nil || p.Until < time.Now().Unix() || !s.put(key, "") {
		return denied
	}
	u, g := id(p.Target), id(s.Guild)
	if u == 0 || u == a.u || u == s.c.ApplicationID {
		return denied
	}
	required := d.PermissionModerateMembers
	if p.Action == "ban" || p.Action == "unban" {
		required = d.PermissionBanMembers
	}
	if a.perm&(required|d.PermissionAdministrator) == 0 {
		return denied
	}
	if p.Action != "unban" {
		m, e := s.c.Rest.GetMember(g, u)
		if e != nil || m.User.Bot {
			return denied
		}
		x, y, ok := s.ranks(a.u, m)
		if !ok || x <= 0 || y <= 0 {
			return denied
		}
	}
	var err error
	switch p.Action {
	case "ban":
		err = s.c.Rest.AddBan(g, u, 0)
	case "unban":
		err = s.c.Rest.DeleteBan(g, u)
	case "timeout":
		_, err = s.c.Rest.UpdateMember(g, u, d.MemberUpdate{CommunicationDisabledUntil: omit.NewPtr(time.Now().Add(10 * time.Minute))})
	case "warn":
		err = s.dm(u, "Staff warning: "+p.Reason)
	default:
		return denied
	}
	if err != nil {
		return failed
	}
	return fmt.Sprintf("Case #%d", s.audit(a.u, p.Action, p.Target, p.Reason))
}
