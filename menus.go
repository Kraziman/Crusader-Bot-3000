package main

import (
	d "github.com/disgoorg/disgo/discord"
	"strings"
)

func (s *Session) setupPanel() d.MessageCreate {
	text := s.tr("Choose a setting, preview it and confirm. Use off to disable. Channel settings take a channel ID. Set Recruit before collecting activity. Host-only settings are changed with the bot stopped.", "Избери настройка, прегледай и потвърди. Използвай off за изключване. Въведи ID на канала. Задай Recruit преди статистиката. Настройките на хоста се променят при спрян бот.")
	return d.MessageCreate{Flags: d.MessageFlagEphemeral | d.MessageFlagIsComponentsV2, Components: []d.LayoutComponent{
		d.NewTextDisplay("## Crusader Bot 3000\n" + text + "\n" + s.diagnose()),
		d.NewActionRow(button("Recruit", "set recruit"), button("Party", "set party"), button("Ideas", "set ideas"), button("News", "set news"), button("Twitch", "set live")),
		d.NewActionRow(button("Activity IDs", "set activity"), button("XP", "set xp"), button("Status", "set status"), button("Retention", "set retention"), button("Categories", "set categories")),
		d.NewActionRow(button("Highlights", "set highlights"), button("Stream rooms", "set stream"), button("Links", "set links"), button("Export", "setup export"), button(s.tr("Confirm", "Потвърди"), "setup confirm"))}}
}
func (s *Session) roomPanel() d.MessageCreate {
	return d.MessageCreate{Flags: d.MessageFlagEphemeral | d.MessageFlagIsComponentsV2, Components: []d.LayoutComponent{
		d.NewTextDisplay(s.tr("## Voice Hub\nManage your current temporary room. Invited members keep access when privacy changes.", "## Voice Hub\nУправлявай текущата временна стая. Поканените запазват достъп при смяна на режима.")),
		d.NewActionRow(button("Public", "room public"), button("Locked", "room locked"), button("Hidden", "room hidden"), button("Claim", "room claim")),
		d.NewActionRow(button("Rename", "ask rename"), button("Limit", "ask limit"), button("Invite", "ask invite"), button("Block", "ask block"), button("Transfer", "ask transfer")),
		d.NewActionRow(button("Gaming", "room gaming"), button("Casual", "room casual"), button("Stream", "room stream"))}}
}
func (s *Session) confirmMissing(a call, raw string) string {
	if !a.admin || !a.staff {
		return denied
	}
	ch := id(strings.TrimSpace(raw))
	if ch == 0 {
		return denied
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all, e := s.c.Rest.GetGuildChannels(id(s.Guild))
	if e != nil {
		return failed
	}
	for _, c := range all {
		if c.ID() == ch {
			return "Existing channel. No changes made."
		}
	}
	if _, ok := s.c.Caches.Channel(ch); ok {
		return denied
	}
	r, e := s.db.Exec("DELETE FROM owned WHERE g=? AND channel=?", s.Guild, ch.String())
	if e != nil {
		return failed
	}
	n, _ := r.RowsAffected()
	if n != 1 {
		return denied
	}
	s.put("case:"+ch.String(), "")
	s.audit(a.u, "clear missing record", ch.String(), "No Discord resource deleted")
	return "Cleared missing record."
}
