# KRSFlow

Backend API untuk alur Kartu Rencana Studi (KRS), ditulis dalam Go menggunakan [Fiber](https://gofiber.io/).

## Status saat ini

Implementasi awal menyediakan endpoint health check dan endpoint cek status KRS dengan penyimpanan in-memory dummy.

## Menjalankan API

```bash
go mod tidy
go run ./cmd/api
```

API berjalan pada port `3000`.

### Data dummy di Git Bash

Secara default, penyimpanan status kosong. Untuk memuat tiga status dummy saat menjalankan API dari Git Bash:

```bash
export SEED_DUMMY=true
go run ./cmd/api
```

Contoh cek status dari jendela Git Bash lain:

```bash
curl --include \
  --header "X-NIM: 434241001" \
  "http://localhost:3000/api/v1/krs/status/sub-001"
```

Data dummy mencakup `sub-001` (QUEUED) dan `sub-002` (CONFIRMED) untuk NIM `434241001`, serta `sub-003` (FAILED, reason `QUOTA_FULL`) untuk NIM `434241002`. Jalankan `unset SEED_DUMMY` di Git Bash sebelum menjalankan API untuk kembali ke perilaku default.

## Endpoint

| Method | Path | Deskripsi |
| --- | --- | --- |
| GET | `/api/v1/health` | Mengembalikan status kesehatan API |
| GET | `/api/v1/krs/status/:id` | Mengembalikan status pengajuan KRS berdasarkan ID |

Endpoint status sementara menerima NIM melalui header `X-NIM`. Header ini hanya untuk prototipe lokal dan tidak aman karena siapa saja dapat mengisinya. Autentikasi belum diimplementasikan; nantinya NIM wajib diambil dari token autentikasi. Status mengikuti alur `QUEUED`, `PROCESSING`, lalu `CONFIRMED`, `FAILED` (dengan `reason`), atau `COMPENSATED`.

Contoh respons:

```json
{
  "success": true,
  "message": "KRSFlow API is running",
  "data": {
    "service": "KRSFlow",
    "status": "healthy"
  }
}
```

## Konfigurasi

Salin `.env.example` menjadi `.env` bila diperlukan. File `.env` tidak dipantau oleh Git; jangan pernah memasukkan kredensial asli ke dalam repository.
