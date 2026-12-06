-- +goose Up
-- Personal, path-bound preferences survive rebuilding the disposable object index.
CREATE TABLE pinned_notes (
 notebook_id text NOT NULL,
 owner uuid NOT NULL,
 key text NOT NULL,
 PRIMARY KEY (notebook_id,owner,key),
 FOREIGN KEY (notebook_id,owner) REFERENCES notebooks(id,owner) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE pinned_notes;
