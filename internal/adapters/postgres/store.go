package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"speech-app/internal/domain"
)

type Store struct {
	pool *pgxpool.Pool
}

func Connect(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) Ensure(ctx context.Context, telegramID int64) (int64, error) {
	const q = `
INSERT INTO users (telegram_id) VALUES ($1)
ON CONFLICT (telegram_id) DO UPDATE SET telegram_id = EXCLUDED.telegram_id
RETURNING id`
	var id int64
	err := s.pool.QueryRow(ctx, q, telegramID).Scan(&id)
	return id, err
}

func (s *Store) Insert(ctx context.Context, userID int64, transcript, summary string) (int64, error) {
	const q = `INSERT INTO meetings (user_id, transcript, summary) VALUES ($1, $2, $3) RETURNING id`
	var id int64
	err := s.pool.QueryRow(ctx, q, userID, transcript, summary).Scan(&id)
	return id, err
}

func (s *Store) List(ctx context.Context, userID int64) ([]domain.Meeting, error) {
	const q = `SELECT id, transcript, summary, created_at FROM meetings WHERE user_id = $1 ORDER BY created_at DESC`
	rows, err := s.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMeetings(rows)
}

func (s *Store) Get(ctx context.Context, userID, meetingID int64) (domain.Meeting, error) {
	const q = `SELECT id, transcript, summary, created_at FROM meetings WHERE user_id = $1 AND id = $2`
	row := s.pool.QueryRow(ctx, q, userID, meetingID)
	m, err := scanMeeting(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Meeting{}, fmt.Errorf("meeting not found")
		}
		return domain.Meeting{}, err
	}
	return m, nil
}

func (s *Store) Search(ctx context.Context, userID int64, term string) ([]domain.Meeting, error) {
	term = strings.TrimSpace(term)
	if term == "" {
		return nil, nil
	}
	pattern := "%" + escapeLike(term) + "%"
	const q = `SELECT id, transcript, summary, created_at FROM meetings WHERE user_id = $1 AND transcript ILIKE $2 ESCAPE '\' ORDER BY created_at DESC`
	rows, err := s.pool.Query(ctx, q, userID, pattern)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMeetings(rows)
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func scanMeetings(rows pgx.Rows) ([]domain.Meeting, error) {
	var out []domain.Meeting
	for rows.Next() {
		var m domain.Meeting
		if err := rows.Scan(&m.ID, &m.Transcript, &m.Summary, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func scanMeeting(row pgx.Row) (domain.Meeting, error) {
	var m domain.Meeting
	err := row.Scan(&m.ID, &m.Transcript, &m.Summary, &m.CreatedAt)
	if err != nil {
		return domain.Meeting{}, err
	}
	return m, nil
}
