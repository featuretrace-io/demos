package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"sync"
)

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// chaos is a process-wide fault mode. The demo sets it so every request sees
// the same incident, the way a downstream outage actually behaves.
type chaos struct {
	mu      sync.Mutex
	mode    string
	allowed map[string]bool
}

func newChaos(modes ...string) *chaos {
	allowed := map[string]bool{"off": true}
	for _, mode := range modes {
		allowed[mode] = true
	}
	return &chaos{mode: "off", allowed: allowed}
}

func (c *chaos) get() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mode
}

func (c *chaos) set(mode string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.allowed[mode] {
		return false
	}
	c.mode = mode
	return true
}
