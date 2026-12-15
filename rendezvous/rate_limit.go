package rendezvous

import (
	"sync"
	"time"
)

const requestsPerMinute = 600
const maxTrackedClients = 4096
const staleClientCleanupInterval = time.Second

type rateEntry struct {
	window time.Time
	count  int
}

type rateLimiter struct {
	mu          sync.Mutex
	clients     map[string]rateEntry
	lastCleanup time.Time
}

var requestLimiter = rateLimiter{clients: make(map[string]rateEntry)}

func (l *rateLimiter) Allow(client string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	entry, exists := l.clients[client]
	if !exists && len(l.clients) >= maxTrackedClients {
		if l.lastCleanup.IsZero() || now.Sub(l.lastCleanup) >= staleClientCleanupInterval {
			for key, value := range l.clients {
				if now.Sub(value.window) >= time.Minute {
					delete(l.clients, key)
				}
			}
			l.lastCleanup = now
		}
		if len(l.clients) >= maxTrackedClients {
			return false
		}
	}
	if !exists || entry.window.IsZero() || now.Sub(entry.window) >= time.Minute {
		entry = rateEntry{window: now}
	}
	entry.count++
	l.clients[client] = entry
	return entry.count <= requestsPerMinute
}
