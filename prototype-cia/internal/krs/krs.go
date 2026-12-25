// Package krs: endpoint HTTP, worker, dan relay.
package krs

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/lib/pq"
	amqp "github.com/rabbitmq/amqp091-go"
	"krs/internal/breaker"
	"krs/internal/queue"
	"krs/internal/quota"
	"krs/internal/rules"
	"krs/internal/store"
)

type Publisher interface {
	Publish(context.Context, quota.Ticket) error
}

type Service struct {
	Rules   map[string]rules.Config
	Redis   *quota.Redis
	Store   *store.Store
	Pub     Publisher
	Periode string
	Secret  []byte
	// Per fakultas, hanya untuk worker. Kosong berarti memakai Store bersama.
	Pools    map[string]*store.Store
	Breakers map[string]*breaker.Breaker
}

func (s *Service) storeFor(fak string) *store.Store {
	if p, ok := s.Pools[fak]; ok {
		return p
	}
	return s.Store
}

// infra membedakan gangguan database dari data yang ditolak (kelas 22 dan 23),
// agar satu pesan bermasalah tidak membuka breaker.
func infra(err error) bool {
	if err == nil || errors.Is(err, quota.ErrNotFound) {
		return false
	}
	var pe *pq.Error
	if errors.As(err, &pe) {
		c := pe.Code.Class()
		return c != "22" && c != "23"
	}
	return true
}

// Token diterbitkan aplikasi PHP setelah login: nim.expiry.hmac
func (s *Service) Token(nim string, exp time.Time) string {
	p := fmt.Sprintf("%s.%d", nim, exp.Unix())
	return p + "." + s.sign(p)
}

func (s *Service) sign(p string) string {
	h := hmac.New(sha256.New, s.Secret)
	h.Write([]byte(p))
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Service) auth(r *http.Request) (string, bool) {
	p := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
	if len(p) != 3 || !hmac.Equal([]byte(p[2]), []byte(s.sign(p[0]+"."+p[1]))) {
		return "", false
	}
	var exp int64
	fmt.Sscan(p[1], &exp)
	return p[0], time.Now().Unix() < exp
}

var validID = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg})
}

func (s *Service) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("POST /krs", s.submit)
	m.HandleFunc("GET /krs/{id}", s.status)
	return m
}

func (s *Service) submit(w http.ResponseWriter, r *http.Request) {
	nim, ok := s.auth(r)
	if !ok {
		fail(w, 401, "token tidak valid")
		return
	}
	var req struct {
		RequestID string   `json:"request_id"`
		Kelas     []string `json:"kelas"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)
	ids := slices.Clone(req.Kelas)
	slices.Sort(ids)
	if err != nil || !validID.MatchString(req.RequestID) || len(ids) == 0 || len(ids) > 12 ||
		len(slices.Compact(ids)) != len(req.Kelas) {
		fail(w, 400, "request_id atau daftar kelas tidak valid")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	t := quota.Ticket{ID: nim + ":" + req.RequestID, NIM: nim, Periode: s.Periode, Kelas: req.Kelas}

	// Retry dengan request_id sama: kembalikan tiket lama, jangan validasi ulang.
	if st, err := s.Redis.Get(t.ID); err == nil {
		reply(w, 200, map[string]any{"request_id": req.RequestID, "status": st.Status, "hasil": st.Hasil})
		return
	} else if !errors.Is(err, quota.ErrNotFound) {
		fail(w, 503, "layanan sementara tidak tersedia") // fail closed
		return
	}

	mhs, err := s.Store.Mahasiswa(ctx, nim)
	if err != nil {
		fail(w, 503, "data mahasiswa tidak dapat dibaca")
		return
	}
	t.Fakultas = mhs.Fakultas
	cfg, ok := s.Rules[mhs.Fakultas]
	if !ok {
		fail(w, 503, "aturan fakultas belum tersedia")
		return
	}
	paket, err1 := s.Store.Kelas(ctx, req.Kelas)
	sudah, err2 := s.Store.KRS(ctx, s.Store.DB, nim, s.Periode)
	if err1 != nil || err2 != nil {
		fail(w, 503, "database tidak tersedia")
		return
	}
	if len(paket) != len(req.Kelas) {
		fail(w, 422, "kelas tidak dikenal")
		return
	}
	if err := cfg.Check(mhs, sudah, paket); err != nil {
		fail(w, 422, err.Error())
		return
	}

	code, _, err := s.Redis.Reserve(t)
	switch {
	case err != nil:
		fail(w, 503, "layanan sementara tidak tersedia")
	case code == "PENUH":
		fail(w, 409, quota.Penuh)
	case code == "SIBUK":
		fail(w, 409, "masih ada pengajuan Anda yang diproses")
	case code == "ADA":
		reply(w, 200, map[string]string{"request_id": req.RequestID, "status": "MENUNGGU"})
	default:
		// Gagal publish tidak membatalkan tiket: relay akan mengirim ulang.
		if err := s.Pub.Publish(ctx, t); err != nil {
			log.Printf("publish %s: %v", t.ID, err)
		} else {
			s.Redis.Published(t.ID)
		}
		reply(w, 202, map[string]string{"request_id": req.RequestID, "status": "MENUNGGU"})
	}
}

func (s *Service) status(w http.ResponseWriter, r *http.Request) {
	nim, ok := s.auth(r)
	if !ok {
		fail(w, 401, "token tidak valid")
		return
	}
	st, err := s.Redis.Get(nim + ":" + r.PathValue("id")) // hanya tiket milik sendiri
	switch {
	case errors.Is(err, quota.ErrNotFound):
		fail(w, 404, err.Error())
	case err != nil:
		fail(w, 503, "layanan sementara tidak tersedia")
	default:
		reply(w, 200, st)
	}
}

// Process menyimpan satu tiket; aman dipanggil berkali-kali.
func (s *Service) Process(ctx context.Context, t quota.Ticket) error {
	reserved, err := s.Redis.Reserved(t.ID)
	if err != nil {
		return err
	}
	var kelas []string
	for _, k := range t.Kelas {
		if reserved[k] {
			kelas = append(kelas, k)
		}
	}
	db := s.storeFor(t.Fakultas)
	mhs, err := db.Mahasiswa(ctx, t.NIM)
	if err != nil {
		return err
	}
	cfg, ok := s.Rules[t.Fakultas]
	if !ok {
		return fmt.Errorf("tidak ada aturan fakultas %q", t.Fakultas)
	}
	s.Redis.Processing(t.ID)
	// Cek ulang SKS, bentrok, dan matkul ganda di dalam transaksi.
	// SatuPaket dilewati di sini karena diperiksa untuk seluruh paket di API.
	cfg.SatuPaket = nil
	hasil, err := db.Save(ctx, t, kelas, func(sudah, paket []rules.Kelas) error {
		return cfg.Check(mhs, sudah, paket)
	})
	if err != nil {
		return err
	}
	return s.Redis.Finalize(t, hasil)
}

// reject dipakai untuk pesan di DLQ: catat penolakan secara idempotent, lalu lepas kursi.
func (s *Service) reject(ctx context.Context, t quota.Ticket) error {
	reserved, err := s.Redis.Reserved(t.ID)
	if err != nil {
		return err
	}
	var kelas []string
	for k := range reserved {
		kelas = append(kelas, k)
	}
	hasil, err := s.storeFor(t.Fakultas).Save(ctx, t, kelas, func(_, _ []rules.Kelas) error {
		return errors.New("gagal diproses, silakan ajukan ulang")
	})
	if err != nil {
		return err
	}
	return s.Redis.Finalize(t, hasil)
}

// Consume menjalankan satu worker pool untuk satu fakultas.
func (s *Service) Consume(ctx context.Context, conn *amqp.Connection, prefix, fak string, workers int) error {
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	if err := queue.Declare(ch, prefix, fak); err != nil {
		return err
	}
	if err := ch.Qos(workers, 0, false); err != nil {
		return err
	}
	q := queue.Name(prefix, fak)
	for name, handle := range map[string]func(context.Context, quota.Ticket) error{q: s.Process, q + ".dlq": s.reject} {
		msgs, err := ch.ConsumeWithContext(ctx, name, "", false, false, false, false, nil)
		if err != nil {
			return err
		}
		for range workers {
			go func() {
				for d := range msgs {
					s.handle(ctx, d, s.Breakers[fak], handle)
				}
			}()
		}
	}
	return nil
}

func (s *Service) handle(ctx context.Context, d amqp.Delivery, b *breaker.Breaker, f func(context.Context, quota.Ticket) error) {
	if b != nil && b.Wait(ctx) != nil {
		return // worker berhenti; pesan tanpa ack akan dikirim ulang
	}
	var t quota.Ticket
	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("panic: %v", r)
			}
		}()
		if err := json.Unmarshal(d.Body, &t); err != nil {
			return err
		}
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return f(c, t)
	}()
	if b != nil {
		b.Done(infra(err))
	}
	if errors.Is(err, quota.ErrNotFound) { // tiket hilang (mis. failover Redis): user ajukan ulang
		log.Printf("tiket %s hilang, pesan dibuang", t.ID)
		d.Ack(false)
		return
	}
	if err != nil {
		log.Printf("tiket %s: %v", t.ID, err)
		time.Sleep(500 * time.Millisecond) // backoff sebelum dikirim ulang
		d.Nack(false, true)
		return
	}
	d.Ack(false) // hanya setelah commit dan status tersimpan
}

// Relay mengirim ulang tiket yang belum dikonfirmasi broker.
func (s *Service) Relay(ctx context.Context, age time.Duration) error {
	ts, err := s.Redis.Unpublished(age)
	if err != nil {
		return err
	}
	for _, t := range ts {
		if err := s.Pub.Publish(ctx, t); err != nil {
			return err
		}
		s.Redis.Published(t.ID)
	}
	return nil
}
