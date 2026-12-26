package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/gorilla/websocket"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

var feedClient = &http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func readFeed(ctx context.Context, endpoint string, body any, result any) error {
	method := "GET"
	var data []byte
	if body != nil {
		method = "POST"
		data, _ = json.Marshal(body)
	}
	r, e := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(data))
	if e != nil {
		return e
	}
	if r.URL.Host == "api.twitch.tv" {
		r.Header.Set("Client-Id", os.Getenv("TWITCH_CLIENT_ID"))
		r.Header.Set("Authorization", "Bearer "+os.Getenv("TWITCH_USER_TOKEN"))
		r.Header.Set("Content-Type", "application/json")
	}
	resp, e := feedClient.Do(r)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("feed refused request")
	}
	if result != nil {
		return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(result)
	}
	return nil
}

var repoPattern = regexp.MustCompile("^[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+$")

func (s *Session) release(ctx context.Context, repo string) {
	if !repoPattern.MatchString(repo) || strings.Contains(repo, "..") {
		return
	}
	var r struct {
		ID                int64
		Tag               string `json:"tag_name"`
		URL               string `json:"html_url"`
		Body              string
		Draft, Prerelease bool
	}
	if readFeed(ctx, "https://api.github.com/repos/"+repo+"/releases/latest", nil, &r) != nil || r.ID == 0 || r.Draft || r.Prerelease || !strings.HasPrefix(r.URL, "https://github.com/"+repo+"/releases/") {
		return
	}
	key := "release:" + r.URL
	if s.get(key) != "" {
		return
	}
	s.broadcast("releases", key, r.Tag+" "+r.URL+"\n"+clip(r.Body, 700), time.Now().Unix())
	s.put(key, "sent")
}
func (s *Session) streamState(ctx context.Context) error {
	var r struct {
		Data []struct {
			ID, Title string
			Game      string `json:"game_name"`
		}
	}
	if e := readFeed(ctx, "https://api.twitch.tv/helix/streams?user_login=notkraziman", nil, &r); e != nil {
		return e
	}
	ch := id(s.get("cfg:live"))
	if ch == 0 {
		return nil
	}
	if len(r.Data) == 0 {
		s.put("stream", "Offline")
		old := s.get("broadcast")
		if old != "" {
			m := id(s.get("card:" + old))
			if m != 0 {
				if e := s.edit(ch, m, "Stream ended • https://twitch.tv/NotKraziman"); e != nil {
					return e
				}
			}
			s.put("broadcast", "")
		}
		return nil
	}
	v := r.Data[0]
	if v.ID == "" {
		return nil
	}
	body := "NotKraziman is live • " + v.Game + "\n" + v.Title + "\nhttps://twitch.tv/NotKraziman"
	s.put("stream", body)
	key := "card:" + v.ID
	if s.get(key) != "" {
		return nil
	}
	m, e := s.send(ch, body)
	if e != nil {
		return e
	}
	s.put(key, m.String())
	s.put("broadcast", v.ID)
	s.broadcast("twitch", v.ID, body, time.Now().Unix())
	return nil
}

type envelope struct {
	Metadata struct {
		Type string `json:"message_type"`
	}
	Payload struct {
		Session struct {
			ID   string
			URL  string `json:"reconnect_url"`
			Keep int    `json:"keepalive_timeout_seconds"`
		}
	}
}

func (s *Session) eventsub(ctx context.Context) error {
	var u struct{ Data []struct{ ID string } }
	if e := readFeed(ctx, "https://api.twitch.tv/helix/users?login=notkraziman", nil, &u); e != nil || len(u.Data) != 1 {
		return errors.New("Twitch user unavailable")
	}
	addr := "wss://eventsub.wss.twitch.tv/ws"
	var conn *websocket.Conn
	defer func() {
		if conn != nil {
			conn.Close()
		}
	}()
	keep := 20 * time.Second
	for ctx.Err() == nil {
		c, _, e := websocket.DefaultDialer.DialContext(ctx, addr, nil)
		if e != nil {
			return e
		}
		c.SetReadLimit(1 << 20)
		c.SetReadDeadline(time.Now().Add(10 * time.Second))
		var hello envelope
		if c.ReadJSON(&hello) != nil || hello.Metadata.Type != "session_welcome" {
			c.Close()
			return errors.New("Twitch welcome missing")
		}
		session := hello.Payload.Session
		if session.Keep > 0 {
			keep = time.Duration(session.Keep+8) * time.Second
		}
		if conn != nil {
			conn.Close()
			conn = c
		} else {
			conn = c
			for _, kind := range []string{"stream.online", "stream.offline"} {
				req := map[string]any{"type": kind, "version": "1", "condition": map[string]string{"broadcaster_user_id": u.Data[0].ID}, "transport": map[string]string{"method": "websocket", "session_id": session.ID}}
				if e := readFeed(ctx, "https://api.twitch.tv/helix/eventsub/subscriptions", req, nil); e != nil {
					return e
				}
			}
		}
		if err := s.streamState(ctx); err != nil {
			return err
		}
		for ctx.Err() == nil {
			c.SetReadDeadline(time.Now().Add(keep))
			var msg envelope
			if e := c.ReadJSON(&msg); e != nil {
				return e
			}
			switch msg.Metadata.Type {
			case "notification":
				if err := s.streamState(ctx); err != nil {
					return err
				}
			case "revocation":
				return errors.New("Twitch authorization revoked")
			case "session_reconnect":
				v, e := url.Parse(msg.Payload.Session.URL)
				if e != nil || v.Scheme != "wss" || v.Host != "eventsub.wss.twitch.tv" {
					return errors.New("unexpected Twitch host")
				}
				addr = v.String()
			default:
				continue
			}
			if msg.Metadata.Type == "session_reconnect" {
				break
			}
		}
	}
	return ctx.Err()
}
func (s *Session) feeds(ctx context.Context) {
	if repo := os.Getenv("CB_PUBLIC_RELEASES"); repo != "" {
		go func() {
			for ctx.Err() == nil {
				s.release(ctx, repo)
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Hour):
				}
			}
		}()
	}
	if os.Getenv("TWITCH_CLIENT_ID") == "" || os.Getenv("TWITCH_USER_TOKEN") == "" {
		return
	}
	for ctx.Err() == nil {
		if id(s.get("cfg:live")) != 0 {
			if e := s.eventsub(ctx); e != nil && ctx.Err() == nil {
				s.notice.Store("Twitch unavailable. Check authorization.")
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Minute):
		}
	}
}
