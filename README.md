# KRSFlow

Backend API untuk alur Kartu Rencana Studi (KRS), ditulis dalam Go menggunakan [Fiber](https://gofiber.io/).

## Status saat ini

Implementasi awal berupa endpoint health check. Struktur folder untuk handler, middleware, model, repository, service, worker, database, dan migrasi sudah disiapkan untuk pengembangan berikutnya.

## Menjalankan API

```bash
go mod tidy
go run ./cmd/api
```

API berjalan pada port `3000`.

## Endpoint

| Method | Path | Deskripsi |
| --- | --- | --- |
| GET | `/api/v1/health` | Mengembalikan status kesehatan API |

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
