package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	StateQueued      = "QUEUED"
	StateProcessing  = "PROCESSING"
	StateConfirmed   = "CONFIRMED"
	StateFailed      = "FAILED"
	StateCompensated = "COMPENSATED"
)

const (
	ReasonQuotaFull      = "QUOTA_FULL"
	ReasonDuplicateClass = "DUPLICATE_CLASS"
)

var ErrNotFound = errors.New("pengajuan KRS tidak ditemukan")

type Submission struct {
	ID             string
	NIM            string
	Fakultas       string
	IdempotencyKey string
	KodeKelas      []string
}

type Status struct {
	ID     string
	NIM    string
	State  string
	Reason string
}

type KRSRepository struct {
	db *pgxpool.Pool
}

func NewKRSRepository(db *pgxpool.Pool) *KRSRepository {
	return &KRSRepository{db: db}
}

func (r *KRSRepository) Save(ctx context.Context, s Submission) (string, error) {
	if len(s.KodeKelas) == 0 {
		return "", errors.New("daftar kelas kosong")
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		INSERT INTO krs_submissions (submission_id, nim, fakultas, idempotency_key)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT DO NOTHING`,
		s.ID, s.NIM, s.Fakultas, s.IdempotencyKey)
	if err != nil {
		return "", err
	}

	if tag.RowsAffected() == 0 {
		var id string
		err = tx.QueryRow(ctx, `
			SELECT submission_id FROM krs_submissions
			WHERE nim = $1 AND idempotency_key = $2`,
			s.NIM, s.IdempotencyKey).Scan(&id)
		return id, err
	}

	for _, kode := range s.KodeKelas {
		_, err = tx.Exec(ctx, `
			INSERT INTO krs_submission_kelas (submission_id, kode_kelas)
			VALUES ($1, $2)`, s.ID, kode)
		if err != nil {
			return "", err
		}
	}

	return s.ID, tx.Commit(ctx)
}

func (r *KRSRepository) MarkProcessing(ctx context.Context, id string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE krs_submissions SET state = $2, updated_at = now()
		WHERE submission_id = $1 AND state = $3`,
		id, StateProcessing, StateQueued)
	return err
}
func (r *KRSRepository) Confirm(ctx context.Context, id string) (Status, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Status{}, err
	}
	defer tx.Rollback(ctx)

	status, err := scanStatus(tx.QueryRow(ctx, `
		SELECT submission_id, nim, state, COALESCE(reason, '')
		FROM krs_submissions WHERE submission_id = $1 FOR UPDATE`, id))
	if err != nil || (status.State != StateQueued && status.State != StateProcessing) {
		return status, err
	}

	reason, err := enroll(ctx, tx, status)
	if err != nil {
		return Status{}, err
	}

	status.State, status.Reason = StateConfirmed, reason
	if reason != "" {
		status.State = StateFailed
	}

	_, err = tx.Exec(ctx, `
		UPDATE krs_submissions
		SET state = $2, reason = NULLIF($3, ''), updated_at = now()
		WHERE submission_id = $1`, id, status.State, status.Reason)
	if err != nil {
		return Status{}, err
	}

	return status, tx.Commit(ctx)
}

func enroll(ctx context.Context, tx pgx.Tx, s Status) (string, error) {
	rows, err := tx.Query(ctx, `
		SELECT kode_kelas FROM krs_submission_kelas
		WHERE submission_id = $1 ORDER BY kode_kelas`, s.ID)
	if err != nil {
		return "", err
	}
	classes, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", err
	}

	sp, err := tx.Begin(ctx) 
	if err != nil {
		return "", err
	}
	defer sp.Rollback(ctx)

	for _, kode := range classes {
		var semester string
		err = sp.QueryRow(ctx, `
			UPDATE kelas SET terisi = terisi + 1
			WHERE kode_kelas = $1 AND terisi < kapasitas
			RETURNING semester`, kode).Scan(&semester)
		if errors.Is(err, pgx.ErrNoRows) {
			return ReasonQuotaFull, nil
		}
		if err != nil {
			return "", err
		}

		_, err = sp.Exec(ctx, `
			INSERT INTO krs_mahasiswa (nim, kode_kelas, semester, submission_id)
			VALUES ($1, $2, $3, $4)`, s.NIM, kode, semester, s.ID)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
			return ReasonDuplicateClass, nil
		}
		if err != nil {
			return "", err
		}
	}

	return "", sp.Commit(ctx)
}

func (r *KRSRepository) GetStatus(ctx context.Context, id string) (Status, error) {
	return scanStatus(r.db.QueryRow(ctx, `
		SELECT submission_id, nim, state, COALESCE(reason, '')
		FROM krs_submissions WHERE submission_id = $1`, id))
}

func scanStatus(row pgx.Row) (Status, error) {
	var s Status
	err := row.Scan(&s.ID, &s.NIM, &s.State, &s.Reason)
	if errors.Is(err, pgx.ErrNoRows) {
		return Status{}, ErrNotFound
	}
	return s, err
}