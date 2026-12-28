package test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"krs/internal/breaker"
	"krs/internal/queue"
	"krs/internal/store"
)

// duaFakultas: mahasiswa m1 di fakultas A, m2 di fakultas B.
func duaFakultas(t *testing.T, poolA *sql.DB) (*env, func()) {
	e := setup(t, 2, 40, false)
	_, err := e.db.Exec(`UPDATE mahasiswa SET fakultas='B' WHERE nim='m2'`)
	check(t, err)
	ch, err := e.conn.Channel()
	check(t, err)
	check(t, queue.Declare(ch, e.prefix, "B"))
	e.Pools = map[string]*store.Store{"A": {DB: poolA}, "B": e.Store}
	e.Breakers = map[string]*breaker.Breaker{
		"A": breaker.New(3, time.Minute), "B": breaker.New(3, time.Minute)}
	ctx, cancel := context.WithCancel(context.Background())
	return e, func() {
		t.Cleanup(cancel)
		check(t, e.Consume(ctx, e.conn, e.prefix, "A", 2))
		check(t, e.Consume(ctx, e.conn, e.prefix, "B", 2))
	}
}

func bukaPool(t *testing.T, dsn string) *sql.DB {
	db, err := sql.Open("postgres", dsn)
	check(t, err)
	t.Cleanup(func() { db.Close() })
	return db
}

func TestPoolPerFakultas(t *testing.T) {
	poolA := bukaPool(t, "postgres://krs:krs@localhost:5432/krs?sslmode=disable")
	poolA.SetMaxOpenConns(1)
	e, start := duaFakultas(t, poolA)
	tahan, err := poolA.Conn(context.Background()) // pool A habis
	check(t, err)
	start()
	for _, nim := range []string{"m1", "m2"} {
		if c := e.submit(nim, "request-001", "K1"); c != 202 {
			t.Fatal(nim, c)
		}
	}
	if s := e.wait("m2:request-001"); s.Status != "BERHASIL" {
		t.Fatal("B terganggu", s)
	}
	if s, _ := e.Redis.Get("m1:request-001"); len(s.Hasil) > 0 {
		t.Fatal("A seharusnya masih tertahan", s)
	}
	check(t, tahan.Close())
	if s := e.wait("m1:request-001"); s.Status != "BERHASIL" {
		t.Fatal("A tidak pulih", s)
	}
}

func TestBreakerPerFakultas(t *testing.T) {
	mati := bukaPool(t, "postgres://krs:krs@localhost:1/krs?sslmode=disable")
	e, start := duaFakultas(t, mati)
	start()
	e.submit("m1", "request-001", "K1")
	for i := 0; i < 200 && !e.Breakers["A"].Open(); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if !e.Breakers["A"].Open() {
		t.Fatal("breaker A tidak terbuka")
	}
	e.submit("m2", "request-001", "K1")
	if s := e.wait("m2:request-001"); s.Status != "BERHASIL" || e.Breakers["B"].Open() {
		t.Fatal("B terganggu", s)
	}
}
