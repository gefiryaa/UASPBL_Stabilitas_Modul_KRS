// server: API, worker, dan relay dalam satu proses (dipisah saat produksi).
// Flag -seed membuat data contoh dan memuat kuota ke Redis.
package main

import (
	"context"
	"database/sql"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/lib/pq"
	amqp "github.com/rabbitmq/amqp091-go"
	krsmod "krs"
	"krs/internal/breaker"
	"krs/internal/krs"
	"krs/internal/queue"
	"krs/internal/quota"
	"krs/internal/rules"
	"krs/internal/store"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	seed := flag.Bool("seed", false, "isi data contoh, muat kuota, lalu keluar")
	flag.Parse()
	ctx := context.Background()

	dsn := env("DATABASE_URL", "postgres://krs:krs@localhost:5432/krs?sslmode=disable")
	db, err := sql.Open("postgres", dsn)
	must(err)
	db.SetMaxOpenConns(20) // pool API
	_, err = db.Exec(krsmod.Schema)
	must(err)
	st := &store.Store{DB: db}
	rd := quota.New(env("REDIS_ADDR", "localhost:6379"))

	if *seed { // jangan dijalankan saat antrean masih berisi
		_, err = db.Exec(`INSERT INTO mahasiswa VALUES ('23001','A',2024,3.5,'IF101') ON CONFLICT DO NOTHING;
			INSERT INTO kelas VALUES ('IF202-A','IF202',3,1,420,570,40,0),('UM101-A','UM101',2,2,420,520,40,0) ON CONFLICT DO NOTHING`)
		must(err)
		sisa, err := st.Sisa(ctx)
		must(err)
		must(rd.SetSeats(sisa))
		s := &krs.Service{Secret: []byte(env("TOKEN_SECRET", "rahasia-dev"))}
		log.Printf("token contoh: %s", s.Token("23001", time.Now().Add(time.Hour)))
		return
	}

	cfg, err := rules.Load("config/rules")
	must(err)
	if _, gagal := rules.Verify(cfg, "config/cases"); len(gagal) > 0 {
		log.Fatal("aturan tidak lolos uji: ", gagal)
	}
	conn, err := amqp.Dial(env("AMQP_URL", "amqp://guest:guest@localhost:5672/"))
	must(err)
	pub, err := queue.NewPublisher(conn, "krs")
	must(err)
	s := &krs.Service{Rules: cfg, Redis: rd, Store: st, Pub: pub, Periode: env("PERIODE", "2026-2"),
		Secret: []byte(env("TOKEN_SECRET", "rahasia-dev"))}
	s.Pools = map[string]*store.Store{}
	s.Breakers = map[string]*breaker.Breaker{}
	for fak := range cfg {
		p, err := sql.Open("postgres", dsn)
		must(err)
		p.SetMaxOpenConns(10) // satu fakultas tidak bisa menghabiskan koneksi fakultas lain
		s.Pools[fak] = &store.Store{DB: p}
		s.Breakers[fak] = breaker.New(5, 10*time.Second)
		must(s.Consume(ctx, conn, "krs", fak, 8))
	}
	go func() {
		for range time.Tick(3 * time.Second) {
			if err := s.Relay(ctx, 5*time.Second); err != nil {
				log.Print("relay: ", err)
			}
		}
	}()
	go func() { log.Fatal("koneksi RabbitMQ putus: ", <-conn.NotifyClose(make(chan *amqp.Error))) }()
	log.Print("API di :8080")
	srv := &http.Server{Addr: ":8080", Handler: s.Handler(), ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
