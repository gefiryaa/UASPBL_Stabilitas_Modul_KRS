// Package store: database sebagai sumber kebenaran.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/lib/pq"
	"krs/internal/quota"
	"krs/internal/rules"
)

type Store struct{ DB *sql.DB }

func (s *Store) Mahasiswa(ctx context.Context, nim string) (m rules.Mahasiswa, err error) {
	var lulus string
	err = s.DB.QueryRowContext(ctx, `SELECT nim,fakultas,angkatan,ips,lulus FROM mahasiswa WHERE nim=$1`, nim).
		Scan(&m.NIM, &m.Fakultas, &m.Angkatan, &m.IPS, &lulus)
	m.Lulus = strings.Fields(lulus)
	return m, err
}

type querier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func scanKelas(ctx context.Context, q querier, query string, args ...any) ([]rules.Kelas, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []rules.Kelas
	for rows.Next() {
		var k rules.Kelas
		if err := rows.Scan(&k.ID, &k.Matkul, &k.SKS, &k.Hari, &k.Mulai, &k.Selesai); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

const cols = `k.kelas_id,k.matkul_id,k.sks,k.hari,k.mulai,k.selesai`

func (s *Store) Kelas(ctx context.Context, ids []string) ([]rules.Kelas, error) {
	return scanKelas(ctx, s.DB, `SELECT `+cols+` FROM kelas k WHERE kelas_id = ANY($1)`, pq.Array(ids))
}

func (s *Store) KRS(ctx context.Context, q querier, nim, periode string) ([]rules.Kelas, error) {
	return scanKelas(ctx, q, `SELECT `+cols+` FROM krs_detail d JOIN kelas k USING (kelas_id)
		WHERE d.nim=$1 AND d.periode=$2`, nim, periode)
}

// Sisa dipakai untuk membangun ulang counter Redis (hanya saat antrean kosong).
func (s *Store) Sisa(ctx context.Context) (map[string]int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT kelas_id, kapasitas-terisi FROM kelas`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

// Save menyimpan paket dalam satu transaksi, idempotent terhadap request_id.
// check dijalankan ulang di dalam transaksi, setelah baris mahasiswa dikunci.
func (s *Store) Save(ctx context.Context, t quota.Ticket, kelas []string,
	check func(sudah, paket []rules.Kelas) error) ([]quota.Item, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `INSERT INTO krs_request(request_id,nim) VALUES($1,$2) ON CONFLICT DO NOTHING`, t.ID, t.NIM)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 { // pesan terulang
		var js string
		if err := tx.QueryRowContext(ctx, `SELECT hasil FROM krs_request WHERE request_id=$1`, t.ID).Scan(&js); err != nil {
			return nil, err
		}
		var h []quota.Item
		return h, json.Unmarshal([]byte(js), &h)
	}
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM mahasiswa WHERE nim=$1 FOR UPDATE`, t.NIM); err != nil {
		return nil, err
	}

	ids := slices.Clone(kelas)
	slices.Sort(ids) // urutan lock tetap, mencegah deadlock
	sudah, err := s.KRS(ctx, tx, t.NIM, t.Periode)
	if err != nil {
		return nil, err
	}
	hasil := []quota.Item{}
	for _, id := range ids {
		item := quota.Item{Kelas: id}
		paket, err := scanKelas(ctx, tx, `SELECT `+cols+` FROM kelas k WHERE kelas_id=$1`, id)
		if err != nil {
			return nil, err
		}
		if check != nil && len(paket) == 1 {
			// kuota aman karena UPDATE bersyarat; aturan lintas-kelas sudah dicek untuk seluruh paket
			if e := check(sudah, paket); e != nil {
				item.Alasan = e.Error()
				hasil = append(hasil, item)
				continue
			}
		}
		if _, err := tx.ExecContext(ctx, `SAVEPOINT kelas`); err != nil {
			return nil, err
		}
		res, err := tx.ExecContext(ctx, `UPDATE kelas SET terisi=terisi+1 WHERE kelas_id=$1 AND terisi<kapasitas`, id)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			item.Alasan = quota.Penuh
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO krs_detail(nim,periode,matkul_id,kelas_id)
				SELECT $1,$2,matkul_id,kelas_id FROM kelas WHERE kelas_id=$3`, t.NIM, t.Periode, id)
			var pe *pq.Error
			switch {
			case errors.As(err, &pe) && pe.Code == "23505":
				item.Alasan = "mata kuliah sudah diambil"
				if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT kelas`); err != nil {
					return nil, err
				}
			case err != nil:
				return nil, err
			default:
				item.Sukses = true
				sudah = append(sudah, paket...)
			}
		}
		hasil = append(hasil, item)
	}
	return hasil, s.commit(ctx, tx, t.ID, hasil)
}

func (s *Store) commit(ctx context.Context, tx *sql.Tx, id string, hasil []quota.Item) error {
	js, _ := json.Marshal(hasil)
	if _, err := tx.ExecContext(ctx, `UPDATE krs_request SET hasil=$1 WHERE request_id=$2`, string(js), id); err != nil {
		return err
	}
	return tx.Commit()
}
