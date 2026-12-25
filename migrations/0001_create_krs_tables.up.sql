BEGIN;

CREATE TABLE kelas (
    kode_kelas VARCHAR(30) PRIMARY KEY,
    semester   VARCHAR(10) NOT NULL,
    kapasitas  INTEGER     NOT NULL CHECK (kapasitas >= 0),
    terisi     INTEGER     NOT NULL DEFAULT 0,
    CHECK (terisi >= 0 AND terisi <= kapasitas),
    UNIQUE (kode_kelas, semester)
);

CREATE TABLE krs_submissions (
    submission_id   TEXT         PRIMARY KEY,
    nim             VARCHAR(20)  NOT NULL,
    fakultas        VARCHAR(10)  NOT NULL,
    idempotency_key VARCHAR(100) NOT NULL,
    state           VARCHAR(20)  NOT NULL DEFAULT 'QUEUED'
        CHECK (state IN ('QUEUED', 'CONFIRMED', 'FAILED', 'COMPENSATED')),
    reason          TEXT,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CHECK (state <> 'FAILED' OR reason IS NOT NULL),
    UNIQUE (nim, idempotency_key),
    UNIQUE (submission_id, nim)
);

CREATE TABLE krs_submission_kelas (
    submission_id TEXT        NOT NULL REFERENCES krs_submissions (submission_id),
    kode_kelas    VARCHAR(30) NOT NULL REFERENCES kelas (kode_kelas),
    PRIMARY KEY (submission_id, kode_kelas)
);

CREATE TABLE krs_mahasiswa (
    nim           VARCHAR(20) NOT NULL,
    kode_kelas    VARCHAR(30) NOT NULL,
    semester      VARCHAR(10) NOT NULL,
    submission_id TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (nim, kode_kelas, semester),
    FOREIGN KEY (kode_kelas, semester) REFERENCES kelas (kode_kelas, semester),
    FOREIGN KEY (submission_id, nim)
        REFERENCES krs_submissions (submission_id, nim),
    FOREIGN KEY (submission_id, kode_kelas)
        REFERENCES krs_submission_kelas (submission_id, kode_kelas)
);

COMMIT;