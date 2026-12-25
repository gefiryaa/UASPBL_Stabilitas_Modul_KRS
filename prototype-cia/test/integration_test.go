// Uji integrasi dengan Redis, RabbitMQ, dan PostgreSQL sungguhan.
// PERINGATAN: menghapus isi database dan Redis uji.
package test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/lib/pq"
	amqp "github.com/rabbitmq/amqp091-go"
	krsmod "krs"
	"krs/internal/krs"
	"krs/internal/queue"
	"krs/internal/quota"
	"krs/internal/rules"
	"krs/internal/store"
)

type env struct {
	*krs.Service
	db     *sql.DB
	conn   *amqp.Connection
	srv    *httptest.Server
	prefix string
	t      *testing.T
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T, mhs, kapasitas int, consume bool) *env {
	db, err := sql.Open("postgres", "postgres://krs:krs@localhost:5432/krs?sslmode=disable")
	check(t, err)
	db.SetMaxOpenConns(40)
	_, err = db.Exec(`DROP TABLE IF EXISTS krs_detail,krs_request,kelas,mahasiswa`)
	check(t, err)
	_, err = db.Exec(krsmod.Schema)
	check(t, err)
	_, err = db.Exec(`INSERT INTO mahasiswa SELECT 'm'||g,'A',2024,3.5,'IF101' FROM generate_series(1,$1::int) g`, mhs)
	check(t, err)
	_, err = db.Exec(`INSERT INTO kelas VALUES ('K1','IF202',3,1,420,570,$1,0),('K2','UM101',2,2,420,520,1000,0),('K1B','IF202',3,3,420,570,1000,0)`, kapasitas)
	check(t, err)

	rd := quota.New("localhost:6379")
	c := rd.Pool.Get()
	_, err = c.Do("FLUSHDB")
	check(t, err)
	c.Close()
	check(t, rd.SetSeats(map[string]int{"K1": kapasitas, "K2": 1000, "K1B": 1000}))

	conn, err := amqp.Dial("amqp://guest:guest@localhost:5672/")
	check(t, err)
	prefix := fmt.Sprintf("test%d", time.Now().UnixNano())
	ch, err := conn.Channel()
	check(t, err)
	check(t, queue.Declare(ch, prefix, "A"))
	pub, err := queue.NewPublisher(conn, prefix)
	check(t, err)
	cfg, err := rules.Load("../config/rules")
	check(t, err)
	s := &krs.Service{Rules: cfg, Redis: rd, Store: &store.Store{DB: db}, Pub: pub, Periode: "p1", Secret: []byte("x")}
	ctx, cancel := context.WithCancel(context.Background())
	if consume {
		check(t, s.Consume(ctx, conn, prefix, "A", 8))
	}
	e := &env{s, db, conn, httptest.NewServer(s.Handler()), prefix, t}
	t.Cleanup(func() {
		cancel()
		e.srv.Close()
		conn.Close()
		db.Close()
	})
	return e
}

func (e *env) submit(nim, reqID string, kelas ...string) int {
	body, _ := json.Marshal(map[string]any{"request_id": reqID, "kelas": kelas})
	r, _ := http.NewRequest("POST", e.srv.URL+"/krs", strings.NewReader(string(body)))
	r.Header.Set("Authorization", "Bearer "+e.Token(nim, time.Now().Add(time.Minute)))
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		e.t.Error(err)
		return 0
	}
	res.Body.Close()
	return res.StatusCode
}

func (e *env) count(q string) (n int) {
	check(e.t, e.db.QueryRow(q).Scan(&n))
	return n
}

func (e *env) wait(id string) quota.Status {
	for range 300 {
		s, err := e.Redis.Get(id)
		check(e.t, err)
		if len(s.Hasil) > 0 {
			return s
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.t.Fatal("tiket tidak selesai: " + id)
	return quota.Status{}
}

func parallel(n int, f func(int)) {
	var wg sync.WaitGroup
	for i := 1; i <= n; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); f(i) }()
	}
	wg.Wait()
}

func TestRebutanKelas(t *testing.T) {
	e := setup(t, 500, 40, true)
	var diterima, ditolak atomic.Int32
	parallel(500, func(i int) {
		switch e.submit(fmt.Sprint("m", i), "request-001", "K1") {
		case 202:
			diterima.Add(1)
		case 409:
			ditolak.Add(1)
		}
	})
	if diterima.Load() != 40 || ditolak.Load() != 460 {
		t.Fatalf("diterima=%d ditolak=%d", diterima.Load(), ditolak.Load())
	}
	for i := 1; i <= 500; i++ {
		id := fmt.Sprintf("m%d:request-001", i)
		if _, err := e.Redis.Get(id); errors.Is(err, quota.ErrNotFound) {
			continue
		}
		if s := e.wait(id); s.Status != "BERHASIL" {
			t.Fatal(id, s)
		}
	}
	if n := e.count(`SELECT count(*) FROM krs_detail`); n != 40 {
		t.Fatal("krs_detail", n)
	}
	if n := e.count(`SELECT terisi FROM kelas WHERE kelas_id='K1'`); n != 40 {
		t.Fatal("terisi", n)
	}
}

func TestBanyakPerangkat(t *testing.T) {
	e := setup(t, 1, 40, true)
	parallel(20, func(i int) { e.submit("m1", fmt.Sprintf("perangkat-%03d", i), "K1") })
	parallel(5, func(i int) { e.submit("m1", fmt.Sprintf("kelas-lain-%d", i), "K1B") })
	time.Sleep(time.Second)
	if n := e.count(`SELECT count(*) FROM krs_detail`); n != 1 {
		t.Fatal("krs_detail", n)
	}
	sisaA, _ := e.Redis.Seats("K1")
	sisaB, _ := e.Redis.Seats("K1B")
	if sisaA+sisaB != 1039 {
		t.Fatal("kursi bocor", sisaA, sisaB)
	}
}

func TestPesanTerulangDanPublishGagal(t *testing.T) {
	e := setup(t, 1, 40, false)
	asli := e.Pub
	e.Pub = gagal{}
	if c := e.submit("m1", "request-001", "K1", "K2"); c != 202 {
		t.Fatal(c)
	}
	e.Pub = asli
	check(t, e.Relay(context.Background(), 0)) // relay mengirim ulang
	tk := quota.Ticket{ID: "m1:request-001", NIM: "m1", Fakultas: "A", Periode: "p1", Kelas: []string{"K1", "K2"}}
	check(t, asli.Publish(context.Background(), tk)) // duplikat
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	check(t, e.Consume(ctx, e.conn, e.prefix, "A", 4))
	if s := e.wait(tk.ID); s.Status != "BERHASIL" {
		t.Fatal(s)
	}
	check(t, e.Process(ctx, tk)) // redelivery setelah commit
	if n := e.count(`SELECT count(*) FROM krs_detail`); n != 2 {
		t.Fatal("krs_detail", n)
	}
	if n := e.count(`SELECT terisi FROM kelas WHERE kelas_id='K1'`); n != 1 {
		t.Fatal("terisi", n)
	}
}

type gagal struct{}

func (gagal) Publish(context.Context, quota.Ticket) error { return errors.New("broker mati") }

// Counter Redis sengaja dibuat salah: database tetap menolak kelebihan kuota.
func TestDatabasePenjagaTerakhir(t *testing.T) {
	e := setup(t, 30, 5, true)
	check(t, e.Redis.SetSeats(map[string]int{"K1": 1000}))
	parallel(30, func(i int) { e.submit(fmt.Sprint("m", i), "request-001", "K1") })
	ditolak := 0
	for i := 1; i <= 30; i++ {
		if e.wait(fmt.Sprintf("m%d:request-001", i)).Status == "DITOLAK" {
			ditolak++
		}
	}
	if n := e.count(`SELECT terisi FROM kelas WHERE kelas_id='K1'`); n != 5 || ditolak != 25 {
		t.Fatal("terisi", n, "ditolak", ditolak)
	}
}

// Pesan yang terus gagal masuk DLQ; tiket ditolak dan kursi kembali sekali.
func TestDeadLetter(t *testing.T) {
	e := setup(t, 1, 40, false)
	_, err := e.db.Exec(`ALTER TABLE krs_detail ADD CONSTRAINT rusak CHECK (kelas_id <> 'K1')`)
	check(t, err)
	if c := e.submit("m1", "request-001", "K1"); c != 202 {
		t.Fatal(c)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	check(t, e.Consume(ctx, e.conn, e.prefix, "A", 1))
	if s := e.wait("m1:request-001"); s.Status != "DITOLAK" {
		t.Fatal(s)
	}
	if n, _ := e.Redis.Seats("K1"); n != 40 {
		t.Fatal("sisa", n)
	}
}

func TestValidasiEndpoint(t *testing.T) {
	e := setup(t, 1, 40, false)
	for nama, got := range map[string][2]int{
		"kelas tidak dikenal": {e.submit("m1", "request-001", "ZZ"), 422},
		"matkul ganda":        {e.submit("m1", "request-002", "K1", "K1B"), 422},
		"kelas diulang":       {e.submit("m1", "request-003", "K1", "K1"), 400},
		"request_id pendek":   {e.submit("m1", "a", "K1"), 400},
	} {
		if got[0] != got[1] {
			t.Error(nama, got)
		}
	}
}

func TestHasilSebagian(t *testing.T) {
	e := setup(t, 1, 0, true)
	if c := e.submit("m1", "request-001", "K1", "K2"); c != 202 {
		t.Fatal(c)
	}
	if s := e.wait("m1:request-001"); s.Status != "SEBAGIAN" {
		t.Fatal(s)
	}
}
