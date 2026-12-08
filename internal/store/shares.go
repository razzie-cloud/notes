package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"
)

// A share is an immutable live capability bound to a book ID and optional path.
// An empty Key grants the book's content namespace, never the physical S3 root.
type Share struct {
	ID, Owner, NotebookID, Key, PasswordHash string
	SessionKey                               []byte
	CreatedAt                                time.Time
	ExpiresAt                                *time.Time
	BookName, Kind                           string
}

func (s Share) Expired(now time.Time) bool { return s.ExpiresAt != nil && !now.Before(*s.ExpiresAt) }
func (s Share) IsDiagram() bool            { return s.Kind == "diagrams" }
func (s Share) WholeBook() bool            { return s.Key == "" }
func ValidShareID(id string) bool {
	if len(id) != 64 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

const shareColumns = "s.id,s.owner,s.notebook_id,s.key,s.password_hash,s.session_key,s.created_at,s.expires_at,n.name,n.kind"

func scanShare(row scanner) (s Share, err error) {
	err = row.Scan(&s.ID, &s.Owner, &s.NotebookID, &s.Key, &s.PasswordHash, &s.SessionKey, &s.CreatedAt, &s.ExpiresAt, &s.BookName, &s.Kind)
	return s, translate(err)
}
func (r *Repository) Shares(ctx context.Context, owner, book string, limit, offset int) ([]Share, error) {
	rows, err := r.Pool.Query(ctx, `SELECT `+shareColumns+` FROM shares s JOIN notebooks n ON n.id=s.notebook_id AND n.owner=s.owner
 WHERE s.owner=$1 AND ($2='' OR s.notebook_id=$2) ORDER BY s.created_at DESC,s.id LIMIT $3 OFFSET $4`, owner, book, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Share{}
	for rows.Next() {
		v, err := scanShare(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// PublicShare is the only unscoped capability lookup. All content/settings reads
// use its persisted owner and book, never proxy identity or caller-supplied IDs.
func (r *Repository) PublicShare(ctx context.Context, id string) (Share, error) {
	if !ValidShareID(id) {
		return Share{}, ErrNotFound
	}
	return scanShare(r.Pool.QueryRow(ctx, `SELECT `+shareColumns+` FROM shares s JOIN notebooks n ON n.id=s.notebook_id AND n.owner=s.owner
 WHERE s.id=$1 AND (s.expires_at IS NULL OR s.expires_at>now())`, id))
}
func (r *Repository) CreateShare(ctx context.Context, s *Share) error {
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return err
	}
	s.ID = hex.EncodeToString(token[:])
	s.SessionKey = make([]byte, 32)
	if _, err := rand.Read(s.SessionKey); err != nil {
		return err
	}
	return translate(r.Pool.QueryRow(ctx, `INSERT INTO shares(id,owner,notebook_id,key,password_hash,session_key,expires_at)
 VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING created_at`, s.ID, s.Owner, s.NotebookID, s.Key, s.PasswordHash, s.SessionKey, s.ExpiresAt).Scan(&s.CreatedAt))
}
func (r *Repository) RemoveShare(ctx context.Context, owner, id string) error {
	if !ValidShareID(id) {
		return ErrNotFound
	}
	result, err := r.Pool.Exec(ctx, `DELETE FROM shares WHERE id=$1 AND owner=$2`, id, owner)
	if err != nil {
		return translate(err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
