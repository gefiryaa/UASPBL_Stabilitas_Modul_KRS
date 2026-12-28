// Package breaker: circuit breaker sederhana, satu per fakultas.
package breaker

import (
	"context"
	"sync"
	"time"
)

type Breaker struct {
	mu        sync.Mutex
	max       int
	cooldown  time.Duration
	fails     int
	openUntil time.Time
	probing   bool
}

func New(max int, cooldown time.Duration) *Breaker {
	return &Breaker{max: max, cooldown: cooldown}
}

// Wait menahan worker selama breaker terbuka. Pesan tidak di-nack, sehingga
// jatah delivery-limit tidak habis. Setelah cooldown hanya satu percobaan lewat.
func (b *Breaker) Wait(ctx context.Context) error {
	for {
		b.mu.Lock()
		ok := b.fails < b.max
		if !ok && !b.probing && time.Now().After(b.openUntil) {
			b.probing, ok = true, true
		}
		b.mu.Unlock()
		if ok {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func (b *Breaker) Done(failed bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.probing = false
	if !failed {
		b.fails = 0
		return
	}
	b.fails++
	if b.fails >= b.max {
		b.openUntil = time.Now().Add(b.cooldown)
	}
}

func (b *Breaker) Open() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.fails >= b.max
}
