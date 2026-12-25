// Package rules memisahkan aturan KRS per fakultas dari alur inti.
package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Kelas struct {
	ID      string `json:"id"`
	Matkul  string `json:"matkul"`
	SKS     int    `json:"sks"`
	Hari    int    `json:"hari"`
	Mulai   int    `json:"mulai"`   // menit sejak 00:00
	Selesai int    `json:"selesai"` // menit sejak 00:00
}

type Mahasiswa struct {
	NIM      string   `json:"nim"`
	Fakultas string   `json:"fakultas"`
	Angkatan int      `json:"angkatan"`
	IPS      float64  `json:"ips"`
	Lulus    []string `json:"lulus"`
}

type BatasSKS struct {
	MinIPS float64 `json:"min_ips"`
	SKS    int     `json:"sks"`
}

type Config struct {
	Fakultas   string              `json:"fakultas"`
	Versi      int                 `json:"versi"`
	MaxSKS     []BatasSKS          `json:"max_sks"`
	Angkatan   []int               `json:"angkatan"`
	CekBentrok bool                `json:"cek_bentrok"`
	Prasyarat  map[string][]string `json:"prasyarat"`
	// SatuPaket: aturan khusus, mata kuliah yang wajib diambil bersamaan.
	SatuPaket [][]string `json:"satu_paket"`
}

func (c Config) validate() error {
	if c.Fakultas == "" || c.Versi < 1 || len(c.MaxSKS) == 0 || len(c.Angkatan) == 0 {
		return fmt.Errorf("fakultas, versi, max_sks, dan angkatan wajib diisi")
	}
	adaDasar := false
	for _, b := range c.MaxSKS {
		if b.SKS <= 0 {
			return fmt.Errorf("sks harus > 0")
		}
		adaDasar = adaDasar || b.MinIPS == 0
	}
	if !adaDasar {
		return fmt.Errorf("max_sks harus punya baris min_ips 0")
	}
	return nil
}

func (c Config) Batas(ips float64) int {
	best, sks := -1.0, 0
	for _, b := range c.MaxSKS {
		if ips >= b.MinIPS && b.MinIPS > best {
			best, sks = b.MinIPS, b.SKS
		}
	}
	return sks
}

// Check memeriksa paket baru terhadap KRS yang sudah tersimpan.
func (c Config) Check(m Mahasiswa, sudah, paket []Kelas) (err error) {
	defer func() { // aturan yang rusak tidak boleh menjatuhkan proses
		if r := recover(); r != nil {
			err = fmt.Errorf("aturan fakultas %s gagal: %v", c.Fakultas, r)
		}
	}()
	if !slices.Contains(c.Angkatan, m.Angkatan) {
		return fmt.Errorf("angkatan %d belum boleh mengisi KRS", m.Angkatan)
	}
	diambil := map[string]bool{}
	total := 0
	semua := append(append([]Kelas{}, sudah...), paket...)
	for i, k := range semua {
		if diambil[k.Matkul] {
			return fmt.Errorf("mata kuliah %s diambil dua kali", k.Matkul)
		}
		diambil[k.Matkul] = true
		total += k.SKS
		if c.CekBentrok {
			for _, x := range semua[:i] {
				if x.Hari == k.Hari && k.Mulai < x.Selesai && x.Mulai < k.Selesai {
					return fmt.Errorf("jadwal %s bentrok dengan %s", k.ID, x.ID)
				}
			}
		}
	}
	if max := c.Batas(m.IPS); total > max {
		return fmt.Errorf("total %d SKS melebihi batas %d", total, max)
	}
	for _, k := range paket {
		for _, p := range c.Prasyarat[k.Matkul] {
			if !slices.Contains(m.Lulus, p) {
				return fmt.Errorf("%s membutuhkan prasyarat %s", k.Matkul, p)
			}
		}
	}
	for _, grup := range c.SatuPaket {
		n := 0
		for _, mk := range grup {
			if diambil[mk] {
				n++
			}
		}
		if n > 0 && n < len(grup) {
			return fmt.Errorf("%s harus diambil bersamaan", strings.Join(grup, " dan "))
		}
	}
	return nil
}

// Load membaca semua konfigurasi; field yang tidak dikenal (salah ketik) ditolak.
func Load(dir string) (map[string]Config, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	out := map[string]Config{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var c Config
		d := json.NewDecoder(bytes.NewReader(b))
		d.DisallowUnknownFields()
		if err := d.Decode(&c); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if err := c.validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		out[c.Fakultas] = c
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("tidak ada konfigurasi di %s", dir)
	}
	return out, nil
}

// Case adalah satu skenario uji aturan sebelum periode KRS.
type Case struct {
	Nama  string    `json:"nama"`
	Mhs   Mahasiswa `json:"mhs"`
	Sudah []Kelas   `json:"sudah"`
	Paket []Kelas   `json:"paket"`
	Lolos bool      `json:"lolos"`
}

// Verify menjalankan file kasus <casesDir>/<fakultas>.json untuk tiap fakultas.
func Verify(configs map[string]Config, casesDir string) (total int, gagal []string) {
	for fak, c := range configs {
		var cases []Case
		b, err := os.ReadFile(filepath.Join(casesDir, fak+".json"))
		if err == nil {
			err = json.Unmarshal(b, &cases)
		}
		if err != nil || len(cases) == 0 {
			gagal = append(gagal, fak+": file kasus tidak ada atau rusak")
			continue
		}
		for _, tc := range cases {
			total++
			if e := c.Check(tc.Mhs, tc.Sudah, tc.Paket); (e == nil) != tc.Lolos {
				gagal = append(gagal, fmt.Sprintf("%s: %q lolos=%v, error=%v", fak, tc.Nama, tc.Lolos, e))
			}
		}
	}
	return total, gagal
}
