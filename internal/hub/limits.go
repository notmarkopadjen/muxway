package hub

import (
	"sync"
	"time"
)

// Failed authentications per client address, and request rates per token.
const (
	failWindow   = 10 * time.Minute
	failLimit    = 10
	lockout      = 10 * time.Minute
	tokenRate    = 20 // requests per second
	tokenBurst   = 40
	clipRate     = 0.2 // spoken clips per second: one every five seconds
	clipBurst    = 1
	createRate   = 0.5 // panes or sessions made per second: one every two seconds
	laterRate    = 5.0 // panes parked or woken per second
	laterBurst   = 5.0
	deskRateS    = deskRate // the desk written, per second per principal
	deskBurstS   = deskBurst
	coloursRate  = deskRate // the colour map written, per second per principal
	coloursBurst = deskBurst
	createBurst  = 1
	pairAttempts = 3
)

type limiter struct {
	mu      sync.Mutex
	fails   map[string][]time.Time
	locked  map[string]time.Time
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	at     time.Time
}

// take refills the bucket at rate per second up to burst and takes one.
func (b *bucket) take(rate, burst float64) bool {
	now := time.Now()
	if b.at.IsZero() {
		b.tokens = burst
	}
	b.tokens = min(burst, b.tokens+now.Sub(b.at).Seconds()*rate)
	b.at = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func newLimiter() *limiter {
	return &limiter{fails: map[string][]time.Time{}, locked: map[string]time.Time{}, buckets: map[string]*bucket{}}
}

func (l *limiter) isLocked(addr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	until, ok := l.locked[addr]
	if ok && time.Now().Before(until) {
		return true
	}
	delete(l.locked, addr)
	return false
}

// lockedOut lists the addresses locked out now.
func (l *limiter) lockedOut() map[string]time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := map[string]time.Time{}
	now := time.Now()
	for addr, until := range l.locked {
		if now.Before(until) {
			out[addr] = until
		}
	}
	return out
}

// unlock lifts a lockout and forgets the address's failures.
func (l *limiter) unlock(addr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, was := l.locked[addr]
	delete(l.locked, addr)
	delete(l.fails, addr)
	return was
}

// fail records a failed authentication and locks the address out after
// failLimit failures within failWindow.
func (l *limiter) fail(addr string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	recent := l.fails[addr][:0]
	for _, t := range l.fails[addr] {
		if now.Sub(t) < failWindow {
			recent = append(recent, t)
		}
	}
	recent = append(recent, now)
	l.fails[addr] = recent
	if len(recent) >= failLimit {
		l.locked[addr] = now.Add(lockout)
		delete(l.fails, addr)
	}
}

// allow takes one request from the token's bucket.
func (l *limiter) allow(tokenID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[tokenID]
	if !ok {
		b = &bucket{}
		l.buckets[tokenID] = b
	}
	return b.take(tokenRate, tokenBurst)
}

// allowClip takes one spoken clip from the token's own, slower bucket.
func (l *limiter) allowClip(tokenID string) bool {
	return l.allowNamed("clip:"+tokenID, clipRate, clipBurst)
}

// allowCreate takes one pane or session creation; a refused one costs
// the slot as much as one that went through.
func (l *limiter) allowCreate(tokenID string) bool {
	return l.allowNamed("create:"+tokenID, createRate, createBurst)
}

// allowDesk takes one write of the desk.
func (l *limiter) allowDesk(tokenID string) bool {
	return l.allowNamed("desk:"+tokenID, deskRateS, deskBurstS)
}

// allowColours takes one write of the colour map.
func (l *limiter) allowColours(tokenID string) bool {
	return l.allowNamed("colours:"+tokenID, coloursRate, coloursBurst)
}

// allowLater takes one parking or waking of a pane.
func (l *limiter) allowLater(tokenID string) bool {
	return l.allowNamed("later:"+tokenID, laterRate, laterBurst)
}

func (l *limiter) allowNamed(key string, rate, burst float64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{}
		l.buckets[key] = b
	}
	return b.take(rate, burst)
}
