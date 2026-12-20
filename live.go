package main

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// Publish only committed changes. Slow clients reconnect and reload history.
func (s *server) commit(tx *sql.Tx, ids map[int]bool, event any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	check(tx.Commit())
	for ch, id := range s.clients {
		if ids[id] {
			select {
			case ch <- event:
			default:
				delete(s.clients, ch)
				close(ch)
			}
		}
	}
}

func (s *server) live(w http.ResponseWriter, r *http.Request, u session) {
	conn, e := websocket.Accept(w, r, nil)
	if e != nil {
		return
	}
	defer conn.CloseNow()
	ch := make(chan any, 64)
	s.mu.Lock()
	s.clients[ch] = u.ID
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.clients, ch); s.mu.Unlock() }()
	ctx, cancel := context.WithDeadline(r.Context(), u.ExpiresAt.Time)
	defer cancel()
	ctx = conn.CloseRead(ctx)
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	write := func(v any) error {
		c, stop := context.WithTimeout(ctx, 5*time.Second)
		defer stop()
		if v == nil {
			return conn.Ping(c)
		}
		return wsjson.Write(c, conn, v)
	}
	if write(map[string]bool{"ready": true}) != nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if write(nil) != nil {
				return
			}
		case v, ok := <-ch:
			if !ok || write(v) != nil {
				return
			}
		}
	}
}
