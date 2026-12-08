// Package store owns durable owner-scoped connection and notebook settings.
// Credentials are held in PostgreSQL, as in Files, with no master key volume.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrForbidden      = errors.New("administrator required for shared connections")
	ErrNotFound       = errors.New("storage settings not found")
	ErrConflict       = errors.New("storage settings changed, name exists, or prefixes overlap")
	ErrPrefixOverlap  = fmt.Errorf("S3 mapping prefixes overlap: %w", ErrConflict)
	ErrBookNameExists = fmt.Errorf("book name already exists: %w", ErrConflict)
	ErrReadOnly       = errors.New("storage is read-only")
)

type Connection struct {
	ID, Owner, Name, Provider, Endpoint, Region, Bucket                 string
	PathStyle, ReadOnly, ConditionalWrites, Shared, UserIDPrefix, InUse bool
	Revision                                                            int64
	RetainSession                                                       bool   `json:"-"`
	AccessKey, SecretKey, SessionToken                                  string `json:"-"`
}
type Notebook struct {
	Kind                                                   string
	ID, Owner, ConnectionID, Name, Bucket, Prefix          string
	ReadOnly, Encrypted, DirectoryEncryption               bool
	FilenameEncryption, FilenameEncoding, Suffix, SecretID string
	Revision                                               int64
	ConnectionRevision                                     int64
	ConnectionReadOnly                                     bool `json:"-"`
	Default                                                bool `json:"-"`
}

func (n Notebook) IsDiagramBook() bool { return n.Kind == "diagrams" }
func (n Notebook) ContentKind() string {
	if n.IsDiagramBook() {
		return "diagrams"
	}
	return "notes"
}

func (n Notebook) Writable(c Connection) bool { return !n.ReadOnly && !c.ReadOnly }

type Secrets struct{ Password, Password2 string }
type Recovery struct {
	Provider            string `json:"provider"`
	PathStyle           bool   `json:"path_style"`
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Bucket              string `json:"bucket"`
	Prefix              string `json:"prefix"`
	Endpoint            string `json:"endpoint"`
	Region              string `json:"region"`
	FilenameEncryption  string `json:"filename_encryption"`
	FilenameEncoding    string `json:"filename_encoding"`
	DirectoryEncryption bool   `json:"directory_name_encryption"`
	Suffix              string `json:"suffix"`
	Password            string `json:"password"`
	Password2           string `json:"password2"`
}
type Repository struct{ Pool *pgxpool.Pool }

func translate(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var p *pgconn.PgError
	if errors.As(err, &p) && p.Code == "23505" && (p.ConstraintName == "notebooks_owner_kind_name_key" || p.ConstraintName == "notebooks_owner_name_key") {
		return ErrBookNameExists
	}
	if errors.As(err, &p) && (p.Code == "23505" || p.Code == "23503" || p.Code == "23514") {
		return ErrConflict
	}
	return err
}

const connCols = `id::text,owner::text,name,provider,endpoint,region,path_style,read_only,revision,conditional_writes,shared,user_id_prefix,EXISTS(SELECT 1 FROM notebooks WHERE connection_id=storage_connections.id),bucket`
const bookCols = `id,owner::text,connection_id::text,name,bucket,prefix,read_only,encrypted,directory_encryption,filename_encryption,filename_encoding,suffix,COALESCE(secret_id::text,''),revision,EXISTS(SELECT 1 FROM storage_connections WHERE id=notebooks.connection_id AND read_only),kind`

type scanner interface{ Scan(...any) error }

func scanConnection(s scanner) (c Connection, e error) {
	e = s.Scan(&c.ID, &c.Owner, &c.Name, &c.Provider, &c.Endpoint, &c.Region, &c.PathStyle, &c.ReadOnly, &c.Revision, &c.ConditionalWrites, &c.Shared, &c.UserIDPrefix, &c.InUse, &c.Bucket)
	return c, translate(e)
}
func scanNotebook(s scanner) (n Notebook, e error) {
	e = s.Scan(&n.ID, &n.Owner, &n.ConnectionID, &n.Name, &n.Bucket, &n.Prefix, &n.ReadOnly, &n.Encrypted, &n.DirectoryEncryption, &n.FilenameEncryption, &n.FilenameEncoding, &n.Suffix, &n.SecretID, &n.Revision, &n.ConnectionReadOnly, &n.Kind)
	return n, translate(e)
}
func validID(id string) bool {
	v, e := uuid.Parse(id)
	return e == nil && v != uuid.Nil && v.String() == id
}
func (r *Repository) Connections(ctx context.Context, owner string) ([]Connection, error) {
	rows, e := r.Pool.Query(ctx, `SELECT `+connCols+` FROM storage_connections WHERE (owner=$1 OR shared) ORDER BY shared DESC,name`, owner)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Connection{}
	for rows.Next() {
		c, e := scanConnection(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
func (r *Repository) Connection(ctx context.Context, owner, id string) (Connection, error) {
	if !validID(id) {
		return Connection{}, ErrNotFound
	}
	return scanConnection(r.Pool.QueryRow(ctx, `SELECT `+connCols+` FROM storage_connections WHERE (owner=$1 OR shared) AND id=$2`, owner, id))
}
func (r *Repository) Notebooks(ctx context.Context, owner string) ([]Notebook, error) {
	rows, e := r.Pool.Query(ctx, `SELECT `+bookCols+` FROM notebooks WHERE owner=$1 ORDER BY name,id`, owner)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Notebook{}
	for rows.Next() {
		n, e := scanNotebook(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, n)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	rows.Close()
	if len(out) == 0 {
		return out, nil
	}
	var selected string
	e = r.Pool.QueryRow(ctx, `SELECT notebook_id FROM notebook_preferences WHERE owner=$1`, owner).Scan(&selected)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return nil, e
	}
	// Retain the existing alphabetical fallback before a choice or after removal.
	index := 0
	for i := range out {
		if out[i].ID == selected {
			index = i
			break
		}
	}
	out[index].Default = true
	return out, nil
}

func (r *Repository) SetDefaultNotebook(ctx context.Context, owner, id string) error {
	if !validID(owner) || !validID(id) {
		return ErrNotFound
	}
	result, err := r.Pool.Exec(ctx, `INSERT INTO notebook_preferences(owner,notebook_id)
	 SELECT owner,id FROM notebooks WHERE owner=$1 AND id=$2
	 ON CONFLICT(owner) DO UPDATE SET notebook_id=EXCLUDED.notebook_id`, owner, id)
	if err != nil {
		return translate(err)
	}
	if result.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}
func (r *Repository) Notebook(ctx context.Context, owner, id string) (Notebook, error) {
	if !validID(id) {
		return Notebook{}, ErrNotFound
	}
	return scanNotebook(r.Pool.QueryRow(ctx, `SELECT `+bookCols+` FROM notebooks WHERE owner=$1 AND id=$2`, owner, id))
}

// Target is for trusted River jobs; HTTP callers must use Notebook with an owner.
func (r *Repository) Target(ctx context.Context, id string) (Notebook, error) {
	if !validID(id) {
		return Notebook{}, ErrNotFound
	}
	return scanNotebook(r.Pool.QueryRow(ctx, `SELECT `+bookCols+` FROM notebooks WHERE id=$1`, id))
}
func (r *Repository) Targets(ctx context.Context, cursor string) ([]Notebook, error) {
	rows, e := r.Pool.Query(ctx, `SELECT `+bookCols+` FROM notebooks WHERE id>$1 ORDER BY id LIMIT 200`, cursor)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Notebook{}
	for rows.Next() {
		n, e := scanNotebook(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Locked reads lock both policy rows until the S3 call finishes. Management
// updates/deletions wait, so a stale handle cannot bypass a read-only change.
func (r *Repository) Locked(ctx context.Context, tx pgx.Tx, owner, id string) (Notebook, Connection, Secrets, error) {
	n, e := scanNotebook(tx.QueryRow(ctx, `SELECT `+bookCols+` FROM notebooks WHERE owner=$1 AND id=$2 FOR SHARE`, owner, id))
	if e != nil {
		return n, Connection{}, Secrets{}, e
	}
	c, e := scanConnection(tx.QueryRow(ctx, `SELECT `+connCols+` FROM storage_connections WHERE (owner=$1 OR shared) AND id=$2 FOR SHARE`, owner, n.ConnectionID))
	if e != nil {
		return n, c, Secrets{}, e
	}
	e = tx.QueryRow(ctx, `SELECT access_key,secret_key,session_token FROM storage_connections WHERE (owner=$1 OR shared) AND id=$2`, owner, c.ID).Scan(&c.AccessKey, &c.SecretKey, &c.SessionToken)
	if e != nil {
		return n, c, Secrets{}, e
	}
	var secret Secrets
	if n.Encrypted {
		e = tx.QueryRow(ctx, `SELECT password,password2 FROM storage_secrets WHERE owner=$1 AND id=$2`, owner, n.SecretID).Scan(&secret.Password, &secret.Password2)
	}
	return n, c, secret, translate(e)
}
func (r *Repository) SaveConnection(ctx context.Context, c *Connection) error {
	if c.Shared && !IsAdmin(ctx) {
		return ErrForbidden
	}
	if c.UserIDPrefix && !c.Shared {
		return ErrConflict
	}
	if !validID(c.Owner) || c.ID != "" && !validID(c.ID) {
		return ErrNotFound
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if c.ID == "" {
		c.ID = uuid.NewString()
		c.Revision = 1
		_, e = tx.Exec(ctx, `INSERT INTO storage_connections(id,owner,name,provider,endpoint,region,path_style,read_only,access_key,secret_key,session_token,conditional_writes,shared,user_id_prefix,bucket) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`, c.ID, c.Owner, c.Name, c.Provider, c.Endpoint, c.Region, c.PathStyle, c.ReadOnly, c.AccessKey, c.SecretKey, c.SessionToken, c.ConditionalWrites, c.Shared, c.UserIDPrefix, c.Bucket)
	} else {
		old, err := scanConnection(tx.QueryRow(ctx, `SELECT `+connCols+` FROM storage_connections WHERE (owner=$1 OR shared) AND id=$2 FOR UPDATE`, c.Owner, c.ID))
		if err != nil {
			return err
		}
		if old.Shared && !IsAdmin(ctx) {
			return ErrForbidden
		}
		if old.Shared != c.Shared || old.Owner != c.Owner {
			return ErrConflict
		}
		if old.Revision != c.Revision {
			return ErrConflict
		}
		var attached bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM notebooks WHERE connection_id=$1)`, c.ID).Scan(&attached); e != nil {
			return e
		}
		if attached && (old.Provider != c.Provider || old.Endpoint != c.Endpoint || old.Region != c.Region || old.PathStyle != c.PathStyle || old.UserIDPrefix != c.UserIDPrefix) {
			return ErrConflict
		}
		if old.ConditionalWrites != c.ConditionalWrites || !attached {
			// Switching validator schemes requires editors to reload. Never reuse
			// an earlier compatibility-mode revision after a strict-mode write or
			// after a detached connection changes its storage location.
			if _, e = tx.Exec(ctx, `DELETE FROM object_write_versions WHERE scope=$1`, c.ID); e != nil {
				return e
			}
		}
		// Blank secret inputs retain existing values; clearing a session token is explicit.
		if c.AccessKey == "" || c.SecretKey == "" {
			var a, s string
			if e = tx.QueryRow(ctx, `SELECT access_key,secret_key FROM storage_connections WHERE (owner=$1 OR shared) AND id=$2`, c.Owner, c.ID).Scan(&a, &s); e != nil {
				return e
			}
			if c.AccessKey == "" {
				c.AccessKey = a
			}
			if c.SecretKey == "" {
				c.SecretKey = s
			}
		}
		_, e = tx.Exec(ctx, `UPDATE storage_connections SET name=$3,provider=$4,endpoint=$5,region=$6,path_style=$7,read_only=$8,access_key=$9,secret_key=$10,session_token=CASE WHEN $12 THEN session_token ELSE $11 END,conditional_writes=$13,user_id_prefix=$14,bucket=$15,revision=revision+1 WHERE owner=$1 AND id=$2`, c.Owner, c.ID, c.Name, c.Provider, c.Endpoint, c.Region, c.PathStyle, c.ReadOnly, c.AccessKey, c.SecretKey, c.SessionToken, c.RetainSession, c.ConditionalWrites, c.UserIDPrefix, c.Bucket)
		c.Revision++
	}
	if e != nil {
		return translate(e)
	}
	return translate(tx.Commit(ctx))
}
func (r *Repository) SaveNotebook(ctx context.Context, n *Notebook, secret Secrets) error {
	if n.Kind == "" {
		n.Kind = "notes"
	}
	if n.Kind != "notes" && n.Kind != "diagrams" {
		return ErrConflict
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if n.ID != "" {
		result, e := tx.Exec(ctx, `UPDATE notebooks SET name=$3,read_only=$4,revision=revision+1 WHERE owner=$1 AND id=$2 AND revision=$5 AND kind=$6`, n.Owner, n.ID, n.Name, n.ReadOnly, n.Revision, n.Kind)
		if e != nil {
			return translate(e)
		}
		if result.RowsAffected() != 1 {
			return ErrConflict
		}
		n.Revision++
		return tx.Commit(ctx)
	}
	if !validID(n.ConnectionID) || !validID(n.Owner) {
		return ErrNotFound
	}
	c, e := scanConnection(tx.QueryRow(ctx, `SELECT `+connCols+` FROM storage_connections WHERE (owner=$1 OR shared) AND id=$2 FOR SHARE`, n.Owner, n.ConnectionID))
	if e != nil {
		return e
	}
	if n.ConnectionRevision != 0 && n.ConnectionRevision != c.Revision {
		return ErrConflict
	}
	n.Bucket, e = c.BucketFor(n.Bucket)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,2))`, n.ConnectionID+":"+n.Bucket); e != nil {
		return e
	}
	var overlap bool
	// Different book kinds own disjoint notes/ and diagrams/ namespaces. They
	// can share exactly one root if every object can be read with the same
	// cipher; nested roots and duplicate namespaces must still be rejected.
	e = tx.QueryRow(ctx, `SELECT EXISTS(
 SELECT 1 FROM notebooks b LEFT JOIN storage_secrets s ON s.id=b.secret_id AND s.owner=b.owner
 WHERE b.owner=$1 AND b.connection_id=$2 AND b.bucket=$3
 AND (b.prefix=$4 OR b.prefix='' OR $4='' OR starts_with(b.prefix,$4||'/') OR starts_with($4,b.prefix||'/'))
 AND NOT (b.prefix=$4 AND b.kind<>$5 AND b.encrypted=$6 AND (
  NOT b.encrypted OR (b.filename_encryption=$7 AND b.filename_encoding=$8
   AND b.directory_encryption=$9 AND b.suffix=$10 AND s.id IS NOT NULL
   AND s.password=$11 AND s.password2=$12))))`, n.Owner, n.ConnectionID, n.Bucket, n.Prefix, n.Kind, n.Encrypted,
		n.FilenameEncryption, n.FilenameEncoding, n.DirectoryEncryption, n.Suffix, secret.Password, secret.Password2).Scan(&overlap)
	if e != nil {
		return e
	}
	if overlap {
		return ErrPrefixOverlap
	}
	n.ID = uuid.NewString()
	n.Revision = 1
	if n.Encrypted {
		n.SecretID = uuid.NewString()
		recovery := Recovery{Provider: c.Provider, PathStyle: c.PathStyle, ID: n.SecretID, Name: n.Name, Bucket: n.Bucket, Prefix: c.StoragePrefix(n.Owner, n.Prefix), Endpoint: c.Endpoint, Region: c.Region, FilenameEncryption: n.FilenameEncryption, FilenameEncoding: n.FilenameEncoding, DirectoryEncryption: n.DirectoryEncryption, Suffix: n.Suffix, Password: secret.Password, Password2: secret.Password2}
		data, e := json.Marshal(recovery)
		if e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO storage_secrets(id,owner,password,password2,recovery) VALUES($1,$2,$3,$4,$5)`, n.SecretID, n.Owner, secret.Password, secret.Password2, data); e != nil {
			return e
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO notebooks(id,owner,connection_id,name,bucket,prefix,read_only,encrypted,directory_encryption,filename_encryption,filename_encoding,suffix,secret_id,kind) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,NULLIF($13,'')::uuid,$14)`, n.ID, n.Owner, n.ConnectionID, n.Name, n.Bucket, n.Prefix, n.ReadOnly, n.Encrypted, n.DirectoryEncryption, n.FilenameEncryption, n.FilenameEncoding, n.Suffix, n.SecretID, n.Kind)
	if e != nil {
		return translate(e)
	}
	return translate(tx.Commit(ctx))
}
func (r *Repository) RemoveNotebook(ctx context.Context, owner, id string, revision int64) error {
	if !validID(id) {
		return ErrNotFound
	}
	res, e := r.Pool.Exec(ctx, `DELETE FROM notebooks WHERE owner=$1 AND id=$2 AND revision=$3`, owner, id, revision)
	if e != nil {
		return translate(e)
	}
	if res.RowsAffected() != 1 {
		return ErrConflict
	}
	return nil
}
func (r *Repository) RemoveConnection(ctx context.Context, owner, id string, revision int64) error {
	if !validID(id) {
		return ErrNotFound
	}
	c, err := r.Connection(ctx, owner, id)
	if err != nil {
		return err
	}
	if c.Shared && !IsAdmin(ctx) {
		return ErrForbidden
	}
	res, e := r.Pool.Exec(ctx, `DELETE FROM storage_connections WHERE owner=$1 AND id=$2 AND revision=$3`, c.Owner, id, revision)
	if e != nil {
		return translate(e)
	}
	if res.RowsAffected() != 1 {
		return ErrConflict
	}
	return nil
}

type RecoveryInfo struct{ ID, Name string }

func (r *Repository) Recoveries(ctx context.Context, owner string) ([]RecoveryInfo, error) {
	rows, e := r.Pool.Query(ctx, `SELECT id::text,recovery->>'name' FROM storage_secrets WHERE owner=$1 ORDER BY created_at`, owner)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []RecoveryInfo{}
	for rows.Next() {
		var v RecoveryInfo
		if e = rows.Scan(&v.ID, &v.Name); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (r *Repository) Recovery(ctx context.Context, owner, id string) ([]byte, error) {
	if !validID(id) {
		return nil, ErrNotFound
	}
	var b []byte
	e := r.Pool.QueryRow(ctx, `SELECT recovery FROM storage_secrets WHERE owner=$1 AND id=$2`, owner, id).Scan(&b)
	return b, translate(e)
}
func ValidName(s string) bool {
	return strings.TrimSpace(s) == s && len(s) > 0 && len(s) <= 120 && !strings.ContainsAny(s, "\x00\r\n")
}

func (r *Repository) Credentials(ctx context.Context, owner, id string) (Connection, error) {
	c, e := r.Connection(ctx, owner, id)
	if e != nil {
		return c, e
	}
	e = r.Pool.QueryRow(ctx, `SELECT access_key,secret_key,session_token FROM storage_connections WHERE (owner=$1 OR shared) AND id=$2`, owner, id).Scan(&c.AccessKey, &c.SecretKey, &c.SessionToken)
	return c, translate(e)
}

type transactionKey struct{}

// WithTransaction lets storage checks share the caller's index/write transaction
// rather than acquiring a second pool connection while holding an object lock.
func WithTransaction(ctx context.Context, tx pgx.Tx) context.Context {
	return context.WithValue(ctx, transactionKey{}, tx)
}
func Transaction(ctx context.Context) pgx.Tx {
	tx, _ := ctx.Value(transactionKey{}).(pgx.Tx)
	return tx
}
