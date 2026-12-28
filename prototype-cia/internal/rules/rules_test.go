package rules

import "testing"

var cfg = Config{Fakultas: "T", Versi: 1, Angkatan: []int{2024}, CekBentrok: true,
	MaxSKS: []BatasSKS{{0, 6}, {3, 9}}, Prasyarat: map[string][]string{"B": {"A"}},
	SatuPaket: [][]string{{"C", "D"}}}

func k(mk string, sks, hari, mulai int) Kelas {
	return Kelas{ID: mk + "-1", Matkul: mk, SKS: sks, Hari: hari, Mulai: mulai, Selesai: mulai + 100}
}

func TestCheck(t *testing.T) {
	m := Mahasiswa{Angkatan: 2024, IPS: 2.5}
	pintar := Mahasiswa{Angkatan: 2024, IPS: 3.0, Lulus: []string{"A"}}
	cases := []struct {
		nama         string
		m            Mahasiswa
		sudah, paket []Kelas
		ok           bool
	}{
		{"tepat batas", m, nil, []Kelas{k("X", 6, 1, 0)}, true},
		{"batas + 1", m, nil, []Kelas{k("X", 7, 1, 0)}, false},
		{"IPS tepat 3.0", pintar, nil, []Kelas{k("X", 9, 1, 0)}, true},
		{"SKS tersimpan ikut dihitung", m, []Kelas{k("Y", 4, 2, 0)}, []Kelas{k("X", 3, 1, 0)}, false},
		{"jadwal bersinggungan tidak bentrok", m, []Kelas{k("Y", 3, 1, 0)}, []Kelas{k("X", 3, 1, 100)}, true},
		{"bentrok", m, []Kelas{k("Y", 3, 1, 0)}, []Kelas{k("X", 3, 1, 99)}, false},
		{"matkul ganda", m, []Kelas{k("X", 3, 2, 0)}, []Kelas{k("X", 3, 1, 0)}, false},
		{"tanpa prasyarat", m, nil, []Kelas{k("B", 3, 1, 0)}, false},
		{"ada prasyarat", pintar, nil, []Kelas{k("B", 3, 1, 0)}, true},
		{"paket tidak lengkap", m, nil, []Kelas{k("C", 2, 1, 0)}, false},
		{"paket lengkap", m, nil, []Kelas{k("C", 2, 1, 0), k("D", 1, 2, 0)}, true},
		{"angkatan salah", Mahasiswa{Angkatan: 2020}, nil, []Kelas{k("X", 3, 1, 0)}, false},
	}
	for _, c := range cases {
		t.Run(c.nama, func(t *testing.T) {
			if err := cfg.Check(c.m, c.sudah, c.paket); (err == nil) != c.ok {
				t.Fatalf("ok=%v err=%v", c.ok, err)
			}
		})
	}
}

func TestKonfigurasiProyek(t *testing.T) {
	c, err := Load("../../config/rules")
	if err != nil {
		t.Fatal(err)
	}
	if _, gagal := Verify(c, "../../config/cases"); len(gagal) > 0 {
		t.Fatal(gagal)
	}
}
