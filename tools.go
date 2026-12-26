package main

import (
	"encoding/json"
	"fmt"
	d "github.com/disgoorg/disgo/discord"
	"strings"
	"time"
)

func safeSource(ch d.GuildChannel, g, tickets ID) bool {
	if ch == nil || ch.GuildID() != g || ch.ParentID() != nil && *ch.ParentID() == tickets {
		return false
	}
	if v, ok := ch.(interface{ NSFW() bool }); ok && v.NSFW() {
		return false
	}
	return ch.Type() == d.ChannelTypeGuildText || ch.Type() == d.ChannelTypeGuildVoice
}
func (s *Session) public(ch ID) bool {
	v, ok := s.c.Caches.Channel(ch)
	if !ok || !safeSource(v, id(s.Guild), id(s.Tickets)) {
		return false
	}
	r := id(s.get("cfg:recruit"))
	if r == 0 {
		return false
	}
	member := d.Member{User: d.User{ID: 1}, GuildID: id(s.Guild), RoleIDs: []ID{r}}
	return s.c.Caches.MemberPermissionsInChannel(v, member)&d.PermissionViewChannel != 0
}

type highlight struct{ Author, Channel, Post ID }

func (s *Session) highlight(a call, op, x string) string {
	key := "highlight:" + x
	if op == "remove" {
		var h highlight
		if json.Unmarshal([]byte(s.get(key)), &h) != nil || h.Author != a.u && !a.staff {
			return denied
		}
		if s.c.Rest.DeleteMessage(h.Channel, h.Post) != nil {
			return failed
		}
		s.put(key, "")
		return "Removed."
	}
	dest := id(s.get("cfg:highlights"))
	if !a.staff || op != "post" || dest == 0 || !s.public(a.ch) || !s.public(dest) || !has(strings.Split(s.get("cfg:activity"), ","), a.ch.String()) || s.get(key) != "" {
		return denied
	}
	m, e := s.c.Rest.GetMessage(a.ch, id(x))
	if e != nil || m.Author.Bot {
		return denied
	}
	body := fmt.Sprintf("Community highlight • <@%s>\nhttps://discord.com/channels/%s/%s/%s\nAuthor removal: /highlight action:remove %s", m.Author.ID, s.Guild, a.ch, x, x)
	post, e := s.send(dest, body)
	if e != nil {
		return failed
	}
	s.save(key, highlight{m.Author.ID, dest, post})
	return "Published."
}

type plan struct {
	Channel        ID
	Action, Reason string
	IDs            []ID
	Until          int64
}

func (s *Session) guard(a call, op, tail string) string {
	if !a.staff || !a.admin || !s.public(a.ch) {
		return denied
	}
	key := "guard:" + a.u.String()
	if op != "apply" {
		p := plan{Channel: a.ch, Action: op, Reason: tail, Until: time.Now().Unix() + 45}
		switch op {
		case "purge":
			n := num(tail)
			if n < 2 || n > 25 || a.perm&(d.PermissionManageMessages|d.PermissionAdministrator) == 0 {
				return denied
			}
			messages, e := s.c.Rest.GetMessages(a.ch, 0, 0, 0, n)
			if e != nil {
				return failed
			}
			for _, m := range messages {
				if !m.Pinned && !m.Author.Bot {
					p.IDs = append(p.IDs, m.ID)
				}
			}
			if len(p.IDs) < 2 {
				return "No eligible batch."
			}
		case "lock", "unlock":
			if tail == "" {
				return "Provide a reason."
			}
		default:
			return denied
		}
		s.save(key, p)
		return fmt.Sprintf("Review %s in <#%s>, %d messages selected. Run /staff action:apply here within 45 seconds.", op, a.ch, len(p.IDs))
	}
	var p plan
	if json.Unmarshal([]byte(s.get(key)), &p) != nil || p.Channel != a.ch || p.Until < time.Now().Unix() || !s.put(key, "") {
		return denied
	}
	if p.Action == "purge" {
		if a.perm&(d.PermissionManageMessages|d.PermissionAdministrator) == 0 || len(p.IDs) < 2 {
			return denied
		}
		if s.c.Rest.BulkDeleteMessages(a.ch, p.IDs) != nil {
			return failed
		}
	} else {
		if a.perm&(d.PermissionManageRoles|d.PermissionAdministrator) == 0 {
			return denied
		}
		role := id(s.get("cfg:recruit"))
		ch, ok := s.c.Caches.Channel(a.ch)
		if !ok {
			return denied
		}
		lock := "lock:" + a.ch.String() + ":" + role.String()
		old := d.RolePermissionOverwrite{RoleID: role}
		existing := false
		for _, o := range ch.PermissionOverwrites() {
			if o.ID() == role {
				var good bool
				old, good = o.(d.RolePermissionOverwrite)
				if !good {
					return denied
				}
				existing = true
			}
		}
		mask := d.PermissionSendMessages | d.PermissionSendMessagesInThreads | d.PermissionCreatePublicThreads | d.PermissionCreatePrivateThreads
		type snapshot struct {
			Allow, Deny d.Permissions
			Existing    bool
		}
		if p.Action == "lock" {
			if s.get(lock) != "" || !s.save(lock, snapshot{old.Allow, old.Deny, existing}) {
				return denied
			}
			allow, deny := old.Allow&^mask, old.Deny|mask
			if s.c.Rest.UpdatePermissionOverwrite(a.ch, role, d.RolePermissionOverwriteUpdate{Allow: &allow, Deny: &deny}) != nil {
				s.put(lock, "")
				return failed
			}
		} else {
			var snap snapshot
			if json.Unmarshal([]byte(s.get(lock)), &snap) != nil || old.Allow != snap.Allow&^mask || old.Deny != snap.Deny|mask {
				return "Role permissions changed. Review manually."
			}
			if !snap.Existing {
				if s.c.Rest.DeletePermissionOverwrite(a.ch, role) != nil {
					return failed
				}
			} else if s.c.Rest.UpdatePermissionOverwrite(a.ch, role, d.RolePermissionOverwriteUpdate{Allow: &snap.Allow, Deny: &snap.Deny}) != nil {
				return failed
			}
			s.put(lock, "")
		}
	}
	s.audit(a.u, p.Action, a.ch.String(), p.Reason)
	return "Completed. Other role or member allows can override a Recruit restriction."
}
func (s *Session) checkAccess() string {
	me, e := s.c.Rest.GetMember(id(s.Guild), s.c.ApplicationID)
	if e != nil {
		return "Cannot inspect application membership."
	}
	me.GuildID = id(s.Guild)
	if s.c.Caches.MemberPermissions(*me)&d.PermissionAdministrator != 0 {
		return "Administrator detected. Remove the grant from all bot roles before staging."
	}
	for _, item := range []struct {
		id       string
		required d.Permissions
	}{{s.Entry, d.PermissionConnect | d.PermissionMoveMembers}, {s.Voice, d.PermissionManageChannels | d.PermissionConnect | d.PermissionMoveMembers | d.PermissionManageRoles}, {s.Tickets, d.PermissionManageChannels | d.PermissionManageRoles | d.PermissionSendMessages | d.PermissionReadMessageHistory}} {
		if item.id == "" {
			continue
		}
		ch, ok := s.c.Caches.Channel(id(item.id))
		if !ok {
			return "Channel missing."
		}
		need := item.required | d.PermissionViewChannel
		if missing := need &^ s.c.Caches.MemberPermissionsInChannel(ch, *me); missing != 0 {
			return fmt.Sprintf("Missing permissions in %s: %v", item.id, missing)
		}
	}
	return ""
}
