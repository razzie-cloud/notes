-- +goose Up
CREATE TABLE notebook_preferences (
 owner uuid PRIMARY KEY,
 notebook_id text NOT NULL,
 FOREIGN KEY(notebook_id,owner) REFERENCES notebooks(id,owner) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE notebook_preferences;
