-- +goose Up
-- Durable capabilities are independent of the rebuildable content index.
CREATE TABLE shares (
 id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{64}$'),
 owner uuid NOT NULL,
 notebook_id text NOT NULL,
 key text NOT NULL DEFAULT '',
 password_hash text NOT NULL DEFAULT '',
 session_key bytea NOT NULL CHECK (octet_length(session_key) = 32),
 created_at timestamptz NOT NULL DEFAULT now(),
 expires_at timestamptz,
 FOREIGN KEY (notebook_id,owner) REFERENCES notebooks(id,owner) ON DELETE CASCADE,
 CHECK (key = '' OR key LIKE '%.md')
);
CREATE INDEX shares_owner_book ON shares(owner,notebook_id,created_at DESC,id);

-- +goose Down
DROP TABLE shares;
