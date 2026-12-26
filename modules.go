package main

import (
	"encoding/json"
	"fmt"
	"github.com/disgoorg/disgo/rest"
	"slices"
	"strconv"
	"strings"

	d "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
)

const schema = `
CREATE TABLE IF NOT EXISTS state(g TEXT,k TEXT,v TEXT,updated INTEGER,PRIMARY KEY(g,k));
CREATE TABLE IF NOT EXISTS activity(g TEXT,u TEXT,ch TEXT,day TEXT,msg INTEGER DEFAULT 0,voice INTEGER DEFAULT 0,xp INTEGER DEFAULT 0,PRIMARY KEY(g,u,ch,day));
CREATE TABLE IF NOT EXISTS deliveries(g TEXT,k TEXT,due INTEGER,u TEXT,body TEXT,status TEXT DEFAULT 'pending',PRIMARY KEY(g,k,u));
CREATE TABLE IF NOT EXISTS cases(n INTEGER PRIMARY KEY AUTOINCREMENT,g TEXT,actor TEXT,action TEXT,target TEXT,reason TEXT,created INTEGER);
`

func (s *Session) get(k string) string {
	var x string
	s.db.QueryRow("SELECT v FROM state WHERE g=? AND k=?", s.Guild, k).Scan(&x)
	return x
}
func (s *Session) put(k, v string) bool {
	_, err := s.db.Exec("INSERT OR REPLACE INTO state VALUES(?,?,?,unixepoch())", s.Guild, k, v)
	if err != nil {
		s.notice.Store("Database write failed")
		return false
	}
	return true
}
func (s *Session) keys(prefix string) []string {
	rows, e := s.db.Query("SELECT k FROM state WHERE g=? AND substr(k,1,length(?))=? AND v<>'' ORDER BY updated DESC", s.Guild, prefix, prefix)
	if e != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		if rows.Scan(&k) == nil {
			out = append(out, k)
		}
	}
	return out
}
func (s *Session) save(k string, v any) bool {
	b, e := json.Marshal(v)
	return e == nil && s.put(k, string(b))
}
func (s *Session) audit(u ID, action, target, reason string) int64 {
	r, e := s.db.Exec("INSERT INTO cases(g,actor,action,target,reason,created) VALUES(?,?,?,?,?,unixepoch())", s.Guild, u.String(), action, target, clip(reason, 500))
	if e != nil {
		return 0
	}
	n, _ := r.LastInsertId()
	return n
}
func clip(x string, n int) string {
	r := []rune(x)
	if len(r) > n {
		return string(r[:n])
	}
	return x
}
func num(x string) int { n, _ := strconv.Atoi(x); return n }
func part(a []string, i int) string {
	if i >= len(a) {
		return ""
	}
	return a[i]
}
func has(x []string, k string) bool { return slices.Contains(x, k) }
func (s *Session) staff(m *d.ResolvedMember) bool {
	return m != nil && (m.Permissions&d.PermissionAdministrator != 0 || s.Staff != "" && slices.Contains(m.RoleIDs, id(s.Staff)))
}

type call struct {
	u, ch        ID
	staff, admin bool
	perm         d.Permissions
}

func (s *Session) actor(u, ch ID, m *d.ResolvedMember) call {
	return call{u, ch, s.staff(m), m.Permissions&(d.PermissionAdministrator|d.PermissionManageGuild) != 0, m.Permissions}
}

const denied = "This action is unavailable or you lack permission."
const failed = "Could not complete the operation. Check the configuration and permissions."

var help = map[string]string{"highlight": "post MESSAGE_ID · remove MESSAGE_ID",
	"room":    "rename NAME · limit 0–99 · public · locked · hidden · invite/block/transfer USER_ID · claim · gaming · casual · stream",
	"party":   "create GAME | MODE | tank:1,heal:1,dps:3 | MINUTES · join ID ROLE · leave ID · close ID · voice ID",
	"support": "panel · inbox · claim · add/remove USER_ID · close REASON · reopen · transcript",
	"staff":   "cases · warn/timeout/ban/unban USER_ID REASON · confirm · cancel",
	"notify":  "on/off twitch|events|releases|news|game:GAME · quiet START END (UTC) · digest · instant · clear",
	"event":   "create TITLE | UNIX_START | ROLE:COUNT | LOCATION | REPEAT_DAYS · cancel ID",
	"suggest": "post TEXT · status ID Reviewing/Planned/Done/Declined RESPONSE",
	"profile": "stats · leaderboard · games TEXT · forget confirm",
	"remind":  "MINUTES TEXT",
	"news":    "preview TEXT · publish · schedule MINUTES · edit MESSAGE_ID TEXT · tag NAME TEXT · get NAME",
	"stream":  "Current Twitch status", "links": "Community links",
}

func (s *Session) publishExtra() error {
	for k, v := range help {
		cmd := d.SlashCommandCreate{Name: k, Description: clip(v, 95), Options: []d.ApplicationCommandOption{d.ApplicationCommandOptionString{Name: "action", Description: clip(v, 95)}}}
		if _, e := s.c.Rest.CreateGuildCommand(s.c.ApplicationID, id(s.Guild), cmd); e != nil {
			return e
		}
	}
	for _, cmd := range []d.ApplicationCommandCreate{d.MessageCommandCreate{Name: "Report message"}, d.UserCommandCreate{Name: "Report user"}} {
		if _, e := s.c.Rest.CreateGuildCommand(s.c.ApplicationID, id(s.Guild), cmd); e != nil {
			return e
		}
	}
	return nil
}

type interaction interface {
	DeferCreateMessage(bool, ...rest.RequestOpt) error
	Token() string
}

func (s *Session) dispatch(e interaction, a call, k, x string) {
	if e.DeferCreateMessage(true) != nil {
		return
	}
	out := s.tr("Busy. Try again shortly.", "Опитай отново след малко.")
	select {
	case s.jobs <- struct{}{}:
		out = func() string {
			defer func() { <-s.jobs }()
			s.work.Lock()
			defer s.work.Unlock()
			return s.run(a, k, strings.TrimSpace(x))
		}()
	default:
	}
	out = clip(out, 1800)
	s.c.Rest.UpdateInteractionResponse(s.c.ApplicationID, e.Token(), d.MessageUpdate{Content: &out, AllowedMentions: &d.AllowedMentions{}})
}
func (s *Session) ticketForm() d.ModalCreate {
	cats := s.get("cfg:categories")
	if cats == "" {
		cats = "help,bug,issue,project"
	}
	return d.ModalCreate{CustomID: "cb:ticket", Title: s.tr("Support request", "Заявка за помощ"), Components: []d.LayoutComponent{d.NewLabel(clip("Category ("+cats+")", 44), d.NewShortTextInput("category")), d.NewLabel(s.tr("Details", "Подробности"), d.NewParagraphTextInput("body"))}}
}
func form(k, title string) d.ModalCreate {
	return d.ModalCreate{CustomID: "cb:" + k, Title: title, Components: []d.LayoutComponent{d.NewLabel("Details", d.NewParagraphTextInput("body"))}}
}
func (s *Session) button(e *events.ComponentInteractionCreate) {
	if e.GuildID() == nil || *e.GuildID() != id(s.Guild) || e.Member() == nil {
		return
	}
	k := e.Data.CustomID()
	if !strings.HasPrefix(k, "cb:") {
		return
	}
	k = k[3:]
	if k == "ticket" {
		e.Modal(s.ticketForm())
		return
	}
	name, args, _ := strings.Cut(k, " ")
	if name == "set" && e.Member().Permissions&(d.PermissionAdministrator|d.PermissionManageGuild) != 0 {
		e.Modal(form("setup "+args, "Configure "+args))
		return
	}
	if name == "ask" {
		e.Modal(form("room "+args, "Room "+args))
		return
	}
	if k == "room" {
		e.CreateMessage(s.roomPanel())
		return
	}
	if k == "resolve" {
		e.Modal(form("support close", "Resolution reason"))
		return
	}
	s.dispatch(e, s.actor(e.User().ID, e.Channel().ID(), e.Member()), name, args)
}
func (s *Session) modal(e *events.ModalSubmitInteractionCreate) {
	if e.GuildID() == nil || *e.GuildID() != id(s.Guild) || e.Member() == nil || !strings.HasPrefix(e.Data.CustomID, "cb:") {
		return
	}
	body, ok := e.Data.TextInput("body")
	if !ok || strings.TrimSpace(body.Value) == "" {
		return
	}
	k, args, _ := strings.Cut(e.Data.CustomID[3:], " ")
	if k == "ticket" {
		cat, ok := e.Data.TextInput("category")
		if !ok {
			return
		}
		args = cat.Value + " |"
	}
	s.dispatch(e, s.actor(e.User().ID, e.Channel().ID(), e.Member()), k, args+" "+clip(body.Value, 900))
}
func button(label, key string) d.ButtonComponent {
	return d.NewPrimaryButton(clip(label, 70), "cb:"+key)
}
func (s *Session) send(ch ID, text string, rows ...d.LayoutComponent) (ID, error) {
	m, err := s.c.Rest.CreateMessage(ch, d.MessageCreate{Content: clip(text, 1800), AllowedMentions: &d.AllowedMentions{}, Components: rows})
	if err != nil {
		return 0, err
	}
	return m.ID, nil
}
func (s *Session) edit(ch, msg ID, text string, rows ...d.LayoutComponent) error {
	text = clip(text, 1800)
	if rows == nil {
		rows = []d.LayoutComponent{}
	}
	_, err := s.c.Rest.UpdateMessage(ch, msg, d.MessageUpdate{Content: &text, Components: &rows, AllowedMentions: &d.AllowedMentions{}})
	return err
}
func (s *Session) run(a call, k, x string) string {
	parts := strings.Fields(x)
	op, arg := part(parts, 0), part(parts, 1)
	tail := strings.TrimSpace(strings.TrimPrefix(x, op))
	switch k {
	case "setup":
		if !a.admin {
			return denied
		}
		opts := strings.Fields("party ideas news live activity xp retention stream categories links status recruit highlights")
		if op == "confirm" {
			draft := s.get("setup:" + a.u.String())
			if draft == "" {
				return denied
			}
			key, v, _ := strings.Cut(draft, " ")
			if !has(opts, key) {
				return denied
			}
			if v == "off" {
				v = ""
			}
			if !s.put("cfg:"+key, v) {
				return failed
			}
			s.put("setup:"+a.u.String(), "")
			s.audit(a.u, "setup", key, v)
			return "Saved " + key
		}
		if op == "export" {
			b, _ := json.Marshal(s.Config)
			out := string(b)
			for _, key := range opts {
				out += "\n" + key + " = " + s.get("cfg:"+key)
			}
			return out
		}
		if !has(opts, op) || arg == "" {
			return "Choose " + strings.Join(opts, ", ") + ". Use /setup action:export for settings. Enter off to disable."
		}
		if len(tail) > 500 || strings.ContainsAny(tail, "\r\n") {
			return denied
		}
		if tail != "off" {
			switch op {
			case "categories":
				if len(tail) > 30 || strings.Contains(tail, "|") {
					return "Use up to 30 characters, comma-separated."
				}
			case "recruit":
				roles, e := s.c.Rest.GetRoles(id(s.Guild))
				if e != nil {
					return failed
				}
				valid := false
				for _, r := range roles {
					if !r.Managed && r.ID != id(s.Guild) && r.ID == id(tail) && r.Permissions&d.PermissionAdministrator == 0 {
						valid = true
					}
				}
				if !valid {
					return denied
				}
			case "party", "ideas", "news", "live", "status", "activity", "highlights":
				if op != "activity" && strings.Contains(tail, ",") {
					return denied
				}
				for _, v := range strings.Split(tail, ",") {
					ch, ok := s.c.Caches.Channel(id(v))
					if !ok || !safeSource(ch, id(s.Guild), id(s.Tickets)) || ch.GuildID() != id(s.Guild) || ch.Type() != d.ChannelTypeGuildText && !(op == "activity" && ch.Type() == d.ChannelTypeGuildVoice) || ch.ParentID() != nil && *ch.ParentID() == id(s.Tickets) {
						return "Use an existing public text channel ID, or voice ID for activity."
					}
				}
			case "retention":
				if num(arg) < 1 || num(arg) > 365 {
					return "Choose 1–365 days."
				}
			case "stream", "xp":
				if tail != "on" {
					return "Choose on or off."
				}
			}
		}
		s.put("setup:"+a.u.String(), clip(op+" "+tail, 600))
		return "Preview: " + clip(x, 600) + "\nUse /setup action:confirm to save. No channels will be created."
	case "highlight":
		return s.highlight(a, op, tail)
	case "room":
		return s.room(a, op, tail)
	case "ticket", "support":
		return s.support(a, k, op, tail, x)
	case "report":
		if !s.cool("report:"+a.u.String(), 60) {
			return "Please wait a minute."
		}
		return fmt.Sprintf("Staff report #%d", s.audit(a.u, "report", op, tail))
	case "staff":
		if op == "clear-missing" {
			return s.confirmMissing(a, tail)
		}
		if has(strings.Fields("lock unlock purge apply"), op) {
			return s.guard(a, op, tail)
		}
		return s.moderate(a, op, arg, tail)
	case "party", "event", "suggest":
		return s.community(a, k, op, tail)
	case "profile", "remind", "notify", "news":
		return s.personal(a, k, op, tail)
	case "stream":
		return "https://twitch.tv/NotKraziman\n" + s.get("stream")
	case "links":
		return "https://twitch.tv/NotKraziman\n" + s.get("cfg:links")
	}
	return denied
}
func (s *Session) cool(key string, seconds int) bool {
	r, e := s.db.Exec("INSERT INTO state VALUES(?,?,'1',unixepoch()) ON CONFLICT(g,k) DO UPDATE SET updated=unixepoch() WHERE updated<=unixepoch()-?", s.Guild, "cool:"+key, seconds)
	if e != nil {
		return false
	}
	n, _ := r.RowsAffected()
	return n == 1
}
