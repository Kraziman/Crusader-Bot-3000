package main

import (
	"encoding/json"
	"fmt"
	d "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (f *fake) CreateGuildScheduledEvent(g ID, x d.GuildScheduledEventCreate, opts ...rest.RequestOpt) (*d.GuildScheduledEvent, error) {
	return &d.GuildScheduledEvent{ID: 5}, nil
}
func (f *fake) AddReaction(ch, m ID, emoji string, opts ...rest.RequestOpt) error { return nil }
func (f *fake) GetRoles(g ID, opts ...rest.RequestOpt) ([]d.Role, error) {
	return []d.Role{{ID: 400, Position: 20}, {ID: 99, Position: 15}, {ID: 10, Position: 1}}, nil
}
func (f *fake) GetMember(g, u ID, opts ...rest.RequestOpt) (*d.Member, error) {
	return &d.Member{GuildID: g, User: d.User{ID: u}, RoleIDs: []ID{u}}, nil
}
func (f *fake) UpdatePermissionOverwrite(ch, id ID, p d.PermissionOverwriteUpdate, opts ...rest.RequestOpt) error {
	return nil
}
func (f *fake) DeletePermissionOverwrite(ch, id ID, opts ...rest.RequestOpt) error { return nil }
func (f *fake) GetMessages(ch, a, b, c ID, limit int, opts ...rest.RequestOpt) ([]d.Message, error) {
	return []d.Message{{ID: 12}, {ID: 13}, {ID: 14, Pinned: true}}, nil
}
func (f *fake) BulkDeleteMessages(ch ID, ids []ID, opts ...rest.RequestOpt) error {
	f.deleted = ids
	return nil
}
func (f *fake) CreateGuildCommand(a, g ID, cmd d.ApplicationCommandCreate, opts ...rest.RequestOpt) (d.ApplicationCommand, error) {
	_, e := json.Marshal(cmd)
	if e == nil {
		f.edited++
	}
	return nil, e
}
func TestRegistrationAndPanels(t *testing.T) {
	s, f := fixture(t)
	if err := s.publishExtra(); err != nil || f.edited != len(help)+2 {
		t.Fatal(err, f.edited)
	}
	for _, v := range []any{s.setupPanel(), s.roomPanel(), s.ticketForm()} {
		b, e := json.Marshal(v)
		if e != nil || !strings.Contains(string(b), "components") {
			t.Fatal(e)
		}
	}
}
func TestPersistenceAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "restart.db")
	a, e := openDB(path)
	if e != nil {
		t.Fatal(e)
	}
	s := Session{db: a.db, Config: Config{Guild: guild}}
	s.put("cfg:party", "88")
	s.remember("ticket", 2, 3, "4")
	s.enqueue("abc", "2", "news", 1)
	a.db.Close()
	b, e := openDB(path)
	if e != nil {
		t.Fatal(e)
	}
	defer b.db.Close()
	s.db = b.db
	s.enqueue("abc", "2", "news", 1)
	var n int
	s.db.QueryRow("select count(*) from deliveries").Scan(&n)
	ch, e := s.lookup("ticket", 2)
	if s.get("cfg:party") != "88" || n != 1 || e != nil || ch != 3 {
		t.Fatal("state not durable")
	}
}
func TestTemplatesAndIdeas(t *testing.T) {
	s, f := fixture(t)
	a := call{u: 10, admin: true, staff: true}
	for _, k := range []string{"ideas", "news", "party"} {
		s.put("cfg:"+k, "88")
	}
	now := time.Now()
	x := s.run(a, "event", fmt.Sprintf("create Raid | %d | Tank:1,DPS:3 | Tavern | 7", now.Unix()+600))
	if !strings.HasPrefix(x, "Published") {
		t.Fatal(x)
	}
	s.parties(now.Unix() + 620)
	if len(s.keys("party:")) != 2 {
		t.Fatal("no repeat")
	}
	if !strings.HasPrefix(s.run(a, "suggest", "post New channel"), "Submitted") {
		t.Fatal("suggestion")
	}
	mid := strings.TrimPrefix(s.keys("idea:")[0], "idea:")
	if s.run(a, "suggest", "status "+mid+" Planned Next week") != "Updated." {
		t.Fatal("review")
	}
	s.run(a, "news", "preview Welcome")
	s.run(a, "news", "publish")
	s.deliver(now.Add(time.Second))
	if len(f.sent) != 4 {
		t.Fatal("unexpected posts", len(f.sent))
	}
	if s.run(a, "news", "edit 24 Hello") != "Edited." || s.run(a, "news", "edit 23 No") != denied {
		t.Fatal("edit ownership")
	}
}
func TestDigest(t *testing.T) {
	s, f := fixture(t)
	a := call{u: 20}
	for _, x := range []string{"on twitch", "on news", "quiet 18 21", "digest"} {
		s.run(a, "notify", x)
	}
	s.broadcast("twitch", "a", "live", 0)
	s.broadcast("news", "b", "post", 0)
	now := time.Date(2030, 1, 1, 18, 0, 0, 0, time.UTC)
	s.deliver(now)
	if len(f.sent) != 0 {
		t.Fatal("quiet")
	}
	s.deliver(now.Add(3 * time.Hour))
	s.deliver(now.Add(3 * time.Hour))
	if len(f.sent) != 1 || !strings.Contains(f.sent[0].Content, "live") || !strings.Contains(f.sent[0].Content, "post") {
		t.Fatal("digest", f.sent)
	}
}
func TestRooms(t *testing.T) {
	s, f := fixture(t)
	s.remember("voice", 10, 901, "300")
	ch := ID(901)
	s.c.Caches.AddVoiceState(d.VoiceState{GuildID: id(guild), ChannelID: &ch, UserID: 10})
	a := call{u: 10}
	for _, x := range []string{"rename Raid", "limit 5", "locked", "hidden", "public", "gaming", "casual", "invite 12", "block 12"} {
		if r := s.run(a, "room", x); r != "Room updated." && r != "Access updated." {
			t.Fatal(x, r)
		}
	}
	if s.run(a, "room", "block 400") != denied || s.run(a, "room", "stream") != denied || f.patch == nil {
		t.Fatal("room protection")
	}
}
func TestPublicAndGuard(t *testing.T) {
	s, f := fixture(t)
	g := id(guild)
	s.put("cfg:recruit", "777")
	s.c.Caches.AddRole(d.Role{GuildID: g, ID: 777, Permissions: d.PermissionViewChannel})
	var ch d.GuildTextChannel
	json.Unmarshal([]byte(fmt.Sprintf(`{"id":"555","type":0,"guild_id":"%s"}`, g)), &ch)
	s.c.Caches.AddChannel(ch)
	if s.public(900) || !s.public(555) || safeSource(ch, 1, 0) {
		t.Fatal("channel scope")
	}
	a := call{u: 400, ch: 555, staff: true, admin: true, perm: d.PermissionAdministrator}
	s.run(a, "staff", "purge 3")
	if len(f.deleted) > 0 {
		t.Fatal("preview was destructive")
	}
	if !strings.HasPrefix(s.run(a, "staff", "apply"), "Completed") || len(f.deleted) != 2 || s.run(a, "staff", "apply") != denied {
		t.Fatal("batch or replay", f.deleted)
	}
	if !strings.HasPrefix(s.run(a, "staff", "warn 10 test"), "Review") || !strings.HasPrefix(s.run(a, "staff", "confirm"), "Case") {
		t.Fatal("warn")
	}
	s.run(a, "staff", "ban 400 invalid")
	if s.run(a, "staff", "confirm") != denied {
		t.Fatal("self target")
	}
}
func TestJoinAlert(t *testing.T) {
	s, _ := fixture(t)
	t.Setenv("CB_JOIN_ALERTS", "1")
	for range 12 {
		s.join(&events.GuildMemberJoin{GenericGuildMember: &events.GenericGuildMember{GuildID: id(guild)}})
	}
	if !strings.Contains(s.run(call{staff: true}, "staff", "cases"), "join burst") {
		t.Fatal("alert missing")
	}
}
