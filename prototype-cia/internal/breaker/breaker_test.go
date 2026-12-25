package breaker

import (
	"context"
	"testing"
	"time"
)

func allowed(b *Breaker, d time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return b.Wait(ctx) == nil
}

func TestBreaker(t *testing.T) {
	b := New(3, 200*time.Millisecond)
	for range 3 {
		b.Done(true)
	}
	if !b.Open() || allowed(b, 50*time.Millisecond) {
		t.Fatal("harus terbuka dan menahan")
	}
	if !allowed(b, time.Second) {
		t.Fatal("satu percobaan harus lewat setelah cooldown")
	}
	if allowed(b, 50*time.Millisecond) {
		t.Fatal("percobaan kedua harus ditahan")
	}
	b.Done(true) // percobaan gagal: terbuka lagi
	if allowed(b, 50*time.Millisecond) {
		t.Fatal("harus terbuka lagi")
	}
	if !allowed(b, time.Second) {
		t.Fatal("percobaan setelah cooldown")
	}
	b.Done(false)
	if b.Open() || !allowed(b, 50*time.Millisecond) {
		t.Fatal("harus tertutup")
	}
}
