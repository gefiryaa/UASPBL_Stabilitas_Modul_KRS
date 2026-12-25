# Prototipe submit KRS (bagian Cia: poin 3 dan 4)

## Alur
1. `POST /krs` (Bearer token) membawa `request_id` dan daftar kelas.
2. API memeriksa aturan fakultas, lalu skrip Lua Redis mengunci NIM dan mereservasi kursi (atomik).
3. Tiket dikirim ke quorum queue `krs.<fakultas>` dengan publisher confirm, API menjawab 202.
4. Worker menyimpan dalam satu transaksi, menulis status, baru ack.
5. `GET /krs/{request_id}` menampilkan MENUNGGU, DIPROSES, BERHASIL, SEBAGIAN, atau DITOLAK.

## Pengaman kuota dan duplikasi
| Lapisan | Mencegah | Kode | Uji |
|---|---|---|---|
| Lua: reservasi kursi | rebutan kursi | internal/quota | TestRebutanKelas |
| Lock in-flight per NIM | dua perangkat sekaligus | internal/quota | TestBanyakPerangkat |
| krs_request unik | pesan/retry terulang | internal/store | TestPesanTerulangDanPublishGagal |
| UPDATE bersyarat + UNIQUE | oversubscription, KRS ganda | internal/store | TestDatabasePenjagaTerakhir |
| Relay | publish gagal | internal/krs | TestPesanTerulangDanPublishGagal |
| DLQ setelah 5 kali gagal | pesan macet, kursi tertahan | internal/krs | TestDeadLetter |

## Aturan fakultas (CONTOH karangan untuk demo, ganti dengan aturan resmi)
| Fakultas | Pembeda |
|---|---|
| A | IF202 butuh prasyarat IF101 |
| B | KM101 dan praktikum KM101P harus satu paket |
| C | maksimum 20 SKS, atau 24 jika IPS >= 3,25 |
| D | angkatan 2023 belum dibuka |

A, B, D memakai batas 18/21/24 SKS menurut IPS. Semua memeriksa bentrok jadwal.
Cara menguji sebelum periode KRS: ubah `config/rules/X.json`, tambah skenario di
`config/cases/X.json`, naikkan `versi`, lalu `go run ./cmd/rulecheck` (exit 1 jika gagal).
Server juga menolak menyala jika ada kasus yang gagal.

## Menjalankan (Go 1.22+, Docker)
    docker compose up -d
    go mod download
    go test -p 1 ./...            # MENGHAPUS database dan Redis lokal
    go run ./cmd/server -seed     # data contoh, mencetak token
    go run ./cmd/server
    curl -XPOST localhost:8080/krs -H "Authorization: Bearer TOKEN" \
      -d '{"request_id":"demo-0001","kelas":["IF202-A","UM101-A"]}'

## Batasan
- PostgreSQL menggantikan Oracle. Untuk Oracle: ganti driver, placeholder, `ON CONFLICT`,
  `ANY($1)`, dan kode error unik (ORA-00001).
- Belum ada: drop/ganti kelas, TTL tiket,
  rate limit dan ruang tunggu, load test k6, integrasi PHP.
- Tiap fakultas punya antrean, worker, pool 10 koneksi, dan circuit breaker (5 gagal, jeda 10 detik).
  API (pool 20), proses, Redis, dan server database tetap dipakai bersama.
- `-seed` memuat ulang kuota Redis dari database: hanya saat antrean kosong.
- Diuji dengan RabbitMQ 3.12 satu node; ketahanan 3 node dan failover Redis belum diuji.
- Queue uji (`test...`) tidak dihapus otomatis.
