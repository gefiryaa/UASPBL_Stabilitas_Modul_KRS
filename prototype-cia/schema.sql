-- PostgreSQL dipakai sebagai pengganti Oracle pada prototipe.
CREATE TABLE IF NOT EXISTS mahasiswa (
  nim TEXT PRIMARY KEY, fakultas TEXT NOT NULL, angkatan INT NOT NULL,
  ips NUMERIC(3,2) NOT NULL, lulus TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS kelas (
  kelas_id TEXT PRIMARY KEY, matkul_id TEXT NOT NULL, sks INT NOT NULL,
  hari INT NOT NULL, mulai INT NOT NULL, selesai INT NOT NULL,
  kapasitas INT NOT NULL CHECK (kapasitas >= 0),
  terisi INT NOT NULL DEFAULT 0 CHECK (terisi BETWEEN 0 AND kapasitas));
CREATE TABLE IF NOT EXISTS krs_detail (
  nim TEXT NOT NULL REFERENCES mahasiswa, periode TEXT NOT NULL,
  matkul_id TEXT NOT NULL, kelas_id TEXT NOT NULL REFERENCES kelas,
  CONSTRAINT uq_krs UNIQUE (nim, periode, matkul_id));
CREATE TABLE IF NOT EXISTS krs_request (
  request_id TEXT PRIMARY KEY, nim TEXT NOT NULL, hasil TEXT NOT NULL DEFAULT '');
