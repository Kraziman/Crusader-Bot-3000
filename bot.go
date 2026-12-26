package main

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
	"sync"
	"sync/atomic"
	"time"
)

type ID = snowflake.ID
type Session struct {
	Config
	db      *sql.DB
	c       *bot.Client
	started time.Time
	cancel  context.CancelFunc
	mu      sync.Mutex
	empty   map[ID]time.Time
	notice  atomic.Value
}

func (s *Session) tr(en, bg string) string {
	if s.Language == "BG" {
		return bg
	}
	return en
}
func (s *Session) check(publish bool) string {
	g := id(s.Guild)
	if _, ok := s.c.Caches.Guild(g); !ok {
		return "Server unavailable. Confirm the guild ID and bot membership."
	}
	for k, v := range map[string]string{"Voice category": s.Voice, "Tickets category": s.Tickets, "Entry": s.Entry} {
		if v == "" {
			continue
		}
		ch, ok := s.c.Caches.Channel(id(v))
		if !ok || ch.GuildID() != g || k == "Entry" && ch.Type() != discord.ChannelTypeGuildVoice || k != "Entry" && ch.Type() != discord.ChannelTypeGuildCategory {
			return k + " missing or wrong type."
		}
	}
	if s.Staff != "" {
		roles, err := s.c.Rest.GetRoles(g)
		if err != nil {
			return "Cannot inspect roles."
		}
		found := false
		for _, r := range roles {
			if r.ID == id(s.Staff) && !r.Managed {
				found = true
			}
		}
		if !found {
			return "Check the ticket staff role."
		}
	}
	if !publish {
		return "Server and configured IDs found. Test effective permissions in a staging server."
	}
	for _, v := range [][2]string{{"hub", "Open Crusader Bot"}, {"setup", "Review the local settings"}, {"admin", "Inspect bot status and permissions"}, {"ticket", "Open or locate your private support channel"}} {
		if v[0] == "ticket" && s.Tickets == "" {
			continue
		}
		cmd := discord.SlashCommandCreate{Name: v[0], Description: v[1]}
		if v[0] == "admin" || v[0] == "setup" {
			cmd.DefaultMemberPermissions = omit.NewPtr(discord.PermissionManageGuild)
		}
		if _, err := s.c.Rest.CreateGuildCommand(s.c.ApplicationID, g, cmd); err != nil {
			return "Registration stopped at /" + v[0] + ". Check application access and retry."
		}
	}
	return "Guild commands published. Other commands were preserved."
}
func (s *Session) command(e *events.ApplicationCommandInteractionCreate) {
	if e.GuildID() == nil || *e.GuildID() != id(s.Guild) || e.Member() == nil {
		return
	}
	name := e.Data.CommandName()
	say := func(x string) {
		e.CreateMessage(discord.MessageCreate{Flags: discord.MessageFlagEphemeral | discord.MessageFlagIsComponentsV2, Components: []discord.LayoutComponent{discord.NewTextDisplay("## Crusader Bot 3000\n" + x)}})
	}
	switch name {
	case "hub":
		msg := s.tr("Welcome to the Crusaders.", "Добре дошли в Crusaders.")
		if s.Entry != "" {
			msg += s.tr("\nJoin to create a voice room: ", "\nВлез за нова гласова стая: ") + "<#" + s.Entry + ">"
		}
		if s.Tickets != "" {
			msg += s.tr("\nUse **/ticket** for private support.", "\nИзползвай **/ticket** за лична помощ.")
		}
		say(msg)
	case "admin", "setup":
		if e.Member().Permissions&(discord.PermissionManageGuild|discord.PermissionAdministrator) == 0 {
			say("Manage Server required.")
			return
		}
		if name == "setup" {
			say(fmt.Sprintf(s.tr("Edit these settings on the host. Stop, save, then restart.", "Редактирай настройките на компютъра. Спри, запази и стартирай отново.")+"\nGuild %s · %s\nVoice %s / %s\nTickets %s / %s", s.Guild, s.Language, s.Entry, s.Voice, s.Tickets, s.Staff))
			return
		}
		msg := fmt.Sprintf("%s %s", s.tr("Uptime", "Време онлайн"), time.Since(s.started).Round(time.Second))
		if p := e.AppPermissions(); p != nil {
			for _, v := range []struct {
				n string
				p discord.Permissions
			}{{"View", discord.PermissionViewChannel}, {"Send", discord.PermissionSendMessages}, {"History", discord.PermissionReadMessageHistory}, {"Manage channels", discord.PermissionManageChannels}, {"Manage permissions", discord.PermissionManageRoles}, {"Move", discord.PermissionMoveMembers}, {"Administrator", discord.PermissionAdministrator}} {
				msg += fmt.Sprintf("\n%s · %t", v.n, *p&v.p != 0)
			}
		}
		say(msg)
	case "ticket":
		if s.Tickets == "" {
			say("Tickets disabled.")
			return
		}
		if e.DeferCreateMessage(true) != nil {
			return
		}
		msg := s.ticket(e.User().ID)
		s.c.Rest.UpdateInteractionResponse(s.c.ApplicationID, e.Token(), discord.MessageUpdate{Content: &msg})
	}
}
func (s *Session) lookup(kind string, u ID) (ID, error) {
	var channel string
	err := s.db.QueryRow("SELECT channel FROM owned WHERE g=? AND kind=? AND owner=?", s.Guild, kind, u.String()).Scan(&channel)
	return id(channel), err
}
func (s *Session) remember(kind string, u, ch ID, parent string) error {
	_, err := s.db.Exec("INSERT INTO owned VALUES(?,?,?,?,?)", s.Guild, kind, u.String(), ch.String(), parent)
	return err
}
func (s *Session) ticket(u ID) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	fail := s.tr("Could not open a private channel. Contact staff.", "Неуспешно отваряне. Свържи се с екипа.")
	ch, err := s.lookup("ticket", u)
	if err == nil {
		return "<#" + ch.String() + ">"
	}
	if err != sql.ErrNoRows {
		return fail
	}
	p := discord.PermissionViewChannel | discord.PermissionSendMessages | discord.PermissionReadMessageHistory
	g := id(s.Guild)
	parent, ok := s.c.Caches.Channel(id(s.Tickets))
	if !ok || parent.GuildID() != g || parent.Type() != discord.ChannelTypeGuildCategory {
		return fail
	}
	room, err := s.c.Rest.CreateGuildChannel(g, discord.GuildTextChannelCreate{Name: "support-" + u.String(), ParentID: id(s.Tickets), PermissionOverwrites: []discord.PermissionOverwrite{
		discord.RolePermissionOverwrite{RoleID: g, Deny: discord.PermissionViewChannel},
		discord.RolePermissionOverwrite{RoleID: id(s.Staff), Allow: p},
		discord.MemberPermissionOverwrite{UserID: u, Allow: p},
		discord.MemberPermissionOverwrite{UserID: s.c.ApplicationID, Allow: p}}})
	if err != nil {
		return fail
	}
	if s.remember("ticket", u, room.ID(), s.Tickets) != nil {
		s.notice.Store("Ticket created but storage failed. Check ticket channels.")
	}
	return "<#" + room.ID().String() + ">"
}
func (s *Session) voice(e *events.GuildVoiceStateUpdate) {
	v := e.VoiceState
	if s.Entry == "" || v.GuildID != id(s.Guild) || v.ChannelID == nil || *v.ChannelID != id(s.Entry) || e.Member.User.Bot {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.in(v.UserID, id(s.Entry)) {
		return
	}
	parent, ok := s.c.Caches.Channel(id(s.Voice))
	if !ok || parent.GuildID() != v.GuildID || parent.Type() != discord.ChannelTypeGuildCategory {
		return
	}
	ch, err := s.lookup("voice", v.UserID)
	if err == sql.ErrNoRows {
		room, err := s.c.Rest.CreateGuildChannel(v.GuildID, discord.GuildVoiceChannelCreate{Name: "Party · " + e.Member.User.Username, ParentID: id(s.Voice)})
		if err != nil {
			s.notice.Store("Room creation failed. Check category permissions.")
			return
		}
		ch = room.ID()
		if s.remember("voice", v.UserID, ch, s.Voice) != nil {
			s.notice.Store("Room storage failed. Check Voice Hub.")
			return
		}
	} else if err != nil || !s.managed(ch) {
		return
	}
	if s.in(v.UserID, id(s.Entry)) {
		_, err = s.c.Rest.UpdateMember(v.GuildID, v.UserID, discord.MemberUpdate{ChannelID: omit.NewPtr(ch)})
		if err != nil {
			s.notice.Store("Move failed. Check Connect and Move Members.")
		}
	}
}
func (s *Session) in(u, ch ID) bool {
	v, ok := s.c.Caches.VoiceState(id(s.Guild), u)
	return ok && v.ChannelID != nil && *v.ChannelID == ch
}
func (s *Session) managed(ch ID) bool {
	v, ok := s.c.Caches.Channel(ch)
	return ok && ch != id(s.Entry) && v.GuildID() == id(s.Guild) && v.Type() == discord.ChannelTypeGuildVoice && v.ParentID() != nil && *v.ParentID() == id(s.Voice)
}
func (s *Session) clean(ctx context.Context) {
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			s.sweep(now)
		}
	}
}
func (s *Session) sweep(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.c.Caches.Guild(id(s.Guild))
	if !ok || s.c.Gateway.Status() != gateway.StatusReady {
		s.empty = map[ID]time.Time{}
		return
	}
	rows, err := s.db.Query("SELECT channel,kind,parent FROM owned WHERE g=?", s.Guild)
	if err != nil {
		return
	}
	var rooms []ID
	for rows.Next() {
		var c, k, p string
		if rows.Scan(&c, &k, &p) == nil && k == "voice" && p == s.Voice && s.managed(id(c)) {
			rooms = append(rooms, id(c))
		}
	}
	rows.Close()
	for _, ch := range rooms {
		busy := false
		for v := range s.c.Caches.VoiceStates(id(s.Guild)) {
			if v.ChannelID != nil && *v.ChannelID == ch {
				busy = true
				break
			}
		}
		if s.expired(ch, busy, now) && s.managed(ch) && s.c.Rest.DeleteChannel(ch) == nil {
			s.db.Exec("DELETE FROM owned WHERE channel=? AND kind='voice'", ch.String())
			delete(s.empty, ch)
		}
	}
}

func (s *Session) expired(ch ID, busy bool, now time.Time) bool {
	if busy {
		delete(s.empty, ch)
		return false
	}
	since, seen := s.empty[ch]
	if !seen {
		s.empty[ch] = now
		return false
	}
	return now.Sub(since) >= time.Minute
}
func (s *Session) deleted(e *events.GuildChannelDelete) {
	if e.GuildID == id(s.Guild) {
		s.db.Exec("delete from owned where g=? and channel=?", s.Guild, e.ChannelID.String())
	}
}
