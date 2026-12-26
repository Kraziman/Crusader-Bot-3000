package main

import (
	"fmt"
	"strings"
	"time"
)

func (s *Session) digest(now time.Time, q []delivery) []delivery {
	batches := map[string][]delivery{}
	var rest []delivery
	for _, x := range q {
		if !strings.HasPrefix(x.k, "feed:") || s.get("digest:"+x.u) != "digest" {
			rest = append(rest, x)
			continue
		}
		hour := 18
		for quiet(s.get("quiet:"+x.u), hour) {
			hour = (hour + 1) % 24
		}
		if now.Hour() != hour || s.get("digest-day:"+x.u) == now.Format("2006-01-02") {
			s.db.Exec("UPDATE deliveries SET due=? WHERE g=? AND k=? AND u=?", now.Unix()+600, s.Guild, x.k, x.u)
			continue
		}
		batches[x.u] = append(batches[x.u], x)
	}
	for u, batch := range batches {
		tx, e := s.db.Begin()
		if e != nil {
			continue
		}
		var plain []string
		for _, x := range batch {
			r, e := tx.Exec("UPDATE deliveries SET status='bundled',body='' WHERE g=? AND k=? AND u=? AND status='pending'", s.Guild, x.k, u)
			if e == nil {
				if n, _ := r.RowsAffected(); n == 1 {
					plain = append(plain, clip(x.body, 180))
				}
			}
			if len(plain) == 8 {
				break
			}
		}
		if len(plain) == 0 {
			tx.Rollback()
			continue
		}
		day := now.Format("2006-01-02")
		body := fmt.Sprintf("Daily digest • %s\n%s", day, strings.Join(plain, "\n"))
		_, e = tx.Exec("INSERT INTO deliveries(g,k,u,body,due) VALUES(?,?,?,?,?)", s.Guild, "digest:"+day, u, body, now.Unix())
		if e == nil {
			_, e = tx.Exec("INSERT OR REPLACE INTO state VALUES(?,?,?,unixepoch())", s.Guild, "digest-day:"+u, day)
		}
		if e != nil {
			tx.Rollback()
			continue
		}
		if tx.Commit() == nil {
			rest = append(rest, delivery{"digest:" + day, u, body})
		}
	}
	return rest
}
