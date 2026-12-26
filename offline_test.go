package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	d "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fake struct {
	rest.Rest
	created []d.GuildChannelCreate
	sent    []d.MessageCreate
	edited  int
	deleted []ID
	patch   d.ChannelUpdate
}

func (f *fake) CreateGuildChannel(g ID, x d.GuildChannelCreate, _ ...rest.RequestOpt) (d.GuildChannel, error) {
	f.created = append(f.created, x)
	return channel("ticket", 900, g, 500), nil
}
func (f *fake) CreateMessage(ch ID, x d.MessageCreate, _ ...rest.RequestOpt) (*d.Message, error) {
	f.sent = append(f.sent, x)
	return &d.Message{ID: ID(len(f.sent) + 20)}, nil
}
func (f *fake) UpdateMessage(ch, m ID, x d.MessageUpdate, _ ...rest.RequestOpt) (*d.Message, error) {
	f.edited++
	return &d.Message{ID: m}, nil
}
func (f *fake) UpdateChannel(ch ID, x d.ChannelUpdate, _ ...rest.RequestOpt) (d.Channel, error) {
	f.patch = x
	return nil, nil
}
func (f *fake) CreateDMChannel(u ID, _ ...rest.RequestOpt) (*d.DMChannel, error) {
	return &d.DMChannel{}, nil
}
func (f *fake) DeleteChannel(ch ID, _ ...rest.RequestOpt) error {
	f.deleted = append(f.deleted, ch)
	return nil
}
func channel(kind string, ch, g, parent ID) d.GuildChannel {
	data := fmt.Sprintf(`{"id":"%s","guild_id":"%s","parent_id":"%s","type":%d,"permission_overwrites":[{"id":"%s","type":0,"allow":"0","deny":"1024"},{"id":"10","type":1,"allow":"1024","deny":"0"}]}`, ch, g, parent, map[string]int{"ticket": 0, "voice": 2, "category": 4}[kind], g)
	var x d.UnmarshalChannel
	if err := json.Unmarshal([]byte(data), &x); err != nil {
		panic(err)
	}
	return x.Channel.(d.GuildChannel)
}
func fixture(t testing.TB) (*Session, *fake) {
	a, e := openDB(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { a.db.Close() })
	c := cache.New(cache.WithCaches(cache.FlagRoles, cache.FlagGuilds, cache.FlagVoiceStates, cache.FlagChannels))
	f := &fake{}
	s := &Session{Config: Config{Guild: guild, Voice: "300", Entry: "301", Tickets: "500", Staff: "400"}, db: a.db, c: &bot.Client{ApplicationID: 99, Caches: c, Rest: f}}
	c.AddGuild(d.CacheGuild{Guild: d.Guild{ID: id(guild)}})
	for _, n := range []ID{300, 500} {
		c.AddChannel(channel("category", n, id(guild), 0))
	}
	c.AddChannel(channel("ticket", 900, id(guild), 500))
	c.AddChannel(channel("voice", 901, id(guild), 300))
	return s, f
}
func TestPrivateTicketRace(t *testing.T) {
	s, f := fixture(t)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.ticket(10) != "<#900>" {
				t.Error("wrong ticket")
			}
		}()
	}
	wg.Wait()
	if len(f.created) != 1 {
		t.Fatal("duplicate creation")
	}
	o := f.created[0].(d.GuildTextChannelCreate).PermissionOverwrites
	if len(o) != 4 || o[0].ID() != id(guild) || o[0].(d.RolePermissionOverwrite).Deny&d.PermissionViewChannel == 0 || o[1].ID() != 400 || o[2].ID() != 10 || o[3].ID() != 99 {
		t.Fatal("ticket isolation")
	}
	a := call{u: 10, ch: 900}
	if s.run(a, "support", "claim") != denied {
		t.Fatal("unauthorised claim")
	}
	a.staff = true
	for _, action := range []string{"claim", "close resolved", "reopen"} {
		if !strings.HasPrefix(s.run(a, "support", action), "Updated") {
			t.Fatal(action)
		}
		if action == "close resolved" && s.owner("ticket", 900) != 0 {
			t.Fatal("closed ticket blocks future request")
		}
	}
	a.ch = 901
	if s.run(a, "support", "close outside") != denied {
		t.Fatal("foreign channel")
	}
}
func TestClaimRace(t *testing.T) {
	s, _ := fixture(t)
	if err := s.remember("voice", 1, 901, "300"); err != nil {
		t.Fatal(err)
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 2; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.transfer(901, 1, ID(i)) {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 || !s.managed(901) || s.managed(900) || s.managed(301) {
		t.Fatal("ownership boundary")
	}
}
func TestQueueRace(t *testing.T) {
	s, _ := fixture(t)
	s.put("cfg:party", "88")
	p := Party{Host: 20, Channel: 88, Message: 11, Slots: slots("tank:1,heal:1,dps:3"), Queue: map[string][]string{}, Until: time.Now().Unix() + 100}
	s.save("party:1", p)
	var wg sync.WaitGroup
	for i := 1; i <= 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.work.Lock()
			defer s.work.Unlock()
			s.run(call{u: ID(i)}, "party", "join 1 tank")
		}()
	}
	wg.Wait()
	var got Party
	if json.Unmarshal([]byte(s.get("party:1")), &got) != nil || len(got.Queue["tank"]) != 16 {
		t.Fatal("queue loss")
	}
	q := got.Queue["tank"]
	next := q[1]
	if got.change(q[0], "join", "heal") || !got.change(q[0], "leave", "") || got.Queue["tank"][0] != next {
		t.Fatal("waitlist")
	}
	s.parties(p.Until)
	if s.run(call{u: 5}, "party", "join 1 heal") != "Registration closed." {
		t.Fatal("expired")
	}
}
func TestAggregatesAndDeletion(t *testing.T) {
	s, _ := fixture(t)
	s.put("cfg:activity", "5")
	s.put("cfg:xp", "on")
	s.count("10", "5", 1, 0)
	s.count("10", "5", 1, 0)
	s.count("10", "6", 10, 0)
	if x := s.stats("10"); !strings.Contains(x, "2 messages • 0 voice min • 1 XP") {
		t.Fatal(x)
	}
	s.put("sub:10:news", "on")
	s.put("sub:11:news", "on")
	if !s.forget("10") || s.get("sub:10:news") != "" || s.get("sub:11:news") != "on" || !strings.Contains(s.stats("10"), "0 messages") {
		t.Fatal("erasure scope")
	}
}
func TestDelivery(t *testing.T) {
	s, f := fixture(t)
	if !quiet("22 7", 23) || !quiet("22 7", 2) || quiet("22 7", 7) || quiet("10 14", 9) {
		t.Fatal("quiet boundaries")
	}
	s.put("sub:10:events", "on")
	s.put("sub:11:events", "off")
	for range 2 {
		s.broadcast("events", "1", "test", 1)
		s.deliver(time.Now())
	}
	if len(f.sent) != 1 {
		t.Fatal("duplicate or unrequested delivery")
	}
}
func TestStaffChecks(t *testing.T) {
	s, _ := fixture(t)
	a := call{u: 1}
	for _, k := range []string{"setup", "staff", "support"} {
		if s.run(a, k, "export") != denied {
			t.Fatal(k)
		}
	}
	a.staff = true
	if !strings.Contains(s.run(a, "staff", "ban 10 spam"), "Review") || s.run(a, "staff", "confirm") != denied || s.run(a, "staff", "confirm") != denied {
		t.Fatal("confirmation replay")
	}
	a.admin = true
	s.run(a, "setup", "xp on")
	if s.get("cfg:xp") != "" {
		t.Fatal("preview")
	}
	s.run(a, "setup", "confirm")
	if s.get("cfg:xp") != "on" {
		t.Fatal("confirmation")
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestFeedDedup(t *testing.T) {
	s, f := fixture(t)
	s.put("cfg:live", "90")
	s.put("sub:10:releases", "on")
	old := feedClient
	defer func() { feedClient = old }()
	online := true
	feedClient = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		body := `{"data":[{"id":"123","game_name":"Game","title":"Test"}]}`
		if !online {
			body = `{"data":[]}`
		}
		if r.URL.Host == "api.github.com" {
			if r.Header.Get("Authorization") != "" {
				t.Fatal("auth leaked")
			}
			body = `{"id":7,"tag_name":"v1","html_url":"https://github.com/test/repo/releases/tag/v1"}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	ctx := context.Background()
	for range 2 {
		s.streamState(ctx)
		s.release(ctx, "test/repo")
	}
	online = false
	s.streamState(ctx)
	s.deliver(time.Now())
	if len(f.sent) != 2 || f.edited != 1 || s.get("stream") != "Offline" {
		t.Fatal(len(f.sent), f.edited)
	}
}
func BenchmarkQueue(b *testing.B) {
	for range b.N {
		p := Party{Slots: slots("tank:1,heal:1,dps:3"), Queue: map[string][]string{}}
		p.change("1", "join", "tank")
		p.card("1")
	}
}
