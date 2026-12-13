package main

import (
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

// Only the extension mode opens this listener. It provides no access to
// timer controls, projects or settings. The public extension ID is an
// origin check for browsers, not authentication against local programs.
const (
	companionAddress = "127.0.0.1:41283"
	companionOrigin  = "chrome-extension://kefjjlabojegmfcagikkdfoeceplccnb"
	companionTTL     = 90 * time.Second
)

type presence struct {
	seen time.Time
	open bool
}
type companion struct {
	mu       sync.Mutex
	sessions map[string]presence
	server   *http.Server
}

func listenCompanion() (*companion, error) {
	l, err := net.Listen("tcp4", companionAddress)
	if err != nil {
		return nil, err
	}
	c := &companion{sessions: make(map[string]presence)}
	c.server = &http.Server{Handler: c, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: 4 * time.Second, MaxHeaderBytes: 4096}
	go c.server.Serve(l)
	return c, nil
}
func (c *companion) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Host != companionAddress || r.Method != "POST" || r.RequestURI != "/v1/presence" ||
		r.Header.Get("Origin") != companionOrigin || r.Header.Get("X-Lapdesk-Companion") != "1" ||
		r.Header.Get("Content-Type") != "application/json" || r.ContentLength < 0 || r.ContentLength > 80 {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if r.ContentLength == 0 {
		io.WriteString(w, "Lapdesk companion 1")
		return
	}
	var payload struct {
		ID   string
		Open *bool
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 80))
	d.DisallowUnknownFields()
	if d.Decode(&payload) != nil || d.Decode(new(any)) != io.EOF || payload.Open == nil || len(payload.ID) != 32 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if _, err := hex.DecodeString(payload.ID); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.prune(now)
	if _, exists := c.sessions[payload.ID]; !exists && len(c.sessions) >= 32 {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	c.sessions[payload.ID] = presence{now, *payload.Open}
	w.WriteHeader(http.StatusNoContent)
}
func (c *companion) prune(now time.Time) {
	for id, p := range c.sessions {
		if now.Sub(p.seen) >= companionTTL || now.UnixMilli()-p.seen.UnixMilli() >= companionTTL.Milliseconds() {
			delete(c.sessions, id)
		}
	}
}
func (c *companion) state(now time.Time) (connected, open bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prune(now)
	for _, p := range c.sessions {
		open = open || p.open
	}
	return len(c.sessions) > 0, open
}
