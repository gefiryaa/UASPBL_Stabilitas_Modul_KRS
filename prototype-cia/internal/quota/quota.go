// Package quota: gerbang cepat di Redis (reservasi kursi, tiket, lock per NIM).
package quota

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/gomodule/redigo/redis"
)

type Ticket struct {
	ID       string   `json:"id"` // nim:request_id
	NIM      string   `json:"nim"`
	Fakultas string   `json:"fakultas"`
	Periode  string   `json:"periode"`
	Kelas    []string `json:"kelas"`
}

type Item struct {
	Kelas  string `json:"kelas"`
	Sukses bool   `json:"sukses"`
	Alasan string `json:"alasan,omitempty"`
}

type Status struct {
	Status string `json:"status"` // MENUNGGU, DIPROSES, BERHASIL, SEBAGIAN, DITOLAK
	Hasil  []Item `json:"hasil,omitempty"`
}

const Penuh = "kelas penuh"

var ErrNotFound = errors.New("tiket tidak ditemukan")

// KEYS: inflight, ticket, pending, seat...  ARGV: ticket_id, payload, waktu, kelas...
var reserve = redis.NewScript(-1, `
if redis.call('EXISTS', KEYS[2]) == 1 then return {'ADA', ARGV[1]} end
local aktif = redis.call('GET', KEYS[1])
if aktif then return {'SIBUK', aktif} end
local ok, penuh = {}, {}
for i = 4, #KEYS do
  if tonumber(redis.call('GET', KEYS[i]) or '0') > 0 then
    redis.call('DECR', KEYS[i])
    ok[#ok+1] = ARGV[i]
  else penuh[#penuh+1] = ARGV[i] end
end
if #ok == 0 then return {'PENUH', ''} end
redis.call('SET', KEYS[1], ARGV[1])
redis.call('HSET', KEYS[2], 'status', 'MENUNGGU', 'data', ARGV[2],
  'ts', ARGV[3], 'kursi', table.concat(ok, ','), 'penuh', table.concat(penuh, ','))
redis.call('SADD', KEYS[3], ARGV[1])
return {'BARU', ARGV[1]}`)

// Status final ditulis sekali; kursi dikembalikan tepat satu kali.
// KEYS: inflight, ticket, pending, seat...  ARGV: ticket_id, status_json
var finalize = redis.NewScript(-1, `
if redis.call('HGET', KEYS[2], 'final') == '1' then return 0 end
for i = 4, #KEYS do redis.call('INCR', KEYS[i]) end
redis.call('HSET', KEYS[2], 'final', '1', 'hasil', ARGV[2])
if redis.call('GET', KEYS[1]) == ARGV[1] then redis.call('DEL', KEYS[1]) end
redis.call('SREM', KEYS[3], ARGV[1])
return 1`)

type Redis struct{ Pool *redis.Pool }

func New(addr string) *Redis {
	return &Redis{&redis.Pool{MaxIdle: 20, MaxActive: 200, Wait: true,
		Dial: func() (redis.Conn, error) {
			return redis.Dial("tcp", addr, redis.DialConnectTimeout(time.Second),
				redis.DialReadTimeout(time.Second), redis.DialWriteTimeout(time.Second))
		}}}
}

func (r *Redis) do(cmd string, args ...any) (any, error) {
	c := r.Pool.Get()
	defer c.Close()
	return c.Do(cmd, args...)
}

func keys(t Ticket, seats []string) redis.Args {
	a := redis.Args{}.Add(3+len(seats), "inflight:"+t.NIM, "ticket:"+t.ID, "pending")
	for _, k := range seats {
		a = a.Add("seat:" + k)
	}
	return a
}

// Reserve mengembalikan BARU, ADA (retry), SIBUK (pengajuan lain), atau PENUH.
func (r *Redis) Reserve(t Ticket) (code, id string, err error) {
	payload, _ := json.Marshal(t)
	a := keys(t, t.Kelas).Add(t.ID, payload, time.Now().Unix()).AddFlat(t.Kelas)
	c := r.Pool.Get()
	defer c.Close()
	res, err := redis.Strings(reserve.Do(c, a...))
	if err != nil {
		return "", "", err
	}
	return res[0], res[1], nil
}

// Finalize menyimpan hasil. Kursi yang gagal bukan karena penuh di database
// dikembalikan (kalau penuh di database, counter Redis memang sudah berlebih).
func (r *Redis) Finalize(t Ticket, hasil []Item) error {
	f, err := redis.StringMap(r.do("HGETALL", "ticket:"+t.ID))
	if err != nil {
		return err
	}
	reserved := split(f["kursi"])
	var lepas []string
	sukses := 0
	all := append([]Item{}, hasil...)
	for _, h := range hasil {
		if h.Sukses {
			sukses++
		} else if h.Alasan != Penuh && reserved[h.Kelas] {
			lepas = append(lepas, h.Kelas)
		}
	}
	for k := range split(f["penuh"]) {
		all = append(all, Item{Kelas: k, Alasan: Penuh})
	}
	s := Status{"SEBAGIAN", all}
	if sukses == len(all) {
		s.Status = "BERHASIL"
	} else if sukses == 0 {
		s.Status = "DITOLAK"
	}
	js, _ := json.Marshal(s)
	c := r.Pool.Get()
	defer c.Close()
	_, err = finalize.Do(c, keys(t, lepas).Add(t.ID, js)...)
	return err
}

func split(s string) map[string]bool {
	m := map[string]bool{}
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ',' {
			if i > start {
				m[s[start:i]] = true
			}
			start = i + 1
		}
	}
	return m
}

// Reserved adalah kelas yang kursinya dipegang tiket ini.
func (r *Redis) Reserved(id string) (map[string]bool, error) {
	s, err := redis.String(r.do("HGET", "ticket:"+id, "kursi"))
	if errors.Is(err, redis.ErrNil) {
		return nil, ErrNotFound
	}
	return split(s), err
}

func (r *Redis) Get(id string) (Status, error) {
	f, err := redis.StringMap(r.do("HGETALL", "ticket:"+id))
	if err != nil {
		return Status{}, err
	}
	if len(f) == 0 {
		return Status{}, ErrNotFound
	}
	s := Status{Status: f["status"]}
	if f["hasil"] != "" {
		err = json.Unmarshal([]byte(f["hasil"]), &s)
	}
	return s, err
}

func (r *Redis) Processing(id string) { r.do("HSET", "ticket:"+id, "status", "DIPROSES") }

// Published menandai tiket sudah diterima broker.
func (r *Redis) Published(id string) { r.do("SREM", "pending", id) }

// Unpublished mengembalikan tiket yang belum dikonfirmasi broker setelah umur tertentu.
func (r *Redis) Unpublished(age time.Duration) ([]Ticket, error) {
	ids, err := redis.Strings(r.do("SMEMBERS", "pending"))
	if err != nil {
		return nil, err
	}
	var out []Ticket
	for _, id := range ids {
		f, err := redis.StringMap(r.do("HGETALL", "ticket:"+id))
		if err != nil {
			return nil, err
		}
		ts, _ := redis.Int64([]byte(f["ts"]), nil)
		var t Ticket
		if time.Since(time.Unix(ts, 0)) >= age && json.Unmarshal([]byte(f["data"]), &t) == nil {
			out = append(out, t)
		}
	}
	return out, nil
}

func (r *Redis) SetSeats(sisa map[string]int) error {
	for k, v := range sisa {
		if _, err := r.do("SET", "seat:"+k, v); err != nil {
			return err
		}
	}
	return nil
}

func (r *Redis) Seats(kelas string) (int, error) { return redis.Int(r.do("GET", "seat:"+kelas)) }
