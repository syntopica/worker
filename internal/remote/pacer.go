package remote

import (
	"sync"
	"time"
)

// Pacer spaces out the requests of every slot that shares one OpenRouter key:
// the endpoint counts them per key. The zero value is ready to use.
type Pacer struct {
	mu   sync.Mutex
	next time.Time
}

// Claim takes the turn when it has come and returns zero; otherwise it returns
// how long to wait before asking again.
func (p *Pacer) Claim(now time.Time) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()

	if wait := p.next.Sub(now); wait > 0 {
		return wait
	}

	p.next = now.Add(minGap)

	return 0
}

// Rest gives nobody a turn for that long.
func (p *Pacer) Rest(now time.Time, wait time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if until := now.Add(wait); until.After(p.next) {
		p.next = until
	}
}
