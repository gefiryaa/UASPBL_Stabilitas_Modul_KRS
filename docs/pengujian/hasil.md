# Hasil Pengujian KRSFlow

## 1. Lingkungan

| Komponen | Spesifikasi |
|---|---|
| CPU | 11th Gen Intel Core i3-1115G4 @ 3.00 GHz, 2 core, 4 logical processor |
| RAM | 11,79 GiB terdeteksi oleh sistem |
| OS | Microsoft Windows 11 Home Single Language, 64-bit, versi 10.0.26300, build 26300 |
| Go | go1.27.3 windows/amd64 |
| Java | Microsoft OpenJDK 21.0.13.0.2 LTS |
| Apache JMeter | 5.6.3 |

## 2. Konfigurasi tahap

Semua pengujian JMeter memakai [rencana uji](../../jmeter/krs_status.jmx), dengan dua request GET berulang: `/api/v1/health` dan `/api/v1/krs/status/sub-001`. Request status memakai header `X-NIM: 434241001`. Kedua request memiliki assertion kode HTTP 200. Parameter jumlah thread, ramp-up, dan durasi diberikan melalui properti `-J`.

| Tahap | Threads | Ramp-up | Durasi |
|---|---:|---:|---:|
| Baseline | 1 | 1 detik | 10 detik |
| Beban 1 | 50 | 10 detik | 60 detik |
| Beban 2 | 200 | 10 detik | 60 detik |
| Beban 3 | 500 | 10 detik | 60 detik |

## 3. Metrik JMeter

Jumlah request, rata-rata, error rate, dan throughput diambil dari `statistics.json` dan dicocokkan dengan sampel JTL. P95 dan p99 dihitung dari seluruh nilai `elapsed` pada file JTL dengan metode nearest-rank. Untuk n sampel dan persentil p, rank adalah ceil(p x n); nilai pada rank tersebut setelah pengurutan menaik menjadi persentil. Jumlah request total menjumlahkan sampel kedua endpoint. Throughput dalam request per detik. Waktu respons dalam milidetik. Nilai rata-rata dan throughput dibulatkan untuk tampilan.

| Tahap | Cakupan | Jumlah request | Throughput (req/detik) | Rata-rata (ms) | p95 (ms) | p99 (ms) | Error rate |
|---|---|---:|---:|---:|---:|---:|---:|
| Baseline | Total | 89.074 | 9.087,33 | 0,085 | 1 | 1 | 0,00% |
| Baseline | GET health | 44.537 | 4.543,66 | 0,083 | 1 | 1 | 0,00% |
| Baseline | GET status | 44.537 | 4.569,30 | 0,086 | 1 | 1 | 0,00% |
| 50 user | Total | 1.749.857 | 29.223,70 | 1,551 | 5 | 10 | 0,00% |
| 50 user | GET health | 874.943 | 14.612,34 | 1,561 | 5 | 10 | 0,00% |
| 50 user | GET status | 874.914 | 14.619,67 | 1,540 | 5 | 10 | 0,00% |
| 200 user | Total | 1.682.878 | 28.099,48 | 6,516 | 16 | 35 | 0,00% |
| 200 user | GET health | 841.488 | 14.050,56 | 6,574 | 16 | 36 | 0,00% |
| 200 user | GET status | 841.390 | 14.060,43 | 6,459 | 16 | 35 | 0,00% |
| 500 user | Total | 1.452.798 | 24.402,42 | 18,871 | 41 | 116 | 0,00% |
| 500 user | GET health | 726.504 | 12.202,97 | 19,366 | 41 | 120 | 0,00% |
| 500 user | GET status | 726.294 | 12.212,98 | 18,377 | 40 | 113 | 0,00% |

Pencocokan ulang dengan tabel sebelumnya menunjukkan jumlah request, rata-rata pada presisi tiga desimal, dan error rate tidak berubah. Tidak ditemukan selisih pada metrik tersebut. Nilai p95 dan p99 di atas adalah hasil hitung ulang dari seluruh sampel JTL.

JTL dan HTML report disimpan lokal di `jmeter/hasil/` dan tidak di-commit karena ukuran file besar. File per tahap: `baseline-1user-10s.jtl` dan `baseline-1user-10s-report/`, `50users-ramp10-duration60.jtl` dan `50users-ramp10-duration60-report/`, `200users-ramp10-duration60.jtl` dan `200users-ramp10-duration60-report/`, serta `500users-ramp10-duration60.jtl` dan `500users-ramp10-duration60-report/`.

## 4. Hasil Postman

Postman Collection dijalankan manual dengan 10/10 test PASS.

## 5. Analisis

Throughput total tertinggi tercatat pada 50 user, yaitu 29.223,70 request per detik. Throughput turun menjadi 28.099,48 pada 200 user dan 24.402,42 pada 500 user. Rata-rata dan latensi persentil naik seiring peningkatan jumlah user. P95 hasil nearest-rank naik dari 5 ms pada 50 user menjadi 16 ms pada 200 user dan 41 ms pada 500 user. Tidak ada error yang tercatat pada semua tahap.

## 6. Keterbatasan

- Status berasal dari data dummy in-memory. Pengujian tidak memakai Redis atau database.
- JMeter dan server berjalan pada mesin yang sama, sehingga hasil dipengaruhi sumber daya laptop dan tidak mewakili jaringan atau lingkungan deployment.
- Request dikirim berulang tanpa jeda atau think time.
- Pengujian beban berlangsung singkat, yaitu 60 detik per tahap.
- Endpoint submit belum diuji. Skenario submit masih menunggu endpoint Cia.
- Jumlah thread JMeter bukan jumlah mahasiswa unik.
- Hasil ini bukan bukti kapasitas produksi.
