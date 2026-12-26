# Skenario Pengujian KRSFlow

Skenario berikut direncanakan untuk pengujian lokal. Hasil aktual belum diisi.

Alur state status: `QUEUED`, `PROCESSING`, lalu `CONFIRMED`, `FAILED`, atau `COMPENSATED`.

| ID | Tujuan | Langkah | Jumlah user | Hasil yang diharapkan | Indikator lulus |
|---|---|---|---:|---|---|
| STATUS-01 | Memastikan status pengajuan dapat dibaca oleh pemiliknya | GET `/api/v1/krs/status/sub-001` ke localhost dengan header `X-NIM: 434241001` | 1 | HTTP 200, `success` bernilai `true`, ID `sub-001`, state `QUEUED` | Kode HTTP dan ID serta state di respons sesuai harapan |
| STATUS-02 | Memastikan permintaan tanpa identitas ditolak | GET `/api/v1/krs/status/sub-001` tanpa header `X-NIM` | 1 | HTTP 401 dan `success` bernilai `false` | Kode HTTP 401 dan envelope error sesuai harapan |
| STATUS-03 | Memastikan status milik NIM lain tidak dapat dibaca | GET `/api/v1/krs/status/sub-003` dengan header `X-NIM: 434241001` | 1 | HTTP 404 dan `success` bernilai `false` | Kode HTTP 404, tanpa data status |
| STATUS-04 | Memastikan ID yang tidak dikenal menghasilkan not found | GET `/api/v1/krs/status/id-tidak-ada` dengan header `X-NIM: 434241001` | 1 | HTTP 404 dan `success` bernilai `false` | Kode HTTP 404, tanpa data status |
| STATUS-05 | Memastikan refresh status berulang tetap konsisten | Kirim berulang kali GET `/api/v1/krs/status/sub-001` dengan NIM pemilik yang sama | 1 | Setiap respons HTTP 200 dengan ID dan state yang konsisten | Semua respons berhasil dan ID serta state tidak berubah |
| LOAD-01 | Mengamati respons saat lonjakan akses bertahap | Jalankan GET health dan status terhadap localhost pada tahap 50, 200, lalu 500 user | 50, 200, 500 | Respons mengikuti kode HTTP yang diharapkan, tanpa kegagalan koneksi | Tidak ada respons gagal; catat metrik JMeter untuk tiap tahap |
| SUBMIT-01 (menunggu endpoint Cia) | Memastikan submit berulang dengan `idempotency_key` sama tidak membuat pengajuan ganda | Kirim payload submit yang sama berulang kali menggunakan `idempotency_key` yang sama, setelah endpoint Cia tersedia | 1 | Menunggu kontrak dan respons endpoint Cia; hasil yang diharapkan adalah satu pengajuan logis | Setelah endpoint tersedia, verifikasi ID pengajuan dan tidak adanya duplikasi |
| SUBMIT-02 (menunggu endpoint Cia) | Memeriksa submit bersamaan untuk satu NIM dari beberapa perangkat | Kirim permintaan submit bersamaan dengan NIM yang sama dari beberapa perangkat, setelah endpoint Cia tersedia | 1 NIM, 2 atau lebih perangkat | Menunggu aturan konkurensi dan kontrak endpoint Cia | Setelah endpoint tersedia, verifikasi hasil tiap permintaan terhadap aturan yang disepakati |
