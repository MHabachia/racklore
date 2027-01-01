package auth

import (
	"sync"
	"time"
)

// limiter zählt Versuche je Schlüssel in einem festen Zeitfenster.
// Der Zustand liegt im Speicher: Ein Neustart setzt ihn zurück, was für eine Instanz genügt.
type limiter struct {
	mu     sync.Mutex
	window time.Duration
	now    func() time.Time
	hits   map[string]*bucket
}

type bucket struct {
	count int
	until time.Time
}

const maxBuckets = 10_000

func newLimiter(window time.Duration, now func() time.Time) *limiter {
	return &limiter{window: window, now: now, hits: map[string]*bucket{}}
}

// allow zählt den Versuch sofort, damit parallele Anfragen das Limit nicht umgehen.
func (l *limiter) allow(key string, limit int) (ok bool, retry time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b := l.hits[key]
	if b == nil || !now.Before(b.until) {
		if len(l.hits) >= maxBuckets {
			l.prune(now)
		}
		b = &bucket{until: now.Add(l.window)}
		l.hits[key] = b
	}
	if b.count >= limit {
		return false, b.until.Sub(now)
	}
	b.count++
	return true, 0
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

func (l *limiter) prune(now time.Time) {
	for k, b := range l.hits {
		if !now.Before(b.until) {
			delete(l.hits, k)
		}
	}
	// Reicht das nicht, läuft gerade ein breiter Angriff. Beliebige Einträge verwerfen,
	// damit der Speicher begrenzt bleibt.
	for k := range l.hits {
		if len(l.hits) < maxBuckets {
			return
		}
		delete(l.hits, k)
	}
}
