package database

import (
	"os"
	"testing"
)

func TestConnectPostgres(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL belum tersedia")
	}

	pool, err := ConnectPostgres(databaseURL)
	if err != nil {
		t.Fatalf("gagal koneksi PostgreSQL: %v", err)
	}
	defer pool.Close()

	t.Log("Berhasil terhubung ke PostgreSQL")
}
